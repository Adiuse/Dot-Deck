import pathlib,socket,subprocess,time,urllib.request
from playwright.sync_api import sync_playwright,expect
root=pathlib.Path.cwd()
chrome=pathlib.Path(__import__('os').environ['CHROME_BIN'])
with socket.socket() as sock:sock.bind(('127.0.0.1',0));port=sock.getsockname()[1]
url=f'http://127.0.0.1:{port}';server=subprocess.Popen([root/'dot-deck','--demo','--port',str(port)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
path='/c/00000000-0000-4000-8000-000000000001'
try:
 for _ in range(50):
  try:urllib.request.urlopen(url,timeout=.5).close();break
  except Exception:time.sleep(.15)
 else:raise RuntimeError('server not ready')
 with sync_playwright() as pw:
  br=pw.chromium.launch(executable_path=str(chrome),headless=True,args=['--no-sandbox','--disable-dev-shm-usage','--no-proxy-server'])
  for viewport,mobile in [({'width':1366,'height':900},False),({'width':390,'height':844},True),({'width':320,'height':740},True)]:
   ctx=br.new_context(viewport=viewport,is_mobile=mobile,has_touch=mobile);pg=ctx.new_page()
   calls=[];posts=[];opened=[True];busy=[False];fail=[False]
   def targets(route):
    r=route.fetch();x=r.json()
    if not opened[0]:x[0]['targets']=[t for t in x[0]['targets'] if t['path']!=path]
    route.fulfill(response=r,json=x)
   def snapshot(req):
    return {'path':req['path'],'title':'Saved Chat','messages':[{'id':'prior','text':'PR43 را بررسی کن','self':True}], 'composer':True,'tabState':'existing_open' if opened[0] else 'temporary_closed','busy':busy[0]}
   def read(route):
    req=route.request.post_data_json;assert req['profile']=='profile-1' and req['path']==path and req['lowRAM']
    calls.append(req);route.fulfill(json=snapshot(req))
   def send(route):
    req=route.request.post_data_json;assert req['profile']=='profile-1' and req['path']==path and req['lowRAM']
    posts.append(req)
    if fail[0]:route.fulfill(status=409,json={'error':'Send result unknown; check original tab before retrying'});return
    s=snapshot(req);s['messages'].append({'id':'new','text':req['text'],'self':True})
    route.fulfill(json=s)
   pg.route('**/api/targets',targets);pg.route('**/api/low/read',read);pg.route('**/api/send',send)
   pg.goto(url);expect(pg.locator('#top-status')).to_contain_text('پروفایل متصل')
   pane=pg.locator('.pane').first
   pane.locator('.profile').select_option('profile-1');pane.locator('.target').select_option('/dots/demo-profile-1');expect(pane.locator('.low-mode')).to_be_disabled()
   pane.locator('.target').select_option(path);expect(pane.locator('.message').first).to_be_visible()
   pane.locator('.low-mode').check();expect(pane.locator('.pane-status')).to_contain_text('تب اصلی باز است',timeout=12000)
   pane.locator('.low-interval').select_option('0');opened[0]=False
   pg.locator('#refresh').click();expect(pane.locator('.target')).to_have_value('saved:'+path)
   pane.locator('.pane-refresh').click();expect(pane.locator('.pane-status')).to_contain_text('تب موقت بسته شد')
   count=len(calls);pg.wait_for_timeout(4800);assert len(calls)==count
   pane.locator('.draft').fill('send closed chat');pane.locator('.draft').press('Enter')
   expect(pane.locator('.message.self').last).to_have_text('send closed chat');assert len(posts)==1
   busy[0]=True;pane.locator('.pane-refresh').click();expect(pane.locator('.pane-status')).to_contain_text('در حال پاسخ')
   pane.locator('.draft').fill('preserve me');pane.locator('.draft').press('Enter');expect(pane.locator('.draft')).to_have_value('preserve me');assert len(posts)==1
   busy[0]=False;pane.locator('.pane-refresh').click();expect(pane.locator('.send')).to_be_enabled()
   fail[0]=True;pane.locator('.draft').press('Enter');expect(pane.locator('.pane-error')).to_contain_text('نتیجه ارسال نامشخص است');expect(pane.locator('.draft')).to_have_value('preserve me');assert len(posts)==2
   pg.reload();expect(pane.locator('.low-mode')).to_be_checked();expect(pane.locator('.target')).to_have_value('saved:'+path);expect(pane.locator('.low-interval')).to_have_value('0')
   pane.locator('.link-chat').click();pane.locator('.chat-link').fill('https://chatgpt.com'+path+'?temporary-chat=true');pane.locator('.use-link').click();expect(pane.locator('.pane-error')).to_contain_text('فقط لینک')
   pane.locator('.chat-link').fill('https://chatgpt.com'+path);pane.locator('.use-link').click();expect(pane.locator('.pane-status')).to_contain_text('تب موقت بسته شد')
   assert pg.evaluate('document.documentElement.scrollWidth <= innerWidth')
   print('PASS closed chat persisted, manual read, explicit send, busy guard, uncertain send no repeat, link validation',viewport)
   ctx.close()
  br.close()
finally:server.terminate();server.wait(timeout=5)
