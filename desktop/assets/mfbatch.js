'use strict';
let batchSelection=new Set(),batchNotes={},batchPending=false,batchGridReady=false,batchGridKey='',batchNoteKey='',batchSourceKey='';
function batchSync(){
 let key=[...batchSelection].sort((a,b)=>a-b).join(',');
 $('batchCount').textContent=batchSelection.size+' / 47';
 if(key!==batchGridKey||!batchGridReady){
  batchGridReady=true;batchGridKey=key;
  labGrid('batchGrid',-1,'batch',null,i=>{if(!labUserBlock(i)||state.busy||batchPending)return;if(batchSelection.has(i))batchSelection.delete(i);else batchSelection.add(i);batchRender(true)});
  // The visual grid has one sector label then four block buttons per row.
  const nodes=$('batchGrid').children;
  for(let i=0;i<64;i++){const b=nodes[Math.floor(i/4)*5+1+i%4];b.disabled=!labUserBlock(i)||!!state.busy||batchPending;b.classList.toggle('selected',batchSelection.has(i));b.setAttribute('aria-pressed',String(batchSelection.has(i)))}
 }
 if(key!==batchNoteKey||!$('batchNotes').children.length){
  batchNoteKey=key;
  const list=[];
  for(const block of [...batchSelection].sort((a,b)=>a-b)){
   const row=document.createElement('label'),name=document.createElement('span'),input=document.createElement('input'),cnt=document.createElement('small');row.className='batch-note';name.textContent='B'+String(block).padStart(2,'0');input.type='text';input.maxLength=9;input.autocomplete='off';input.placeholder='Nota';input.value=batchNotes[block]||'';cnt.textContent=new TextEncoder().encode(input.value).length+'/9';input.setAttribute('aria-label','Nota del bloque '+block);input.oninput=()=>{batchNotes[block]=input.value;cnt.textContent=new TextEncoder().encode(input.value).length+'/9';batchRender()};row.append(name,input,cnt);list.push(row)
  }
  if(!list.length){const p=document.createElement('p');p.className='muted';p.textContent='Selecciona uno o varios bloques de datos.';list.push(p)}
  $('batchNotes').replaceChildren(...list)
 }
}
function batchAddSector(s){if(state.busy||batchPending)return;for(let i=s*4;i<s*4+4;i++)if(labUserBlock(i))batchSelection.add(i);batchRender(true)}
function batchToggleSector(s){if(state.busy||batchPending)return;const blocks=[s*4,s*4+1,s*4+2,s*4+3].filter(labUserBlock),all=blocks.every(b=>batchSelection.has(b));for(const b of blocks){if(all)batchSelection.delete(b);else batchSelection.add(b)}batchRender(true)}
function batchSelectAll(){if(state.busy||batchPending)return;for(let i=1;i<64;i++)if(labUserBlock(i))batchSelection.add(i);batchRender(true)}
function batchClearSelection(){if(state.busy||batchPending)return;batchSelection.clear();batchRender(true)}
function batchDemo(){if(state.busy||batchPending)return;for(const b of batchSelection)batchNotes[b]='LAB-'+String(b).padStart(2,'0');batchNoteKey='!';batchRender(true)}
function batchRecords(){return [...batchSelection].sort((a,b)=>a-b).map(block=>({block,note:batchNotes[block]||''}))}
function batchValidRecord(r){const bytes=new TextEncoder().encode(r.note).length;return bytes>0&&bytes<=9&&r.note.trim().length>0&&!/[\x00-\x1F\x7F-\x9F]/.test(r.note)}
function batchRender(force=false){
 batchSync();const l=state.lab||{},d=l.batch||{},running=l.status==='running'&&!!l.batch,busy=!!state.busy||batchPending,ready=state.status==='ready',confirmed=$('batchConfirm').checked,keyOK=/^[a-f0-9]{12}$/i.test($('batchKey').value.trim()),can=ready&&!busy&&confirmed&&keyOK;
 const rec=batchRecords(),valid=rec.length>0&&rec.every(batchValidRecord);
 $('batchStatus').textContent=({running:'En proceso',source:'Origen leído',success:'Verificado',error:'Revisar'})[l.batch?l.status:'']||'Pendiente';
 $('batchChecked').textContent=(d.checked||0)+' / '+(d.total||0);$('batchVerified').textContent=(d.verified||0)+' / '+(d.total||0);
 $('batchProgress').style.width=(d.total?100*(d.operation==='read'?d.checked:d.verified)/d.total:0)+'%';
 $('batchMessage').textContent=(l.batch&&l.message?l.message:'Conecta el equipo y selecciona los bloques.')+(running?' · Bloque '+d.activeBlock:'');
 $('batchSource').textContent=d.hasSource?(d.source||[]).length+((d.source||[]).length===1?' nota':' notas'):'Sin conjunto';$('batchSourceBlocks').textContent=d.hasSource?'Bloques '+(d.source||[]).map(r=>r.block).join(', ')+' · La copia usa estas posiciones.':'Lee el origen para guardar las notas.';
 const sourceKey=JSON.stringify(d.source||[]);if(batchSourceKey!==sourceKey){batchSourceKey=sourceKey;const rows=(d.source||[]).map(r=>{const box=document.createElement('div'),b=document.createElement('span'),note=document.createElement('strong');b.textContent='B'+String(r.block).padStart(2,'0');note.textContent=r.note;box.append(b,note);return box});$('batchSourcePreview').replaceChildren(...rows)}
 $('batchWrite').disabled=!can||!valid;$('batchRead').disabled=!can||!rec.length;$('batchCopy').disabled=!can||!d.hasSource;$('batchReset').disabled=busy;$('batchCancel').hidden=!running;
 $('batchAll').disabled=busy;$('batchNone').disabled=busy;$('batchDemo').disabled=busy||!rec.length;
 for(let s=0;s<16;s++){const label=$('batchGrid').children[s*5],selected=[s*4,s*4+1,s*4+2,s*4+3].filter(labUserBlock).every(b=>batchSelection.has(b));label.disabled=busy;label.classList.toggle('selected',selected);label.setAttribute('aria-pressed',String(selected))}
 for(let i=0;i<64;i++){let b=$('batchGrid').children[Math.floor(i/4)*5+1+i%4];b.disabled=busy||!labUserBlock(i);b.classList.toggle('verified',!!d.written?.includes(i));b.classList.toggle('active-block',running&&d.activeBlock===i)}
 for(const row of $('batchNotes').children)if(row.children.length>=2)row.children[1].disabled=busy;
}
async function batchRun(operation){
 if(batchPending||state.busy||state.status!=='ready'||!$('batchConfirm').checked)return;
 const key=$('batchKey').value.trim(),keyType=$('batchKeyType').value,records=batchRecords(),d=state.lab?.batch||{};
 if(!/^[a-f0-9]{12}$/i.test(key)||((operation==='read'||operation==='write')&&!records.length)||(operation==='write'&&!records.every(batchValidRecord))||(operation==='copy'&&!d.hasSource))return;
 if(operation!=='read'&&!confirm('Se escribirán '+(operation==='copy'?(d.source||[]).length:records.length)+' bloques de notas Campo en esta tarjeta de laboratorio. Mantén una sola tarjeta sobre la antena. Una interrupción puede dejar una copia parcial. ¿Continuar?'))return;
 batchPending=true;batchRender();
 try{const r=await req('mflabbatch',{operation,records:operation==='copy'?[]:records.map(r=>({block:r.block,note:operation==='write'?r.note:''})),key,keyType,confirmed:true});if(r?.error)toast(r.error);else{$('batchKey').value='';await poll(true)}}finally{batchPending=false;batchRender()}
}
async function batchReset(){if(state.busy||batchPending)return;await labReset();$('batchConfirm').checked=false;$('batchKey').value='';batchSelection.clear();batchNotes={};batchNoteKey='!';batchRender(true)}
$('batchKey').oninput=()=>batchRender();
batchRender(true);
