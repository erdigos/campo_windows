const vm=require('vm'),fs=require('fs'),path=require('path'),assert=require('assert');
const root=path.join(__dirname,'../desktop/assets'),html=fs.readFileSync(path.join(root,'index.html'),'utf8'),ids=[...html.matchAll(/\bid="([^"]+)"/g)].map(x=>x[1]);assert.equal(new Set(ids).size,ids.length);
const els={};function element(){return {textContent:'',value:'',checked:false,hidden:false,disabled:false,className:'',children:[],classList:{toggle(){},add(){},remove(){}},style:{setProperty(){}},replaceChildren(...kids){this.children=kids},append(...kids){this.children.push(...kids)},setAttribute(){}}}
const ctx=vm.createContext({window:{Campo:{}},document:{getElementById(id){assert(ids.includes(id),'missing DOM id: '+id);return els[id]??=element()},createElement:element,createDocumentFragment:element},localStorage:{getItem(){return '[]'}},console,JSON,TextEncoder,setTimeout(){},clearTimeout(){},setInterval(){},confirm(){return true}});
let code=fs.readFileSync(path.join(root,'app.js'),'utf8').replace(/filters\(\);scanMode\('hf'\);renderAudit\(true\);poll\(\);setInterval[\s\S]*$/,'');
vm.runInContext(code,ctx);
vm.runInContext(fs.readFileSync(path.join(root,'ndefcopy.js'),'utf8'),ctx);
assert.equal(els.ndefRead.disabled,true);assert.equal(els.ndefCopy.disabled,true);
vm.runInContext("state={status:'ready',busy:false,ndef:{}};ndefRender(true)",ctx);
els.ndefSourceConfirm.checked=true;vm.runInContext('ndefRender(true)',ctx);assert.equal(els.ndefRead.disabled,false);assert.equal(els.ndefCopy.disabled,true);
vm.runInContext("state.ndef={status:'source',hasSource:true,record:{kind:'text',value:'Mi nota de prueba',lang:'es'}};ndefRender(true)",ctx);
assert.equal(els.ndefValue.textContent,'Mi nota de prueba');assert.equal(els.ndefCopy.disabled,true);
els.ndefDestConfirm.checked=true;vm.runInContext('ndefRender(true)',ctx);assert.equal(els.ndefCopy.disabled,false);
vm.runInContext("state.busy=true;state.ndef.phase='copy-write';ndefRender(true)",ctx);assert.equal(els.ndefCopy.disabled,true);assert.equal(els.ndefReset.disabled,true);
vm.runInContext("state.busy=false;state.ndef.phase='';state.ndef.status='success';ndefRender(true)",ctx);assert.equal(els.ndefDestStatus.textContent,'Verificado');assert.equal(els.ndefCopy.disabled,true);
console.log('PASS NDEF UI logic, confirmation gates, source preview and verified result.');
