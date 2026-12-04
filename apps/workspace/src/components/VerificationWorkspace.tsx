import {VerificationTeam} from './VerificationTeam';
import {AssetCoordinateReference} from './AssetCoordinates';
import {StocktakeReconciliation} from './StocktakeReconciliation';
import {ObservationHistory} from './ObservationHistory';
import {useNavigationGuard,useUnsavedForm} from './NavigationGuard';
import './verification-team.css';
import {InventoryScanner} from './InventoryScanner';
import {ReportDownloads} from './ReportDownloads';
import {useEffect,useState,type FormEvent} from 'react';
import {Button} from './coss/button';
import {Input} from './coss/input';
import {Facts,RecordHeader} from './RecordLayout';
import {OperationRegister} from './OperationRegister';
import {localDate} from '../format';

type Api=(path:string,options?:RequestInit)=>Promise<any>;
type Option={id:string;name:string};
type Session={id:string;can_record:boolean;can_review:boolean;name:string;unit:string;assigned_name:string;assignee:string;due_on:string;status:string;expected:number;verified:number;missing:number;location_discrepancies:number;condition_discrepancies:number};
type Item={asset_id:string|null;revision:number;photo_count:number;id:string;inventory_no:string;name:string;expected_location:string|null;expected_condition:string|null;result:string|null;actual_location:string|null;actual_condition:string|null;custodian:string|null;notes:string|null};
const states:Record<string,string>={open:'Dalam pemeriksaan',review:'Menunggu tinjauan',closed:'Selesai'};
const results:Record<string,string>={match:'Sesuai',missing:'Tidak ditemukan',location:'Lokasi berbeda',condition:'Kondisi berbeda',correction:'Data perlu diperbaiki',unregistered:'Aset belum terdaftar'};
const blank={inventory:'',result:'match',name:'',location:'',condition:'',custodian:'',notes:''};
export default function VerificationWorkspace({api,role,viewer,units,onPhotos}:{onPhotos:(path:string)=>void;api:Api;role:string;viewer:string;units:Option[]}){
 const [uploadItem,setUploadItem]=useState<Item|null>(null);
 const [sessions,setSessions]=useState<Session[]>([]),[selected,setSelected]=useState(''),[items,setItems]=useState<Item[]>([]);
 const [staff,setStaff]=useState<Option[]>([]),[locations,setLocations]=useState<(Option&{unit_id:string})[]>([]);
 const [form,setForm]=useState({name:'',unit:'',location:'',assignee:'',start:'',due:''}),[observation,setObservation]=useState(blank),[note,setNote]=useState('');
 const [busy,setBusy]=useState(false),[error,setError]=useState(''),[revision,setRevision]=useState(0),[newSession,setNewSession]=useState(false);
 const session=sessions.find(s=>s.id===selected);
 const guard=useNavigationGuard();
 const[observationDirty,setObservationDirty]=useState(false),[expectedRevision,setExpectedRevision]=useState<number|undefined>(),[historyID,setHistoryID]=useState(''),[locationProgress,setLocationProgress]=useState<{location:string;total:number;verified:number}[]>([]);
 const historyAsset = items.find(item => item.id === historyID)?.asset_id;
 useUnsavedForm(observationDirty,busy,'hasil stock opname',()=>{setObservation(blank);setObservationDirty(false);setExpectedRevision(undefined)});
 useEffect(()=>{const request=new AbortController();api('/verification/sessions',{signal:request.signal}).then(v=>{if(!request.signal.aborted)setSessions(v)}).catch(e=>{if(!request.signal.aborted)setError(e.message)});return()=>request.abort()},[api,revision]);
 useEffect(()=>{if(role!=='admin')return;const request=new AbortController();Promise.all([api('/admin/users',{signal:request.signal}),api('/locations/tree',{signal:request.signal})]).then(([u,l])=>{
  if(!request.signal.aborted){setStaff(u.filter((x:{active:boolean;role:string})=>x.active&&['staff','admin'].includes(x.role)));setLocations(l)}
 }).catch(e=>{if(!request.signal.aborted)setError(e.message)});return()=>request.abort()},[api,role]);
 useEffect(()=>{setItems([]);if(!selected)return;const request=new AbortController();
  api('/verification/sessions/'+selected,{signal:request.signal}).then(v=>{if(!request.signal.aborted){setItems(v.items);setLocationProgress(v.progress_by_location||[])}}).catch(e=>{if(!request.signal.aborted)setError(e.message)});return()=>request.abort()},[api,selected,revision]);
 function choose(id:string){setObservationDirty(false);setExpectedRevision(undefined);setHistoryID('');setLocationProgress([]);setUploadItem(null);setSelected(id);setObservation(blank);setNote('');setError('')}
 async function save(path:string,data:unknown,method='POST'){
  if(busy)return;setBusy(true);setError('');
  try{const response=await api('/verification/sessions'+path,{method,body:JSON.stringify(data)});setRevision(r=>r+1);
    if(path===''){choose(response.id);setNewSession(false)}else{setObservation(blank);setObservationDirty(false);setExpectedRevision(undefined);setNote('')}
  }catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 const change=(key:keyof typeof observation,value:string)=>{setObservationDirty(true);if(key==='inventory')setExpectedRevision(items.find(item=>item.inventory_no===value.replace(/^WBL-ASSET:/,'').trim())?.revision);setObservation(old=>({...old,[key]:value}))};
 function selectObservation(item:Item){guard.run(()=>{setObservation({inventory:item.inventory_no,name:item.name,result:item.result??'match',location:item.actual_location??'',condition:item.actual_condition??'',custodian:item.custodian??'',notes:item.notes??''});setExpectedRevision(item.revision);setObservationDirty(false)})}
 function submit(e:FormEvent){e.preventDefault();void save('/'+selected+'/observation',{...observation,expected_revision:expectedRevision},'PUT')}
 return <div className="verification-workspace">{error&&<p role="alert" className="error">{error}</p>}
 {role==='admin'&&<Button variant="outline" onClick={()=>setNewSession(!newSession)}>{newSession?'Tutup formulir':'Buat sesi'}</Button>}
 {newSession&&<form className="verification-form" onSubmit={e=>{e.preventDefault();void save('',form)}}><h2>Sesi baru</h2>
 <label>Nama sesi<Input nativeInput required maxLength={160} value={form.name} onChange={e=>setForm({...form,name:e.target.value})}/></label>
 <label>Unit bisnis<select aria-label="Unit bisnis" required value={form.unit} onChange={e=>setForm({...form,unit:e.target.value,location:''})}><option value="">Pilih unit</option>{units.map(u=><option key={u.id} value={u.id}>{u.name}</option>)}</select></label>
 <label>Lokasi dan turunannya<select aria-label="Lokasi dan turunannya" value={form.location} onChange={e=>setForm({...form,location:e.target.value})}><option value="">Seluruh unit</option>{locations.filter(l=>l.unit_id===form.unit).map(l=><option key={l.id} value={l.id}>{l.name}</option>)}</select></label>
 <label>Petugas<select aria-label="Petugas" required value={form.assignee} onChange={e=>setForm({...form,assignee:e.target.value})}><option value="">Pilih petugas</option>{staff.map(u=><option key={u.id} value={u.id}>{u.name}</option>)}</select></label>
 {(['start','due'] as const).map(k=><label key={k}>{k==='start'?'Tanggal mulai':'Target selesai'}<Input nativeInput required type="date" min={k==='due'?form.start:undefined} value={form[k]} onChange={e=>setForm({...form,[k]:e.target.value})}/></label>)}
 <Button disabled={busy} type="submit">Mulai pemeriksaan</Button></form>}
 <OperationRegister title="Sesi pemeriksaan" items={sessions} loading={busy} searchText={s=>s.name+' '+s.unit+' '+s.assigned_name} columns={[
 {name:'Sesi',render:s=><button onClick={()=>guard.run(()=>choose(s.id))}>{s.name}</button>},{name:'Unit',render:s=>s.unit},{name:'Petugas',render:s=>s.assigned_name},{name:'Progres',render:s=>s.verified+' / '+s.expected},{name:'Tahap',render:s=>states[s.status]}]}/>
 {session&&<section className="verification-detail"><RecordHeader reference={session.unit} title={session.name} status={states[session.status]}/>
 <VerificationTeam key={selected} id={selected} admin={role==='admin'} open={session.status==='open'} people={staff} api={api} onSaved={()=>setRevision(value=>value+1)}/><section className="verification-location-progress"><h3>Progres per lokasi</h3>{locationProgress.map(location=><div key={location.location}><span>{location.location}</span><progress aria-label={'Progres '+location.location} max={location.total||1} value={location.verified}/><span>{location.verified} / {location.total}</span></div>)}</section><ReportDownloads kind="verification" filters={{session:selected}}/><Facts items={[[ 'Petugas',session.assigned_name],['Target selesai',localDate(session.due_on)],['Belum diperiksa',session.expected-session.verified],['Tidak ditemukan',session.missing],['Lokasi berbeda',session.location_discrepancies],['Kondisi berbeda',session.condition_discrepancies]]}/>
 <OperationRegister title="Aset dalam sesi" items={items} loading={busy} searchText={i=>i.inventory_no+' '+i.name+' '+(i.expected_location??'')} columns={[
 {name:'Inventaris',render:i=><button className="mono" onClick={()=>selectObservation(i)}>{i.inventory_no}</button>},{name:'Aset',render:i=>i.name},{name:'Lokasi awal',render:i=>i.expected_location??'Belum tercatat'},{name:'Kondisi awal',render:i=>i.expected_condition},{name:'Pemeriksaan',render:i=>i.result?results[i.result]:'Belum diperiksa'},
 {name:'Foto lapangan',render:i=><div className="row-actions"><button onClick={()=>setHistoryID(i.id)}>Riwayat hasil</button>{i.photo_count>0&&<button onClick={()=>onPhotos('/verification/items/'+i.id+'/photos')}>Lihat {i.photo_count} foto</button>}{session.status==='open'&&session.can_record&&<button onClick={()=>setUploadItem(i)}>Tambah foto</button>}</div>}]}/>
 {historyID&&<ObservationHistory key={historyID} id={historyID} api={api} revision={revision}/>}
 {historyAsset&&<AssetCoordinateReference key={historyID} id={historyAsset} api={api}/>}
 {uploadItem&&session.status==='open'&&session.can_record&&<form key={uploadItem.id} className="verification-form" onSubmit={async e=>{
  e.preventDefault();if(busy)return;const form=e.currentTarget;setBusy(true);setError('');
  try{await api('/verification/items/'+uploadItem.id+'/photos',{method:'POST',body:new FormData(form)});setUploadItem(null);setRevision(n=>n+1)}catch(error){setError((error as Error).message)}finally{setBusy(false)}
 }}><h2>Foto lapangan · {uploadItem.inventory_no}</h2><label>Foto pemeriksaan<input type="file" name="file" required accept="image/jpeg,image/png"/></label><Button type="submit" disabled={busy}>Simpan foto</Button><Button type="button" variant="outline" disabled={busy} onClick={()=>setUploadItem(null)}>Tutup</Button></form>}
 {session.status==='open'&&session.can_record&&<><form className="verification-form" onSubmit={submit}><h2>Catat pemeriksaan</h2>
 <label>Nomor inventaris atau isi QR<Input nativeInput required value={observation.inventory} onChange={e=>change('inventory',e.target.value)}/></label>
 <InventoryScanner key={selected} onScan={number=>change('inventory',number)}/>
 <label>Hasil<select aria-label="Hasil" value={observation.result} onChange={e=>change('result',e.target.value)}>{Object.entries(results).map(([k,v])=><option key={k} value={k}>{v}</option>)}</select></label>
 {observation.result==='unregistered'&&<label>Nama aset temuan<Input nativeInput required value={observation.name} onChange={e=>change('name',e.target.value)}/></label>}
 {([['location','Lokasi aktual'],['condition','Kondisi aktual'],['custodian','Penanggung jawab'],['notes','Catatan']] as const).map(([k,title])=><label key={k}>{title}<Input nativeInput required={k==='notes'&&observation.result!=='match'} value={observation[k]} onChange={e=>change(k,e.target.value)}/></label>)}
 <Button type="submit" disabled={busy}>Simpan hasil</Button></form>
 <Button variant="outline" disabled={busy||session.expected!==session.verified} onClick={()=>save('/'+selected+'/transition',{action:'submit'})}>Ajukan tinjauan</Button></>}
 {session.status==='review'&&role==='admin'&&session.can_review&&<div className="verification-form"><label>Catatan tinjauan<Input nativeInput value={note} onChange={e=>setNote(e.target.value)}/></label>
 <Button disabled={!note.trim()||busy} onClick={()=>save('/'+selected+'/transition',{action:'return',note})}>Kembalikan ke petugas</Button>
 <Button disabled={!note.trim()||busy} onClick={()=>save('/'+selected+'/transition',{action:'close',note})}>Tutup sesi</Button></div>}
 {session.status==='closed'&&<StocktakeReconciliation key={selected} id={selected} items={items} api={api} onPhotos={onPhotos} onChanged={()=>setRevision(value=>value+1)}/>}
 </section>}</div>;
}
