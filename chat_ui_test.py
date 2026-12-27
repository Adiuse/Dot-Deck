"""Normal Chat + Dot window selection/persistence and duplicate-tab safety."""
import subprocess,time,urllib.request,pathlib,socket
from playwright.sync_api import sync_playwright,expect
root=pathlib.Path.cwd(); b=root/'dot-deck'; chrome=pathlib.Path(__import__('os').environ['CHROME_BIN'])
with socket.socket() as sock:sock.bind(('127.0.0.1',0));port=sock.getsockname()[1]
url=f'http://127.0.0.1:{port}';p=subprocess.Popen([b,'--demo','--port',str(port)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
try:
 for _ in range(50):
  try:urllib.request.urlopen(url,timeout=.5).close();break
  except Exception:time.sleep(.15)
 else:raise RuntimeError('server not ready')
 with sync_playwright() as pw:
  br=pw.chromium.launch(executable_path=str(chrome),headless=True,args=['--no-sandbox','--disable-dev-shm-usage','--no-proxy-server'])
  page=br.new_page(viewport={'width':1366,'height':900});page.goto(url)
  expect(page.locator('#top-status')).to_contain_text('پروفایل متصل')
  dot,chat=page.locator('.pane').first,page.locator('.pane').nth(1)
  path='/c/00000000-0000-4000-8000-000000000001'
  dot.locator('.profile').select_option('profile-1');dot.locator('.target').select_option('/dots/demo-profile-1');expect(dot.locator('.message')).to_have_count(1)
  chat.locator('.profile').select_option('profile-1');chat.locator('.target').select_option(path);expect(chat.locator('.message')).to_have_count(1)
  chat.locator('.draft').fill('regular chat only');chat.locator('.draft').press('Enter')
  expect(chat.locator('.message.self')).to_have_text('regular chat only');expect(dot.locator('.message')).to_have_count(1)
  page.reload();chat=page.locator('.pane').nth(1);expect(chat.locator('.target')).to_have_value(path);expect(chat.locator('.message.self')).to_have_text('regular chat only')
  print('PASS ordinary Chat and Dot in same profile; isolated send and layout restore')
  # Inject actual duplicate target metadata; read requests must target exactly
  # the selected tab, and a missing selected ID must never fall back silently.
  id2='tab-999'; active=[True];posts=[]
  def targets(route):
   response=route.fetch();data=response.json()
   if active[0]:
    data[0]['targets'].append({'id':id2,'name':'Duplicate chat','path':path})
   else:
    data[0]['targets']=[t for t in data[0]['targets'] if t['id']!=id2]
   route.fulfill(response=response,json=data)
  page.route('**/api/targets',targets)
  def read(route):
   from urllib.parse import urlparse,parse_qs
   q=parse_qs(urlparse(route.request.url).query)
   if q.get('tab')==[id2]:route.fulfill(json={'path':path,'title':'Duplicate','messages':[{'id':'one','text':'Selected duplicate','self':False}],'composer':True})
   else:route.continue_()
  page.route('**/api/chat?*',read)
  def send(route):
   posts.append(route.request.post_data_json);route.fulfill(json={'path':path,'title':'Duplicate','messages':[{'id':'sent','text':posts[-1]['text'],'self':True}],'composer':True})
  page.route('**/api/send',send)
  page.locator('#refresh').click();expect(chat.locator('.target')).to_have_value(path+'|tab-101')
  chat.locator('.target').select_option(path+'|'+id2);expect(chat.locator('.message')).to_have_text('Selected duplicate')
  chat.locator('.draft').fill('selected only');chat.locator('.draft').press('Enter');expect(chat.locator('.message.self')).to_have_text('selected only')
  assert len(posts)==1 and posts[0]['tab']==id2
  page.reload();chat=page.locator('.pane').nth(1);expect(chat.locator('.target')).to_have_value(path+'|'+id2);expect(chat.locator('.message')).to_have_text('Selected duplicate')
  active[0]=False;page.locator('#refresh').click();expect(chat.locator('.target')).to_have_value('');expect(chat.locator('.send')).to_be_disabled();assert len(posts)==1
  print('PASS exact duplicate tab ID persists; missing selected tab fails closed')
  br.close()
finally:p.terminate();p.wait(timeout=5)
