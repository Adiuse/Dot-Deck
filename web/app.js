'use strict';
const $=s=>document.querySelector(s), grid=$('#grid'), template=$('#pane-template');
staticUI(document);applyLanguage(language);$('#language').addEventListener('change',e=>applyLanguage(e.target.value));
let PROFILES=Object.create(null);
const profileID=/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$/;
const KEY='dotdeck.layout.v1'; let discovered=[], panes=[], maxID=null, discovering=false, focusEpoch=0, lowReads=0;
const CHAT_PATH=/^\/c\/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\/?$/i;
const intervals=[0,1,5,10,15];
const hasTarget=p=>!!p.profile&&(p.lowRAM?CHAT_PATH.test(p.path):!!p.tab);
document.addEventListener('focusin',()=>focusEpoch++);document.addEventListener('pointerdown',()=>focusEpoch++,true);
const uid=()=>globalThis.crypto?.randomUUID?.()||`${Date.now()}-${Math.random().toString(36).slice(2)}`;
function stored(){try{const x=JSON.parse(localStorage.getItem(KEY));if(!Array.isArray(x))return null;return x.slice(0,16).filter(y=>y&&typeof y.id==='string'&&typeof y.profile==='string'&&typeof y.path==='string').map(y=>({id:y.id,profile:profileID.test(y.profile)?y.profile:'',path:y.path,tab:typeof y.tab==='string'?y.tab:'',minimized:y.minimized===true,lowRAM:y.lowRAM===true&&CHAT_PATH.test(y.path),interval:intervals.includes(y.interval)?y.interval:5,savedName:typeof y.savedName==='string'?y.savedName.slice(0,160):''}));}catch{return null}}
function save(){try{localStorage.setItem(KEY,JSON.stringify(panes.map(p=>({id:p.id,profile:p.profile,path:p.path,tab:p.tab||p.savedTab||'',minimized:p.minimized===true,lowRAM:p.lowRAM,interval:p.interval,savedName:p.savedName||''}))))}catch{/* storage unavailable */}}
function setNotice(text){const e=$('#notice');e.hidden=!text;ui(e,text||'')}
function state(){ ui($('#pane-count'),`${panes.length} پنجره`);$('#empty-grid').hidden=panes.length>0;grid.hidden=!panes.length;$('#add').disabled=panes.length>=16;grid.classList.toggle('maximized',!!maxID);for(const p of panes){p.el.classList.toggle('is-max',p.id===maxID);p.el.classList.toggle('is-min',p.minimized===true);p.minBtn.textContent=p.minimized?'＋':'−';uiAttr(p.minBtn,'title',p.minimized?'بازگرداندن اندازه':'کوچک کردن');uiAttr(p.minBtn,'aria-label',p.minimized?'بازگرداندن اندازه':'کوچک کردن');p.minBtn.setAttribute('aria-expanded',String(!p.minimized));p.maxBtn.textContent=p.id===maxID?'⊟':'⛶';uiAttr(p.maxBtn,'title',p.id===maxID?'بازگرداندن اندازه':'بزرگ کردن');uiAttr(p.maxBtn,'aria-label',p.id===maxID?'بازگرداندن اندازه':'بزرگ کردن')}}
async function api(url, body){const headers={'X-Dot-Deck':'1'};const opt={headers,cache:'no-store',credentials:'same-origin'};if(body!==undefined){opt.method='POST';headers['Content-Type']='application/json';opt.body=JSON.stringify(body)}const res=await fetch(url,opt);let j;try{j=await res.json()}catch{throw Error(`خطای ارتباط (${res.status})`)}if(!res.ok)throw Error(j.error||`خطا ${res.status}`);return j}
function option(value,text,localized=true){const o=document.createElement('option');o.value=value;if(localized)ui(o,text);else o.textContent=text;return o}
function targetValue(t,targets){return targets.filter(x=>x.path===t.path).length===1?t.path:t.path+'|'+t.id}
function setLowControls(p, temporary=p.temporary===true){
 p.lowControls.hidden=!p.profile;p.el.classList.toggle('is-low',p.lowRAM);
 p.lowCheck.checked=p.lowRAM;p.lowCheck.disabled=p.sending||!CHAT_PATH.test(p.path)||temporary;
 p.intervalEl.hidden=!p.lowRAM;p.intervalEl.value=String(p.interval);
 p.intervalEl.disabled=p.sending;p.linkBtn.disabled=p.sending;
}
function refreshSelect(p){
 if(p.sending)return;
 const selected=p.profile;p.profileEl.replaceChildren(option('','انتخاب پروفایل…'));
 if(selected&&!Object.hasOwn(PROFILES,selected))p.profileEl.append(option(selected,selected,false));
 for(const [id,label] of Object.entries(PROFILES)){const d=discovered.find(x=>x.id===id);p.profileEl.append(option(id,label+(d?.error?' · قطع':'')))}
 p.profileEl.value=selected;
 const d=discovered.find(x=>x.id===p.profile),ts=d?.targets||[];
 p.targetEl.replaceChildren(option('',!p.profile?'ابتدا مرورگر را انتخاب کن':d?.error?'دسترسی ندارد':!ts.length?'گفتگویی باز نیست':'انتخاب گفتگو…'));
 for(const t of ts){const duplicate=ts.filter(x=>x.path===t.path).length>1;const prefix=t.path.startsWith('/dots/')?'Dot':'Chat';p.targetEl.append(option(targetValue(t,ts),prefix+' · '+t.name+(duplicate?' · '+t.id:''),false))}
 const hits=ts.filter(t=>t.path===p.path);
 const savedID=p.tab||p.savedTab;const chosen=savedID?hits.find(t=>t.id===savedID):hits.length===1?hits[0]:null;
 const oldTab=p.tab;
 p.tab=chosen?.id||'';if(p.tab)p.savedTab=p.tab;
 if(chosen)p.savedName=chosen.name;
 p.temporary=chosen?.temporary===true;setLowControls(p);
 p.profileEl.disabled=false;p.targetEl.disabled=!p.profile||(!ts.length&&!p.lowRAM);
 if(p.lowRAM){
  if(chosen)p.targetEl.value=targetValue(chosen,ts);
  else {const saved='saved:'+p.path;const o=option(saved,'',false);uiComposite(o,'ذخیره‌شده',p.savedName||'Chat');p.targetEl.append(o);p.targetEl.value=saved}
  uiValues.delete(p.name);p.name.textContent=(PROFILES[p.profile]||p.profile)+' · '+(p.savedName||'Chat');
  p.draft.disabled=false;p.draft.readOnly=false;p.newline.disabled=false;p.send.disabled=p.modelBusy||!p.draft.value.trim();
  if(!p.last&&!p.sendError)ui(p.status,'کم‌مصرف · گفتگو ذخیره شده');
  return
 }
 if(oldTab!==p.tab){p.rev++;p.last='';p.messages.replaceChildren(placeholder('در حال اتصال…','برای نمایش گفتگو چند لحظه صبر کن.'))}
 p.targetEl.value=chosen?targetValue(chosen,ts):'';
 if(chosen){uiValues.delete(p.name);p.name.textContent=(PROFILES[p.profile]||p.profile)+' · '+chosen.name;p.draft.disabled=false;p.draft.readOnly=false;p.newline.disabled=false;p.send.disabled=!p.draft.value.trim()}
 else{if(p.profile){uiValues.delete(p.name);p.name.textContent=PROFILES[p.profile]||p.profile}else ui(p.name,'پنجرهٔ جدید');p.draft.disabled=true;p.newline.disabled=true;p.send.disabled=true;p.el.classList.remove('connected');ui(p.status,p.profile?'گفتگو انتخاب نشده':'انتخاب پروفایل');if(p.path&&p.profile)showError(p,d?.error||(hits.length>0?'تب مشخص را دوباره انتخاب کن.':'تب انتخابی پیدا نشد. گفتگو را در مرورگر مربوطه باز کن و بازخوانی بزن.'))}
}
function showError(p,msg){p.error.hidden=!msg;ui(p.error,msg||'');if(msg){p.el.classList.remove('connected');ui(p.status,'ارتباط برقرار نیست')}}
function selectChanged(p){if(p.targetEl.value==='saved:'+p.path&&p.lowRAM)return;p.sendError='';p.sendWarning='';p.rev++;p.lowRAM=false;p.modelBusy=false;p.lowDue=0;const ts=discovered.find(x=>x.id===p.profile)?.targets||[];const t=ts.find(x=>targetValue(x,ts)===p.targetEl.value);p.tab=t?.id||'';p.savedTab=p.tab;p.path=t?.path||'';p.savedName=t?.name||'';p.last='';p.messages.replaceChildren(placeholder('در حال اتصال…','برای نمایش گفتگو چند لحظه صبر کن.'));showError(p,'');refreshSelect(p);save();if(p.tab)void poll(p,true)}
function placeholder(title,desc){const x=document.createElement('div');x.className='placeholder';const icon=document.createElement('div');icon.textContent='◌';const h=document.createElement('strong');ui(h,title);const t=document.createElement('p');ui(t,desc);x.append(icon,h,t);return x}
function addPane(data={id:uid(),profile:'',path:''}){if(panes.length>=16)return;const el=template.content.firstElementChild.cloneNode(true),q=s=>el.querySelector(s);staticUI(el);let p={...data,el,profileEl:q('.profile'),targetEl:q('.target'),name:q('.name'),status:q('.pane-status'),messages:q('.messages'),draft:q('.draft'),send:q('.send'),newline:q('.newline'),error:q('.pane-error'),maxBtn:q('.pane-max'),minBtn:q('.pane-min'),minimized:data.minimized===true,lowRAM:data.lowRAM===true&&CHAT_PATH.test(data.path),interval:intervals.includes(data.interval)?data.interval:5,savedName:data.savedName||'',lowDue:0,modelBusy:false,lowControls:q('.low-controls'),lowCheck:q('.low-mode'),intervalEl:q('.low-interval'),linkBtn:q('.link-chat'),linkEntry:q('.link-entry'),linkInput:q('.chat-link'),savedTab:data.tab||'',tab:'',last:'',busy:false,sending:false,sendError:'',sendWarning:'',composing:false,shiftBreak:false,rev:0};panes.push(p);grid.append(el);updateDraftDirection(p.draft);p.profileEl.addEventListener('change',()=>{p.sendError='';p.sendWarning='';p.profile=p.profileEl.value;p.lowRAM=false;p.modelBusy=false;p.savedName='';p.lowDue=0;p.linkEntry.hidden=true;p.path='';p.tab='';p.savedTab='';p.rev++;p.last='';p.draft.value='';updateDraftDirection(p.draft);p.messages.replaceChildren(placeholder('یک گفتگو انتخاب کن','گفتگوهای باز در پروفایل انتخابی نمایش داده می‌شوند.'));showError(p,'');refreshSelect(p);save();});p.targetEl.addEventListener('change',()=>{p.draft.value='';updateDraftDirection(p.draft);selectChanged(p)});p.lowCheck.addEventListener('change',()=>{
 if(p.sending||!CHAT_PATH.test(p.path)){p.lowCheck.checked=p.lowRAM;return}
 p.lowRAM=p.lowCheck.checked;p.rev++;p.lowDue=0;p.modelBusy=false;showError(p,'');p.sendError='';p.sendWarning='';refreshSelect(p);save();
 if(hasTarget(p))void poll(p,true)
});
p.intervalEl.addEventListener('change',()=>{p.interval=Number(p.intervalEl.value);p.lowDue=Date.now()+p.interval*60000;save()});
p.linkBtn.addEventListener('click',()=>{p.linkEntry.hidden=!p.linkEntry.hidden;if(!p.linkEntry.hidden)p.linkInput.focus()});
q('.cancel-link').addEventListener('click',()=>{p.linkEntry.hidden=true;p.linkInput.value=''});
function useLink(){
 if(p.sending||!p.profile)return;
 let u;try{u=new URL(p.linkInput.value.trim())}catch{showError(p,'لینک معتبر گفتگو وارد کن.');return}
 if(u.origin!=='https://chatgpt.com'||u.username||u.password||!CHAT_PATH.test(u.pathname)||u.searchParams.get('temporary-chat')==='true'){showError(p,'فقط لینک چت معمولی ذخیره‌شده ChatGPT پذیرفته می‌شود.');return}
 if(p.draft.value.trim()&&!window.confirm(tr('متن تایپ‌شده در این پنجره پاک می‌شود. ادامه می‌دهی؟')))return;
 p.rev++;p.lowRAM=true;p.modelBusy=false;p.path=u.pathname;p.savedName='';p.tab='';p.savedTab='';p.last='';p.lowDue=0;p.sendError='';p.sendWarning='';
 p.draft.value='';updateDraftDirection(p.draft);p.linkInput.value='';p.linkEntry.hidden=true;
 p.messages.replaceChildren(placeholder('گفتگو ذخیره شد','در حال باز کردن موقت گفتگو…'));showError(p,'');refreshSelect(p);save();void poll(p,true)
}
q('.use-link').addEventListener('click',useLink);p.linkInput.addEventListener('keydown',e=>{if(e.key==='Enter'){e.preventDefault();useLink()}});
q('.pane-close').addEventListener('click',()=>{if(p.sending)return;if(maxID===p.id)maxID=null;panes=panes.filter(x=>x!==p);p.el.remove();save();state()});// The three sizes belong to each pane; only one maximized pane can be shown at once.
function expand(){if(!p.minimized)return;p.minimized=false;state();const pos=p.minScroll;if(pos)p.messages.scrollTop=pos.bottom?p.messages.scrollHeight:pos.top;else p.messages.scrollTop=p.messages.scrollHeight;p.minScroll=null}
p.minBtn.addEventListener('click',()=>{
 if(p.minimized){expand();save();void poll(p,true);return}
 p.minScroll={top:p.messages.scrollTop,bottom:p.messages.scrollHeight-p.messages.scrollTop-p.messages.clientHeight<110};
 if(maxID===p.id)maxID=null;
 p.minimized=true;state();save()
});
p.maxBtn.addEventListener('click',()=>{if(p.minimized)expand();maxID=maxID===p.id?null:p.id;state();save();if(maxID)window.scrollTo({top:0,behavior:'smooth'});void poll(p,true)});q('.pane-refresh').addEventListener('click',()=>void poll(p,true));p.draft.addEventListener('input',()=>{updateDraftDirection(p.draft);p.send.disabled=!hasTarget(p)||p.sending||p.modelBusy||!p.draft.value.trim()});q('form').addEventListener('submit',e=>{e.preventDefault();void send(p)});p.draft.addEventListener('compositionstart',()=>p.composing=true);p.draft.addEventListener('compositionend',()=>p.composing=false);
const touch=()=>window.matchMedia('(hover: none), (pointer: coarse)').matches;
p.draft.addEventListener('keydown',e=>{
 if(e.key!=='Enter'||e.isComposing||e.keyCode===229||p.composing)return;
 if(e.shiftKey){p.shiftBreak=true;setTimeout(()=>p.shiftBreak=false,0);return}
 e.preventDefault();if(!e.repeat)void send(p)
});
// Some Android soft keyboards emit a cancellable beforeinput newline event
// instead of keydown for the Send action. Do not send during composition or
// for Shift+Enter, and do not send on a non-cancellable insertion.
p.draft.addEventListener('beforeinput',e=>{
 if(!touch()||e.isComposing||p.composing||p.shiftBreak||!e.cancelable||!['insertLineBreak','insertParagraph'].includes(e.inputType))return;
 e.preventDefault();void send(p)
});
p.newline.addEventListener('pointerdown',e=>{if(!p.newline.disabled)e.preventDefault()});
p.newline.addEventListener('click',()=>{
 if(p.draft.disabled||p.draft.readOnly||p.sending)return;
 const a=p.draft.selectionStart,b=p.draft.selectionEnd;
 p.draft.setRangeText('\n',a,b,'end');p.draft.focus({preventScroll:true});
 p.draft.dispatchEvent(new Event('input',{bubbles:true}))
});refreshSelect(p);state();save();return p}
// Direction is a display concern only. Preserve every original character;
// choose a base direction per logical line, not by its first English token.
const rtlLetter=/(?=\p{L})[\p{Script=Arabic}\p{Script=Hebrew}]/u;
function lineDirection(text){return rtlLetter.test(text)?'rtl':'ltr'}
function updateDraftDirection(draft){draft.dir=draft.value?lineDirection(draft.value):document.documentElement.dir}
// Only normal web URLs may be navigated; never inject markup or execute schemes.
function safeHref(href){
 if(typeof href!=='string'||href.length>8192||!/^https?:\/\//i.test(href)||/[\u0000-\u0020\u007f]/.test(href))return null;
 try{const u=new URL(href);return ['http:','https:'].includes(u.protocol)&&u.hostname&&!u.username&&!u.password?u.href:null}catch{return null}
}
function linkNode(label,href){
 const a=document.createElement('a');a.className='message-link';a.href=href;a.target='_blank';a.rel='noopener noreferrer';
 // A visible URL stays isolated from Persian punctuation; labels retain line direction.
 if(/^https?:\/\//i.test(label)){const b=document.createElement('bdi');b.dir='ltr';b.textContent=label;a.append(b)}else a.textContent=label;
 return a;
}
function rawLinks(line,text){
 let start=0;
 for(const m of text.matchAll(/https?:\/\/[^\s<>"\u0600-\u06ff\u200e\u200f\u202a-\u202e\u2066-\u2069]+/gi)){
  let label=m[0].replace(/[.,;!?:]+$/,'');
  for(const [open,close] of [['(',')'],['[',']'],['{','}']])while(label.endsWith(close)&&label.split(close).length>label.split(open).length)label=label.slice(0,-1);
  const href=safeHref(label);if(!href)continue;
  line.append(document.createTextNode(text.slice(start,m.index)),linkNode(label,href));start=m.index+label.length;
 }
 line.append(document.createTextNode(text.slice(start)));
}
function renderMessageText(el,text,links=[]){
 el.dir='rtl';const ranges=[],unplaced=[];
 for(const m of Array.isArray(links)?links:[]){
  const href=safeHref(m?.href);if(!href||typeof m.label!=='string'||!m.label.trim())continue;
  const {start,end,label}=m;
  if(Number.isInteger(start)&&Number.isInteger(end)&&start>=0&&end>start&&end<=text.length&&text.slice(start,end)===label)ranges.push({start,end,label,href});
  else unplaced.push({label,href});
 }
 ranges.sort((a,b)=>a.start-b.start||a.end-b.end);const exact=[];
 for(const m of ranges){if(exact.length&&m.start<exact.at(-1).end){unplaced.push(m);continue}exact.push(m)}
 const lines=text.split('\n');let offset=0;
 for(let i=0;i<lines.length;i++){
  const body=lines[i],line=document.createElement('span');line.className='message-line';line.dir=lineDirection(body);
  let cursor=offset;const end=offset+body.length;
  for(const m of exact){if(m.end<=offset||m.start>=end)continue;
   const a=Math.max(m.start,offset),b=Math.min(m.end,end);
   rawLinks(line,text.slice(cursor,a));line.append(linkNode(text.slice(a,b),m.href));cursor=b;
  }
  rawLinks(line,text.slice(cursor,end));if(i<lines.length-1)line.append(document.createTextNode('\n'));el.append(line);offset=end+1;
 }
 // An unambiguously visible anchor whose exact text position cannot be mapped
 // still gets a separate link rather than binding the href to unrelated text.
 if(unplaced.length){const list=document.createElement('div');list.className='message-extra-links';const seen=new Set();for(const m of unplaced){const key=JSON.stringify([m.label,m.href]);if(seen.has(key))continue;seen.add(key);list.append(linkNode(m.label,m.href))}el.append(list)}
}

const richAttempted=new Set();
const richImageObserver=new IntersectionObserver(entries=>{for(const entry of entries){if(entry.isIntersecting){richImageObserver.unobserve(entry.target);entry.target._loadImage?.()}}},{rootMargin:'100px'});
function richTarget(p,m,index){return {profile:p.profile,tab:p.tab,path:p.path,messageID:m.id,index}}
function renderRich(p,e,m){
 if(Array.isArray(m.media)&&m.media.length&&p.path.startsWith('/dots/')){
  const gallery=document.createElement('div');gallery.className='message-gallery';
  for(const media of m.media){
   const tile=document.createElement('button');tile.type='button';tile.className='message-image';
   const name=document.createElement('span');name.className='image-name';name.textContent=media.name;tile.append(name);
   const request={...richTarget(p,m,media.index),name:media.name},revision=p.rev;
   let loading=false,loaded=false;tile._loadImage=async()=>{if(loading||loaded||!tile.isConnected)return;loading=true;try{const data=await api('/api/rich/image',request);
    if(!tile.isConnected||p.rev!==revision||p.path!==request.path||p.profile!==request.profile||p.tab!==request.tab)return;
    if(typeof data.data!=='string'||!/^data:image\/jpeg;base64,[A-Za-z0-9+/=]+$/.test(data.data)||data.data.length>800000)throw Error('Image unavailable');
    const im=document.createElement('img');im.alt=media.name;im.src=data.data;tile.prepend(im);tile.classList.remove('unavailable');loaded=true;
   }catch{if(tile.isConnected)tile.classList.add('unavailable')}finally{loading=false}};
   tile.addEventListener('click',()=>{if(loaded)tile.classList.toggle('expanded');else void tile._loadImage()});
   gallery.append(tile);requestAnimationFrame(()=>{if(tile.isConnected){richImageObserver.observe(tile);if(e.dataset.recentImage==='true')void tile._loadImage()}})
  }
  e.append(gallery)
 }
 const card=m.question;
 if(card&&typeof card.text==='string'&&Array.isArray(card.choices)&&p.path.startsWith('/dots/')){
  const box=document.createElement('div');box.className='message-question';const title=document.createElement('div');title.className='question-title';renderMessageText(title,card.text,[]);box.append(title);
  const buttons=document.createElement('div');buttons.className='question-options';box.append(buttons);
  for(const [index,ch] of card.choices.entries()){
   const b=document.createElement('button');b.type='button';b.textContent=ch.label;b.dir=lineDirection(ch.label);const key=JSON.stringify([p.profile,p.path,m.id]);b.disabled=!!ch.disabled||richAttempted.has(key);
   b.addEventListener('click',async ev=>{
    if(!ev.isTrusted||p.sending||b.disabled||!panes.includes(p)||!e.isConnected)return;
    const req={...richTarget(p,m,index),question:card.text,label:ch.label};
    if(!req.tab)return;
    richAttempted.add(key);p.sending=true;p.rev++;const rev=p.rev;for(const btn of buttons.children)btn.disabled=true;
    p.send.disabled=true;p.profileEl.disabled=true;p.targetEl.disabled=true;
    try{const result=await api('/api/rich/choice',req);if(result.status!=='clicked')throw Error('Operation not confirmed; check original conversation before retrying');ui(p.status,'گزینه به گفتگوی اصلی ارسال شد؛ وضعیت را بررسی کن.');}
    catch(err){p.sendError=err.message;showError(p,p.sendError)}
    finally{p.sending=false;p.profileEl.disabled=false;p.targetEl.disabled=false;p.send.disabled=!p.draft.value.trim();if(p.rev===rev){p.last='';void poll(p,true)}}
   });buttons.append(b)
  }
  e.append(box)
 }
}
function render(p,c){if(!panes.includes(p)||c.path!==p.path)return;p.modelBusy=p.lowRAM&&c.busy===true;if(p.lowRAM&&c.title){p.savedName=c.title.slice(0,160);uiValues.delete(p.name);p.name.textContent=(PROFILES[p.profile]||p.profile)+' · '+p.savedName;save()}const signature=JSON.stringify(c.messages||[]);if(signature!==p.last){const atBottom=p.messages.scrollHeight-p.messages.scrollTop-p.messages.clientHeight<110||!p.last;p.last=signature;const frag=document.createDocumentFragment();const recentMedia=(c.messages||[]).filter(m=>m.media?.length).slice(-2);for(const m of c.messages||[]){const e=document.createElement('div');if(recentMedia.includes(m))e.dataset.recentImage='true';e.className='message'+(m.self?' self':'');if(m.text)renderMessageText(e,m.text,m.links);renderRich(p,e,m);if(!e.childNodes.length){e.classList.add('attachment-label');ui(e,'[پیوست؛ در صفحهٔ اصلی گفتگو باز کن]')}frag.append(e)}if(!frag.childNodes.length)frag.append(placeholder('گفتگو آماده است','هنوز پیامی در صفحه نمایش داده نشده است.'));p.messages.replaceChildren(frag);if(atBottom)p.messages.scrollTop=p.messages.scrollHeight}showError(p,p.sendError);if(!p.sendError){p.el.classList.add('connected');ui(p.status,p.lowRAM?((c.tabState==='temporary_closed'?'کم‌مصرف · تب موقت بسته شد':c.tabState==='existing_open'?'کم‌مصرف · تب اصلی باز است':'کم‌مصرف · تب موقت باز ماند')+(p.modelBusy?' · در حال پاسخ':'')+(c.pendingRows>0?' · بخشی هنوز در حال بارگذاری':'')+(p.sendWarning?' · ارسال تأیید شد':'')):(p.sendWarning?'ارسال شد؛ قالب‌بندی نمایش پیام متفاوت است':'متصل · به‌روز'))}else{ui(p.status,'وضعیت ارسال را بررسی کن')};p.draft.disabled=!c.composer;p.draft.readOnly=p.sending;p.newline.disabled=p.sending||!c.composer;p.send.disabled=p.sending||p.modelBusy||!c.composer||!p.draft.value.trim()}
async function poll(p,force=false){
 if(!panes.includes(p)||!hasTarget(p)||p.busy||p.sending||(!force&&(document.hidden||p.minimized||(maxID&&maxID!==p.id))))return;
 if(p.lowRAM&&!force&&(p.interval===0||Date.now()<p.lowDue||lowReads>0))return;
 p.busy=true;const low=p.lowRAM;if(low)lowReads++;
 const revision=p.rev;const original={profile:p.profile,tab:low?(p.savedTab||''):p.tab,path:p.path,lowRAM:low};
 if(low&&!p.last&&!p.sendError)ui(p.status,'در حال خواندن گفتگو…');
 try{
  const c=low?await api('/api/low/read',original):await api('/api/chat?'+new URLSearchParams({profile:p.profile,tab:p.tab,path:p.path}));
  if(revision===p.rev&&!p.sending&&p.profile===original.profile&&p.path===original.path&&p.lowRAM===low&&(low||p.tab===original.tab))render(p,c)
 }catch(e){if(revision===p.rev&&p.path===original.path&&p.profile===original.profile&&p.lowRAM===low&&(low||p.tab===original.tab))showError(p,e.message)}
 finally{p.busy=false;if(low){lowReads--;if(revision===p.rev)p.lowDue=Date.now()+p.interval*60000}}
}
async function send(p){
 if(!hasTarget(p)||p.sending||p.modelBusy||!p.draft.value.trim())return;
 const text=p.draft.value;if(new TextEncoder().encode(text).length>16000){showError(p,'پیام بیش از حد طولانی است.');return}
 const active=document.activeElement;const restore=active===p.draft||active===p.send;const startEpoch=focusEpoch;
 p.sending=true;p.rev++;p.sendError='';p.sendWarning='';showError(p,'');
 p.profileEl.disabled=true;p.targetEl.disabled=true;p.lowCheck.disabled=true;p.intervalEl.disabled=true;p.linkBtn.disabled=true;p.draft.readOnly=true;p.newline.disabled=true;p.send.disabled=true;ui(p.status,p.lowRAM?'در حال باز کردن و ارسال…':'در حال ارسال…');
 const req={profile:p.profile,tab:p.lowRAM?(p.savedTab||''):p.tab,path:p.path,text};if(p.lowRAM)req.lowRAM=true;
 try{
  const c=await api('/api/send',req);
  if(p.path===req.path&&p.profile===req.profile&&(req.lowRAM||p.tab===req.tab)){
   p.draft.value='';updateDraftDirection(p.draft);p.sendWarning=c.sendWarning||'';render(p,c)
  }
 }catch(e){p.sendError=e.message+' — پیش از تکرار، گفتگو را بررسی کن.';showError(p,p.sendError)}
 finally{
  p.sending=false;p.profileEl.disabled=false;p.targetEl.disabled=!p.profile||(!p.lowRAM&&!discovered.find(x=>x.id===p.profile)?.targets?.length);
  setLowControls(p);p.draft.readOnly=false;p.draft.disabled=!hasTarget(p);p.newline.disabled=!hasTarget(p);p.send.disabled=!hasTarget(p)||p.modelBusy||!p.draft.value.trim();
  if(req.lowRAM)p.lowDue=Date.now()+p.interval*60000;
  if(restore&&panes.includes(p)&&!p.minimized&&(!maxID||maxID===p.id)&&p.path===req.path&&p.profile===req.profile&&(req.lowRAM||p.tab===req.tab)&&!p.draft.disabled&&document.hasFocus()&&(document.activeElement===p.draft||focusEpoch===startEpoch))p.draft.focus({preventScroll:true})
 }
}
async function discover(){if(discovering)return;discovering=true;$('#refresh').disabled=true;try{discovered=await api('/api/targets');PROFILES=Object.create(null);for(const d of discovered){if(profileID.test(d.id))PROFILES[d.id]=d.id}const n=discovered.filter(x=>!x.error).length;ui($('#top-status'),`${n} پروفایل متصل`);$('#top-status').classList.toggle('ok',n>0);setNotice(n===0?'هیچ پروفایلی قابل دسترسی نیست؛ Browser Hand را بررسی کن.':'');for(const p of panes){refreshSelect(p);if(hasTarget(p))void poll(p,!p.lowRAM)}save()}catch(e){ui($('#top-status'),'قطع ارتباط');$('#top-status').classList.remove('ok');setNotice(e.message)}finally{discovering=false;$('#refresh').disabled=false}}
$('#add').addEventListener('click',()=>{if(maxID){maxID=null;state()}addPane()});$('#empty-add').addEventListener('click',()=>addPane());$('#refresh').addEventListener('click',()=>void discover());const saved=stored();for(const x of saved===null?Array.from({length:4},()=>({id:uid(),profile:'',path:''})):saved)addPane(x);state();void discover();setInterval(()=>{if(!document.hidden)for(const p of panes)void poll(p)},4500);document.addEventListener('visibilitychange',()=>{if(!document.hidden)for(const p of panes)void poll(p,!p.lowRAM)});

// PWA installation: no conversation data is cached by the worker.
let installEvent=null;const installBtn=$('#install');function installState(){installBtn.hidden=window.matchMedia('(display-mode: standalone)').matches||navigator.standalone===true;}window.addEventListener('beforeinstallprompt',e=>{e.preventDefault();installEvent=e;installState()});window.addEventListener('appinstalled',()=>{installEvent=null;installState();setNotice('Dot Deck نصب شد.')});installBtn.addEventListener('click',async()=>{if(installEvent){const event=installEvent;installEvent=null;await event.prompt();await event.userChoice;installState()}else{setNotice('از منوی مرورگر گزینه Install app یا Add to Home Screen را انتخاب کن. در iPhone: Share → Add to Home Screen.')}});installState();if('serviceWorker' in navigator){navigator.serviceWorker.register('/sw.js',{scope:'/'}).catch(()=>{/* website remains functional */})}
