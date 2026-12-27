package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func appTest() App {
	return App{Adapter: newDemo(), LocalPort: "18800", TailHost: "host.tail.ts.net:8443", TailUser: "owner@example.test"}
}
func req(a App, method, path, host, remote, origin, user, api string, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+host+path, bytes.NewReader(body))
	r.Host = host
	r.RemoteAddr = remote
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if user != "" {
		r.Header.Set("Tailscale-User-Login", user)
	}
	if api != "" {
		r.Header.Set("X-Dot-Deck", api)
	}
	if len(body) > 0 {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}
func TestAuthBoundary(t *testing.T) {
	a := appTest()
	cases := []struct {
		name, host, remote, user string
		want                     int
	}{{"loopback", "127.0.0.1:18800", "127.0.0.1:1234", "", 200}, {"foreign host", "evil.test:18800", "127.0.0.1:1234", "", 403}, {"not loopback", "127.0.0.1:18800", "192.0.2.1:1234", "", 403}, {"public funnel port denied", "host.tail.ts.net", "127.0.0.1:1234", "owner@example.test", 403}, {"tail user missing", "host.tail.ts.net:8443", "127.0.0.1:1234", "", 403}, {"other tail identity", "host.tail.ts.net:8443", "127.0.0.1:1234", "other@example.test", 403}, {"correct private owner", "host.tail.ts.net:8443", "127.0.0.1:1234", "owner@example.test", 200}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			candidate := a
			candidate.TailOnly = strings.HasPrefix(c.host, "host.tail.ts.net")
			w := req(candidate, "GET", "/", c.host, c.remote, "", c.user, "", nil)
			if w.Code != c.want {
				t.Fatalf("got %d want %d", w.Code, c.want)
			}
		})
	}
}
func TestAPIAndCSRF(t *testing.T) {
	a := appTest()
	q := Request{Profile: "profile-1", Tab: "tab-1", Path: "/dots/demo-profile-1", Text: "<script>not executable</script> سلام"}
	body, _ := json.Marshal(q)
	for _, c := range []struct {
		header, origin string
		want           int
	}{{"", "http://127.0.0.1:18800", 403}, {"1", "", 403}, {"1", "https://evil.example", 403}, {"1", "http://127.0.0.1:18800", 200}} {
		w := req(a, "POST", "/api/send", "127.0.0.1:18800", "127.0.0.1:2345", c.origin, "", c.header, body)
		if w.Code != c.want {
			t.Fatalf("got %d want %d %s", w.Code, c.want, w.Body.String())
		}
	}
	w := req(a, "GET", "/api/chat?profile=profile-1&tab=tab-1&path=%2Fdots%2Fdemo-profile-1", "127.0.0.1:18800", "127.0.0.1:2345", "", "", "1", nil)
	var chat Chat
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &chat) != nil || len(chat.Messages) != 3 || chat.Messages[1].Text != q.Text {
		t.Fatalf("unexpected chat: %s", w.Body.String())
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatal("missing security policy")
	}
}
func TestTargetsAndMismatches(t *testing.T) {
	a := appTest()
	w := req(a, "GET", "/api/targets", "localhost:18800", "127.0.0.1:2345", "", "", "1", nil)
	var p []Profile
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &p) != nil || len(p) != 5 {
		t.Fatal(w.Body.String())
	}
	for _, q := range []Request{{Profile: "other", Tab: "tab-1", Path: "/dots/demo-profile-1"}, {Profile: "profile-1", Tab: "--evil", Path: "/dots/demo-profile-1"}, {Profile: "profile-1", Tab: "tab-1", Path: "/c/private"}, {Profile: "profile-1", Tab: "tab-2", Path: "/dots/demo-profile-1"}} {
		q.Text = "test"
		b, _ := json.Marshal(q)
		w = req(a, "POST", "/api/send", "localhost:18800", "127.0.0.1:2345", "http://localhost:18800", "", "1", b)
		if w.Code < 400 {
			t.Fatalf("incorrectly accepted %+v", q)
		}
	}
	c, _ := a.Adapter.Read(context.Background(), Request{Profile: "profile-1", Tab: "tab-1", Path: "/dots/demo-profile-1"})
	if len(c.Messages) != 1 {
		t.Fatal("invalid request changed conversation")
	}
}

func TestProxyListenerCannotUseLocalBypass(t *testing.T) {
	a := appTest()
	a.TailOnly = true
	w := req(a, "GET", "/", "127.0.0.1:18800", "127.0.0.1:1", "", "other@example.test", "", nil)
	if w.Code != 403 {
		t.Fatalf("proxy accepted local host: %d", w.Code)
	}
	a.TailOnly = false
	w = req(a, "GET", "/", "host.tail.ts.net:8443", "127.0.0.1:1", "", "owner@example.test", "", nil)
	if w.Code != 403 {
		t.Fatal("local listener accepted tail host")
	}
}

