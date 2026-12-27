"""Public anchor extraction and safe clickable rendering, desktop + mobile."""
import json,pathlib,re,socket,subprocess,time,urllib.request
from playwright.sync_api import sync_playwright,expect
root=pathlib.Path.cwd(); source=(root/'main.go').read_text(); chrome=pathlib.Path(__import__('os').environ['CHROME_BIN'])
helper=re.search(r'const linkSnapshotJS = `([\s\S]*?)`',source).group(1)
chat=re.search(r'const chatSnapshotJS = `([\s\S]*?)`',source).group(1)
parts=source.split('const snapshotJS = ')[1].split('\n\n')[0].split('`')
dot=parts[1]+helper+parts[3]
chat_path='/c/11111111-2222-4333-8444-555555555555'; dot_path='/dots/test'
content='''<div class="fixture">✅ متن فارسی <a href="http://127.0.0.1:18765/?report=exact">مشاهده گزارش آزمایشی</a><br>https://example.com/plain?x=1&amp;y=2.<br><a href="https://example.com/a">تکرار</a> و <a href="https://example.com/b">تکرار</a><br><span hidden><a href="https://evil.example/hidden">hidden value</a></span><a href="javascript:alert(1)">نامعتبر</a><br><a href="https://user:pass@example.com/">credential</a></div>'''
with socket.socket() as sock:sock.bind(('127.0.0.1',0));port=sock.getsockname()[1]
url=f'http://127.0.0.1:{port}';server=subprocess.Popen([root/'dot-deck','--demo','--port',str(port)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
try:
 for _ in range(60):
  try:urllib.request.urlopen(url,timeout=.5).close();break
  except Exception:time.sleep(.15)
 else:raise RuntimeError('server not ready')
 with sync_playwright() as pw:
  br=pw.chromium.launch(executable_path=str(chrome),headless=True,args=['--no-sandbox','--disable-dev-shm-usage','--no-proxy-server'])
  page=br.new_page();dot_html=f'<article data-message-id="a"><div class="message-text">{content}</div></article>'
  chat_html=f'<main><div data-turn-key="t"><div data-turn-response="answer"><div data-chatgpt-assistant-response data-chatgpt-search-unit-key="a">{content}</div></div></div></main>'
  results=[]
  for path,html,script in [(dot_path,dot_html,dot),(chat_path,chat_html,'(()=>{'+helper+chat+'})()')]:
   page.route('https://chatgpt.com'+path,lambda r:r.fulfill(body=html,content_type='text/html; charset=utf-8'))
   page.goto('https://chatgpt.com'+path);m=page.evaluate(script)['messages'][0];results.append(m)
   assert [a['href'] for a in m['links']]==['http://127.0.0.1:18765/?report=exact','https://example.com/a','https://example.com/b'],m
   # JS UTF-16 offsets: emoji before label must not break range.
   assert page.evaluate('(m)=>m.links.every(l=>m.text.slice(l.start,l.end)===l.label)',m)
   assert 'hidden value' not in m['text'];print('PASS visible true href, duplicate label order, unsafe and hidden omitted:',path)
  for viewport,mobile in [({'width':1366,'height':900},False),({'width':390,'height':844},True)]:
   ctx=br.new_context(viewport=viewport,is_mobile=mobile,has_touch=mobile);pg=ctx.new_page();path='/dots/demo-profile-1';msg=results[0]
   pg.route('**/api/chat?*',lambda r:r.fulfill(json={'path':path,'messages':[msg],'composer':True}))
   ctx.route('http://127.0.0.1:18765/**',lambda r:r.fulfill(body='report',content_type='text/plain'))
   pg.goto(url);pane=pg.locator('.pane').first;pane.locator('.profile').select_option('profile-1');pane.locator('.target').select_option(path)
   bubble=pane.locator('.message');expect(bubble).to_be_visible();assert bubble.text_content()==msg['text']
   assert bubble.locator('a').evaluate_all('es=>es.map(e=>e.getAttribute("href"))')==['http://127.0.0.1:18765/?report=exact','https://example.com/plain?x=1&y=2','https://example.com/a','https://example.com/b']
   assert bubble.locator('a').evaluate_all('es=>es.every(e=>e.target==="_blank"&&e.rel.includes("noopener")&&e.rel.includes("noreferrer"))')
   link=bubble.locator('a').first;assert link.text_content()=='مشاهده گزارش آزمایشی',repr(link.text_content()); print('LABEL:',repr(link.text_content()))
   with pg.expect_popup(timeout=10000) as pop:link.click(timeout=10000)
   popup=pop.value;popup.wait_for_load_state();assert popup.url=='http://127.0.0.1:18765/?report=exact';assert popup.evaluate('opener===null');popup.close()
   assert pg.url==url+'/' and pg.evaluate('document.documentElement.scrollWidth <= innerWidth')
   # Untrusted returned payload does not create executable markup, credential URLs, unsafe hrefs.
   assert pg.evaluate('''()=>{let e=document.createElement('div');renderMessageText(e,'<img onerror=alert(1)> evil https://example.com/ok.',[{start:0,end:3,label:'<im',href:'javascript:alert(1)'},{label:'evil',href:'data:text/html,bad'},{label:'evil',href:'https://user:pass@example.com/'}]);return e.querySelectorAll('img').length===0&&e.querySelectorAll('a').length===1&&e.querySelector('a').href==='https://example.com/ok'}''')
   print('PASS clickable label and raw URL, same-page retained, popup safe, exact RTL text:',viewport);ctx.close()
  br.close()
finally:server.terminate();server.wait(timeout=5)
