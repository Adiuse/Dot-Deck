const { chromium }=require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const {spawn}=require('node:child_process'),net=require('node:net'),assert=require('node:assert/strict');
(async()=>{
 const listener=net.createServer();await new Promise(r=>listener.listen(0,'127.0.0.1',r));const port=listener.address().port;await new Promise(r=>listener.close(r));const host='http://127.0.0.1:'+port,proc=spawn('./dot-deck',['--demo','--profiles','test','--port',String(port)],{stdio:'ignore'});let browser;
 try{
 for(let i=0;i<50;i++){try{await fetch(host);break}catch{await new Promise(r=>setTimeout(r,100))}}
 browser=await chromium.launch({executablePath:process.env.CHROME_BIN || undefined,headless:true,args:['--disable-dev-shm-usage','--no-proxy-server']});
 for(const width of [1280,390,320]){
 const page=await browser.newPage({viewport:{width,height:844}});await page.goto(host);const subtitle=page.locator('.brand p'),lang=page.locator('#language');
 await lang.selectOption('zh');assert.equal(await subtitle.innerText(),'来自伊朗，用心打造 ❤️');assert.ok(await subtitle.isVisible());assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));await page.reload();assert.equal(await subtitle.innerText(),'来自伊朗，用心打造 ❤️');
 await lang.selectOption('en');assert.equal(await subtitle.textContent(),'Your conversation workspace');
 await lang.selectOption('fa');assert.equal(await subtitle.textContent(),'میز کار گفتگوهای تو');
 console.log('PASS Chinese only, persistence, no overflow',width);await page.close();
 }
 }finally{if(browser)await browser.close();proc.kill()}
})().catch(e=>{console.error(e);process.exit(1)});
