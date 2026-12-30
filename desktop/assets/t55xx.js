'use strict';
// This panel deliberately separates live, read-only snapshots and offline
// examples. There is no route from its editor to the radio or to restoration.
let t55ActiveMode='live',t55Selected=0,t55Pending=false,t55RenderKey='';
let t55LabSelected=0,t55Words=['00000000','11223344','A5A5A5A5','00000000','01020304','00000000','00000000','00000000'];
const t55Valid=v=>typeof v==='string'&&/^[0-9A-Fa-f]{8}$/.test(v);
function t55Mode(mode){
 t55ActiveMode=mode;
 $('t55Live').hidden=mode!=='live';$('t55Lab').hidden=mode!=='lab';
 $('t55LiveTab').classList.toggle('active',mode==='live');$('t55LabTab').classList.toggle('active',mode==='lab');
 if(mode==='live'){t55Render(true);poll(true)}else t55LabRender();
}
function t55BlockLabel(i){return i===0?'Configuración':i===7?'Reservado / PWD':'Datos'}
function t55Map(container,values,selected,onClick,live){
 const nodes=[];
 for(let i=0;i<8;i++){
  const b=document.createElement('button'),small=document.createElement('small'),v=document.createElement('b'),label=document.createElement('span');
  b.type='button';b.className=[i===selected?'selected':'',values[i]?'read':'',i===7?'reserve':''].filter(Boolean).join(' ');
  b.setAttribute('aria-pressed',String(i===selected));b.setAttribute('aria-label','Bloque '+i+' '+t55BlockLabel(i));
  small.textContent='BLOQUE '+String(i).padStart(2,'0');v.textContent=values[i]||'— — — —';label.textContent=t55BlockLabel(i);
  b.append(small,v,label);b.onclick=()=>onClick(i);nodes.push(b);
 }
 $(container).replaceChildren(...nodes);
}
function t55Bits(container,word,editable=false){
 const bitstr=t55Valid(word)?parseInt(word,16).toString(2).padStart(32,'0'):'—'.repeat(32);
 const nodes=[];
 for(let i=0;i<32;i++){
  const n=document.createElement(editable?'button':'span');n.className=bitstr[i]==='1'?'one':'';n.textContent=bitstr[i];n.title='Bit '+(31-i);
  if(editable){n.type='button';n.disabled=!t55Valid(word);n.setAttribute('aria-label','Bit '+(31-i)+': '+bitstr[i]);n.onclick=()=>{let w=$('t55LabWord').value;if(t55Valid(w)){$('t55LabWord').value=((parseInt(w,16)^(1<<(31-i)))>>>0).toString(16).padStart(8,'0').toUpperCase();t55EditWord()}}}
  nodes.push(n);
 }
 $(container).replaceChildren(...nodes);
}
function t55Render(force=false){
 const d=state.t55||{}, ready=state.status==='ready', busy=!!state.busy||t55Pending;
 const key=JSON.stringify([d,ready,busy,t55Selected,$('t55LabConfirm').checked]);
 if(!force&&key===t55RenderKey)return; t55RenderKey=key;
 const values={};
 if(t55Valid(d.config))values[0]=d.config;
 if(d.status==='finished'&&d.operation==='read'&&t55Valid(d.data))values[d.block]=d.data;
 const word=values[t55Selected];
 $('t55Status').textContent=({running:'Leyendo…',finished:'Lectura puntual',unconfirmed:'No confirmado',error:'Error'})[d.status]||'Sin lecturas';
 $('t55Chip').textContent=d.chip||'—';$('t55Mod').textContent=d.modulation||'—';$('t55Rate').textContent=d.rate||'—';
 $('t55Config').textContent=d.config||'—';$('t55Protection').textContent=d.protection==='Yes'?'Activa':d.protection==='No'?'No indicada':'No confirmada';
 $('t55Max').textContent=d.maxBlock||'—';
 for(const [id,k] of [['t55Downlink','downlink'],['t55Aor','aor'],['t55Inverse','inverse'],['t55Sequence','sequence'],['t55Extended','extended']])$(id).textContent=d[k]||'—';
 $('t55Inventory').disabled=d.status!=='finished'||busy;
 $('t55Message').textContent=d.message||(ready?'Acerca una T55xx a la antena LF y pulsa Detectar.':'Conecta el Proxmark3 para leer etiquetas.');
 $('t55Log').textContent=clean(d.log)||'Sin resultados. Las operaciones de este panel son de solo lectura.';
 $('t55Detect').disabled=!ready||busy;$('t55Clear').disabled=busy;
 $('t55Read').disabled=!ready||busy||t55Selected===7||!$('t55LabConfirm').checked;
 $('t55Read').textContent=t55Selected===7?'Bloque 7 no disponible':'Leer bloque '+String(t55Selected).padStart(2,'0');
 $('t55SelectedTitle').textContent='BLOQUE '+String(t55Selected).padStart(2,'0')+' · '+t55BlockLabel(t55Selected).toUpperCase();
 $('t55Value').textContent=word||'— — — —';$('t55WordState').textContent=word?'Detectado':t55Selected===7?'Reservado':'Sin lectura';
 t55Map('t55LiveMap',values,t55Selected,i=>{t55Selected=i;t55Render(true)},true);
 t55Bits('t55LiveBits',word);
}
async function t55Run(operation){
 if(t55Pending||state.busy||state.status!=='ready')return;
 if(operation==='read'&&(!$('t55LabConfirm').checked||t55Selected===7))return;
 t55Pending=true;
 // Discard the displayed snapshot before requesting the next operation.
 state.t55={status:'running',message:'Solicitando una nueva lectura…'};
 t55Render(true);
 try{
  const result=await req('t55diagnostic',{operation,block:t55Selected});
  if(!result||result.error){toast(result?.error||'No se pudo iniciar el diagnóstico');state.t55={};}
  await poll(true);
 }finally{t55Pending=false;t55Render(true)}
}
async function t55Clear(){
 if(t55Pending||state.busy)return;
 t55Pending=true;
 try{const r=await req('t55reset',{});if(r?.error){toast(r.error);return}state.t55={};$('t55LabConfirm').checked=false;t55Selected=0;await poll(true)}
 finally{t55Pending=false;t55Render(true)}
}
function t55LabDirty(){return $('t55LabWord').value.toUpperCase()!==t55Words[t55LabSelected]}
function t55Discard(){return !t55LabDirty()||confirm('¿Descartar los cambios de la palabra que aún no has aplicado?')}
function t55LabRender(){
 t55Map('t55LabMap',t55Words,t55LabSelected,i=>{if(i===t55LabSelected||!t55Discard())return;t55LabSelected=i;t55LabRender()},false);
 $('t55LabSelected').textContent='BLOQUE '+String(t55LabSelected).padStart(2,'0');
 $('t55LabWord').value=t55Words[t55LabSelected];t55EditWord();
}
function t55EditWord(){
 const input=$('t55LabWord'),word=input.value.trim().toUpperCase(),valid=t55Valid(word);
 input.value=word;input.setAttribute('aria-invalid',String(!valid));$('t55Apply').disabled=!valid||word===t55Words[t55LabSelected];
 $('t55Decimal').textContent=valid?String(parseInt(word,16)):'—';$('t55Bytes').textContent=valid?word.match(/../g).join(' '):'—';
 t55Bits('t55LabBits',valid?word:'',true);
}
function t55ApplyWord(){
 const word=$('t55LabWord').value;
 if(!t55Valid(word)){toast('Escribe exactamente 8 caracteres hexadecimales.');return}
 t55Words[t55LabSelected]=word.toUpperCase();t55LabRender();toast('Palabra actualizada solo en el laboratorio.');
}
function t55Demo(){
 if(!t55Discard())return;
 t55Words=['00000000','11223344','A5A5A5A5','00000000','01020304','00000000','00000000','00000000'];t55LabSelected=0;t55LabRender();
}
async function t55Import(input){
 const f=input.files?.[0];input.value='';if(!f||!t55Discard())return;
 if(f.size>32768){toast('El proyecto JSON no debe superar 32 KB.');return}
 try{
 const project=JSON.parse(await f.text());
 if(project?.format!=='campo-t55xx-lab-v1'||!Array.isArray(project.words)||project.words.length!==8||!project.words.every(t55Valid))throw Error('Proyecto no válido: se requieren 8 palabras hexadecimales de 32 bits.');
 t55Words=project.words.map(x=>x.toUpperCase());t55LabSelected=0;t55LabRender();toast('Proyecto offline abierto.');
 }catch(e){toast(e.message)}
}
function t55Export(){
 if(t55LabDirty()){toast('Aplica primero la palabra editada.');return}
 const project={format:'campo-t55xx-lab-v1',description:'Documento offline; no es un archivo de restauración.',words:t55Words.slice()};
 downloadBlob(new Blob([JSON.stringify(project,null,2)+'\n'],{type:'application/json'}),'campo-t55xx-laboratorio.json');
}
t55LabRender();t55Render(true);
