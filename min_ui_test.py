"""Window sizing across regular Chat/Dot targets, desktop and touch mobile."""
import pathlib,socket,subprocess,time,urllib.request
from playwright.sync_api import sync_playwright,expect
root=pathlib.Path.cwd()
chrome=pathlib.Path(__import__('os').environ['CHROME_BIN'])
with socket.socket() as sock:sock.bind(('127.0.0.1',0));port=sock.getsockname()[1]
url=f'http://127.0.0.1:{port}'
server=subprocess.Popen([root/'dot-deck','--demo','--port',str(port)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
try:
 for _ in range(50):
  try:urllib.request.urlopen(url,timeout=.5).close();break
  except Exception:time.sleep(.15)
 else:raise RuntimeError('server not ready')
 with sync_playwright() as pw:
  br=pw.chromium.launch(executable_path=str(chrome),headless=True,args=['--no-sandbox','--disable-dev-shm-usage','--no-proxy-server'])
  for viewport,mobile in [({'width':1366,'height':900},False),({'width':390,'height':844},True),({'width':320,'height':740},True)]:
   ctx=br.new_context(viewport=viewport,is_mobile=mobile,has_touch=mobile)
   pg=ctx.new_page();pg.goto(url)
   expect(pg.locator('#top-status')).to_contain_text('پروفایل متصل')
   a,b=pg.locator('.pane').first,pg.locator('.pane').nth(1)
   a.locator('.profile').select_option('profile-1');a.locator('.target').select_option('/dots/demo-profile-1')
   b.locator('.profile').select_option('profile-1');b.locator('.target').select_option('/c/00000000-0000-4000-8000-000000000001')
   expect(a.locator('.message').first).to_be_visible();expect(b.locator('.message').first).to_be_visible()
   h=a.bounding_box()['height'];a.locator('.draft').fill('retain draft')
   a.locator('.pane-min').click();expect(a.locator('.draft')).to_be_hidden();expect(a.locator('.pane-min')).to_have_attribute('aria-expanded','false')
   assert a.bounding_box()['height']<90 and a.bounding_box()['height']<h/3
   expect(b.locator('.draft')).to_be_visible();expect(a.locator('.pane-title')).to_be_visible()
   assert pg.evaluate('document.documentElement.scrollWidth <= innerWidth')
   if mobile:assert b.bounding_box()['y']-a.bounding_box()['y']<105
   a.locator('.pane-min').click();expect(a.locator('.draft')).to_have_value('retain draft')
   assert abs(a.bounding_box()['height']-h)<2
   a.locator('.pane-max').click();expect(pg.locator('.pane:visible')).to_have_count(1)
   assert a.bounding_box()['height']>h
   a.locator('.pane-min').click();expect(pg.locator('.pane:visible')).to_have_count(4);expect(a.locator('.draft')).to_be_hidden()
   b.locator('.pane-min').click();expect(b.locator('.draft')).to_be_hidden()
   a.locator('.pane-max').click();expect(a.locator('.draft')).to_be_visible();expect(pg.locator('.pane:visible')).to_have_count(1)
   a.locator('.pane-max').click();expect(pg.locator('.pane:visible')).to_have_count(4);expect(b.locator('.draft')).to_be_hidden()
   expect(a.locator('.draft')).to_have_value('retain draft')
   a.locator('.pane-min').click();pg.reload();expect(a.locator('.draft')).to_be_hidden();expect(b.locator('.draft')).to_be_hidden()
   expect(a.locator('.target')).to_have_value('/dots/demo-profile-1');expect(b.locator('.target')).to_have_value('/c/00000000-0000-4000-8000-000000000001')
   pg.locator('.pane').last.locator('.pane-close').click();pg.locator('.pane').last.locator('.pane-close').click();b.locator('.pane-close').click()
   expect(pg.locator('.pane')).to_have_count(1);assert a.bounding_box()['height']<90
   a.locator('.pane-min').click();expect(a.locator('.draft')).to_be_visible();assert a.bounding_box()['height']>420
   a.locator('.draft').fill('send after restore');a.locator('.draft').press('Enter');expect(a.locator('.message.self').last).to_have_text('send after restore')
   a.locator('.pane-min').click();a.locator('.pane-close').click();expect(pg.locator('#empty-grid')).to_be_visible()
   pg.locator('#empty-add').click();expect(pg.locator('.pane .draft')).to_be_visible()
   print('PASS 3 sizes, minimized single pane, restore, persist, close, send, overflow:',viewport,mobile)
   ctx.close()
  br.close()
finally:server.terminate();server.wait(timeout=5)
