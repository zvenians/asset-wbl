import {useEffect,useState} from 'react';
import {Button} from './coss/button';
import {Input} from './coss/input';
import {Facts,RecordHeader} from './RecordLayout';
import type {Asset} from '../inventory';
import {rupiah} from '../format';
import {AssetOperationalForm} from './AssetOperationalForm';
import './asset-record-page.css';
type RecordData=Asset&{serial_number:string;custodian:string;brand:string;model:string;description:string};
export function AssetRecordPage({id,editing,api,go,onBack,onMove}:{id:string;editing:boolean;api:(path:string,options?:RequestInit)=>Promise<any>;go:(path:string)=>void;onBack:()=>void;onMove:(asset:Asset)=>void}){
 const[record,setRecord]=useState<RecordData|null>(null),[form,setForm]=useState({name:'',condition:'',usage_status:'',serial_number:'',custodian:''}),[error,setError]=useState(''),[busy,setBusy]=useState(false),[dirty,setDirty]=useState(false),[saved,setSaved]=useState(false);
 useEffect(()=>{const request=new AbortController();setRecord(null);setError('');api('/assets/'+id,{signal:request.signal}).then(value=>{setRecord(value);setForm({name:value.name,condition:value.condition,usage_status:value.usage_status,serial_number:value.serial_number||'',custodian:value.custodian||''});setDirty(false)}).catch(cause=>{if(!request.signal.aborted)setError(cause.message)});return()=>request.abort()},[id,editing]);
 useEffect(()=>{const warn=(event:BeforeUnloadEvent)=>{if(dirty){event.preventDefault();event.returnValue=''}};window.addEventListener('beforeunload',warn);return()=>window.removeEventListener('beforeunload',warn)},[dirty]);
 function field(key:keyof typeof form,value:string){setForm(previous=>({...previous,[key]:value}));setDirty(true);setSaved(false)}
 async function save(event:React.FormEvent){event.preventDefault();if(busy)return;setBusy(true);setError('');try{await api('/assets/'+id,{method:'PUT',body:JSON.stringify(form)});setDirty(false);setSaved(true);setRecord(previous=>previous?{...previous,...form}:null)}catch(cause){setError((cause as Error).message)}finally{setBusy(false)}}
 return <article className="asset-record-page"><nav aria-label="Breadcrumb"><Button variant="ghost" onClick={onBack}>Kembali ke daftar aset</Button><span>/ {record?.inventory_no||'Aset'} / {editing?'Ubah data':'Detail'}</span></nav>{error&&<p role="alert" className="error">{error}</p>}{!record?<p role="status">{error?'Aset belum bisa dibuka.':'Memuat aset…'}</p>:<><RecordHeader reference={record.inventory_no} title={editing?'Ubah '+record.name:record.name}/>{saved&&<p role="status">Perubahan aset tersimpan.</p>}{editing?<AssetOperationalForm record={record as any} api={api} onMove={()=>onMove(record)} onCancel={()=>go('/assets/'+id)} onSaved={values=>{setRecord(previous=>previous?{...previous,...values}:null);setSaved(true)}}/>:<><section><h2>Ringkasan</h2><Facts items={[["Kategori",record.category],["Unit bisnis",record.unit],["Kondisi",record.condition],["Status",record.usage_status],["Nomor seri",record.serial_number],["PIC",record.custodian],["Gedung",record.building],["Area",record.area],["Lokasi terperinci",record.location_detail],...(record.purchase_cost!=null?[["Harga perolehan",rupiah(record.purchase_cost)] as [string,string]]:[])]}/></section><Button onClick={()=>go('/assets/'+id+'/edit')}>Ubah data</Button></>}</>}</article>
}
