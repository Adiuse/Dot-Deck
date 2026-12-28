package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var assets embed.FS

var profiles = []string{"profile-1", "profile-2", "profile-3", "profile-4", "profile-5"}
var profileRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

func parseProfiles(raw string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, item := range strings.Split(raw, ",") {
		p := strings.TrimSpace(item)
		if !profileRE.MatchString(p) || seen[p] || len(out) >= 16 {
			return nil, errors.New("invalid or duplicate browser profile ID; use 1–16 comma-separated identifiers")
		}
		seen[p] = true
		out = append(out, p)
	}
	return out, nil
}

var tabRE = regexp.MustCompile(`^tab-[0-9]+$`)
var dotPathRE = regexp.MustCompile(`^/dots/[A-Za-z0-9_~-]+/?$`)
var chatPathRE = regexp.MustCompile(`^/c/[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}/?$`)

func validPath(p string) bool { return dotPathRE.MatchString(p) || chatPathRE.MatchString(p) }

var errTarget = errors.New("Conversation tab is no longer available; refresh the profile list")

type Target struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Temporary bool   `json:"temporary,omitempty"`
}
type Profile struct {
	ID      string   `json:"id"`
	Targets []Target `json:"targets"`
	Error   string   `json:"error,omitempty"`
}
type MessageLink struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Label string `json:"label"`
	Href  string `json:"href"`
}
type Media struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
}
type Choice struct {
	Label    string `json:"label"`
	Disabled bool   `json:"disabled"`
}
type Question struct {
	Text    string   `json:"text"`
	Choices []Choice `json:"choices"`
}
type Message struct {
	ID         string        `json:"id"`
	Self       bool          `json:"self"`
	Text       string        `json:"text"`
	Attachment bool          `json:"attachment,omitempty"`
	Links      []MessageLink `json:"links,omitempty"`
	Media      []Media       `json:"media,omitempty"`
	Question   *Question     `json:"question,omitempty"`
}
type Chat struct {
	Path          string    `json:"path"`
	Title         string    `json:"title"`
	Messages      []Message `json:"messages"`
	Composer      bool      `json:"composer"`
	Draft         string    `json:"draft,omitempty"`
	SendReady     bool      `json:"sendReady"`
	SendWarning   string    `json:"sendWarning,omitempty"`
	Busy          bool      `json:"busy,omitempty"`
	HasAttachment bool      `json:"hasAttachment,omitempty"`
	TabState      string    `json:"tabState,omitempty"`
	PendingRows   int       `json:"pendingRows,omitempty"`
}
type Request struct {
	Profile string `json:"profile"`
	Tab     string `json:"tab"`
	Path    string `json:"path"`
	Text    string `json:"text,omitempty"`
	LowRAM  bool   `json:"lowRAM,omitempty"`
}
type Adapter interface {
	List(context.Context, string) ([]Target, error)
	Read(context.Context, Request) (Chat, error)
	Send(context.Context, Request) (Chat, error)
}

type Real struct {
	wrapper       string
	locks         map[string]*sync.Mutex
	lowGate       chan struct{}
	richAttempted sync.Map
}

func newReal(wrapper string) *Real {
	x := &Real{wrapper: wrapper, locks: map[string]*sync.Mutex{}, lowGate: make(chan struct{}, 1)}
	for _, p := range profiles {
		x.locks[p] = &sync.Mutex{}
	}
	return x
}
func validProfile(p string) bool {
	for _, v := range profiles {
		if p == v {
			return true
		}
	}
	return false
}
func validRequest(q Request) bool {
	if q.LowRAM {
		return validProfile(q.Profile) && chatPathRE.MatchString(q.Path) && (q.Tab == "" || tabRE.MatchString(q.Tab))
	}
	return validProfile(q.Profile) && tabRE.MatchString(q.Tab) && validPath(q.Path)
}

type limitBuffer struct {
	bytes.Buffer
	remaining int
}

