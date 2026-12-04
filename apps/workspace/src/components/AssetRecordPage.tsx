import {useEffect,useState} from 'react';
import {Button} from './coss/button';
import {Facts,RecordHeader} from './RecordLayout';
import type {Asset} from '../inventory';
import {AssetOperationalForm} from './AssetOperationalForm';
import {FinancialSummary} from './FinancialSummary';
import {FinancialCorrectionForm} from './FinancialCorrectionForm';
import {AssetMaintenanceHistory} from './MaintenanceRecord';
import {AssetPhotos} from './AssetPhotos';
import {AssetRecordHistory,AssetTransferHistory} from './AssetRecordHistory';
import {ActivityTimeline} from './ActivityTimeline';
import {AssetCoordinates} from './AssetCoordinates';
import './asset-record-page.css';
type API=(path:string,options?:RequestInit)=>Promise<any>;
type RecordData=Asset&{can_write:boolean;serial_number:string;custodian:string;brand:string;model:string;description:string;has_photo:boolean};
export function AssetRecordPage({id,editing,api,go,onBack,onMove,admin,getFile,vehicle}:{id:string;editing:boolean;api:API;go:(path:string)=>void;onBack:()=>void;onMove:(asset:Asset)=>void;admin:boolean;getFile:(path:string,signal:AbortSignal)=>Promise<Blob>;vehicle?:React.ReactNode}){
 const[record,setRecord]=useState<RecordData|null>(null),[error,setError]=useState(''),[saved,setSaved]=useState(false),[tab,setTab]=useState('Ringkasan'),[photo,setPhoto]=useState(''),[qr,setQR]=useState(''),[photoRevision,setPhotoRevision]=useState(0);
 useEffect(()=>{const request=new AbortController();setRecord(null);setError('');api('/assets/'+id,{signal:request.signal}).then(setRecord).catch(cause=>{if(!request.signal.aborted)setError(cause.message)});return()=>request.abort()},[id,editing]);
 useEffect(()=>{if(!record)return;let alive=true;import('qrcode').then(({default:code})=>code.toDataURL('WBL-ASSET:'+record.inventory_no,{width:180,margin:2})).then(url=>{if(alive)setQR(url)}).catch(()=>{});return()=>{alive=false}},[record?.inventory_no]);
 useEffect(()=>{if(!record?.has_photo){setPhoto('');return}const controller=new AbortController();let url='';getFile('/assets/'+id+'/photo',controller.signal).then(blob=>{if(!controller.signal.aborted){url=URL.createObjectURL(blob);setPhoto(url)}}).catch(()=>{});return()=>{controller.abort();if(url)URL.revokeObjectURL(url)}},[id,record?.has_photo,photoRevision]);
 if(record&&editing&&!record.can_write)return <article className="asset-record-page"><Button variant="ghost" onClick={()=>go('/assets/'+id)}>Kembali ke detail aset</Button><h2>Aset hanya dapat dilihat</h2><p role="status">Akses hanya lihat. Hubungi administrator untuk izin mengubah aset.</p></article>;
 const tabs=['Ringkasan',...(admin?['Penyusutan']:[]),'Pemeliharaan','Dokumen dan foto','Lokasi dan mutasi','Stock opname',...(admin?['Revaluasi','Riwayat aktivitas']:[])];
 return <article className="asset-record-page"><nav aria-label="Breadcrumb"><Button variant="ghost" onClick={onBack}>Kembali ke daftar aset</Button><span>/ {record?.inventory_no||'Aset'} / {editing?'Ubah data':'Detail'}</span></nav>{error&&<p role="alert" className="error">{error}</p>}{!record?<p role="status">{error?'Aset belum bisa dibuka.':'Memuat aset…'}</p>:<><RecordHeader reference={record.inventory_no} title={editing?'Ubah '+record.name:record.name}/>{saved&&<p role="status">Perubahan aset tersimpan.</p>}{editing?<><AssetOperationalForm admin={admin} record={record as any} api={api} onMove={()=>onMove(record)} onCancel={()=>go('/assets/'+id)} onSaved={values=>{setRecord(previous=>previous?{...previous,...values}:null);setSaved(true)}}/><AssetPhotos canEdit={record.can_write} id={id} api={api} getFile={getFile} onChanged={()=>{setPhotoRevision(value=>value+1);setRecord(previous=>previous?{...previous,has_photo:true}:null)}}/>{admin&&<FinancialCorrectionForm id={id} api={api}/>}</>:<><div className="record-actions">{record.can_write&&<><Button onClick={()=>go('/assets/'+id+'/edit')}>Ubah data</Button><Button variant="outline" onClick={()=>onMove(record)}>Pindahkan aset</Button></>}</div><div role="tablist" aria-label="Informasi aset" className="record-tabs">{tabs.map(name=><button key={name} role="tab" id={'tab-'+name} aria-selected={tab===name} aria-controls="asset-panel" tabIndex={tab===name?0:-1} onClick={()=>setTab(name)} onKeyDown={event=>{if(!['ArrowLeft','ArrowRight','Home','End'].includes(event.key))return;event.preventDefault();const index=tabs.indexOf(name),next=event.key==='Home'?0:event.key==='End'?tabs.length-1:(index+(event.key==='ArrowRight'?1:-1)+tabs.length)%tabs.length;setTab(tabs[next]);document.getElementById('tab-'+tabs[next])?.focus()}}>{name}</button>)}</div><div id="asset-panel" role="tabpanel" aria-labelledby={'tab-'+tab} tabIndex={0}>
 {tab==='Ringkasan'&&<section className="record-overview"><div>{photo?<img className="record-cover" src={photo} width="640" height="360" alt={'Foto utama '+record.name}/>:<p>Belum ada foto utama aset.</p>}<h2>Ringkasan operasional</h2><Facts items={[["Kategori",record.category],["Unit bisnis",record.unit],["Kondisi",record.condition],["Status",record.usage_status],["Merek",record.brand],["Model",record.model],["Nomor seri",record.serial_number],["PIC",record.custodian],["Gedung",record.building],["Area",record.area],["Lokasi terperinci",record.location_detail]]}/>{record.description&&<p>{record.description}</p>}</div>{qr&&<aside><img src={qr} alt={'QR inventaris '+record.inventory_no} width="180" height="180"/><code>{record.inventory_no}</code></aside>}</section>}
 {tab==='Penyusutan'&&admin&&<FinancialSummary id={id} api={api}/>}
 {tab==='Pemeliharaan'&&<AssetMaintenanceHistory id={id} api={api}/>}
 {tab==='Dokumen dan foto'&&<><AssetPhotos canEdit={record.can_write} id={id} api={api} getFile={getFile} onChanged={()=>{setPhotoRevision(value=>value+1);setRecord(previous=>previous?{...previous,has_photo:true}:null)}}/><AssetRecordHistory key="documents" id={id} kind="documents" api={api} download={getFile}/>{record.kind==='vehicle'&&vehicle}</>}
 {tab==='Lokasi dan mutasi'&&<>{record.can_write&&<Button variant="outline" onClick={()=>onMove(record)}>Ajukan perpindahan lokasi</Button>}<AssetCoordinates key={id} id={id} api={api} edit={admin}/><AssetTransferHistory id={id} api={api}/></>}
 {tab==='Stock opname'&&<AssetRecordHistory key="verification" id={id} kind="verification" api={api} download={getFile}/>}
 {tab==='Revaluasi'&&admin&&<AssetRecordHistory key="revaluation" id={id} kind="revaluation" api={api} download={getFile}/>}
 {tab==='Riwayat aktivitas'&&admin&&<ActivityTimeline api={(path,options)=>api(path+'&asset='+id,options)}/>}
 </div></>}</>}</article>
}
