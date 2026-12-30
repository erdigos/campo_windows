const {spawn}=require('node:child_process'),{chromium}=require('playwright'),assert=require('node:assert/strict'),path=require('node:path');
(async()=>{
 const exe=process.argv[2]||path.resolve('campo-test-2.5.0'),p=spawn(exe,[],{stdio:['ignore','pipe','inherit']});
 let browser;
 try{
  const url=await new Promise((ok,fail)=>{let buf='';const timer=setTimeout(()=>fail(Error('server timeout')),5000);p.stdout.on('data',d=>{buf+=d;const m=buf.match(/http:\/\/127\.0\.0\.1:[0-9]+\/#\S+/);if(m){clearTimeout(timer);ok(m[0])}});p.on('exit',()=>fail(Error('server exited')))});
  browser=await chromium.launch({executablePath:process.env.CHROMIUM||chromium.executablePath(),headless:true,args:['--no-sandbox','--disable-dev-shm-usage']});
  const page=await browser.newPage({viewport:{width:1440,height:960}}),errors=[];
  page.on('pageerror',err=>errors.push(err.message));
  await page.goto(url);await page.locator('[data-tab="mifare"]').click();
  assert.equal(await page.locator('#sectors button').count(),16);
  await page.locator('#sectors button').nth(5).click();
  assert.equal(await page.locator('#sectorInspectorRange').innerText(),'Bloques 20–23');
  assert.equal(await page.locator('#sectorBlockTiles>div').count(),4);
  await page.screenshot({path:'/tmp/campo25-sectores.png',fullPage:true});
  await page.locator('#sectorToLab').click();assert.equal(await page.locator('#batchCount').innerText(),'3 / 47');
  await page.locator('#batchAll').click();assert.equal(await page.locator('#batchCount').innerText(),'47 / 47');
  assert.equal(await page.locator('#batchGrid button:disabled').count(),17);
  await page.locator('#batchDemo').click();assert.equal(await page.locator('#batchNotes input').count(),47);assert.equal(await page.locator('#batchNotes input').first().inputValue(),'LAB-01');
  assert.equal(await page.locator('#batchCopy').isDisabled(),true);
  await page.locator('#batchNone').click();assert.equal(await page.locator('#batchCount').innerText(),'0 / 47');
  await page.locator('#batchGrid button').nth(2).click();await page.locator('#batchGrid button').nth(3).click();await page.locator('#batchDemo').click();
  assert.equal(await page.locator('#batchCount').innerText(),'2 / 47');
  await page.screenshot({path:'/tmp/campo25-copias.png',fullPage:true});
  // Offline browser API must refuse new radio work.
  const result=await page.evaluate(()=>req('mflabbatch',{operation:'read',records:[{block:1}],key:'123456789ABC',keyType:'a',confirmed:true}));
  assert.match(result.error,/Conecta primero/);
  await page.locator('[data-tab="mifare"]').click();await page.locator('#size4').click();assert.equal(await page.locator('#sectors button').count(),40);await page.locator('#sectors button').nth(32).click();assert.equal(await page.locator('#sectorInspectorRange').innerText(),'Bloques 128–143');assert.equal(await page.locator('#sectorBlockTiles>div').count(),16);assert.equal(await page.locator('#sectorToLab').isDisabled(),true);
  assert.deepEqual(errors,[]);
  console.log('PASS Chromium: sectors, 1K/4K layout, block selection, batch forms, offline API and no JS errors.');
 }finally{if(browser)await browser.close();p.kill()}
})().catch(err=>{console.error(err);process.exit(1)});