func (b *limitBuffer) Write(p []byte) (int, error) {
	if len(p) > b.remaining {
		return 0, errors.New("browser response too large")
	}
	n, e := b.Buffer.Write(p)
	b.remaining -= n
	return n, e
}
func (r *Real) call(ctx context.Context, p, op string, args ...string) (json.RawMessage, error) {
	if !validProfile(p) {
		return nil, errTarget
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	a := append([]string{p, op}, args...)
	cmd := exec.CommandContext(ctx, r.wrapper, a...)
	var out limitBuffer
	out.remaining = 2 << 20
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return nil, errors.New("Browser Hand unavailable or browser permission denied")
	}
	var x struct {
		Success bool            `json:"success"`
		Result  json.RawMessage `json:"result"`
		Error   string          `json:"error"`
	}
	if json.Unmarshal(out.Bytes(), &x) != nil || !x.Success {
		return nil, errors.New("Browser Hand rejected the operation; check browser permissions")
	}
	if op == "tabs" || op == "open" || op == "close" {
		return json.RawMessage(out.Bytes()), nil
	}
	return x.Result, nil
}
func (r *Real) list(ctx context.Context, p string) ([]Target, error) {
	raw, e := r.call(ctx, p, "tabs", "--query", "chatgpt.com/")
	if e != nil {
		return nil, e
	}
	var data struct {
		Tabs []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
			URL   string `json:"url"`
		} `json:"tabs"`
	}
	if json.Unmarshal(raw, &data) != nil {
		return nil, errors.New("Invalid browser tab response")
	}
	out := []Target{}
	for _, t := range data.Tabs {
		u, e := url.Parse(t.URL)
		if e != nil || u.Scheme != "https" || u.Host != "chatgpt.com" || u.User != nil || u.EscapedPath() != u.Path || !validPath(u.Path) || !tabRE.MatchString(t.ID) {
			continue
		}
		name := strings.TrimSpace(t.Title)
		if name == "" {
			name = "Conversation"
		}
		if len(name) > 160 {
			name = name[:160]
		}
		out = append(out, Target{t.ID, name, u.Path, u.Query().Get("temporary-chat") == "true"})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
func (r *Real) List(ctx context.Context, p string) ([]Target, error) {
	if !validProfile(p) {
		return nil, errTarget
	}
	m := r.locks[p]
	m.Lock()
	defer m.Unlock()
	return r.list(ctx, p)
}

// Preserve rendered labels and the actual href of visible public anchors.
// UTF-16 offsets match JavaScript slicing in the renderer. Ambiguous labels
// are emitted without offsets and displayed separately, never guessed.
const linkSnapshotJS = `const messageLinks=(root,text,base=0)=>{
 const groups=new Map();const out=[];
 for(const a of root.querySelectorAll('a[href]')){
  if(!a.getClientRects().length||a.closest('[aria-hidden="true"],[hidden],[data-open="false"]')||getComputedStyle(a).visibility!=='visible')continue;
  const label=a.innerText||'';if(!label.trim()||label.length>24000||!a.href)continue;
  let u;try{u=new URL(a.href)}catch{continue}
  if(!['http:','https:'].includes(u.protocol)||!u.hostname||u.username||u.password||u.href.length>8192)continue;
  if(!groups.has(label))groups.set(label,[]);groups.get(label).push(u.href);
 }
 for(const [label,hrefs] of groups){
  const positions=[];let from=0,found;
  while((found=text.indexOf(label,from))!==-1){positions.push(found);from=found+label.length}
  for(let i=0;i<hrefs.length;i++){
   const start=positions.length===hrefs.length?positions[i]+base:-1;
   out.push({start,end:start<0?-1:start+label.length,label,href:hrefs[i]});
  }
 }
 return out;
};`
const dotRichJS = `
const visible=e=>!!e&&e.getClientRects().length>0&&!e.closest('[aria-hidden="true"],[hidden]');
const messageRows=()=>[...document.querySelectorAll('article[data-message-id]')].slice(-60);
const imgRows=a=>[...a.querySelectorAll('button.attachment-image-trigger img.attachment-image')].filter(visible);
const cardInfo=a=>{
 const cards=[...a.querySelectorAll('[data-dot-request-card="true"]')].filter(visible);
 if(cards.length!==1)return null;
 const card=cards[0],group=card.querySelector('[role="group"]');
 if(!group||!visible(group)||group.parentElement!==card||card.firstElementChild===group)return null;
 const text=card.firstElementChild.innerText.trim(),buttons=[...group.children];
 if(!text||text.length>4000||buttons.length<2||buttons.length>12||!buttons.every(b=>b.matches('button[data-option-picker-choice="true"][data-dot-request-action="true"]')&&visible(b)))return null;
 const choices=buttons.map(b=>({label:(b.querySelector('.message-bubble-label')?.innerText||'').trim(),disabled:b.disabled||b.getAttribute('aria-disabled')==='true'}));
 if(choices.some(c=>!c.label||c.label.length>500)||new Set(choices.map(c=>c.label)).size!==choices.length)return null;
 return {text,choices,buttons};
};`
const snapshotJS = `(()=>{if(location.origin!=='https://chatgpt.com'||!location.pathname.startsWith('/dots/'))return {path:location.pathname,messages:[],composer:false};` + linkSnapshotJS + dotRichJS + `
const c=document.querySelector('[contenteditable=true][aria-label="Message"]'),b=document.querySelector('button[aria-label="Send"]');
return {path:location.pathname,title:document.title,messages:messageRows().map(a=>{
 let ts=[...a.querySelectorAll('.message-text')].filter(visible),text='',links=[];
 for(const e of ts){if(text.length>=24000)break;if(text.length||e!==ts[0])text+='\n';const part=(e.innerText||'').slice(0,24000-text.length);links.push(...messageLinks(e,part,text.length));text+=part}
 const media=imgRows(a).slice(0,20).map((im,index)=>({index,name:(im.alt||'Image').slice(0,300)}));
 const card=cardInfo(a),question=card?{text:card.text,choices:card.choices}:null;
 const attachment=!!a.querySelector('.message-bubble,.attachment-image-card,[data-dot-request-card]')&&!text.trim();
 return {id:a.getAttribute('data-message-id'),self:a.classList.contains('self'),text,links,attachment,media,question};
}).filter(a=>a.text.trim()||a.attachment||a.media.length||a.question),composer:!!c,draft:c?c.innerText:'',sendReady:!!b&&!b.disabled}})()`

// Read only the exact requested path, and only the visible public transcript.
const chatSnapshotJS = `const visible=e=>!!e&&e.getClientRects().length>0&&!e.closest('[aria-hidden="true"],[hidden],[data-open="false"]');
const eds=[...document.querySelectorAll('main [contenteditable=true][role="textbox"][data-composer-markdown][aria-label="Ask ChatGPT"]')].filter(visible);
const c=eds.length===1?eds[0]:null;
const body=c?.closest('[data-composer-body]');
const b=body?.querySelector('button[data-composer-primary-action][aria-label="Send prompt"],button[data-composer-primary-action][aria-label="Send"]');
const busy=!!body?.querySelector('button[data-composer-primary-action][aria-label^="Stop"]');
const attach=body?[...body.querySelectorAll('[data-composer-attachments]')]:[];
const messages=[];const seen=new Set();let pendingRows=0;
const attachmentOnly=e=>[...e.querySelectorAll('img,video,audio,a[download],a[href^="sandbox:"],[data-testid="file-attachment"],[data-testid="attachment"]')].some(visible);
for(const t of document.querySelectorAll('main [data-turn-key]')){
 if(!visible(t))continue;
 for(const e of t.querySelectorAll('[data-user-message-bubble],[data-turn-response="answer"] [data-chatgpt-assistant-response]')){
  if(!visible(e)||e.closest('[data-turn-key]')!==t)continue;
  const self=e.hasAttribute('data-user-message-bubble');
  const unit=self?e.closest('[data-chatgpt-search-unit-key]'):e;
  const id=unit?.getAttribute('data-chatgpt-search-unit-key');
  if(!id||seen.has(id))continue;seen.add(id);
  const text=(e.innerText||'').slice(0,24000);
  // Chromium skips innerText for content in a newly opened background tab.
  // Never infer an attachment from empty innerText. Do not recover hidden
  // content using textContent: wait for the public DOM to actually render.
  if(!text.trim()){
   if(!(e.textContent||'').trim()&&attachmentOnly(e))messages.push({id,self,text:'',attachment:true});
   else pendingRows++;
   continue;
  }
  messages.push({id,self,text,links:messageLinks(e,text),attachment:false});
 }
}
return {path:location.pathname,title:document.title,messages:messages.slice(-60),composer:!!c,draft:c?c.innerText:'',sendReady:!!b&&!b.disabled&&b.getAttribute('aria-disabled')!=='true',busy,hasAttachment:attach.length!==1||attach[0].children.length!==0,pendingRows};`

func snapshotFor(q Request) string {
	pathJSON, _ := json.Marshal(q.Path)
	if chatPathRE.MatchString(q.Path) {
		return `(()=>{const path=` + string(pathJSON) + `;if(location.origin!=='https://chatgpt.com'||location.pathname!==path)return {path:location.pathname,messages:[],composer:false};` + linkSnapshotJS + chatSnapshotJS + `})()`
	}
	return strings.Replace(snapshotJS, "!location.pathname.startsWith('/dots/')", "location.pathname!=="+string(pathJSON), 1)
}
func (r *Real) readChecked(ctx context.Context, q Request) (Chat, error) {
	var c Chat
	raw, e := r.call(ctx, q.Profile, "evaluate", "--target-id", q.Tab, "--code", snapshotFor(q))
	if e != nil {
		return c, e
	}
	if json.Unmarshal(raw, &c) != nil || c.Path != q.Path || !c.Composer || (chatPathRE.MatchString(q.Path) && (len(c.Messages) == 0 || (c.PendingRows > 0 && !c.Busy))) {
		return c, errors.New("Conversation page is not ready or changed; no action taken")
	}
	return c, nil
}

// Only one Low RAM operation across profiles can own a temporary tab at a time.
func (r *Real) takeLow(ctx context.Context) (func(), error) {
	select {
	case r.lowGate <- struct{}{}:
		return func() { <-r.lowGate }, nil
	case <-ctx.Done():
		return nil, errors.New("Low RAM queue timed out; no action taken")
	}
}

type lowTab struct {
	q     Request
	owned bool
}

func (r *Real) openLow(ctx context.Context, q Request) (lowTab, error) {
	var lt lowTab
	ts, e := r.list(ctx, q.Profile)
	if e != nil {
		return lt, e
	}
	hits := []Target{}
	ids := map[string]bool{}
	for _, t := range ts {
		ids[t.ID] = true
		if t.Path == q.Path {
			hits = append(hits, t)
		}
	}
	if len(hits) > 0 {
		var chosen Target
		for _, t := range hits {
			if t.ID == q.Tab {
				chosen = t
				break
			}
		}
		if chosen.ID == "" && len(hits) == 1 {
			chosen = hits[0]
		}
		if chosen.ID == "" {
			return lt, errors.New("Multiple matching browser tabs; select the exact original tab first")
		}
		if chosen.Temporary {
			return lt, errors.New("Temporary ChatGPT conversation is not a saved chat; Low RAM unavailable")
		}
		q.Tab = chosen.ID
		q.LowRAM = false
		return lowTab{q, false}, nil
	}
	// No preexisting match: unique named tab. Never use focus or include-user-tabs.
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return lt, errors.New("Cannot create unique temporary tab name")
	}
	name := fmt.Sprintf("dotdeck-low-%x", nonce[:])
	raw, e := r.call(ctx, q.Profile, "open", "--url", "https://chatgpt.com"+q.Path, "--page-name", name)
	if e != nil {
		return lt, errors.New("Temporary tab opening could not be verified; check browser before retrying")
	}
	var x struct {
		Target            struct{ ID, URL string }
		Created           bool
		ReusedExistingTab bool
		PageName          string
	}
	if json.Unmarshal(raw, &x) != nil || !tabRE.MatchString(x.Target.ID) || x.PageName != name {
		return lt, errors.New("Temporary tab identity could not be verified; check browser")
	}
	u, e := url.Parse(x.Target.URL)
	if e != nil || u.Scheme != "https" || u.Host != "chatgpt.com" || u.User != nil || u.EscapedPath() != u.Path || u.Path != q.Path || u.Query().Get("temporary-chat") == "true" {
		return lt, errors.New("Temporary tab has unexpected URL; no action taken")
	}
	q.Tab = x.Target.ID
	q.LowRAM = false
	return lowTab{q, x.Created && !x.ReusedExistingTab && !ids[q.Tab]}, nil
}
func (r *Real) waitLowReady(ctx context.Context, q Request, newlyOpened bool) (Chat, error) {
	// Background ChatGPT hydration can exceed 10 seconds on a large chat.
	deadline, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	var previous []byte
	var previousAt time.Time
	for {
		c, e := r.readChecked(deadline, q)
		if e == nil {
			if !newlyOpened || c.Busy {
				return c, nil
			}
			// Require two consistent public snapshots before closing a new tab.
			// No textContent fallback or invisible response content.
			sig, _ := json.Marshal(c.Messages)
			if bytes.Equal(previous, sig) && time.Since(previousAt) >= time.Second {
				return c, nil
			}
			if !bytes.Equal(previous, sig) {
				previous = sig
				previousAt = time.Now()
			}
		} else {
			previous = nil
		}
		select {
		case <-deadline.Done():
			return Chat{}, errors.New("Conversation text is not fully rendered yet; temporary tab may remain open")
		case <-time.After(1100 * time.Millisecond):
		}
	}
}
func (r *Real) finishLow(lt lowTab, c Chat, allow bool) Chat {
	if !lt.owned {
		c.TabState = "existing_open"
		return c
	}
	c.TabState = "temporary_left_open"
	// Never close on uncertain send, existing drafts or attachments. Recheck
	// exact ID/path, and let Browser Hand enforce its own ownership guard.
	if !allow || c.Path != lt.q.Path || norm(c.Draft) != "" || c.HasAttachment {
		return c
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	ts, e := r.list(ctx, lt.q.Profile)
	if e != nil {
		return c
	}
	match := false
	for _, t := range ts {
		if t.ID == lt.q.Tab && t.Path == lt.q.Path {
			match = true
		}
	}
	if !match {
		return c
	}
	raw, e := r.call(ctx, lt.q.Profile, "close", "--target-id", lt.q.Tab)
	var x struct {
		Closed   bool
		TargetID string
		URL      string
	}
	if e == nil && json.Unmarshal(raw, &x) == nil && x.Closed && x.TargetID == lt.q.Tab {
		u, err := url.Parse(x.URL)
		if err == nil && u.Scheme == "https" && u.Host == "chatgpt.com" && u.Path == lt.q.Path {
			c.TabState = "temporary_closed"
		}
	}
	return c
}
func (r *Real) lowRead(ctx context.Context, q Request) (Chat, error) {
	release, e := r.takeLow(ctx)
	if e != nil {
		return Chat{}, e
	}
	defer release()
	m := r.locks[q.Profile]
	m.Lock()
	defer m.Unlock()
	lt, e := r.openLow(ctx, q)
	if e != nil {
		return Chat{}, e
	}
	c, e := r.waitLowReady(ctx, lt.q, lt.owned)
	if e != nil {
		return c, e
	}
	return r.finishLow(lt, c, true), nil
}
func (r *Real) lowSend(ctx context.Context, q Request) (Chat, error) {
	release, e := r.takeLow(ctx)
	if e != nil {
		return Chat{}, e
	}
	defer release()
	m := r.locks[q.Profile]
	m.Lock()
	defer m.Unlock()
	lt, e := r.openLow(ctx, q)
	if e != nil {
		return Chat{}, e
	}
	before, e := r.waitLowReady(ctx, lt.q, lt.owned)
	if e != nil {
		return before, e
	}
	if before.Busy {
		c := r.finishLow(lt, before, true)
		return c, errors.New("Conversation is busy; no draft inserted or sent")
	}
	c, e := r.sendLocked(ctx, lt.q)
	if e != nil {
		// Preserve any pending native draft or uncertain delivery for inspection.
		return c, e
	}
	// Successful send remains successful even if the temporary close failed.
	return r.finishLow(lt, c, true), nil
}

func (r *Real) Read(ctx context.Context, q Request) (Chat, error) {
	if !validRequest(q) {
		return Chat{}, errTarget
	}
	if q.LowRAM {
		return r.lowRead(ctx, q)
	}
	m := r.locks[q.Profile]
	m.Lock()
	defer m.Unlock()
	// Exact tab ID is selected by Browser Hand; readChecked validates the
	// origin, path and composer in that tab. A separate tab enumeration
	// provides no additional identity guarantee and delays concurrent sends.
	return r.readChecked(ctx, q)
}
func norm(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }

// Acknowledgement is independent from the exact BEFORE-click guard.
// The already-sent message renderer can consolidate spaces AND blank lines.
// Compare the same ordered tokens only AFTER a confirmed click and report
// formatting differences; never use this comparison to authorize editing
// or clicking a draft.
func deliveredMatch(want, got string) (match, formattingChanged bool) {
	if strings.ReplaceAll(want, "\r\n", "\n") == strings.ReplaceAll(got, "\r\n", "\n") {
		return true, false
	}
	w, g := strings.Fields(want), strings.Fields(got)
	if len(w) == 0 || len(w) != len(g) {
		return false, false
	}
	for i := range w {
		if w[i] != g[i] {
			return false, false
		}
	}
	return true, true
}

// New IDs prevent matching an older identical message. For a formatting-only
// match require a cleared composer AND exactly one matching new self message.
// That avoids acknowledging a stale message, an arbitrary different message,
// or an ambiguous concurrent send. Exact matches take precedence.
func confirmDelivered(after Chat, seen map[string]bool, want string) (Chat, bool) {
	formatted := 0
	for _, v := range after.Messages {
		if !v.Self || v.ID == "" || seen[v.ID] {
			continue
		}
		match, changed := deliveredMatch(want, v.Text)
		if !match {
			continue
		}
		if !changed {
			return after, true
		}
		formatted++
	}
	if formatted == 1 && norm(after.Draft) == "" {
		after.SendWarning = "Message delivered; displayed formatting differs from the original draft"
		return after, true
	}
	return after, false
}

// A regular chat virtualizes older turns. A newly mounted old user row is
// NOT a new send acknowledgement. Require the previous last self row as
// an ordered anchor and a cleared composer, then match the newest self row.
func confirmRegularDelivered(after, before Chat, want string) (Chat, bool) {
	if norm(after.Draft) != "" {
		return after, false
	}
	anchor := ""
	for _, m := range before.Messages {
		if m.Self && m.ID != "" {
			anchor = m.ID
		}
	}
	if anchor == "" {
		return after, false
	}
	at, last := -1, -1
	for i, m := range after.Messages {
		if m.Self && m.ID != "" {
			if m.ID == anchor {
				at = i
			}
			last = i
		}
	}
	if at < 0 || last <= at {
		return after, false
	}
	newer := after.Messages[last]
	for _, m := range before.Messages {
		if m.ID == newer.ID {
			return after, false
		}
	}
	match, changed := deliveredMatch(want, newer.Text)
	if !match {
		return after, false
	}
	if changed {
		after.SendWarning = "Message delivered; displayed formatting differs from the original draft"
	}
	return after, true
}

// The editor stores paragraphs as separate DOM blocks; innerText inserts
// additional visual line breaks between them. Read the actual paragraph
// boundaries instead of folding whitespace or comparing visual layout.
// Do not accept unknown nodes as plain message text.
const composerTextJS = `const composerText=c=>{
  if(!c.classList.contains('ProseMirror'))return c.innerText;
  // ChatGPT turns bare URLs into generated inline links containing a
  // text-free, aria-hidden SVG icon. Ignore only that verified decoration.
  // Never drop arbitrary SVGs, widgets, editable content, or different URLs.
  const generatedLink=n=>{
    if(!n||n.tagName!=='SPAN'||!n.hasAttribute('data-rich-text-generated-autolink')||!n.hasAttribute('text-link-href'))return false;
    const href=n.getAttribute('text-link-href');
    if(href!==n.textContent)return false;
    try{const u=new URL(href);return ['http:','https:'].includes(u.protocol)&&!u.username&&!u.password}catch{return false}
  };
  const inline=n=>{
    if(n.nodeType===Node.TEXT_NODE)return n.nodeValue;
    if(n.nodeType!==Node.ELEMENT_NODE)return null;
    if(n.nodeName==='SPAN'&&n.hasAttribute('data-inline-url-icon')){
      const parent=n.closest('span[data-rich-text-generated-autolink][text-link-href]');
      const purelyDecorative=n.getAttribute('aria-hidden')==='true'&&n.getAttribute('contenteditable')==='false'&&n.textContent===''&&[...n.querySelectorAll('*')].every(e=>['SPAN','SVG','PATH'].includes(e.tagName.toUpperCase())&&e.getAttribute('contenteditable')!=='true');
      return purelyDecorative&&generatedLink(parent)?'':null;
    }
    if(n.nodeName==='SPAN'&&n.hasAttribute('data-rich-text-generated-autolink')&&!generatedLink(n))return null;
    if(n.tagName==='BR')return n.classList.contains('ProseMirror-trailingBreak')?'':'\n';
    if(!['SPAN','B','STRONG','EM','I','CODE','A','U','S','MARK','DEL','SUB','SUP'].includes(n.tagName))return null;
    let out='';for(const child of n.childNodes){const part=inline(child);if(part===null)return null;out+=part}return out
  };
  const lines=[];for(const p of c.childNodes){
    if(p.nodeType!==Node.ELEMENT_NODE||p.tagName!=='P')return null;
    let line='';for(const n of p.childNodes){const part=inline(n);if(part===null)return null;line+=part}lines.push(line)
  }
  return lines.join('\n')
};
const normalized=s=>s.replace(/\r\n/g,'\n');
const editorFor=()=>{
 if(!path.startsWith('/c/'))return document.querySelector('[contenteditable=true][aria-label="Message"]');
 const candidates=[...document.querySelectorAll('main [contenteditable=true][role="textbox"][data-composer-markdown][aria-label="Ask ChatGPT"]')].filter(e=>e.getClientRects().length>0&&!e.closest('[aria-hidden="true"],[hidden]'));
 return candidates.length===1?candidates[0]:null
};
const sendFor=c=>{
 if(!path.startsWith('/c/'))return document.querySelector('button[aria-label="Send"]');
 const body=c.closest('[data-composer-body]');if(!body)return null;
 // Only the known primary Send action; voice/stop, duplicate, hidden buttons
 // and unrelated turn controls must never be treated as Send.
 const bs=[...body.querySelectorAll('button[data-composer-primary-action][aria-label="Send prompt"],button[data-composer-primary-action][aria-label="Send"]')].filter(b=>b.getClientRects().length>0&&!b.closest('[aria-hidden="true"],[hidden]'));
 return bs.length===1&&bs[0].getAttribute('aria-disabled')!=='true'?bs[0]:null
};
const noAttachment=c=>{
 if(!path.startsWith('/c/'))return true;
 const body=c.closest('[data-composer-body]');if(!body)return false;
 const a=body.querySelectorAll('[data-composer-attachments]');
 return a.length===1&&a[0].children.length===0
};
const conversationBusy=c=>path.startsWith('/c/')&&!!c.closest('[data-composer-body]')?.querySelector('button[data-composer-primary-action][aria-label^="Stop"]');


`

func editorEntryJS(q Request) string {
	pathJSON, _ := json.Marshal(q.Path)
	textJSON, _ := json.Marshal(q.Text)
	return `(()=>{const path=` + string(pathJSON) + `,message=` + string(textJSON) + `;` + composerTextJS + `
	if(location.origin!=='https://chatgpt.com'||location.pathname!==path)return 'target_changed';
	const c=editorFor();
	if(!c)return 'composer_missing';
	if(!noAttachment(c))return 'existing_draft';
	if(conversationBusy(c))return 'button_not_ready';
	const current=composerText(c);
	if(current===null||current.trim()!=='')return 'existing_draft';
	try {
	  c.focus({preventScroll:true});
	  const range=document.createRange();range.selectNodeContents(c);
	  const selection=window.getSelection();selection.removeAllRanges();selection.addRange(range);
	  return document.execCommand('insertText',false,normalized(message))?'typed':'insert_failed'
	} catch {return 'insert_failed'}
	})()`
}
func editorClickJS(q Request) string {
	pathJSON, _ := json.Marshal(q.Path)
	textJSON, _ := json.Marshal(q.Text)
	return `(()=>{const path=` + string(pathJSON) + `,message=` + string(textJSON) + `;` + composerTextJS + `
	if(location.origin!=='https://chatgpt.com'||location.pathname!==path)return 'target_changed';
	const c=editorFor();
	if(!c)return 'composer_missing';
	if(!noAttachment(c))return 'existing_draft';
	if(conversationBusy(c))return 'button_not_ready';
	const actual=composerText(c);
	if(actual===null||normalized(actual)!==normalized(message)){
    const expected=normalized(message), observed=actual===null?null:normalized(actual);
    const ec=Array.from(expected), ac=observed===null?[]:Array.from(observed);
    let at=0;while(at<ec.length&&at<ac.length&&ec[at]===ac[at])at++;
    const ws=s=>s.replace(/\s+/gu,' ').trim();
    // Log only lengths, bounded enums and node categories; never draft text,
    // message contents, target IDs, actual characters, attributes or URLs.
    const classify=x=>x===undefined?'end':x==='\n'?'newline':x===' '?'space':x==='\u00a0'?'nbsp':x==='\t'?'tab':/\s/u.test(x)?'other_whitespace':'non_whitespace';
    const tags=[...c.querySelectorAll('*')].map(e=>['P','SPAN','A','BR','DIV','B','STRONG','EM','I','CODE','U','S','MARK','DEL','SUB','SUP','BUTTON','IMG'].includes(e.tagName)?e.tagName:'OTHER');
    return {phase:'draft_mismatch',kind:observed===null?'unsupported_structure':observed===''?'empty':ws(expected)===ws(observed)?'whitespace_only':'content_difference',expected:ec.length,actual:observed===null?-1:ac.length,expectedLines:expected.split('\n').length,actualLines:observed===null?-1:observed.split('\n').length,offset:at,expectedCategory:classify(ec[at]),actualCategory:classify(ac[at]),blocks:[...new Set(tags)].slice(0,20)}
  };
	const b=sendFor(c);
	if(!b||b.disabled)return 'button_not_ready';
	b.click();return 'clicked'
	})()`
}

// A browser result is untrusted. Only predefined names and bounded numbers
// are included in diagnostics, not any user or page content.
type guardDiagnostic struct {
	Phase            string   `json:"phase"`
	Kind             string   `json:"kind"`
	Expected         int      `json:"expected"`
	Actual           int      `json:"actual"`
	ExpectedLines    int      `json:"expectedLines"`
	ActualLines      int      `json:"actualLines"`
	Offset           int      `json:"offset"`
	ExpectedCategory string   `json:"expectedCategory"`
	ActualCategory   string   `json:"actualCategory"`
	Blocks           []string `json:"blocks"`
}

func parseGuardResult(raw json.RawMessage) (string, *guardDiagnostic, error) {
	var phase string
	if json.Unmarshal(raw, &phase) == nil {
		return phase, nil, nil
	}
	var d guardDiagnostic
	if json.Unmarshal(raw, &d) != nil || d.Phase != "draft_mismatch" {
		return "", nil, errors.New("invalid guard response")
	}
	return d.Phase, &d, nil
}
func guardSummary(d *guardDiagnostic) string {
	if d == nil {
		return ""
	}
	in := func(x string, allowed ...string) string {
		for _, v := range allowed {
			if x == v {
				return x
			}
		}
		return "unknown"
	}
	bounded := func(x int) int {
		if x < -1 || x > 100000 {
			return -1
		}
		return x
	}
	category := func(x string) string {
		return in(x, "end", "newline", "space", "nbsp", "tab", "other_whitespace", "non_whitespace")
	}
	tags := []string{}
	for i, x := range d.Blocks {
		if i >= 20 {
			break
		}
		tags = append(tags, in(x, "P", "SPAN", "A", "BR", "DIV", "B", "STRONG", "EM", "I", "CODE", "U", "S", "MARK", "DEL", "SUB", "SUP", "BUTTON", "IMG", "OTHER"))
	}
	return fmt.Sprintf(" [kind=%s expected=%d actual=%d lines=%d/%d offset=%d category=%s/%s nodes=%s]", in(d.Kind, "unsupported_structure", "empty", "whitespace_only", "content_difference"), bounded(d.Expected), bounded(d.Actual), bounded(d.ExpectedLines), bounded(d.ActualLines), bounded(d.Offset), category(d.ExpectedCategory), category(d.ActualCategory), strings.Join(tags, ","))
}

func (r *Real) Send(ctx context.Context, q Request) (Chat, error) {
	if !validRequest(q) || norm(q.Text) == "" || len(q.Text) > 16000 {
		return Chat{}, errors.New("Invalid message or target")
	}
	if q.LowRAM {
		return r.lowSend(ctx, q)
	}
	m := r.locks[q.Profile]
	m.Lock()
	defer m.Unlock()
	return r.sendLocked(ctx, q)
}
func (r *Real) sendLocked(ctx context.Context, q Request) (Chat, error) {
	// The guarded snapshot checks the requested tab's origin and exact path.
	before, e := r.readChecked(ctx, q)
	if e != nil {
		return before, e
	}
	if norm(before.Draft) != "" {
		return before, errors.New("The original conversation already has a draft or attachment. Clear or send it there first.")
	}
	if chatPathRE.MatchString(q.Path) {
		anchor := false
		for _, m := range before.Messages {
			if m.Self && m.ID != "" {
				anchor = true
			}
		}
		if !anchor {
			return before, errors.New("No visible prior user message; open the latest turn in the original conversation before sending")
		}
	}
	seen := map[string]bool{}
	for _, v := range before.Messages {
		seen[v.ID] = true
	}
	// Native browser insertion is used once, as opposed to Browser Hand's
	// generic typing fallback which reads textContent and drops block breaks.
	raw, e := r.call(ctx, q.Profile, "evaluate", "--target-id", q.Tab, "--code", editorEntryJS(q))
	var phase string
	if e != nil || json.Unmarshal(raw, &phase) != nil {
		return before, errors.New("Text insertion uncertain; no send clicked; check original tab")
	}
	switch phase {
	case "typed":
	case "existing_draft":
		return before, errors.New("The original conversation already has a draft or attachment. Clear or send it there first.")
	case "target_changed", "composer_missing":
		return before, errors.New("Conversation target changed or composer missing; nothing clicked")
	case "button_not_ready":
		return before, errors.New("Conversation is busy; no draft inserted")
	default:
		return before, errors.New("Native text insertion failed; nothing clicked")
	}
	var diagnostic *guardDiagnostic
	// The click revalidates the target and the exact message. A temporarily
	// unavailable button or not-yet-reconciled editor can be rechecked, but
	// never retry on a click result that is uncertain or already clicked.
	for i := 0; i < 4; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return before, errors.New("Send guard timed out; nothing clicked")
			case <-time.After(150 * time.Millisecond):
			}
		}
		raw, e = r.call(ctx, q.Profile, "evaluate", "--target-id", q.Tab, "--code", editorClickJS(q))
		if e != nil {
			return before, errors.New("Send result unknown; check original tab before retrying")
		}
		phase, diagnostic, e = parseGuardResult(raw)
		if e != nil {
			return before, errors.New("Send result unknown; check original tab before retrying")
		}
		if phase == "clicked" {
			break
		}
		if phase != "button_not_ready" && phase != "draft_mismatch" {
			break
		}
	}
	switch phase {
	case "clicked":
	case "draft_mismatch":
		return before, errors.New("Editor text does not exactly match the requested message; nothing clicked" + guardSummary(diagnostic))
	case "button_not_ready":
		return before, errors.New("Send button not ready; nothing clicked")
	case "target_changed", "composer_missing":
		return before, errors.New("Conversation target changed or composer missing; nothing clicked")
	default:
		return before, errors.New("Unexpected send guard result; check original tab")
	}

	// Recheck only, never click again. The original five rapid snapshots
	// could expire before a slow conversation rendered the sent message.
	// Keep the confirmation window bounded by the overall request context.
	confirmCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	for i := 0; confirmCtx.Err() == nil; i++ {
		if i > 0 {
			select {
			case <-confirmCtx.Done():
				return Chat{}, errors.New("Send was clicked but not confirmed. Check original tab before retrying; do not resend automatically")
			case <-time.After(350 * time.Millisecond):
			}
		}
		after, e := r.readChecked(confirmCtx, q)
		if e != nil {
			continue
		}
		if chatPathRE.MatchString(q.Path) {
			if confirmed, ok := confirmRegularDelivered(after, before, q.Text); ok {
				return confirmed, nil
			}
		} else if confirmed, ok := confirmDelivered(after, seen, q.Text); ok {
			return confirmed, nil
		}
	}
	return Chat{}, errors.New("Send was clicked but not confirmed. Check original tab before retrying; do not resend automatically")
}

