'use strict';
let labPending=false,labRenderKey='',labSelected=0,labMemory=Array(64).fill('00'.repeat(16)),labCmpA=null,labCmpB=null,labCmpSelected=0,labInventory=[];
const labWord=v=>typeof v==='string'&&/^[0-9a-fA-F]{32}$/.test(v);
const labUserBlock=i=>i>0&&i<64&&i%4!==3;
const labKind=i=>i===0?'Fabricante':i%4===3?'Trailer':'Datos';
try{const v=JSON.parse(localStorage.getItem('campo.lab.inventory.v1')||'[]');if(Array.isArray(v))labInventory=v.filter(x=>x&&typeof x.name==='string'&&typeof x.type==='string').slice(0,200)}catch{}
function labMode(mode){
 for(const [id,m] of [['Live','live'],['Batch','batch'],['Mem','mem'],['Cmp','cmp'],['Inv','inv']]){
  $('lab'+id).hidden=m!==mode;$('labTab'+id).classList.toggle('active',m===mode);
 }
 if(mode==='live')labRender(true);else if(mode==='batch')batchRender(true);else if(mode==='mem')labMemRender();else if(mode==='cmp')labCompareRender();else labInvRender();
}
function labRender(force=false){
 if(typeof batchRender==='function'&&!$('labBatch').hidden)batchRender(force);
 const d=state.lab||{},ready=state.status==='ready',busy=!!state.busy||labPending,confirmLab=$('labConfirm').checked,keyOK=/^[a-f0-9]{12}$/i.test($('labKey').value.trim()),noteOK=new TextEncoder().encode($('labNote').value.trim()).length>0&&new TextEncoder().encode($('labNote').value.trim()).length<=9;
 const k=JSON.stringify([d,ready,busy,confirmLab,keyOK,noteOK]);if(!force&&k===labRenderKey)return;labRenderKey=k;
 $('labDetect').disabled=!ready||busy;$('labInventory').disabled=!d.chip||d.status==='running';
 $('labDetectState').textContent=d.chip?'Identificado':'Sin lectura';$('labChip').textContent=d.chip||'—';$('labGen').textContent=d.generation||'Generación no comprobada';
 $('labLiveState').textContent=({running:'En proceso',source:'Origen leído',success:'Verificado',error:'Revisar',finished:'Listo'})[d.status]||'Pendiente';
 $('labSource').textContent=d.hasSource?d.source:'—';$('labSourceBlock').textContent=d.hasSource?'Bloque de origen '+d.sourceBlock:'Lee una nota creada en Campo';
 $('labMsg').textContent=d.message||(ready?'Selecciona un bloque de datos y su clave conocida.':'Conecta el equipo para comenzar.');
 $('labRead').disabled=!ready||busy||!confirmLab||!keyOK;$('labWrite').disabled=$('labRead').disabled||!noteOK;$('labCopy').disabled=$('labRead').disabled||!d.hasSource;$('labReset').disabled=busy;
}
async function labRun(operation){
 if(labPending||state.busy||state.status!=='ready')return;
 const b=Number($('labBlock').value),key=$('labKey').value.trim(),keyType=$('labKeyType').value,note=$('labNote').value.trim();
 if(operation!=='detect'&&(!$('labConfirm').checked||!labUserBlock(b)||!/^[a-f0-9]{12}$/i.test(key)))return;
 if((operation==='write'||operation==='copy')&&!confirm('¿Confirmas que la tarjeta y el bloque son de laboratorio? No retires la tarjeta hasta que termine la verificación. Solo se escribirán notas Campo en bloques vacíos o que ya contengan una nota Campo.'))return;
 labPending=true;labRender(true);
 try{const r=await req('mflab',{operation,block:b,key:operation==='detect'?'':key,keyType,note:operation==='write'?note:'',confirmed:$('labConfirm').checked});if(r?.error)toast(r.error);else {if(operation!=='detect')$('labKey').value='';await poll(true)}}
 finally{labPending=false;labRender(true)}
}
async function labReset(){
 if(labPending||state.busy)return;labPending=true;
 try{const r=await req('mflabreset',{});if(r?.error){toast(r.error);return}state.lab={};$('labKey').value='';$('labConfirm').checked=false;await poll(true)}finally{labPending=false;labRender(true)}
}
function labGrid(container,selected,mode,values,click){
 const nodes=[];
 for(let s=0;s<16;s++){
  const label=document.createElement(mode==='batch'?'button':'span');label.className='lab-sector';label.textContent='S '+String(s).padStart(2,'0');if(mode==='batch'){label.type='button';label.setAttribute('aria-label','Seleccionar datos del sector '+s);label.onclick=()=>batchToggleSector(s)}nodes.push(label)
  for(let j=0;j<4;j++){
   const i=s*4+j,b=document.createElement('button'),v=document.createElement('b'),sub=document.createElement('small');
   b.type='button';b.className=[i===selected?'selected':'',i===0?'manufacturer':i%4===3?'trailer':'',mode==='cmp'&&values&&values[i]>0?'different':''].filter(Boolean).join(' ');
   v.textContent=String(i).padStart(2,'0');sub.textContent=mode==='cmp'?(values?values[i]+' / 16':'—'):labKind(i);b.append(v,sub);b.setAttribute('aria-label','Bloque '+i+' '+sub.textContent);b.setAttribute('aria-pressed',String(i===selected));b.onclick=()=>click(i);nodes.push(b)
  }
 }
 $(container).replaceChildren(...nodes)
}
function labRawHex(){return $('labHex').value.replace(/\s/g,'').toUpperCase()}
function labDirty(){return labRawHex()!==labMemory[labSelected]}
function labDiscard(){return !labDirty()||confirm('¿Descartar los cambios del bloque que no has aplicado?')}
function labMemRender(){
 labGrid('labMemGrid',labSelected,'mem',null,i=>{if(i===labSelected||!labDiscard())return;labSelected=i;labMemRender()});
 $('labSelected').textContent='BLOQUE '+String(labSelected).padStart(2,'0');$('labBlockType').textContent=labKind(labSelected)+' · Sector '+Math.floor(labSelected/4);
 $('labHex').value=labMemory[labSelected].match(/../g).join(' ');labEdit();
}
function labEdit(){
 const h=labRawHex(),valid=labWord(h);$('labHex').setAttribute('aria-invalid',String(!valid));$('labApply').disabled=!valid||h===labMemory[labSelected];
 const a=valid?h.match(/../g):Array(16).fill('—'),cells=a.map((v,i)=>{const b=document.createElement('span');b.textContent=v;b.title='Byte '+i;return b});$('labBytes').replaceChildren(...cells);
 $('labAscii').textContent=valid?'ASCII: '+a.map(v=>{let b=parseInt(v,16);return b>=32&&b<=126?String.fromCharCode(b):'·'}).join(''):'Introduce exactamente 16 bytes hexadecimales.';
}
function labApply(){let h=labRawHex();if(!labWord(h))return;labMemory[labSelected]=h;labMemRender();toast('Bloque editado offline.')}
function labDemo(){if(!labDiscard())return;labMemory=Array(64).fill('00'.repeat(16));labMemory[1]='43414D504F204C41422044454D4F0000';labSelected=0;labMemRender()}
async function labLoadFile(f){
 if(!f||f.size>300000)throw Error('Archivo demasiado grande o no disponible.');
 if(/\.json$/i.test(f.name)){
  const j=JSON.parse(await f.text());if(j?.format!=='campo-mifare-lab-v1'||!Array.isArray(j.blocks)||j.blocks.length!==64||!j.blocks.every(labWord))throw Error('JSON de laboratorio no compatible.');
  return j.blocks.map(x=>x.toUpperCase())
 }
 const a=new Uint8Array(await f.arrayBuffer());if(a.length!==1024)throw Error('Se requiere un volcado 1K de exactamente 1024 bytes.');
 let r=[];for(let i=0;i<64;i++)r.push(Array.from(a.slice(i*16,i*16+16),b=>b.toString(16).padStart(2,'0')).join('').toUpperCase());return r
}
async function labImportMemory(input){let f=input.files?.[0];input.value='';if(!f||!labDiscard())return;try{labMemory=await labLoadFile(f);labSelected=0;labMemRender();toast('Volcado cargado en el editor offline.')}catch(e){toast(e.message)}}
function labSaveMemory(){if(labDirty()){toast('Aplica primero el bloque editado.');return}downloadBlob(new Blob([JSON.stringify({format:'campo-mifare-lab-v1',description:'Documento offline, no es un archivo de restauración.',blocks:labMemory},null,2)],{type:'application/json'}),'campo-mifare-laboratorio.json')}
async function labCompareImport(which,input){let f=input.files?.[0];input.value='';if(!f)return;try{let a=await labLoadFile(f);if(which==='a'){labCmpA=a;$('labCmpAName').textContent=f.name}else{labCmpB=a;$('labCmpBName').textContent=f.name}labCmpSelected=0;labCompareRender()}catch(e){toast(e.message)}}
function labDifferences(a,b){return a.map((v,i)=>{let n=0;for(let x=0;x<32;x+=2)if(v.slice(x,x+2)!==b[i].slice(x,x+2))n++;return n})}
function labCompareRender(){
 let d=labCmpA&&labCmpB?labDifferences(labCmpA,labCmpB):null;
 $('labDiffBytes').textContent=d?d.reduce((a,b)=>a+b,0):'—';$('labDiffBlocks').textContent=d?d.filter(x=>x>0).length:'—';$('labDiffPercent').textContent=d?(100*(1024-d.reduce((a,b)=>a+b,0))/1024).toFixed(1)+'%':'—';
 labGrid('labCmpGrid',labCmpSelected,'cmp',d,i=>{labCmpSelected=i;labCompareRender()})
 const target=$('labCmpDetail');target.replaceChildren();if(!d){target.textContent='Abre dos volcados para compararlos.';return}
 const heading=document.createElement('strong');heading.textContent='Bloque '+labCmpSelected+' · '+d[labCmpSelected]+' bytes diferentes';target.append(heading)
 let a=labCmpA[labCmpSelected].match(/../g),b=labCmpB[labCmpSelected].match(/../g)
 for(const [label,vals] of [['A',a],['B',b]]){let r=document.createElement('div'),l=document.createElement('b');r.className='lab-diff-row';l.textContent=label;r.append(l);vals.forEach((v,i)=>{let el=document.createElement('span');el.textContent=v;el.className=a[i]===b[i]?'':'different';r.append(el)});target.append(r)}
}
function labInvRender(){
 const r=$('labInvList');r.replaceChildren();if(!labInventory.length){let p=document.createElement('p');p.className='muted';p.textContent='Todavía no tienes fichas. Guarda una desde el diagnóstico HF o T55xx, o crea una manualmente.';r.append(p);return}
 labInventory.forEach((x,i)=>{let c=document.createElement('div'),left=document.createElement('div'),name=document.createElement('strong'),meta=document.createElement('small'),notes=document.createElement('p'),del=document.createElement('button');c.className='lab-inv-item';name.textContent=x.name;meta.textContent=x.type+(x.variant?' · '+x.variant:'');notes.textContent=x.notes||'';del.textContent='Eliminar';del.className='small';del.onclick=()=>{if(confirm('¿Eliminar esta ficha local?')){labInventory.splice(i,1);labInvPersist()}};left.append(name,meta,notes);c.append(left,del);r.append(c)})
}
function labInvPersist(){try{localStorage.setItem('campo.lab.inventory.v1',JSON.stringify(labInventory));labInvRender()}catch(e){labInvRender();toast('No se pudo guardar en el perfil local; puedes exportar las fichas.')}} 
function labInvSave(){let name=$('labInvName').value.trim();if(!name){toast('Escribe un nombre para la ficha.');return}if(labInventory.length>=200){toast('Límite de 200 fichas.');return}labInventory.unshift({name,type:$('labInvType').value,variant:$('labInvGen').value.trim(),notes:$('labInvNotes').value.trim(),date:new Date().toISOString()});$('labInvName').value='';$('labInvGen').value='';$('labInvNotes').value='';labInvPersist();toast('Ficha guardada localmente.')}
function labInvExport(){downloadBlob(new Blob([JSON.stringify({format:'campo-inventory-v1',items:labInventory},null,2)],{type:'application/json'}),'campo-inventario.json')}
function labInventoryFromHF(){const d=state.lab||{};if(!d.chip)return;labMode('inv');$('labInvType').value='MIFARE Classic 1K';$('labInvGen').value=d.generation||'';$('labInvName').value='';$('labInvNotes').value=''}
function labInventoryFromT55(){const d=state.t55||{};if(d.status!=='finished')return;show('lab');labMode('inv');$('labInvType').value='T55xx / T5577';$('labInvGen').value=d.chip||'';$('labInvName').value='';$('labInvNotes').value=[d.modulation,d.rate,d.protection==='Yes'?'Protección activa':d.protection==='No'?'Sin protección indicada':''].filter(Boolean).join(' · ')}
for(let i=1;i<64;i++)if(labUserBlock(i)){let o=document.createElement('option');o.value=i;o.textContent='Bloque '+String(i).padStart(2,'0')+' · Sector '+Math.floor(i/4);$('labBlock').append(o)}
$('labBlock').value='1';$('labKey').oninput=()=>labRender(true);$('labNote').oninput=()=>labRender(true);labMemRender();labCompareRender();labInvRender();labRender(true);
