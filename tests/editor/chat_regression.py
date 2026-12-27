"""Normal Chat adapter: real Chromium + ProseMirror, synthetic public transcript only."""
import json,re,os
from pathlib import Path
from playwright.sync_api import sync_playwright
source=Path('../../main.go').read_text()
shared=re.search(r'const composerTextJS = `([\s\S]*?)`',source).group(1)
links=re.search(r'const linkSnapshotJS = `([\s\S]*?)`',source).group(1)
snap=re.search(r'const chatSnapshotJS = `([\s\S]*?)`',source).group(1)
path='/c/11111111-2222-4333-8444-555555555555'
def script(name,text,expected=path):
 body=source.split('func '+name+'(')[1].split('\nfunc ')[0].split('+ composerTextJS + `')[1].split('`')[0]
 return '(()=>{const path='+json.dumps(expected)+',message='+json.dumps(text)+';'+shared+body
def snapshot(expected=path):
 return '(()=>{const path='+json.dumps(expected)+';if(location.origin!=="https://chatgpt.com"||location.pathname!==path)return {path:location.pathname,messages:[],composer:false};'+links+snap+'})()'
html='''<style>.ProseMirror{white-space:break-spaces}.ProseMirror p{white-space:pre;margin:0}</style><main>
<div data-turn-key="turn1"><div data-turn-transcript="live">
<div data-chatgpt-search-unit-key="turn1:0:user"><div data-user-message-bubble>Public question</div></div>
<div data-open="false" aria-hidden="true"><div data-chatgpt-assistant-response data-chatgpt-search-unit-key="secret">DO NOT READ</div></div>
<div data-turn-response="answer"><div data-chatgpt-assistant-response data-chatgpt-search-unit-key="answer1">Public answer</div></div>
<div data-turn-recap="initial">DO NOT READ RECAP</div></div></div>
<div data-composer-body><div data-composer-attachments></div><div id="mount"></div><button data-composer-primary-action aria-label="Send prompt">Send</button></div>
<button aria-label="Send prompt">Unrelated</button>
</main>'''
with sync_playwright() as p:
 b=p.chromium.launch(executable_path=os.environ['CHROME_BIN'],headless=True,args=['--no-sandbox'])
 page=b.new_page()
 page.route('https://chatgpt.com'+path,lambda r:r.fulfill(status=200,content_type='text/html',body=html))
 page.goto('https://chatgpt.com'+path);page.add_script_tag(path=str(Path('fixture.bundle.js').resolve()))
 page.evaluate("""()=>{window.clicks=[];window.prepare=()=>{makeEditor();const e=document.querySelector('.ProseMirror');e.setAttribute('aria-label','Ask ChatGPT');e.setAttribute('role','textbox');e.setAttribute('data-composer-markdown','');document.querySelector('[data-composer-primary-action]').setAttribute('aria-label','Send prompt');document.querySelector('[data-composer-attachments]').replaceChildren();clicks.length=0};document.querySelector('[data-composer-primary-action]').onclick=()=>clicks.push(readEditor().text);document.querySelector('main > button').onclick=()=>clicks.push('WRONG');prepare()}""")
 s=page.evaluate(snapshot());assert [(m['id'],m['text'],m['self']) for m in s['messages']]==[('turn1:0:user','Public question',True),('answer1','Public answer',False)],s
 assert s['composer'] and s['sendReady']
 assert page.evaluate(snapshot('/c/aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee'))['messages']==[]
 print('PASS exact path, public user/final response only; recap and hidden content excluded')
 # Reproduce the actual background-tab state: mounted DOM contains ordinary
 # text, but Chromium innerText is empty until layout/hydration completes.
 page.evaluate('''()=>{for(const e of document.querySelectorAll('[data-user-message-bubble],[data-turn-response="answer"] [data-chatgpt-assistant-response]'))Object.defineProperty(e,'innerText',{configurable:true,get:()=>''})}''')
 pending=page.evaluate(snapshot());assert pending['messages']==[] and pending['pendingRows']==2,pending
 page.evaluate('''()=>{for(const e of document.querySelectorAll('[data-user-message-bubble],[data-turn-response="answer"] [data-chatgpt-assistant-response]'))delete e.innerText}''')
 loaded=page.evaluate(snapshot());assert len(loaded['messages'])==2 and loaded['pendingRows']==0 and all(not m['attachment'] for m in loaded['messages']),loaded
 # An actual attachment-only row can be explicitly recognized.
 page.evaluate('''()=>{const e=document.querySelector('[data-user-message-bubble]');e.replaceChildren();const img=document.createElement('img');img.width=30;img.height=30;e.append(img)}''')
 a=page.evaluate(snapshot());assert a['messages'][0]['attachment'] and a['pendingRows']==0,a
 print('PASS background hydration is pending, never fake attachment; actual attachment recognized; no hidden text fallback')

 for t in ['سلام  hello\n\nخط دوم','https://example.com\n\nمتن','  code\n    indented\nlast']:
  page.evaluate('prepare()')
  assert page.evaluate(script('editorEntryJS',t))=='typed'
  page.wait_for_timeout(120)
  assert page.evaluate(script('editorClickJS',t))=='clicked'
  assert page.evaluate('clicks')==[t]
 print('PASS exact normal Chat text, multiline, and primary-only send')
 page.evaluate('prepare(); document.querySelector("[data-composer-attachments]").append(document.createElement("div"))')
 assert page.evaluate(script('editorEntryJS','x'))=='existing_draft'
 page.evaluate('prepare();document.querySelector("[data-composer-primary-action]").setAttribute("aria-label","Stop generating")')
 assert page.evaluate(script('editorEntryJS','x'))=='button_not_ready'
 page.evaluate('prepare()');assert page.evaluate(script('editorEntryJS','abc'))=='typed'
 assert page.evaluate(script('editorClickJS','abc','/c/aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee'))=='target_changed'
 page.evaluate('document.querySelector("[data-composer-primary-action]").setAttribute("aria-label","Start Voice")')
 assert page.evaluate(script('editorClickJS','abc'))=='button_not_ready'
 page.evaluate('document.querySelector("[data-composer-primary-action]").setAttribute("aria-label","Send prompt");document.querySelector("[data-composer-body]").append(document.querySelector("[data-composer-primary-action]").cloneNode(true))')
 assert page.evaluate(script('editorClickJS','abc'))=='button_not_ready'
 assert page.evaluate('clicks')==[]
 print('PASS attachment, busy, wrong path, voice, duplicate button refusals; no click')
 b.close()