// Exercise the actual subprocess adapter with a deterministic Browser Hand
// fixture. It models delayed DOM confirmation and refused guard clicks.
func TestRealSendGuardAndCallCount(t *testing.T) {
	for _, tc := range []struct {
		name       string
		accepted   bool
		wantClicks int
		maxCalls   int
	}{
		{"success", true, 1, 4},
		{"spaces", true, 1, 4},
		{"delayed", true, 1, 9},
		{"wrongpath", false, 0, 1},
		{"existingdraft", false, 0, 1},
		{"guardreject", false, 0, 6},
		{"buttonwait", true, 1, 5},
		{"guarderror", false, 0, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			wrapper := filepath.Join(dir, "browser-hand")
			script := `#!/usr/bin/env python3
import sys,json,pathlib
base=pathlib.Path(__file__).parent
mode=(base/'mode').read_text()
state=base/'calls'
calls=state.read_text().splitlines() if state.exists() else []
op=sys.argv[2]
assert sys.argv[1]=='profile-1'
assert op!='tabs', 'redundant tab enumeration'
assert sys.argv[sys.argv.index('--target-id')+1]=='tab-1'
assert op=='evaluate'
code=sys.argv[sys.argv.index('--code')+1]
if 'document.execCommand' in code:
    assert 'location.pathname!==path' in code and 'current.trim()' in code
    label='entry'; result='typed'
elif 'b.click()' in code:
    assert 'location.origin' in code and 'location.pathname!==path' in code
    assert 'normalized(actual)!==normalized(message)' in code and 'b.disabled' in code
    label='click-guard'
    if mode=='guardreject':
        result={'phase':'draft_mismatch','kind':'whitespace_only','expected':12,'actual':13,'expectedLines':1,'actualLines':1,'offset':4,'expectedCategory':'space','actualCategory':'nbsp','blocks':['P','BR','not-allowed-raw-string']}
    elif mode=='buttonwait' and 'click-guard' not in calls:
        result='button_not_ready'
    elif mode=='guarderror':
        state.write_text('\n'.join(calls+[label])+'\n')
        sys.exit(1)
    else:
        result='clicked'
        (base/'clicked').write_text('1')
else:
    label='snapshot'
    clicked=(base/'clicked').exists()
    confirmed=clicked and (mode!='delayed' or calls.count('snapshot')>=4)
    result={'path':'/dots/incorrect' if mode=='wrongpath' else '/dots/test','composer':True,'draft':'existing' if mode=='existingdraft' else '', 'messages':[{'id':'prior','self':True,'text':'test message'}]+([{'id':'new','self':True,'text':'test  message' if mode=='spaces' else 'test message'}] if confirmed else [])}
state.write_text('\n'.join(calls+[label])+'\n')
print(json.dumps({'success':True,'result':result}))
`
			if err := os.WriteFile(wrapper, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "mode"), []byte(tc.name), 0600); err != nil {
				t.Fatal(err)
			}
			adapter := newReal(wrapper)
			chat, err := adapter.Send(context.Background(), Request{Profile: "profile-1", Tab: "tab-1", Path: "/dots/test", Text: "test message"})
			if (err == nil) != tc.accepted {
				t.Fatalf("err=%v accepted=%v", err, tc.accepted)
			}
			if tc.name == "spaces" && chat.SendWarning == "" {
				t.Fatal("missing formatting warning")
			}
			if tc.accepted && (len(chat.Messages) != 2 || chat.Messages[1].ID != "new") {
				t.Fatalf("missing new message confirmation: %+v", chat)
			}
			calls, err := os.ReadFile(filepath.Join(dir, "calls"))
			if err != nil {
				t.Fatal(err)
			}
			if count := len(strings.Fields(string(calls))); count > tc.maxCalls {
				t.Fatalf("too many calls: %s", calls)
			}
			_, err = os.Stat(filepath.Join(dir, "clicked"))
			clicks := 0
			if err == nil {
				clicks = 1
			}
			if clicks != tc.wantClicks {
				t.Fatalf("unexpected clicks %d", clicks)
			}
			if tc.name != "guardreject" && tc.name != "buttonwait" && strings.Count(string(calls), "click-guard") > 1 {
				t.Fatal("guard executed twice")
			}
			t.Logf("adapter calls: %q", calls)
		})
	}
}

