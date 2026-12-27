"""Language switching and custom profiles in the isolated demo mode."""
import os,pathlib,socket,subprocess,time,urllib.request
from playwright.sync_api import sync_playwright,expect
root=pathlib.Path.cwd()
with socket.socket() as sock:sock.bind(('127.0.0.1',0));port=sock.getsockname()[1]
url=f'http://127.0.0.1:{port}';p=subprocess.Popen([root/'dot-deck','--demo','--profiles','work,personal','--port',str(port)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
try:
 for _ in range(60):
  try:urllib.request.urlopen(url,timeout=.5).close();break
  except Exception:time.sleep(.15)
 else:raise RuntimeError('server not ready')
 with sync_playwright() as pw:
  br=pw.chromium.launch(executable_path=os.environ['CHROME_BIN'],headless=True,args=['--no-sandbox','--disable-dev-shm-usage','--no-proxy-server'])
  for viewport,mobile in [({'width':1366,'height':900},False),({'width':390,'height':844},True),({'width':320,'height':700},True)]:
   ctx=br.new_context(viewport=viewport,is_mobile=mobile,has_touch=mobile)
   pg=ctx.new_page();errors=[];pg.on('pageerror',lambda e:errors.append(str(e)))
   path='/dots/demo-work';msg='متن فارسی با English\nEnglish sentence\n中文消息'
   pg.route('**/api/chat?*',lambda r:r.fulfill(json={'path':path,'messages':[{'text':msg,'self':False},{'attachment':True,'self':False}],'composer':True}))
   pg.goto(url);pane=pg.locator('.pane').first
   expect(pg.locator('#top-status')).to_contain_text('پروفایل متصل')
   assert pane.locator('.profile option').evaluate_all('es=>es.map(e=>e.value)')==['','work','personal']
   pane.locator('.profile').select_option('work');pane.locator('.target').select_option(path);expect(pane.locator('.message')).to_have_count(2)
   pane.locator('.draft').fill('保留草稿\nمتن');layout=pg.evaluate("localStorage.getItem('dotdeck.layout.v1')")
   for lang,dir,add,title,send,placeholder in [('en','ltr','New panel','Conversations','Send message','Write a message…'),('zh','ltr','新建面板','对话','发送消息','输入消息…'),('fa','rtl','پنجره جدید','گفتگوها','ارسال پیام','پیام بنویس…')]:
    pg.locator('#language').select_option(lang)
    expect(pg.locator('html')).to_have_attribute('dir',dir);expect(pg.locator('#add')).to_contain_text(add)
    expect(pg.locator('.workspace-label h2')).to_have_text(title);expect(pane.locator('.send')).to_have_attribute('aria-label',send);expect(pane.locator('.draft')).to_have_attribute('placeholder',placeholder)
    expect(pane.locator('.draft')).to_have_value('保留草稿\nمتن')
    assert pane.locator('.message').first.text_content()==msg
    assert pane.locator('.message-line').evaluate_all("es=>es.map(e=>e.dir)")==['rtl','ltr','ltr']
    assert pg.evaluate("localStorage.getItem('dotdeck.layout.v1')")==layout
    assert pg.evaluate('document.documentElement.scrollWidth <= innerWidth'),(lang,viewport)
    expect(pane.locator('.profile')).to_have_value('work');expect(pane.locator('.target')).to_have_value(path)
    if lang=='zh':expect(pane.locator('.attachment-label')).to_contain_text('附件')
    if lang=='en':expect(pane.locator('.attachment-label')).to_contain_text('Attachment')
   pg.locator('#language').select_option('zh');pg.reload();expect(pg.locator('html')).to_have_attribute('lang','zh-CN');expect(pg.locator('#language')).to_have_value('zh')
   expect(pg.locator('.pane').first.locator('.profile')).to_have_value('work');expect(pg.locator('#top-status')).to_contain_text('浏览器配置已连接')
   pane=pg.locator('.pane').first;expect(pane.locator('.message')).to_have_count(2)
   pg.route('**/api/send',lambda r:r.fulfill(status=409,json={'error':'Editor text does not exactly match the requested message; nothing clicked [kind=unsupported_structure]'}))
   pane.locator('.draft').fill('测试');pane.locator('.draft').press('Enter')
   expect(pane.locator('.pane-error')).to_contain_text('输入框文本与待发送消息不完全一致')
   expect(pane.locator('.pane-error')).to_contain_text('[kind=unsupported_structure]')
   pg.locator('#language').select_option('en');expect(pane.locator('.pane-error')).to_contain_text('Editor text does not exactly match')
   pg.locator('#language').select_option('fa');expect(pane.locator('.pane-error')).to_contain_text('مطابقت ندارد')
   expect(pane.locator('.draft')).to_have_value('测试');assert not errors,errors
   ctx.close()
   print('PASS 3 locales, custom profiles, direction, mixed text, persistence, no overflow, errors:',viewport)
  br.close()
finally:p.terminate();p.wait(timeout=5)
