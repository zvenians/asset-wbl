import {useEffect, useRef, useState} from 'react';
import {Button} from './coss/button';
import {Progress,ProgressTrack,ProgressIndicator} from './coss/progress';
import {Input} from './coss/input';

type API = (path: string, options?: RequestInit) => Promise<any>;
type Entry = {category:string;file: File; caption: string; state: 'pending'|'uploading'|'done'|'failed'; error?: string; documentID?:string};
const stateLabel = {pending:'Menunggu',uploading:'Mengunggah',done:'Tersimpan',failed:'Gagal'};

export function EvidenceUpload({api,assetID,requestID,categories,defaultCategory,remaining,onSaved,realization=false}: {
  realization?:boolean;api:API;assetID:string;requestID?:string;categories:Record<string,string>;defaultCategory:string;remaining:number;
  onSaved:(id:string,signal:AbortSignal)=>Promise<void>;
}) {
  const [entries,setEntries]=useState<Entry[]>([]);
  const choices=requestID?{damage:'Bukti kerusakan',inspection:'Bukti pemeriksaan',identification:'Identifikasi aset',condition:'Kondisi sebelum disposal',...(realization?{realization:'Bukti realisasi'}:{})}:categories;
  const [running,setRunning]=useState(false);
  const [refreshError,setRefreshError]=useState('');
  const operation=useRef<AbortController|null>(null);
  useEffect(()=>()=>operation.current?.abort(),[]);
  function select(files:FileList|null) {
    if (!files || running) return;
    const unique=new Map(Array.from(files,file=>[file.name+'|'+file.size+'|'+file.lastModified,file]));
    setEntries([...unique.values()].map(file=>({file,category:requestID?'':defaultCategory,caption:requestID?'':file.name,state:'pending'})));
    setRefreshError('');
  }
  function change(index:number,patch:Partial<Entry>) {
    setEntries(current=>current.map((e,i)=>i===index?{...e,...patch}:e));
  }
  async function upload() {
    if(operation.current) return;
    const controller=new AbortController();
    operation.current=controller;
    setRunning(true);setRefreshError('');
    try {
      for(const [index,entry] of entries.entries()){
        if(controller.signal.aborted || entry.state==='done')continue;
        change(index,{state:'uploading',error:''});
        const body=new FormData();
        body.append('file',entry.file);
        if(requestID){body.append('caption',entry.caption);body.append('purpose',entry.category)}
        else body.append('metadata',JSON.stringify({asset_id:assetID,title:entry.caption.trim(),category:entry.category,sensitivity:'internal'}));
        let id:string;
        try {
          const result=await api(requestID?'/disposals/'+requestID+'/photos':'/documents',{method:'POST',body,signal:controller.signal});
          if(controller.signal.aborted)return;
          id=result.id;
          change(index,{state:'done',documentID:id});
        } catch(cause) {
          if(controller.signal.aborted)return;
          change(index,{state:'failed',error:(cause as Error).message});
          continue;
        }
        try {await onSaved(id,controller.signal)}
        catch {if(!controller.signal.aborted)setRefreshError('File tersimpan. Buka kembali pengajuan untuk memuat bukti.')}
      }
    } finally {
      if(!controller.signal.aborted)setRunning(false);
      operation.current=null;
    }
  }
  const done=entries.filter(e=>e.state==='done').length;
  const failed=entries.filter(e=>e.state==='failed').length;
  const overLimit=entries.length-done>remaining;
  return <div className="disposal-upload" onDragOver={e=>e.preventDefault()} onDrop={e=>{e.preventDefault();select(e.dataTransfer.files)}}>
    <h4>{requestID?'Tambah foto bukti':'Unggah dokumen pendukung'}</h4>
    <label>{requestID?'Pilih foto JPEG atau PNG':'Pilih PDF, JPEG, atau PNG'}<input multiple type="file" disabled={running} accept={requestID?'image/jpeg,image/png':'.pdf,.jpg,.jpeg,.png'} onChange={e=>{select(e.target.files);e.target.value=''}}/></label>
    {requestID && <label>Ambil foto<input type="file" accept="image/*" capture="environment" disabled={running} onChange={e=>{select(e.target.files);e.target.value=''}}/></label>}
    {entries.map((entry,index)=><div key={index}><label>{requestID?'Tujuan foto':'Kategori dokumen'} · {entry.file.name}<select required value={entry.category} disabled={running||entry.state==='done'} onChange={e=>change(index,{category:e.target.value})}><option value="">Pilih kategori</option>{Object.entries(choices).map(([key,label])=><option key={key} value={key}>{label}</option>)}</select></label><label>{requestID?'Keterangan':'Judul'} · {entry.file.name}<Input nativeInput maxLength={requestID?300:180} value={entry.caption} disabled={running||entry.state==='done'} onChange={e=>change(index,{caption:e.target.value})}/></label><small>{stateLabel[entry.state]}{entry.error?' · '+entry.error:''}</small></div>)}
    {entries.length>0 && <><Progress value={done} max={entries.length} aria-label="File tersimpan"><ProgressTrack><ProgressIndicator/></ProgressTrack></Progress><p role="status">{done} dari {entries.length} tersimpan · {failed} gagal · {entries.length-done-failed} tersisa</p>
      {overLimit && <p role="alert">Jumlah file melebihi sisa kapasitas pengajuan.</p>}
      <Button type="button" variant="outline" disabled={running||overLimit||entries.some(e=>!e.category)||done===entries.length||(!requestID&&entries.some(e=>!e.caption.trim()))} loading={running} onClick={upload}>{failed?'Coba lagi file gagal':'Unggah file'}</Button></>}
    {refreshError && <p role="alert">{refreshError}</p>}
  </div>;
}
