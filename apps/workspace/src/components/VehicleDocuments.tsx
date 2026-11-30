import {useEffect,useRef,useState} from 'react';
import {Button} from './coss/button';

type Version={document:string;version:string;number:number;category:string;filename:string;at:string};
type Api=(path:string,options?:RequestInit)=>Promise<any>;
export function VehicleDocuments({asset,api,download}:{asset:string;api:Api;download:(path:string,signal:AbortSignal)=>Promise<Blob>}) {
 const path='/vehicles/'+asset+'/documents';
 const [versions,setVersions]=useState<Version[]|null>(null),[error,setError]=useState(''),[busy,setBusy]=useState(false);
 const [preview,setPreview]=useState<{url:string;type:string;name:string}|null>(null);
 const [revision,setRevision]=useState(0);
 const upload=useRef<AbortController|null>(null),previewRequest=useRef<AbortController|null>(null);
 useEffect(()=>()=>{
   upload.current?.abort();previewRequest.current?.abort();
 },[]);
 useEffect(()=>()=>{if(preview)URL.revokeObjectURL(preview.url)},[preview]);
 useEffect(()=>{
   const controller=new AbortController();
   api(path,{signal:controller.signal}).then(items=>{if(!controller.signal.aborted)setVersions(items)})
     .catch(cause=>{if(!controller.signal.aborted)setError(cause.message)});
   return()=>controller.abort();
 },[api,path,revision]);
 async function save(file:File,category:string){
   if(upload.current)return;
   const controller=new AbortController();upload.current=controller;setBusy(true);setError('');
   const body=new FormData();body.append('file',file);
   try {await api(path+'/'+category,{method:'POST',body,signal:controller.signal});
     if(!controller.signal.aborted)setRevision(n=>n+1);
   }catch(cause){if(!controller.signal.aborted)setError((cause as Error).message)}
   finally{upload.current=null;if(!controller.signal.aborted)setBusy(false)}
 }
 async function open(item:Version){
   previewRequest.current?.abort();setPreview(null);setError('');
   const controller=new AbortController();previewRequest.current=controller;
   try{const blob=await download('/documents/'+item.document+'/file?version='+item.version,controller.signal);
     if(!controller.signal.aborted)setPreview({url:URL.createObjectURL(blob),type:blob.type,name:item.filename});
   }catch{if(!controller.signal.aborted)setError('Versi dokumen belum dapat dibuka.')}
 }
 return <section className="vehicle-renewals" aria-label="Arsip dokumen kendaraan">
   <h3>Dokumen kendaraan</h3>{error&&<p role="alert">{error}</p>}
   {['stnk','bpkb'].map(category=><div key={category}>
     <label>Unggah {category.toUpperCase()}<input type="file" disabled={busy} accept=".pdf,.jpg,.jpeg,.png" onChange={event=>{
       const file=event.target.files?.[0];event.target.value='';if(file)void save(file,category);
     }}/></label>
     {versions?.filter(version=>version.category===category).map(item=>
       <Button key={item.version} variant="outline" onClick={()=>open(item)}>{category.toUpperCase()} v{item.number} · {item.filename}</Button>)}
   </div>)}
   {busy&&<p role="status">Menyimpan versi dokumen…</p>}
   {preview&&<div><Button variant="outline" onClick={()=>setPreview(null)}>Tutup pratinjau</Button>
     {preview.type==='application/pdf'?<iframe title={preview.name} src={preview.url}/>:<img alt={preview.name} src={preview.url}/>}
     <a href={preview.url} download={preview.name}>Unduh versi ini</a></div>}
 </section>;
}
