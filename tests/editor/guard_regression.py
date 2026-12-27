"""Run production JS against isolated real ProseMirror/Chromium, no real chat."""
import json,re,os
from pathlib import Path
from playwright.sync_api import sync_playwright
source=Path('../../main.go').read_text()
shared=re.search(r'const composerTextJS = `([\s\S]*?)`',source).group(1)
def script(name,text,path='/dots/test'):
 body=source.split('func '+name+'(')[1].split('\nfunc ')[0].split('+ composerTextJS + `')[1].split('`')[0]
 return '(()=>{const path='+json.dumps(path)+',message='+json.dumps(text)+';'+shared+body
chrome=Path(os.environ['CHROME_BIN']).resolve()
with sync_playwright() as p:
 b=p.chromium.launch(executable_path=str(chrome),headless=True,args=['--no-sandbox'])
 page=b.new_page()
 page.route('https://chatgpt.com/dots/test',lambda r:r.fulfill(status=200,content_type='text/html',body='<style>.ProseMirror{white-space:break-spaces}.ProseMirror p{white-space:pre;margin:0}</style><div id="mount"></div><button aria-label="Send">Send</button>'))
 page.goto('https://chatgpt.com/dots/test')
 page.add_script_tag(path=str(Path('fixture.bundle.js').resolve()))
 page.evaluate("""(()=>{window.clicks=[];document.querySelector('button').onclick=()=>clicks.push(readEditor().text)})()""")
 for t in ['سلام  hello  world','سلام  hello\nخط دوم  test','one\n\ntwo','یک \n  دو','  code\n    indented\nlast','test <b> & "quotes"','آزمون  متن  چندخطی 😀  ' * 14 + '\n' + 'خط دوم با  فاصلهٔ  دقیق', 'alpha\tbravo', 'چهار\n\n\nپنج']:
  page.evaluate('makeEditor(); clicks.length=0;document.querySelector("button").disabled=false')
  assert page.evaluate(script('editorEntryJS',t))=='typed',repr(t)
  page.wait_for_timeout(100)
  assert page.evaluate('readEditor().text')==t,repr(t)
  assert page.evaluate(script('editorClickJS',t))=='clicked',repr(t)
  assert page.evaluate('clicks')==[t],repr(t)
  print('PASS exact ProseMirror text and guarded click',repr(t))
 # Mixed Farsi and a URL, repeated spaces and trailing blank lines.
 for t in ['اکی  متن و لینک\nhttps://chatgpt.com/c/example\n\nخط آخر','اکی  متن و لینک\nhttps://chatgpt.com/c/example\n\nخط آخر\n\n  ']:
  page.evaluate('makeEditor(); clicks.length=0')
  assert page.evaluate(script('editorEntryJS',t))=='typed'
  page.wait_for_timeout(100)
  assert page.evaluate(script('editorClickJS',t))=='clicked'
  assert page.evaluate('clicks')==[t]
 page.evaluate('makeEditor(); clicks.length=0')
 assert page.evaluate(script('editorEntryJS','abc  xyz'))=='typed'
 page.wait_for_timeout(100)
 d=page.evaluate(script('editorClickJS','abc xyz'))
 assert d['phase']=='draft_mismatch' and d['kind']=='whitespace_only' and d['expected']==7 and d['actual']==8
 assert page.evaluate('clicks')==[]
 print('PASS bounded diagnostic and no click for non-exact whitespace')
 page.evaluate('makeEditor(); clicks.length=0')
 assert page.evaluate(script('editorEntryJS','hello','/dots/wrong'))=='target_changed'
 assert page.evaluate('readEditor().text')==''
 assert page.evaluate(script('editorEntryJS','original  draft'))=='typed'
 page.wait_for_timeout(100)
 assert page.evaluate(script('editorEntryJS','replacement'))=='existing_draft'
 assert page.evaluate(script('editorClickJS','original draft'))['phase']=='draft_mismatch'
 assert page.evaluate(script('editorClickJS','original  draft','/dots/wrong'))=='target_changed'
 page.evaluate('document.querySelector("button").disabled=true')
 assert page.evaluate(script('editorClickJS','original  draft'))=='button_not_ready'
 assert page.evaluate('clicks')==[]
 page.evaluate('document.querySelector("button").disabled=false')
 assert page.evaluate(script('editorClickJS','original  draft'))=='clicked'
 assert page.evaluate('clicks')==['original  draft']
 print('PASS wrong target, existing draft, whitespace mismatch and disabled button remain blocked')
 # Re-create the exact observed auto-link markup, using a synthetic URL.
 page.evaluate("""() => {view.destroy();const mount=document.querySelector('#mount');mount.replaceChildren();let c=document.createElement('div');c.className='ProseMirror';c.setAttribute('contenteditable','true');c.setAttribute('aria-label','Message');mount.append(c);window.c=c;window.nclick=0;document.querySelector('button').onclick=()=>nclick++}""")
 url='https://chatgpt.com/c/example'
 t='ارسال مجدد متن:\nاکی  متن و لینک\n'+url+'\n\nخط آخر'
 attrs='data-rich-text-generated-autolink="" text-link-href="'+url+'"'
 icon='<span data-inline-url-icon="" aria-hidden="true" contenteditable="false"><span contenteditable="false"><svg viewBox="0 0 16 16"><path d="M0 0"></path></svg></span><span></span></span>'
 html='<p>ارسال مجدد متن:</p><p>اکی  متن و لینک</p><p><span '+attrs+'><span>'+icon+url+'</span></span></p><p><br class="ProseMirror-trailingBreak"></p><p>خط آخر</p>'
 def set_html(markup):
  page.evaluate("(html)=>{c.innerHTML=html;nclick=0}",markup)
 set_html(html)
 assert page.evaluate(script('editorClickJS',t))=='clicked'
 assert page.evaluate('nclick')==1
 print('PASS exact observed auto-link structure, 5 lines and repeated spaces')
 # Unknown SVG anywhere else, nondecorative icon, changed href, unexpected
 # editable/widget child, and altered contents all remain fail-closed.
 for bad in [
   html.replace('data-rich-text-generated-autolink="" ',''),
   html.replace('aria-hidden="true"','aria-hidden="false"'),
   html.replace('contenteditable="false"><span','contenteditable="true"><span',1),
   html.replace('<span></span></span>','<span>hidden text</span></span>'),
   html.replace('text-link-href="'+url+'"','text-link-href="https://different.invalid/"'),
   html.replace('<path d="M0 0"></path>','<foreignObject></foreignObject>'),
   html.replace('<p>خط آخر</p>','<p>خط آخر<svg></svg></p>'),
   html.replace('اکی  متن و لینک','اکی متن و لینک')
 ]:
  set_html(bad)
  d=page.evaluate(script('editorClickJS',t))
  assert isinstance(d,dict) and d['phase']=='draft_mismatch',d
  assert page.evaluate('nclick')==0
 print('PASS 8 counterexamples refused without clicking')
 b.close()
