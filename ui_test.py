import subprocess,time,urllib.request,os,pathlib,socket
from playwright.sync_api import sync_playwright,expect
root=pathlib.Path.cwd(); b=root/'dot-deck'; chrome=pathlib.Path(__import__('os').environ['CHROME_BIN'])
with socket.socket() as sock:sock.bind(('127.0.0.1',0));port=sock.getsockname()[1]
url=f'http://127.0.0.1:{port}';p=subprocess.Popen([b,'--demo','--port',str(port)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
try:
 for _ in range(50):
  try:
   urllib.request.urlopen(url,timeout=.5).close();break
  except Exception:time.sleep(.15)
 else: raise RuntimeError('server not ready')
 with sync_playwright() as pw:
  browser=pw.chromium.launch(executable_path=str(chrome),headless=True,args=['--no-sandbox','--disable-dev-shm-usage','--no-proxy-server'])
  page=browser.new_page(viewport={'width':1366,'height':900});page.goto(url);expect(page.locator('.pane')).to_have_count(4);expect(page.locator('#top-status')).to_contain_text('پروفایل متصل');page.get_by_role('button',name='پنجره جدید').click();expect(page.locator('.pane')).to_have_count(5);page.locator('.pane').last.locator('.pane-close').click();expect(page.locator('.pane')).to_have_count(4)
  first=page.locator('.pane').first;expect(first.locator('.newline')).to_be_hidden();first.locator('.profile').select_option('profile-1');first.locator('.target').select_option('/dots/demo-profile-1');expect(first.locator('.message')).to_have_count(1);first.locator('.draft').fill('سلام <script>alert(1)</script>');first.locator('.draft').press('Enter');expect(first.locator('.message')).to_have_count(3);expect(first.locator('.message.self')).to_have_text('سلام <script>alert(1)</script>');expect(first.locator('.draft')).to_be_focused();assert page.locator('.message script').count()==0
  second=page.locator('.pane').nth(1);second.locator('.profile').select_option('profile-2');second.locator('.target').select_option('/dots/demo-profile-2');expect(second.locator('.message')).to_have_count(1);second.locator('.draft').fill('خط یک');second.locator('.draft').press('End');second.locator('.draft').press('Shift+Enter');second.locator('.draft').press_sequentially('خط دو');assert '\n' in second.locator('.draft').input_value();expect(second.locator('.message')).to_have_count(1);second.locator('.draft').press('Enter');expect(second.locator('.message')).to_have_count(3);expect(second.locator('.draft')).to_be_focused();expect(first.locator('.message')).to_have_count(3)
  cdp=page.context.new_cdp_session(page);cdp.send('Network.enable');cdp.send('Network.emulateNetworkConditions',{'offline':False,'latency':700,'downloadThroughput':1000000,'uploadThroughput':1000000});first.locator('.draft').fill('stay in other pane');first.locator('.draft').press('Enter');second.locator('.draft').focus();expect(first.locator('.message')).to_have_count(5);expect(second.locator('.draft')).to_be_focused();cdp.send('Network.emulateNetworkConditions',{'offline':False,'latency':0,'downloadThroughput':-1,'uploadThroughput':-1});print('PASS focus retained after send; no focus stealing when switched')
  # A red send error must survive read-only polling, retain the draft, and
  # permit only a new explicit send attempt.
  failed=[]
  def fail_send(route):
   failed.append(1)
   route.fulfill(status=409,content_type='application/json',body='{"error":"synthetic send refusal"}')
  page.route('**/api/send',fail_send)
  first.locator('.draft').fill('keep draft after error');first.locator('.draft').press('Enter')
  expect(first.locator('.pane-error')).to_contain_text('synthetic send refusal')
  expect(first.locator('.draft')).to_have_value('keep draft after error')
  expect(first.locator('.draft')).to_be_focused()
  first.locator('.pane-refresh').click()
  page.wait_for_timeout(1000)
  expect(first.locator('.pane-error')).to_contain_text('synthetic send refusal')
  assert len(failed)==1
  expect(first.locator('.message')).to_have_count(5)
  page.unroute('**/api/send',fail_send)
  first.locator('.draft').fill('')
  print('PASS 409 diagnostic retained across polling without automatic resend')
  page.evaluate("navigator.serviceWorker.ready");manifest=page.evaluate("fetch('/manifest.webmanifest').then(r=>r.json())");assert manifest['display']=='standalone' and len(manifest['icons'])==2;assert page.evaluate("caches.keys().then(v=>v.length)")==0
  print('PASS focused desktop Enter, Shift+Enter newline, manifest, no cache')
  first.locator('.pane-max').click();expect(page.locator('.grid')).to_have_class('grid maximized');expect(page.locator('.pane:visible')).to_have_count(1);first.locator('.pane-max').click();expect(page.locator('.pane:visible')).to_have_count(4);page.screenshot(path='desktop.png',full_page=True)
  page.reload();expect(page.locator('.pane').first.locator('.profile')).to_have_value('profile-1');expect(page.locator('.pane').first.locator('.target')).to_have_value('/dots/demo-profile-1');expect(page.locator('.pane').first.locator('.message')).to_have_count(5)
  page.set_viewport_size({'width':390,'height':844});assert page.evaluate('document.documentElement.scrollWidth <= innerWidth');assert page.evaluate('getComputedStyle(document.querySelector(".grid")).gridTemplateColumns.split(" ").length')==1;page.screenshot(path='phone.png',full_page=True);first=page.locator('.pane').first;first.locator('.pane-max').click();expect(page.locator('.pane:visible')).to_have_count(1);first.locator('.pane-max').click();expect(page.locator('.pane:visible')).to_have_count(4)
  for loc in page.locator('.pane-close').all():pass
  while page.locator('.pane').count():page.locator('.pane').first.locator('.pane-close').click()
  expect(page.locator('#empty-grid')).to_be_visible();page.reload();expect(page.locator('.pane')).to_have_count(0);page.locator('#empty-add').click();expect(page.locator('.pane')).to_have_count(1)
  mobile=browser.new_context(viewport={'width':390,'height':844},is_mobile=True,has_touch=True);mp=mobile.new_page();mp.goto(url)
  expect(mp.locator('#top-status')).to_contain_text('پروفایل متصل')
  pan=mp.locator('.pane').first;pan.locator('.profile').select_option('profile-3');pan.locator('.target').select_option('/dots/demo-profile-3')
  expect(pan.locator('.message')).to_have_count(1)
  expect(pan.locator('.newline')).to_be_visible()
  expect(pan.locator('.draft')).to_have_attribute('enterkeyhint','send')
  pan.locator('.draft').fill('first');pan.locator('.draft').press('End')
  pan.locator('.newline').tap();assert '\n' in pan.locator('.draft').input_value()
  pan.locator('.draft').press_sequentially('second')
  expect(pan.locator('.message')).to_have_count(1)
  pan.locator('.draft').press('Enter');expect(pan.locator('.message')).to_have_count(3)
  expect(pan.locator('.message.self').last).to_have_text('first\nsecond')
  pan.locator('.draft').fill('soft keyboard IME')
  pan.locator('.draft').evaluate("""e=>e.dispatchEvent(new InputEvent('beforeinput',{inputType:'insertLineBreak',bubbles:true,cancelable:true}))""")
  expect(pan.locator('.message')).to_have_count(5)
  pan.locator('.draft').fill('physical keyboard');pan.locator('.draft').press('End')
  pan.locator('.draft').press('Shift+Enter');assert '\n' in pan.locator('.draft').input_value()
  expect(pan.locator('.message')).to_have_count(5)
  pan.locator('.draft').evaluate("""e=>{e.dispatchEvent(new CompositionEvent('compositionstart',{bubbles:true}));e.dispatchEvent(new KeyboardEvent('keydown',{key:'Enter',isComposing:true,bubbles:true,cancelable:true}));e.dispatchEvent(new InputEvent('beforeinput',{inputType:'insertLineBreak',isComposing:true,bubbles:true,cancelable:true}));e.dispatchEvent(new CompositionEvent('compositionend',{bubbles:true}))}""")
  mp.wait_for_timeout(300);expect(pan.locator('.message')).to_have_count(5)
  pan.locator('.draft').fill('tap still works');pan.locator('.send').tap();expect(pan.locator('.message')).to_have_count(7)
  mobile.close();print('PASS mobile Enter send, native beforeinput, newline button, Shift+Enter, composition guard and tap send')
  print('PASS desktop/mobile add close maximize restore draft send XSS-as-text reload empty layout')
  wp=browser.new_page(viewport={'width':1366,'height':900});wp.goto(url)
  expect(wp.locator('#top-status')).to_contain_text('پروفایل متصل')
  pan=wp.locator('.pane').first;pan.locator('.profile').select_option('profile-1');pan.locator('.target').select_option('/dots/demo-profile-1');expect(pan.locator('.pane-status')).to_contain_text('متصل')
  posts=[]
  def warning_send(route):
   posts.append(1)
   response=route.fetch()
   data=response.json()
   data['sendWarning']='Message delivered; displayed formatting differs from the original draft'
   route.fulfill(response=response,json=data)
  wp.route('**/api/send',warning_send)
  pan.locator('.draft').fill('line one  \n\nline two');pan.locator('.draft').press('Enter')
  expect(pan.locator('.draft')).to_have_value('')
  expect(pan.locator('.pane-status')).to_contain_text('ارسال شد')
  expect(pan.locator('.pane-error')).to_be_hidden()
  pan.locator('.pane-refresh').click();wp.wait_for_timeout(600)
  expect(pan.locator('.pane-status')).to_contain_text('ارسال شد')
  expect(pan.locator('.pane-error')).to_be_hidden()
  assert len(posts)==1
  print('PASS delivery formatting warning is not a send error; draft cleared, no resend')
  browser.close()
finally:
 p.terminate();p.wait(timeout=5)
