const {chromium}=require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const scripts=require('./rich-fixture.json');
const assert=require('node:assert/strict');
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME_BIN || undefined,headless:true,args:['--disable-dev-shm-usage','--no-proxy-server']});
 try{
 const page=await browser.newPage({viewport:{width:400,height:800}});
 const html='<article data-message-id="image-1"><div class="message-bubble"><div class="message-text">Image message</div><button class="attachment-image-trigger"><img class="attachment-image" alt="test.png"></button></div></article><article data-message-id="card-1"><div data-dot-request-card="true"><div>Choose?</div><div role="group"><button data-option-picker-choice="true" data-dot-request-action="true"><span class="message-bubble-label">Yes</span></button><button disabled data-option-picker-choice="true" data-dot-request-action="true"><span class="message-bubble-label">No</span></button></div></div></article><article data-message-id="unknown"><button>Not a picker</button></article><div contenteditable="true" aria-label="Message"></div><button aria-label="Send">Send</button>';
 await page.route('https://chatgpt.com/dots/demo',r=>r.fulfill({contentType:'text/html',body:html}));
 await page.goto('https://chatgpt.com/dots/demo');
 await page.evaluate(()=>{const c=document.createElement('canvas');c.width=30;c.height=15;c.getContext('2d').fillRect(0,0,30,15);document.querySelector('img').src=c.toDataURL();window.clicked=0;document.querySelector('[data-option-picker-choice]').addEventListener('click',()=>{window.clicked++;document.querySelector('[data-option-picker-choice]').disabled=true})});
 await page.locator('img').evaluate(im=>im.decode());
 const snap=await page.evaluate(scripts.snapshot);
 assert.equal(snap.messages.length,2);assert.equal(snap.messages[0].media[0].name,'test.png');assert.deepEqual(snap.messages[1].question.choices,[{label:'Yes',disabled:false},{label:'No',disabled:true}]);
 assert.equal((await page.evaluate(scripts.wrong)).status,'changed');assert.equal((await page.evaluate(scripts.disabled)).status,'changed');assert.equal(await page.evaluate(()=>window.clicked),0);
 const im=await page.evaluate(scripts.image);assert.equal(im.status,'ok');assert.match(im.data,/^data:image\/jpeg;base64,/);
 assert.equal((await page.evaluate(scripts.choice)).status,'clicked');assert.equal((await page.evaluate(scripts.choice)).status,'changed');assert.equal(await page.evaluate(()=>window.clicked),1);
 console.log('PASS actual browser: exact image and question extraction, JPEG only, wrong/disabled choice rejected, single exact choice clicked');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)});
