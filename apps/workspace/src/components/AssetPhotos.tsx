import {useEffect,useState} from 'react';
import {Button} from './coss/button';
import {EvidenceGallery} from './EvidenceGallery';
import {EvidenceDropzone} from './EvidenceDropzone';
type API=(path:string,options?:RequestInit)=>Promise<any>;
type Photo={id:string;filename:string;caption:string;cover:boolean;archived:boolean};
export function AssetPhotos({id,api,getFile}:{id:string;api:API;getFile:(path:string,signal:AbortSignal)=>Promise<Blob>}){
 const[photos,setPhotos]=useState<Photo[]>([]),[files,setFiles]=useState<File[]>([]),[caption,setCaption]=useState(''),[busy,setBusy]=useState(false),[error,setError]=useState(''),[gallery,setGallery]=useState(false),[version,setVersion]=useState(0),[progress,setProgress]=useState(''),[loading,setLoading]=useState(true);
 const path='/assets/'+id+'/photos';
 async function reload(){setLoading(true);try{setPhotos(await api(path))}catch(cause){setError((cause as Error).message)}finally{setLoading(false)}}
 useEffect(()=>{void reload()},[id]);
 async function upload(){if(busy)return;setBusy(true);setError('');try{for(const [index,file] of files.entries()){setProgress('Mengunggah foto '+(index+1)+' dari '+files.length);const body=new FormData();body.append('file',file);body.append('caption',caption);await api(path,{method:'POST',body});setFiles(current=>current.slice(1))}setVersion(current=>current+1);setCaption('');setProgress('Foto tersimpan.')}catch(cause){setError((cause as Error).message)}finally{await reload();setBusy(false)}}
 async function change(photo:string,action:string){setBusy(true);setError('');try{await api(path+'/'+photo+'/'+action,{method:'POST'});await reload()}catch(cause){setError((cause as Error).message)}finally{setBusy(false)}}
 return <section className="asset-photos"><header><h2>Foto aset</h2><Button variant="outline" disabled={!photos.length} onClick={()=>setGallery(true)}>Buka galeri</Button></header>{error&&<p role="alert" className="error">{error}</p>}{loading?<p role="status">Memuat foto…</p>:photos.length===0?<p>Belum ada foto aset.</p>:<ul>{photos.map(photo=><li key={photo.id}><div><strong>{photo.caption||photo.filename}</strong><small>{photo.cover?'Foto utama':photo.archived?'Diarsipkan':'Foto pendukung'}</small></div>{!photo.archived&&!photo.cover&&<div><Button variant="outline" disabled={busy} onClick={()=>change(photo.id,'cover')}>Jadikan utama</Button><Button variant="ghost" disabled={busy} onClick={()=>change(photo.id,'archive')}>Arsipkan</Button></div>}</li>)}</ul>}<div className="asset-form-grid"><EvidenceDropzone files={files} onFiles={setFiles} disabled={busy}/><label>Keterangan<input value={caption} maxLength={300} onChange={event=>setCaption(event.target.value)}/></label></div><Button variant="outline" loading={busy} disabled={!files.length} onClick={upload}>Unggah {files.length||''} foto</Button>{progress&&<p role="status">{progress}</p>}{gallery&&<EvidenceGallery path={path} read={api} getFile={getFile} onClose={()=>setGallery(false)}/>}</section>
}
