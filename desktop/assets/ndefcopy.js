'use strict';
let ndefRenderKey='',ndefPending=false;
function ndefRender(force=false){
 const n=state.ndef||{},ready=state.status==='ready',busy=!!state.busy||ndefPending,source=!!n.hasSource,destCheck=$('ndefDestConfirm').checked,sourceCheck=$('ndefSourceConfirm').checked;
 const key=JSON.stringify([n,ready,busy,destCheck,sourceCheck]);if(!force&&key===ndefRenderKey)return;ndefRenderKey=key;
 $('ndefSourceStatus').textContent=source?'Leído':n.phase?.startsWith('source')?'Leyendo…':'Pendiente';
 $('ndefDestStatus').textContent=n.status==='success'?'Verificado':n.status==='error'?'Revisar':n.phase&&!n.phase.startsWith('source')?'En proceso':'Pendiente';
 $('ndefRead').disabled=!ready||busy||!sourceCheck;
 $('ndefCopy').disabled=!ready||busy||!source||!destCheck||n.status==='success';
 $('ndefReset').disabled=busy;
 $('ndefKind').textContent=source?(n.record?.kind==='url'?'Enlace HTTP(S)':'Texto UTF-8'):'Sin registro';
 $('ndefValue').textContent=source?n.record.value:'El texto o enlace aparecerá aquí.';
 $('ndefSize').textContent=source?new TextEncoder().encode(n.record.value).length+' bytes de contenido':'';
 $('ndefMessage').textContent=n.message||(!ready?'Conecta el Proxmark3 antes de empezar.':'Lee primero el origen. No se modifica la etiqueta original.');
 $('ndefCapacity').textContent=n.capacity?'Capacidad NDEF anunciada: '+n.capacity+' bytes.':'';
 $('ndefStep1').className=source?'complete':'active';
 $('ndefStep2').className=n.status==='success'?'complete':source&&!n.phase?.startsWith('verify')?'active':'';
 $('ndefStep3').className=n.status==='success'?'complete':n.phase?.startsWith('verify')?'active':'';
}
async function ndefRun(operation){
 if(ndefPending||state.busy||state.status!=='ready')return;
 if(operation==='source'&&!$('ndefSourceConfirm').checked)return;
 if(operation==='copy'&&(!$('ndefDestConfirm').checked||!state.ndef?.hasSource||state.ndef?.status==='success'))return;
 if(operation==='copy'&&!confirm('¿Confirmas que has retirado el origen y colocado una etiqueta NFC de datos propia y vacía? No la muevas durante la escritura y la verificación.'))return;
 ndefPending=true;
 if(operation==='source'){$('ndefDestConfirm').checked=false;state.ndef={status:'running',message:'Solicitando lectura de origen…'}}
 else state.ndef={...state.ndef,status:'running',message:'Solicitando la copia…'};
 ndefRender(true);
 try{const r=await req('ndefcopy',{operation,confirmed:true});if(r?.error)toast(r.error);await poll(true)}
 finally{ndefPending=false;ndefRender(true)}
}
async function ndefReset(){
 if(ndefPending||state.busy)return;ndefPending=true;
 try{const r=await req('ndefreset',{});if(r?.error){toast(r.error);return}state.ndef={};$('ndefSourceConfirm').checked=false;$('ndefDestConfirm').checked=false;await poll(true)}
 finally{ndefPending=false;ndefRender(true)}
}
ndefRender(true);