func TestDeliveredMatchSpacedMessage(t *testing.T) {
	for _, c := range []struct {
		want, got      string
		match, changed bool
	}{
		{"one  two\nthree", "one  two\nthree", true, false},
		{"one  two\nthree", "one two\nthree", true, true},
		{"one\ntwo", "one two", true, true},
		{"one\ttwo", "one two", true, true},
		{"one two", "one TWO", false, false},
		{"one two", "onetwo", false, false},
		{"پیام دو خطی ؟ \nبا \n\n\nچند فاصله   \n", "پیام دو خطی ؟\nبا\n\nچند فاصله", true, true},
		{"one\n\ntwo", "one\ntwo", true, true},
	} {
		m, d := deliveredMatch(c.want, c.got)
		if m != c.match || d != c.changed {
			t.Fatalf("unexpected match for %q and %q: %v %v", c.want, c.got, m, d)
		}
	}
}

func TestConfirmDeliveredNewMessageAndClearedComposer(t *testing.T) {
	want := "line  one\n\n\nline two   "
	displayed := "line one\n\nline two"
	old := Message{ID: "old", Self: true, Text: displayed}
	newRow := Message{ID: "new", Self: true, Text: displayed}
	seen := map[string]bool{"old": true}
	for _, c := range []struct {
		name, draft string
		messages    []Message
		ok, warn    bool
	}{
		{"normalized", "", []Message{old, newRow}, true, true},
		{"old only", "", []Message{old}, false, false},
		{"composer still populated", want, []Message{old, newRow}, false, false},
		{"different words", "", []Message{old, {ID: "new", Self: true, Text: "line two"}}, false, false},
		{"not self", "", []Message{old, {ID: "new", Self: false, Text: displayed}}, false, false},
		{"ambiguous", "", []Message{old, newRow, {ID: "newer", Self: true, Text: displayed}}, false, false},
		{"exact", "", []Message{old, {ID: "new", Self: true, Text: want}}, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok := confirmDelivered(Chat{Draft: c.draft, Messages: c.messages}, seen, want)
			if ok != c.ok || (got.SendWarning != "") != c.warn {
				t.Fatalf("unexpected confirmation: %v, warning=%q", ok, got.SendWarning)
			}
		})
	}
}

func TestGuardDiagnosticSanitized(t *testing.T) {
	d := &guardDiagnostic{Kind: "private text", Expected: 4, Actual: 7, ExpectedCategory: "secret", ActualCategory: "space", Blocks: []string{"P", "raw text"}, Offset: 900000}
	s := guardSummary(d)
	if strings.Contains(s, "private text") || strings.Contains(s, "secret") || strings.Contains(s, "raw text") || !strings.Contains(s, "unknown") || !strings.Contains(s, "offset=-1") {
		t.Fatal(s)
	}
}

func TestRegularChatPathAndIsolation(t *testing.T) {
	valid := "/c/11111111-2222-4333-8444-555555555555"
	for _, p := range []string{valid, "/dots/test", "/c/private", "/c/11111111-2222-4333-8444-555555555555/other", "/g/123", "/share/123", "/settings", "/"} {
		want := p == valid || p == "/dots/test"
		if validRequest(Request{Profile: "profile-1", Tab: "tab-1", Path: p}) != want {
			t.Fatalf("path %s", p)
		}
	}
	d := newDemo()
	ctx := context.Background()
	ts, _ := d.List(ctx, "profile-1")
	dot, chat := ts[0], ts[1]
	a := Request{Profile: "profile-1", Tab: chat.ID, Path: chat.Path, Text: "regular only"}
	c, e := d.Send(ctx, a)
	if e != nil || len(c.Messages) != 3 {
		t.Fatal(e, c)
	}
	c, e = d.Read(ctx, Request{Profile: "profile-1", Tab: dot.ID, Path: dot.Path})
	if e != nil || len(c.Messages) != 1 {
		t.Fatal("cross conversation leak", e, c)
	}
	if _, e = d.Send(ctx, Request{Profile: "profile-1", Tab: dot.ID, Path: chat.Path, Text: "wrong"}); e == nil {
		t.Fatal("mismatched tab accepted")
	}
}
func TestRegularConfirmationVirtualized(t *testing.T) {
	before := Chat{Messages: []Message{{ID: "anchor", Self: true, Text: "older"}}}
	good := Chat{Messages: []Message{{ID: "anchor", Self: true, Text: "older"}, {ID: "next", Self: true, Text: "new"}}}
	if _, ok := confirmRegularDelivered(good, before, "new"); !ok {
		t.Fatal("valid new send unconfirmed")
	}
	for _, bad := range []Chat{
		{Messages: []Message{{ID: "old-mounted", Self: true, Text: "new"}, {ID: "anchor", Self: true, Text: "older"}}},
		{Messages: []Message{{ID: "old-mounted", Self: true, Text: "new"}}},
		{Messages: good.Messages, Draft: "new"},
	} {
		if _, ok := confirmRegularDelivered(bad, before, "new"); ok {
			t.Fatal("false ack", bad)
		}
	}
}
