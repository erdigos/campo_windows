'use strict';
const accessToken=location.hash.slice(1);
async function req(path,data){try{let r=await fetch('/api/'+path,{method:data===undefined?'GET':'POST',headers:{'X-Campo-Token':accessToken,'Content-Type':'application/json'},body:data===undefined?undefined:JSON.stringify(data),cache:'no-store'});if(r.status===204)return null;if(!r.ok)return {error:'No se pudo contactar con Campo ('+r.status+')'};return await r.json()}catch(e){return {error:'Servidor local no disponible'}}}
async function asyncReq(path,opts={}){let r=await fetch('/api/'+path,{...opts,headers:{'X-Campo-Token':accessToken,...(opts.headers||{})}});if(!r.ok)throw Error('Error '+r.status);return r}
async function action(path,data={}){let r=await req(path,data);if(r.error)toast(r.error);return r.error||''}
window.Campo={
 state:(since,view)=>req('state?since='+encodeURIComponent(since)+'&view='+encodeURIComponent(view)),files:()=>req('files'),probe:()=>req('probe',{}),resetCard:()=>req('resetcard',{}),
 connect:()=>action('connect',{port:document.getElementById('manualPort').value.trim()||document.getElementById('portSelect').value}),
 disconnect:()=>action('disconnect'),send:async c=>(await req('send',{command:c})).error||'',enter:async ()=>(await req('enter',{})).error||'',clear:()=>action('clear'),
 close:async()=>{if(confirm('¿Cerrar Campo y desconectar el Proxmark3?')){await action('close');document.body.innerHTML='<main style="padding:80px"><h1>Campo cerrado.</h1><p>Puedes cerrar esta ventana.</p></main>';window.close()}},
 importFile:()=>{const f=document.createElement('input');f.type='file';f.onchange=async()=>{if(!f.files.length)return;try{let d=new FormData();d.append('file',f.files[0]);let r=await asyncReq('upload',{method:'POST',body:d});let j=await r.json();if(j.error)throw Error(j.error);toast('Archivo importado');loadFiles()}catch(e){toast(e.message)}};f.click()},
 exportFile:async id=>{try{let r=await asyncReq('download?id='+encodeURIComponent(id));downloadBlob(await r.blob(),id.split('/').pop())}catch(e){toast(e.message)}}
};
function downloadBlob(blob,name){let link=document.createElement('a');let u=URL.createObjectURL(blob);link.href=u;link.download=name;link.click();setTimeout(()=>URL.revokeObjectURL(u),1000)}
async function refreshPorts(){let el=document.getElementById('portSelect');let old=el.value;try{let r=await asyncReq('ports'),p=await r.json();el.replaceChildren();let empty=new Option(p.length?'Selecciona un puerto':'Sin puertos','');el.add(empty);for(let x of p)el.add(new Option(x.label,x.name));if(p.some(x=>x.name===old))el.value=old;else if(p.length===1)el.value=p[0].name}catch(e){el.replaceChildren(new Option('No se pudo enumerar',''))}}
let openedHex=null;
async function openHex(a){try{let r=await asyncReq('download?id='+encodeURIComponent(a.id));let bytes=new Uint8Array(await r.arrayBuffer());openedHex=a.name;document.getElementById('hexTitle').textContent=a.name;let lines=[];for(let i=0;i<bytes.length;i+=16){lines.push(Array.from(bytes.slice(i,i+16),x=>x.toString(16).padStart(2,'0').toUpperCase()).join(' '))}document.getElementById('hexEdit').value=lines.join('\n');document.getElementById('hexPanel').hidden=false;document.getElementById('hexPanel').scrollIntoView({behavior:'smooth'})}catch(e){toast(e.message)}}
function closeHex(){document.getElementById('hexPanel').hidden=true;openedHex=null}
function saveHex(){let raw=document.getElementById('hexEdit').value.replace(/\s/g,'');if(raw.length%2||!/^[a-f0-9]*$/i.test(raw)){toast('Hexadecimal inválido: cada byte debe tener dos dígitos.');return}let b=new Uint8Array(raw.length/2);for(let i=0;i<b.length;i++)b[i]=parseInt(raw.slice(i*2,i*2+2),16);downloadBlob(new Blob([b],{type:'application/octet-stream'}),'editado-'+openedHex)}
window.addEventListener('DOMContentLoaded',()=>{refreshPorts();const p=document.getElementById('portSelect');p.addEventListener('change',()=>{document.getElementById('manualPort').value=''})});
