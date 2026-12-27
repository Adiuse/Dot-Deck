"""Synthetic live UI test: exact text, alignment, bidi order and send."""
import pathlib,socket,subprocess,time,urllib.request
from playwright.sync_api import sync_playwright,expect
root=pathlib.Path.cwd()
chrome=pathlib.Path(__import__('os').environ['CHROME_BIN'])
with socket.socket() as sock:sock.bind(('127.0.0.1',0));port=sock.getsockname()[1]
url=f'http://127.0.0.1:{port}'
server=subprocess.Popen([root/'dot-deck','--demo','--port',str(port)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
mixed="PR43 را بررسی کن.\nنسخه RMC v10 فعال است.\nEnglish sentence: 123.\n\nلینک https://example.com/a?foo=1&bar=2/ را ببین.\n  فاصله  و\tتب  \n<script>alert(1)</script>"
try:
 for _ in range(50):
  try:urllib.request.urlopen(url,timeout=.5).close();break
  except Exception:time.sleep(.15)
 else:raise RuntimeError('server not ready')
 with sync_playwright() as pw:
  br=pw.chromium.launch(executable_path=str(chrome),headless=True,args=['--no-sandbox','--disable-dev-shm-usage','--no-proxy-server'])
  for viewport,mobile in [({'width':1366,'height':900},False),({'width':390,'height':844},True),({'width':320,'height':740},True)]:
   ctx=br.new_context(viewport=viewport,is_mobile=mobile,has_touch=mobile)
   pg=ctx.new_page();posts=[]
   path='/dots/demo-profile-1'
   def read(route):
    route.fulfill(json={'path':path,'title':'Mixed direction','messages':[{'id':'one','text':mixed,'self':False}], 'composer':True})
   def send(route):
    req=route.request.post_data_json;posts.append(req)
    route.fulfill(json={'path':path,'title':'Mixed direction','messages':[{'id':'one','text':mixed,'self':False},{'id':'two','text':req['text'],'self':True}], 'composer':True})
   pg.route('**/api/chat?*',read);pg.route('**/api/send',send)
   pg.goto(url);expect(pg.locator('#top-status')).to_contain_text('پروفایل متصل')
   pane=pg.locator('.pane').first
   pane.locator('.profile').select_option('profile-1');pane.locator('.target').select_option(path)
   bubble=pane.locator('.message').first
   expect(bubble).to_be_visible()
   assert bubble.text_content()==mixed
   assert bubble.evaluate("e=>getComputedStyle(e).textAlign")=='right'
   assert bubble.evaluate("e=>getComputedStyle(e).direction")=='rtl'
   lines=bubble.locator('.message-line')
   assert lines.count()==7
   assert lines.evaluate_all("es=>es.map(e=>e.dir)")==['rtl','rtl','ltr','ltr','rtl','rtl','ltr']
   assert bubble.locator('script').count()==0
   assert bubble.locator('bdi').text_content()=="https://example.com/a?foo=1&bar=2/"
   # Inspect actual laid-out glyph positions, not just CSS declarations.
   def pos(loc,js_index):
    return loc.evaluate("""(e,i)=>{const n=e.firstChild;const r=document.createRange();r.setStart(n,i);r.setEnd(n,i+1);return r.getBoundingClientRect().x}""",js_index)
   assert pos(lines.nth(0),0)<pos(lines.nth(0),3) # PR43 is LTR internally.
   assert pos(lines.nth(0),0)>pos(lines.nth(0),5) # PR43 begins at the right side before Persian.
   assert pos(lines.nth(2),0)<pos(lines.nth(2),7) # pure English stays LTR.
   assert pos(bubble.locator('bdi'),0)<pos(bubble.locator('bdi'),10)
   # Exact source text remains unchanged for text selections too.
   raw= bubble.evaluate("""e=>{const sel=getSelection(),r=document.createRange();r.selectNodeContents(e);sel.removeAllRanges();sel.addRange(r);const s=sel.toString();sel.removeAllRanges();return s}""")
   assert raw==mixed,repr(raw)
   draft=pane.locator('.draft')
   draft.fill('English only 123');expect(draft).to_have_attribute('dir','ltr')
   draft.fill(mixed);expect(draft).to_have_attribute('dir','rtl')
   assert draft.evaluate("e=>getComputedStyle(e).textAlign")=='right'
   draft.press('Enter');expect(pane.locator('.message.self')).to_be_visible();assert posts[0]['text']==mixed
   assert pane.locator('.message.self').text_content()==mixed
   expect(draft).to_have_value('');expect(draft).to_have_attribute('dir','rtl')
   # Long mixed paragraphs from the reported layout must remain RTL even
   # when the initial token is Latin and the paragraph wraps several times.
   long='BPM / S23: تمام چهار گروه Gate نهایی PASS شدند، Preflight و Offline هم PASS. مرحله PR60 تکمیل شد و Finding جدید وجود ندارد. PetForm در مرحله بررسی است.'
   result=bubble.evaluate('''(e,t)=>{const a=document.createElement('div');a.className='message';a.style.width='100%';e.parentElement.append(a);renderMessageText(a,t);const line=a.firstElementChild,range=document.createRange();range.selectNodeContents(line);const rects=[...range.getClientRects()].filter(r=>r.width>0);const rows={};for(const r of rects)rows[r.y]=Math.max(rows[r.y]||0,r.right);return {right:line.getBoundingClientRect().right,rows:Object.values(rows),dir:getComputedStyle(line).direction,align:getComputedStyle(line).textAlign,display:getComputedStyle(line).display,text:a.textContent}}''',long)
   assert result['dir']=='rtl' and result['align']=='right' and result['display']=='block' and result['text']==long
   assert len(result['rows'])>1 and all(abs(x-result['right'])<4 for x in result['rows']),result
   assert pg.evaluate('document.documentElement.scrollWidth <= innerWidth')
   if viewport['width']==390:pg.screenshot(path='rtl-phone.png',full_page=True)
   if viewport['width']==1366:pg.screenshot(path='rtl-desktop.png',full_page=True)
   print('PASS right alignment; RTL mixed/LTR English; glyph order; URL; whitespace; safe text; exact send:',viewport)
   ctx.close()
  br.close()
finally:server.terminate();server.wait(timeout=5)