type RichRequest struct {
	Profile   string `json:"profile"`
	Tab       string `json:"tab"`
	Path      string `json:"path"`
	MessageID string `json:"messageID"`
	Index     int    `json:"index"`
	Name      string `json:"name,omitempty"`
	Question  string `json:"question,omitempty"`
	Label     string `json:"label,omitempty"`
}

func (q RichRequest) valid() bool {
	return validRequest(Request{Profile: q.Profile, Tab: q.Tab, Path: q.Path}) && dotPathRE.MatchString(q.Path) && len(q.MessageID) > 0 && len(q.MessageID) <= 512 && q.Index >= 0 && q.Index < 20 && len(q.Name) <= 1200 && len(q.Question) <= 16000 && len(q.Label) <= 2000
}
func richJS(q RichRequest, action string) string {
	raw, _ := json.Marshal(q)
	code := `(()=>{const q=` + string(raw) + `;if(location.origin!=='https://chatgpt.com'||location.pathname!==q.path)return {status:'changed'};` + dotRichJS + `
 const rows=messageRows().filter(a=>a.getAttribute('data-message-id')===q.messageID);
 if(rows.length!==1||!visible(rows[0]))return {status:'changed'};
 const row=rows[0];`
	if action == "image" {
		return code + `
 const im=imgRows(row)[q.index];
 if(!im||(im.alt||'Image').slice(0,300)!==q.name||!im.complete||!im.naturalWidth||!im.naturalHeight)return {status:'unavailable'};
 try{const c=document.createElement('canvas');let scale=Math.min(1,1000/Math.max(im.naturalWidth,im.naturalHeight));for(let n=0;n<6;n++){c.width=Math.max(1,Math.round(im.naturalWidth*scale));c.height=Math.max(1,Math.round(im.naturalHeight*scale));c.getContext('2d').drawImage(im,0,0,c.width,c.height);const data=c.toDataURL('image/jpeg',.78);if(data.length<48000)return {status:'ok',data};scale*=.8;}return {status:'unavailable'};}catch{return {status:'unavailable'}}})()`
	}
	return code + `
 const card=cardInfo(row),choice=card?.choices[q.index],button=card?.buttons[q.index];
 if(!card||card.text!==q.question||!choice||choice.label!==q.label||choice.disabled||!button)return {status:'changed'};
 button.click();return {status:'clicked'}})()`
}
func (r *Real) Rich(ctx context.Context, q RichRequest, action string) (string, error) {
	if !q.valid() {
		return "", errTarget
	}
	m := r.locks[q.Profile]
	m.Lock()
	defer m.Unlock()
	key := q.Profile + "|" + q.Path + "|" + q.MessageID
	if action == "choice" {
		if _, exists := r.richAttempted.Load(key); exists {
			return "", errors.New("Choice already attempted; check original conversation before retrying")
		}
	}
	raw, e := r.call(ctx, q.Profile, "evaluate", "--target-id", q.Tab, "--code", richJS(q, action))
	if e != nil {
		if action == "choice" {
			r.richAttempted.Store(key, true)
		}
		return "", errors.New("Operation not confirmed; check original conversation before retrying")
	}
	var x struct {
		Status string
		Data   string
	}
	if json.Unmarshal(raw, &x) != nil {
		if action == "choice" {
			r.richAttempted.Store(key, true)
		}
		return "", errors.New("Operation not confirmed; check original conversation before retrying")
	}
	if action == "image" && x.Status == "ok" {
		if !strings.HasPrefix(x.Data, "data:image/jpeg;base64,") || len(x.Data) > 800000 {
			return "", errors.New("Image unavailable")
		}
		b, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(x.Data, "data:image/jpeg;base64,"))
		if e != nil || len(b) < 3 || b[0] != 255 || b[1] != 216 || b[2] != 255 {
			return "", errors.New("Image unavailable")
		}
		return x.Data, nil
	}
	if action == "choice" && x.Status == "clicked" {
		r.richAttempted.Store(key, true)
		return "clicked", nil
	}
	return "", errors.New("Original attachment or question changed; no action taken")
}

