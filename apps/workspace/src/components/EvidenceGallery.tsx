import {useEffect, useState} from 'react';
import {Dialog} from '@animate-ui/react/primitives/base-ui/dialog';
import {Button} from './coss/button';

type Photo={id:string;filename:string;caption?:string;purpose?:string|null;archived?:boolean};
type ImageState={id:string;url?:string;failed?:boolean};
type Props={path:string;read:(path:string,options?:RequestInit)=>Promise<Photo[]>;getFile:(path:string,signal:AbortSignal)=>Promise<Blob>;onClose:()=>void;archiveMode?:'active'|'archived'|'all';initialPhoto?:string};
export const photoPurposes: Record<string,string> = {damage:'Bukti kerusakan',inspection:'Bukti pemeriksaan',identification:'Identifikasi aset',condition:'Kondisi sebelum disposal',realization:'Bukti realisasi'};
const pageSize=4;

export function EvidenceGallery({path,read,getFile,onClose,archiveMode='all',initialPhoto}:Props) {
  const [photos,setPhotos]=useState<Photo[]|null>(null);
  const [error,setError]=useState('');
  const [page,setPage]=useState(0);
  const [index,setIndex]=useState<number|null>(null);
  const [thumbnails,setThumbnails]=useState<ImageState[]>([]);
  const [full,setFull]=useState<ImageState|null>(null);
  const [zoom,setZoom]=useState(100);
  const first=page*pageSize;
  const current=index===null?undefined:photos?.[index];
  useEffect(()=>{
    const controller=new AbortController();
    read(path,{signal:controller.signal}).then(data=>{if(controller.signal.aborted)return;const visible=data.filter(photo=>archiveMode==='all'||(archiveMode==='archived'?photo.archived:!photo.archived));setPhotos(visible);if(initialPhoto){const selected=visible.findIndex(photo=>photo.id===initialPhoto);if(selected>=0){setIndex(selected);setPage(Math.floor(selected/pageSize))}}})
      .catch(e=>{if(!controller.signal.aborted)setError(e.message)});
    return ()=>controller.abort();
  },[path,read,archiveMode,initialPhoto]);
  useEffect(()=>{
    const controller=new AbortController();
    const urls:string[]=[];
    setThumbnails([]);
    void Promise.all((photos?.slice(first,first+pageSize)??[]).map(async photo=>{
        try{
          const blob=await getFile(path+'/'+photo.id+'?size=thumbnail',controller.signal);
          if(controller.signal.aborted)return;
          const url=URL.createObjectURL(blob);urls.push(url);
          setThumbnails(list=>[...list,{id:photo.id,url}]);
        }catch{if(controller.signal.aborted)return;setThumbnails(list=>[...list,{id:photo.id,failed:true}])}
    }));
    return ()=>{controller.abort();urls.forEach(URL.revokeObjectURL)};
  },[path,photos,first,getFile]);
  useEffect(()=>{
    setFull(null);
    setZoom(100);
    if(!current)return;
    const controller=new AbortController();
    let url='';
    getFile(path+'/'+current.id,controller.signal).then(blob=>{
      if(controller.signal.aborted)return;
      url=URL.createObjectURL(blob);setFull({id:current.id,url});
    }).catch(()=>{if(!controller.signal.aborted)setFull({id:current.id,failed:true})});
    return ()=>{controller.abort();if(url)URL.revokeObjectURL(url)};
  },[path,current,getFile]);
  function select(next:number){if(!photos || next<0 || next>=photos.length)return;setIndex(next);setPage(Math.floor(next/pageSize))}
  return <Dialog.Root open onOpenChange={open=>{if(!open)onClose()}}><Dialog.Portal>
    <Dialog.Backdrop className="command-backdrop"/><div className="action-dialog-viewport">
    <Dialog.Popup className="action-dialog evidence-gallery" aria-label="Galeri foto bukti" onKeyDown={e=>{
      if(index===null)return;
      if(e.key==='ArrowLeft'){e.preventDefault();select(index-1)}
      if(e.key==='ArrowRight'){e.preventDefault();select(index+1)}
    }}>
      <header><h2>Foto bukti</h2><Button variant="outline" onClick={onClose}>Tutup</Button></header>
      {error && <p role="alert">{error}</p>}
      {!photos && !error && <p role="status">Memuat foto…</p>}
      {photos?.length===0 && <p>Belum ada foto bukti.</p>}
      <div className="evidence-thumbnails">{photos?.slice(first,first+pageSize).map((photo,i)=>{
        const item=thumbnails.find(t=>t.id===photo.id);
        return <button key={photo.id} type="button" aria-pressed={index===first+i} onClick={()=>select(first+i)}>
          {item?.url?<img src={item.url} alt="" loading="lazy"/>:<span>{item?.failed?'Pratinjau tidak tersedia':'Memuat…'}</span>}
          <small>{photo.caption||photo.filename}</small>
        </button>
      })}</div>
      {photos && photos.length>pageSize && <nav aria-label="Halaman foto"><Button variant="outline" disabled={!page} onClick={()=>{setPage(page-1);setIndex(null)}}>Sebelumnya</Button>
        <span>{page+1} / {Math.ceil(photos.length/pageSize)}</span><Button variant="outline" disabled={first+pageSize>=photos.length} onClick={()=>{setPage(page+1);setIndex(null)}}>Berikutnya</Button></nav>}
      {current && (full?.id===current.id && full.url ? <figure><label>Pembesaran foto<input aria-label="Pembesaran foto" type="range" min="100" max="300" step="25" value={zoom} onChange={event=>setZoom(Number(event.target.value))}/><output>{zoom}%</output></label><div className="evidence-zoom-viewport"><img style={{width:zoom+'%',maxWidth:'none',maxHeight:'none'}} src={full.url} alt={current.caption||current.filename}/></div><figcaption>{current.purpose && <span>{photoPurposes[current.purpose]} · </span>}<a href={full.url} download={current.filename}>Unduh foto asli</a></figcaption></figure>:
        <p role="status">{full?.id===current.id && full.failed?'Foto asli tidak tersedia.':'Memuat foto asli…'}</p>)}
    </Dialog.Popup></div>
  </Dialog.Portal></Dialog.Root>;
}
