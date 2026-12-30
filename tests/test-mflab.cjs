const vm=require('vm'),fs=require('fs'),path=require('path'),assert=require('assert');
const root=path.join(__dirname,'../desktop/assets'),html=fs.readFileSync(path.join(root,'index.html'),'utf8'),ids=[...html.matchAll(/\bid="([^"]+)"/g)].map(x=>x[1]);assert.equal(new Set(ids).size,ids.length);
const els={},storage={};function element(){return {textContent:'',value:'',checked:false,hidden:false,disabled:false,className:'',children:[],classList:{toggle(){},add(){},remove(){}},style:{setProperty(){}},replaceChildren(...kids){this.children=kids},append(...kids){this.children.push(...kids)},setAttribute(){}}}
const ctx=vm.createContext({window:{Campo:{}},document:{getElementById(id){assert(ids.includes(id),'missing DOM id: '+id);return els[id]??=element()},createElement:element,createDocumentFragment:element},localStorage:{getItem(k){return storage[k]||'[]'},setItem(k,v){storage[k]=v}},console,JSON,TextEncoder,setTimeout(){},clearTimeout(){},setInterval(){},confirm(){return true}});
let code=fs.readFileSync(path.join(root,'app.js'),'utf8').replace(/filters\(\);scanMode\('hf'\);renderAudit\(true\);poll\(\);setInterval[\s\S]*$/,'');
vm.runInContext(code,ctx);
vm.runInContext(fs.readFileSync(path.join(root,'mflab.js'),'utf8'),ctx);
assert.equal(els.labMemGrid.children.length,80);assert.equal(els.labBlock.children.length,47);assert.equal(els.labWrite.disabled,true);
vm.runInContext("state={status:'ready',busy:false,lab:{}};labRender(true)",ctx);
els.labKey.value='123456789ABC';els.labNote.value='prueba';els.labConfirm.checked=true;vm.runInContext('labRender(true)',ctx);assert.equal(els.labWrite.disabled,false);assert.equal(els.labCopy.disabled,true);
vm.runInContext("state.lab={hasSource:true,source:'prueba'};labRender(true)",ctx);assert.equal(els.labCopy.disabled,false);
vm.runInContext("state.busy=true;labRender(true)",ctx);assert.equal(els.labCopy.disabled,true);
vm.runInContext("labSelected=1;labMemRender();$('labHex').value='11223344556677889900AABBCCDDEEFF';labEdit();labApply()",ctx);
assert.equal(vm.runInContext('labMemory[1]',ctx),'11223344556677889900AABBCCDDEEFF');
vm.runInContext("labCmpA=Array(64).fill('00'.repeat(16));labCmpB=labCmpA.slice();labCmpB[1]='AA'+'00'.repeat(15);labCompareRender()",ctx);
assert.equal(els.labDiffBytes.textContent,1);assert.equal(els.labDiffBlocks.textContent,1);assert.equal(els.labDiffPercent.textContent,'99.9%');
vm.runInContext("$('labInvName').value='Gen2 de laboratorio';$('labInvType').value='MIFARE Classic 1K';$('labInvGen').value='Gen2 / CUID';labInvSave()",ctx);
assert.equal(JSON.parse(storage['campo.lab.inventory.v1']).length,1);assert.equal(els.labInvList.children.length,1);
console.log('PASS MIFARE lab: 64 blocks, 47 allowed data blocks, physical operation guards, offline edit, comparator and inventory.')
