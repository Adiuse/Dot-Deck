const { chromium }=require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const {spawn}=require('node:child_process'),net=require('node:net'),assert=require('node:assert/strict');
(async()=>{
 const listener=net.createServer();await new Promise(r=>listener.listen(0,'127.0.0.1',r));const port=listener.address().port;await new Promise(r=>listener.close(r));const host='http://127.0.0.1:'+port,proc=spawn('./dot-deck',['--demo','--profiles','test','--port',String(port)],{stdio:'ignore'});let browser;
 try{
 for(let i=0;i<50;i++){try{await fetch(host);break}catch{await new Promise(r=>setTimeout(r,100))}}
 browser=await chromium.launch({executablePath:process.env.CHROME_BIN || undefined,headless:true,args:['--disable-dev-shm-usage','--no-proxy-server']});
 for(const viewport of [{width:1280,height:800},{width:390,height:844}]){
 const page=await browser.newPage({viewport});let imageCalls=0,choiceCalls=0;let chosen=false;const path='/dots/demo-test';
 const canvas=await page.evaluate(()=>{const c=document.createElement('canvas');c.width=50;c.height=30;c.getContext('2d').fillRect(0,0,50,30);return c.toDataURL('image/jpeg')});
 await page.route('**/api/chat?*',r=>r.fulfill({json:{path,messages:[{id:'im',text:'تصویر',media:[{index:0,name:'test.png'}]},{id:'q',attachment:true,question:{text:'یک مورد را انتخاب کن',choices:[{label:'بله',disabled:chosen},{label:'خیر',disabled:chosen}]}}],composer:true}}));
 await page.route('**/api/rich/image',r=>{imageCalls++;assert.equal(r.request().postDataJSON().messageID,'im');return r.fulfill({json:{data:canvas}})});
 await page.route('**/api/rich/choice',r=>{choiceCalls++;const q=r.request().postDataJSON();assert.equal(q.messageID,'q');assert.equal(q.label,'بله');assert.equal(q.question,'یک مورد را انتخاب کن');chosen=true;return r.fulfill({json:{status:'clicked'}})});
 await page.goto(host);let p=page.locator('.pane').first();await p.locator('.profile').selectOption('test');await p.locator('.target').selectOption(path);
 await p.locator('.message-image img').waitFor({state:'visible'});assert.equal(await p.locator('.question-options button').count(),2);await p.locator('.message-image').click();assert.ok(await p.locator('.message-image').evaluate(e=>e.classList.contains('expanded')));
 await p.locator('.question-options button').first().click();await page.waitForTimeout(500);assert.equal(choiceCalls,1);assert.ok(await p.locator('.question-options button').first().isDisabled());assert.ok(imageCalls>=1);
 assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));console.log('PASS actual Deck UI image expand, exact one choice, no overflow',viewport.width);
 await page.close()
 }
 }finally{if(browser)await browser.close();proc.kill()}
})().catch(e=>{console.error(e);process.exit(1)});
