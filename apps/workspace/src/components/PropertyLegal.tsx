import {useEffect,useState} from 'react';
import {ActionDialog,type ActionConfig} from './ActionDialog';
import {OperationRegister} from './OperationRegister';
import {Facts,RecordHeader} from './RecordLayout';
import {Button} from './coss/button';
import {Input} from './coss/input';
import {localDate} from '../format';
import {LegalAmendments} from './LegalAmendments';
import {useNavigationGuard} from './NavigationGuard';

type Option={id:string;name:string};
type Legal={id:string;asset:string;inventory_no:string;unit:string;location:string|null;owner:string;type:string;stage:string;stage_id:string;reference:string;agency:string;land_area:number|null;building_area:number|null;issued_on:string|null;expires_on:string|null;processing_on:string;deadline:string|null;document_id:string;notes:string;history:{stage:string;actor:string;note:string;at:string}[];versions:{id:string;name:string;number:number}[]};
type Api=(path:string,options?:RequestInit)=>Promise<any>;
export default function PropertyLegal({api,download}:{api:Api;download:(path:string,signal:AbortSignal)=>Promise<Blob>}){
 const guard=useNavigationGuard();
 const [data,setData]=useState<{records:Legal[];stages:Option[];types:Option[]}>({records:[],stages:[],types:[]});
 const [edit,setEdit]=useState(false),[query,setQuery]=useState(''),[matches,setMatches]=useState<{id:string;inventory_no:string;name:string}[]>([]);
 const [form,setForm]=useState<Record<string,string>>({}),[people,setPeople]=useState<Option[]>([]),[id,setID]=useState(''),[action,setAction]=useState<ActionConfig|null>(null);
 const [revision,setRevision]=useState(0),[busy,setBusy]=useState(false),[error,setError]=useState(''),[preview,setPreview]=useState('');
 const refresh=()=>setRevision(r=>r+1);
 const[record,setRecord]=useState<Legal|null>(null);
 useEffect(()=>{if(!id){setRecord(null);return}setRecord(previous=>previous?.id===id?previous:null);const req=new AbortController();api('/registers/legal?id='+id,{signal:req.signal}).then(result=>{if(!req.signal.aborted)setRecord(result.items[0]||null)}).catch(cause=>{if(!req.signal.aborted)setError(cause.message)});return()=>req.abort()},[api,id,revision]);
 useEffect(()=>{const req=new AbortController();Promise.all([api('/legal?options_only=1',{signal:req.signal}),api('/admin/users',{signal:req.signal})]).then(([result,users])=>{if(!req.signal.aborted){setData(result);setPeople(users.filter((u:{active:boolean;role:string})=>u.active&&(u.role==='admin'||u.role==='staff')).map((u:{id:string;name?:string;full_name:string})=>({id:u.id,name:u.full_name||u.name||u.id})))}}).catch(e=>{if(!req.signal.aborted)setError(e.message)});return()=>req.abort()},[api,revision]);
 useEffect(()=>{setMatches([]);if(!edit||query.trim().length<2)return;const req=new AbortController();
  const timer=setTimeout(()=>api('/assets?kind=property&q='+encodeURIComponent(query),{signal:req.signal}).then(result=>{if(!req.signal.aborted)setMatches(result.items)}).catch(e=>{if(!req.signal.aborted)setError(e.message)}),200);
  return()=>{clearTimeout(timer);req.abort()};
 },[api,edit,query]);
 useEffect(()=>()=>{if(preview)URL.revokeObjectURL(preview)},[preview]);
 const [version,setVersion]=useState('');
 useEffect(()=>{setPreview('');if(!version||!record)return;const req=new AbortController();
  download('/documents/'+record.document_id+'/file?version='+version,req.signal).then(blob=>{if(!req.signal.aborted)setPreview(URL.createObjectURL(blob))}).catch(()=>{if(!req.signal.aborted)setError('File belum dapat dibuka.')});return()=>req.abort();
 },[id,version,download,record?.document_id]);
 function field(key:string,value:string){setForm(v=>({...v,[key]:value}))}
 function option(kind:'types'|'stages'){
  setAction({title:kind==='types'?'Jenis legalitas baru':'Tahap pengurusan baru',confirm:'Simpan',fields:[{name:'name',label:'Nama',required:true,maxLength:120}],
  onSubmit:async values=>{await api('/legal/options/'+kind,{method:'POST',body:JSON.stringify(values)});refresh()}});
 }
 return <div><ActionDialog config={action} onClose={()=>setAction(null)}/>{error&&<p className="error" role="alert">{error}</p>}
 <div className="row-actions"><Button onClick={()=>guard.run(()=>{setEdit(!edit);setForm({});setQuery('')})}>{edit?'Tutup formulir':'Tambah berkas'}</Button><Button variant="outline" onClick={()=>option('types')}>Tambah jenis</Button><Button variant="outline" onClick={()=>option('stages')}>Tambah tahap</Button></div>
 {edit&&<form className="verification-form" onSubmit={async e=>{e.preventDefault();if(busy)return;setBusy(true);setError('');try{const v=await api('/legal',{method:'POST',body:JSON.stringify(form)});setID(v.id);setVersion('');setEdit(false);refresh()}catch(c){setError((c as Error).message)}finally{setBusy(false)}}}>
 <h2>Berkas pengurusan</h2><label>Cari properti<Input nativeInput value={query} onChange={e=>{setQuery(e.target.value);field('asset','')}}/></label>
 <label>Properti<select aria-label="Properti" required value={form.asset??''} onChange={e=>field('asset',e.target.value)}><option value="">Pilih hasil pencarian</option>{matches.map(a=><option key={a.id} value={a.id}>{a.inventory_no} · {a.name}</option>)}</select></label>
 {([{k:'type',label:'Jenis legalitas',options:data.types},{k:'stage',label:'Tahap awal',options:data.stages},{k:'responsible',label:'Penanggung jawab',options:people}]).map(({k,label,options})=><label key={k}>{label}<select aria-label={label} required value={form[k]??''} onChange={e=>field(k,e.target.value)}><option value="">Pilih</option>{options.map(o=><option key={o.id} value={o.id}>{o.name}</option>)}</select></label>)}
 {([['reference','Nomor dokumen','text'],['agency','Instansi terkait','text'],['land','Luas tanah (m²)','number'],['building','Luas bangunan (m²)','number'],['issued','Tanggal terbit','date'],['expires','Masa berlaku','date'],['processing','Tanggal pengurusan','date'],['deadline','Batas pengurusan','date'],['notes','Catatan','text']] as const).map(([k,label,type])=><label key={k}>{label}<Input nativeInput type={type} step={type==='number'?'0.01':undefined} min={type==='number'?'0':undefined} required={k==='processing'} value={form[k]??''} onChange={e=>field(k,e.target.value)}/></label>)}
 <Button disabled={busy} type="submit">Simpan berkas</Button></form>}
 <OperationRegister remote={{api,path:'/registers/legal',download,refresh:revision}} title="Pengurusan properti" items={data.records} searchText={r=>[r.asset,r.inventory_no,r.reference,r.type,r.stage].join(' ')} loading={busy} columns={[
 {name:'Properti',render:r=><button onClick={()=>guard.run(()=>{setID(r.id);setVersion('')})}>{r.asset} · {r.inventory_no}</button>},{name:'Jenis',render:r=>r.type},{name:'Tahap',render:r=>r.stage},{name:'Penanggung jawab',render:r=>r.owner},{name:'Batas pengurusan',render:r=>localDate(r.deadline)}]}/>
 {record&&<section className="verification-detail"><RecordHeader reference={record.inventory_no} title={record.asset} status={record.stage}/>
 <Facts items={[[ 'Jenis legalitas',record.type],['Nomor dokumen',record.reference||null],['Unit bisnis',record.unit],['Lokasi',record.location],['Instansi',record.agency||null],['Penanggung jawab',record.owner],['Luas tanah',record.land_area==null?null:record.land_area.toLocaleString('id-ID')+' m²'],['Luas bangunan',record.building_area==null?null:record.building_area.toLocaleString('id-ID')+' m²'],['Tanggal terbit',localDate(record.issued_on)],['Masa berlaku',localDate(record.expires_on)],['Pengurusan dimulai',localDate(record.processing_on)],['Batas pengurusan',localDate(record.deadline)]]}/>
 <LegalAmendments key={record.id} id={record.id} context={record.type+' · '+record.inventory_no+' · '+record.asset} api={api} people={people} refresh={revision} onSaved={refresh}/>
 <div className="workflow-summary"><section><h3>Dokumen pendukung</h3><label>Unggah versi dokumen<input disabled={busy} type="file" accept=".pdf,.png,.jpg,.jpeg" onChange={async e=>{const file=e.target.files?.[0];e.target.value='';if(!file)return;setBusy(true);setError('');try{const body=new FormData();body.append('file',file);await api('/documents/'+record.document_id+'/versions',{method:'POST',body});refresh()}catch(c){setError((c as Error).message)}finally{setBusy(false)}}}/></label>
 {!record.versions.length&&<p>Belum ada dokumen. Unggah dokumen asli untuk memulai riwayat versi.</p>}
 {record.versions.length>0&&<><h4>Dokumen terkini</h4>{record.versions.filter(v=>v.number===Math.max(...record.versions.map(item=>item.number))).map(v=><Button key={v.id} variant="outline" onClick={()=>setVersion(v.id)}>Versi {v.number} · {v.name}</Button>)}<details><summary>Dokumen asli dan riwayat versi</summary>{[...record.versions].sort((a,b)=>a.number-b.number).map((v,index)=><Button key={v.id} variant="outline" onClick={()=>setVersion(v.id)}>{index===0?'Dokumen asli · ':''}Versi {v.number} · {v.name}</Button>)}</details></>}{preview&&<><iframe title="Pratinjau legalitas" src={preview}/><Button onClick={()=>setVersion('')}>Tutup pratinjau</Button></>}</section>
 <section className="decision-history"><h3>Riwayat pengurusan</h3><ol>{record.history.map((e,i)=><li key={i}><span aria-hidden="true">•</span><div><strong>{e.stage}</strong><p>{e.note}</p><small>{e.actor} · {localDate(e.at,true)}</small></div></li>)}</ol>
 <Button onClick={()=>setAction({title:'Perbarui tahap',confirm:'Catat perubahan',fields:[{name:'stage',label:'Tahap berikutnya',kind:'select',required:true,options:data.stages.filter(s=>s.id!==record.stage_id).map(s=>({label:s.name,value:s.id}))},{name:'note',label:'Catatan pengurusan',required:true,kind:'textarea'}],onSubmit:async values=>{await api('/legal/'+id+'/stage',{method:'POST',body:JSON.stringify({...values,previous:record.stage_id})});refresh()}})}>Perbarui tahap</Button></section></div></section>}</div>;
}