type richAdapter interface {
	Rich(context.Context, RichRequest, string) (string, error)
}
type Demo struct {
	mu    sync.Mutex
	chats map[string][]Message
	seq   int
}

func newDemo() *Demo { return &Demo{chats: map[string][]Message{}} }
func (d *Demo) List(_ context.Context, p string) ([]Target, error) {
	for i, v := range profiles {
		if p == v {
			return []Target{{fmt.Sprintf("tab-%d", i+1), strings.Title(p) + " Dot", "/dots/demo-" + p, false}, {fmt.Sprintf("tab-%d", i+101), strings.Title(p) + " Chat", fmt.Sprintf("/c/00000000-0000-4000-8000-%012d", i+1), false}}, nil
		}
	}
	return nil, errTarget
}
func (d *Demo) Read(ctx context.Context, q Request) (Chat, error) {
	if !validRequest(q) {
		return Chat{}, errTarget
	}
	ts, _ := d.List(ctx, q.Profile)
	var target Target
	for _, t := range ts {
		if t.ID == q.Tab && t.Path == q.Path {
			target = t
			break
		}
	}
	if target.ID == "" {
		if !q.LowRAM {
			return Chat{}, errTarget
		}
		target = Target{"", "Saved Chat", q.Path, false}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	m, ok := d.chats[q.Profile+"|"+q.Path]
	if !ok {
		m = []Message{{ID: "welcome", Text: "سلام! این یک گفتگوی آزمایشی است؛ هیچ پیام واقعی ارسال نمی‌شود."}}
		d.chats[q.Profile+"|"+q.Path] = m
	}
	c := Chat{Path: q.Path, Title: target.Name, Messages: append([]Message(nil), m...), Composer: true}
	if q.LowRAM {
		c.TabState = "temporary_closed"
	}
	return c, nil
}
func (d *Demo) Send(ctx context.Context, q Request) (Chat, error) {
	if norm(q.Text) == "" || len(q.Text) > 16000 {
		return Chat{}, errors.New("Invalid message")
	}
	if _, e := d.Read(ctx, q); e != nil {
		return Chat{}, e
	}
	d.mu.Lock()
	d.seq++
	d.chats[q.Profile+"|"+q.Path] = append(d.chats[q.Profile+"|"+q.Path], Message{ID: fmt.Sprintf("sent%d", d.seq), Self: true, Text: q.Text}, Message{ID: fmt.Sprintf("reply%d", d.seq), Text: "پیام آزمایشی دریافت شد."})
	d.mu.Unlock()
	return d.Read(ctx, q)
}

type App struct {
	Adapter   Adapter
	LocalPort string
	TailHost  string
	TailUser  string
	TailOnly  bool
}

func (a App) authorize(r *http.Request) bool {
	h := strings.ToLower(r.Host)
	local := h == "127.0.0.1:"+a.LocalPort || h == "localhost:"+a.LocalPort
	host, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil || !net.ParseIP(host).IsLoopback() {
		return false
	}
	if !a.TailOnly {
		return local
	}
	return a.TailHost != "" && h == strings.ToLower(a.TailHost) && a.TailUser != "" && r.Header.Get("Tailscale-User-Login") == a.TailUser
}
func (a App) origin(r *http.Request) string {
	if a.TailOnly && a.TailHost != "" {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func errJSON(w http.ResponseWriter, status int, e error) {
	writeJSON(w, status, map[string]string{"error": e.Error()})
}
func (a App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	if !a.authorize(r) {
		http.Error(w, "Access denied", 403)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		if r.Header.Get("X-Dot-Deck") != "1" {
			http.Error(w, "Access denied", 403)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != a.origin(r) {
			http.Error(w, "Cross-origin request denied", 403)
			return
		}
		if r.Method == "POST" && r.Header.Get("Origin") != a.origin(r) {
			http.Error(w, "Invalid origin", 403)
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "Cross-site request denied", 403)
			return
		}
		timeout := 45 * time.Second
		if r.URL.Path == "/api/low/read" {
			timeout = 80 * time.Second
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		switch r.URL.Path {
		case "/api/targets":
			if r.Method != "GET" {
				w.WriteHeader(405)
				return
			}
			ps := make([]Profile, len(profiles))
			var wg sync.WaitGroup
			for i, p := range profiles {
				wg.Add(1)
				go func(i int, p string) {
					defer wg.Done()
					t, e := a.Adapter.List(ctx, p)
					if t == nil {
						t = []Target{}
					}
					ps[i] = Profile{ID: p, Targets: t}
					if e != nil {
						ps[i].Error = e.Error()
					}
				}(i, p)
			}
			wg.Wait()
			writeJSON(w, 200, ps)
		case "/api/chat":
			if r.Method != "GET" {
				w.WriteHeader(405)
				return
			}
			q := Request{Profile: r.URL.Query().Get("profile"), Tab: r.URL.Query().Get("tab"), Path: r.URL.Query().Get("path")}
			if !validRequest(q) {
				errJSON(w, 400, errTarget)
				return
			}
			c, e := a.Adapter.Read(ctx, q)
			if e != nil {
				errJSON(w, 409, e)
				return
			}
			c.Draft = ""
			writeJSON(w, 200, c)
		case "/api/low/read":
			if r.Method != "POST" {
				w.WriteHeader(405)
				return
			}
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				w.WriteHeader(415)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 4000)
			var q Request
			dec := json.NewDecoder(r.Body)
			dec.DisallowUnknownFields()
			var extra any
			if dec.Decode(&q) != nil || dec.Decode(&extra) != io.EOF || !q.LowRAM || !validRequest(q) || q.Text != "" {
				errJSON(w, 400, errTarget)
				return
			}
			c, e := a.Adapter.Read(ctx, q)
			if e != nil {
				errJSON(w, 409, e)
				return
			}
			c.Draft = ""
			writeJSON(w, 200, c)
		case "/api/rich/image", "/api/rich/choice":
			if r.Method != "POST" {
				w.WriteHeader(405)
				return
			}
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				w.WriteHeader(415)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 24000)
			var q RichRequest
			dec := json.NewDecoder(r.Body)
			dec.DisallowUnknownFields()
			var extra any
			if dec.Decode(&q) != nil || dec.Decode(&extra) != io.EOF || !q.valid() {
				errJSON(w, 400, errTarget)
				return
			}
			action := strings.TrimPrefix(r.URL.Path, "/api/rich/")
			if (action == "image" && (q.Name == "" || q.Question != "" || q.Label != "")) || (action == "choice" && (q.Question == "" || q.Label == "" || q.Name != "")) {
				errJSON(w, 400, errTarget)
				return
			}
			ra, ok := a.Adapter.(richAdapter)
			if !ok {
				errJSON(w, 409, errors.New("Rich content unavailable in demo"))
				return
			}
			value, e := ra.Rich(ctx, q, action)
			if e != nil {
				errJSON(w, 409, e)
				return
			}
			if action == "image" {
				writeJSON(w, 200, map[string]string{"data": value})
			} else {
				writeJSON(w, 200, map[string]string{"status": value})
			}
		case "/api/send":
			if r.Method != "POST" {
				w.WriteHeader(405)
				return
			}
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				w.WriteHeader(415)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 24000)
			var q Request
			dec := json.NewDecoder(r.Body)
			dec.DisallowUnknownFields()
			if dec.Decode(&q) != nil || !validRequest(q) || norm(q.Text) == "" || len(q.Text) > 16000 {
				errJSON(w, 400, errors.New("Invalid request"))
				return
			}
			var extra any
			if dec.Decode(&extra) != io.EOF {
				errJSON(w, 400, errors.New("Invalid request"))
				return
			}
			start := time.Now()
			if q.LowRAM {
				var lowCancel context.CancelFunc
				ctx, lowCancel = context.WithTimeout(r.Context(), 80*time.Second)
				defer lowCancel()
			}
			c, e := a.Adapter.Send(ctx, q)
			if e != nil {
				// Adapter errors are fixed application diagnostics, never the
				// submitted message, original draft, IDs or remote responses.
				log.Printf("send profile=%s status=409 elapsed_ms=%d reason=%s", q.Profile, time.Since(start).Milliseconds(), e)
				errJSON(w, 409, e)
				return
			}
			log.Printf("send profile=%s status=200 elapsed_ms=%d", q.Profile, time.Since(start).Milliseconds())
			c.Draft = ""
			writeJSON(w, 200, c)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		w.WriteHeader(405)
		return
	}
	name := ""
	switch r.URL.Path {
	case "/":
		name = "index.html"
	case "/app.js":
		name = "app.js"
	case "/i18n.js":
		name = "i18n.js"
	case "/style.css":
		name = "style.css"
	case "/manifest.webmanifest":
		name = "manifest.webmanifest"
	case "/sw.js":
		name = "sw.js"
	case "/icon-192.png":
		name = "icon-192.png"
	case "/icon-512.png":
		name = "icon-512.png"
	default:
		http.NotFound(w, r)
		return
	}
	b, e := assets.ReadFile("web/" + name)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	switch name {
	case "index.html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case "app.js", "i18n.js", "sw.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case "manifest.webmanifest":
		w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	case "icon-192.png", "icon-512.png":
		w.Header().Set("Content-Type", "image/png")
	case "style.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	}
	_, _ = w.Write(b)
}
func main() {
	port := flag.String("port", "18800", "loopback port")
	wrapper := flag.String("wrapper", "browser-hand-profile", "path or executable name of the authorized Browser Hand profile adapter")
	profileIDs := flag.String("profiles", strings.Join(profiles, ","), "comma-separated authorized browser profile IDs")
	tailHost := flag.String("tail-host", "", "private Tailscale Serve host:port")
	tailPort := flag.String("tail-port", "18801", "dedicated loopback port for private Tailscale Serve")
	tailUserFile := flag.String("tail-user-file", "", "file containing allowed Tailscale login")
	demo := flag.Bool("demo", false, "synthetic testing only")
	flag.Parse()
	var err error
	profiles, err = parseProfiles(*profileIDs)
	if err != nil {
		log.Fatal(err)
	}
	var adapter Adapter
	if *demo {
		adapter = newDemo()
	} else {
		if _, e := exec.LookPath(*wrapper); e != nil {
			log.Fatal("Browser Hand profile adapter unavailable; use --wrapper or --demo")
		}
		adapter = newReal(*wrapper)
	}
	user := ""
	if *tailHost != "" {
		if *tailUserFile == "" {
			log.Fatal("tail user file required")
		}
		b, e := os.ReadFile(*tailUserFile)
		if e != nil {
			log.Fatal("cannot read tail user file")
		}
		user = strings.TrimSpace(string(b))
		if user == "" {
			log.Fatal("empty tail user")
		}
	}
	makeServer := func(p string, a App) *http.Server {
		return &http.Server{Addr: "127.0.0.1:" + p, Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	}
	if *tailHost != "" {
		if *tailPort == *port {
			log.Fatal("private proxy port must differ from local port")
		}
		tail := makeServer(*tailPort, App{Adapter: adapter, LocalPort: *port, TailHost: *tailHost, TailUser: user, TailOnly: true})
		go func() {
			log.Printf("Private proxy listener enabled on loopback %s", *tailPort)
			log.Fatal(tail.ListenAndServe())
		}()
	}
	srv := makeServer(*port, App{Adapter: adapter, LocalPort: *port})
	log.Printf("Dot Deck listening on loopback port %s", *port)
	log.Fatal(srv.ListenAndServe())
}
