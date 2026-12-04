import {NavigationGuardProvider,useNavigationGuard} from './components/NavigationGuard';
import wblLogo from '../../../packages/design-tokens/images/wbl-logo.png';
import {LocationBrowser} from './components/LocationBrowser';
import {Popover,PopoverTrigger,PopoverPopup} from './components/coss/popover';
import {Avatar,AvatarFallback} from './components/coss/avatar';
import {OperationRegister} from './components/OperationRegister';
import {localDate,rupiah} from './format';
import {EvidenceGallery} from './components/EvidenceGallery';
import {AssetActivity,initialDashboardFilters} from './components/AssetActivity';
import {WorkspaceLogin} from './components/WorkspaceLogin';
import React,{useEffect,useRef,useState} from 'react';
import {DocumentBrowser} from './components/DocumentBrowser';
import {Input} from './components/coss/input';
import {Button} from './components/coss/button';
import {AssetRecordPage} from './components/AssetRecordPage';
import {AssetCoordinateReference} from './components/AssetCoordinates';
import {AssetPhotos} from './components/AssetPhotos';
import {FinancialSummary} from './components/FinancialSummary';
import {WorkerMonitor} from './components/WorkerMonitor';
import {UserRegister} from './components/UserRegister';
import {emptyInventoryFilters,type InventoryFilters} from './components/InventoryFilterBar';
import {ActivityTimeline} from './components/ActivityTimeline';

import{createRoot}from'react-dom/client';
import{KeyRound,Landmark,ClipboardCheck,LayoutDashboard,Package,Building2,CarFront,ChartNoAxesCombined,Wrench,Files,Search,Plus,LogOut,Bell,PanelLeftClose,PanelLeftOpen,Command,ChevronRight,Menu,ScanLine,MapPinned,ArrowLeftRight,X,Fingerprint,UsersRound,Archive}from'lucide-react';
import '@wbl/design-tokens/style.css';
import './style.css';
const AssetRegistration=React.lazy(()=>import('./accounting').then(module=>({default:module.AssetRegistration})));
const LocationRegistration=React.lazy(()=>import('./components/LocationMetadataForm'));
const AccessScopeEditor=React.lazy(()=>import('./components/AccessScopeEditor'));
const MovementPanel=React.lazy(()=>import('./accounting').then(module=>({default:module.MovementPanel})));
const RevaluationPanel=React.lazy(()=>import('./accounting').then(module=>({default:module.RevaluationPanel})));
const AssetDetail=React.lazy(()=>import('./inventory').then(module=>({default:module.AssetDetail})));
const Inventory=React.lazy(()=>import('./inventory').then(module=>({default:module.Inventory})));
import type {Asset} from './inventory';
const DisposalPanel=React.lazy(()=>import('./disposal').then(module=>({default:module.DisposalPanel})));
import {ActionDialog} from './components/ActionDialog';
import type {ActionConfig} from './components/ActionDialog';
import {AnimateIcon} from '@animate-ui/react/icons';
import {Dialog} from '@animate-ui/react/primitives/base-ui/dialog';

const VehicleDocuments=React.lazy(()=>import('./components/VehicleDocuments').then(module=>({default:module.VehicleDocuments})));
const Responsibilities=React.lazy(()=>import('./components/Responsibilities'));
const PropertyLegal=React.lazy(()=>import('./components/PropertyLegal'));
const VerificationWorkspace=React.lazy(()=>import('./components/VerificationWorkspace'));
const AssetMap=React.lazy(()=>import('./components/AssetMap'));
const ReportingCenter=React.lazy(()=>import('./components/ReportingCenter'));
const MaintenanceWorkspace=React.lazy(()=>import('./components/MaintenanceWorkspace'));
type Master={id:string;name:string;kind:string};
type Report={id:string;incident_type:string;has_photo:boolean;asset_id:string|null;description:string;location:string;urgency:string;status:string;created_at:string};
type Order={id:string;asset:string;status:string;created_at:string;diagnosis?:string;action_taken?:string;can_execute?:boolean;can_verify?:boolean;can_approve?:boolean};
type Plan={id:string;asset:string;title:string;next_due:string;active:boolean};
type Notice={id:string;title:string;body:string;read_at:string|null;created_at:string};
type Document={id:string;number:string;title:string;category:string;expires_on:string};
type Period={id:string;period:string;locked:boolean;entries:number;charge:string};
type Policy={id:string;category:string;version:number;method:string;life_months:number|null;residual:string;effective_on:string;simulation:boolean};
type LocationNode={id:string;name:string;parent_id:string|null;unit_id:string;unit:string;asset_count:number};
const apiBase=(import.meta.env.VITE_WBL_API_ORIGIN??'').replace(/\/$/, '')+'/api/v1';
type UploadKind='document'|'photo'|'spreadsheet';
async function checkUpload(file:File,kind:UploadKind,signal?:AbortSignal|null) {
 const limits:Record<UploadKind,number>=await api('/storage/limits',{signal});
 if(file.size>limits[kind])throw Error('Ukuran maksimum per file '+limits[kind]/1048576+' MiB.');
}
async function api(path:string,options:RequestInit={}){
 const token=sessionStorage.getItem('wbl_token');
 const headers=new Headers(options.headers);
 if(token)headers.set('Authorization','Bearer '+token);
 if(typeof options.body==='string')headers.set('Content-Type','application/json');
 if(options.body instanceof FormData){
  const file=options.body.get('file');
  if(file instanceof File)await checkUpload(file,path.includes('/documents')?'document':'photo',options.signal);
 }
 const response=await fetch(apiBase+path,{...options,headers});
 if(response.status===401&&path!=='/auth/login'&&token===sessionStorage.getItem('wbl_token')){
  window.dispatchEvent(new Event('wbl:session-expired'));
  throw Error('Sesi Anda habis. Silakan masuk lagi.');
 }
 const data=await response.json().catch(()=>null);
 if(!response.ok||data===null)throw Error(data?.error||'Layanan aset belum tersedia. Coba lagi atau hubungi administrator.');
 return data;
}
async function evidenceFile(path:string,signal:AbortSignal){
 const response=await fetch(apiBase+path,{signal,headers:{Authorization:'Bearer '+sessionStorage.getItem('wbl_token')}});
 if(!response.ok)throw Error('Foto tidak tersedia.');
 return response.blob();
}
const transferHistory=(id:string,signal:AbortSignal)=>api('/assets/'+id+'/transfers',{signal});
const date=(v:string)=>new Date(v).toLocaleDateString('id-ID',{timeZone:'Asia/Makassar'});
const kindLabel:Record<string,string>={building:'Bangunan',equipment:'Peralatan',land:'Tanah',machine:'Mesin',vehicle:'Kendaraan'};
const label=(value:string)=>value.replaceAll('_',' ').replace(/^./,first=>first.toUpperCase());
const auditActions:Record<string,string>={create:'Menambah',update:'Mengubah',archive:'Mengarsipkan',transfer:'Memindahkan',approve:'Menerapkan',renewal:'Memperpanjang',upload:'Mengunggah',import:'Mengimpor',lock:'Mengunci',generate:'Menghitung',status:'Mengubah status',diterima:'Menerima',ditolak:'Menolak',role_update:'Mengubah peran'};
const auditEntities:Record<string,string>={asset:'aset',location:'lokasi',document:'dokumen',user:'pengguna',report:'laporan',work_order:'tugas perbaikan',vehicle:'kendaraan',depreciation_period:'periode penyusutan',depreciation_policy:'aturan penyusutan',asset_revaluation:'revaluasi aset'};
const auditLabel=(action:string,entity:string)=>(auditActions[action]??label(action))+' '+(auditEntities[entity]??entity.replaceAll('_',' '));
const nav=[['Dashboard',LayoutDashboard,'Ringkasan'],['Inventaris',Package,'Aset'],['Lokasi aset',MapPinned,'Aset'],['Stock opname',ClipboardCheck,'Aset'],['Disposal',Archive,'Aset'],['Tanah dan bangunan',Building2,'Properti dan kendaraan'],['Legalitas',Landmark,'Properti dan kendaraan'],['Kendaraan',CarFront,'Properti dan kendaraan'],['Perawatan',Wrench,'Maintenance'],['Laporan insiden',ScanLine,'Maintenance'],['Penyusutan',ChartNoAxesCombined,'Keuangan'],['Revaluasi',ArrowLeftRight,'Keuangan'],['Pusat laporan',ChartNoAxesCombined,'Administrasi'],['Dokumen',Files,'Administrasi'],['Notifikasi',Bell,'Administrasi'],['Pengguna',UsersRound,'Administrasi'],['Hak akses',KeyRound,'Administrasi'],['Riwayat aktivitas',Fingerprint,'Administrasi']] as const;
type AdminUser={active:boolean;id:string;email:string;name:string;role:string;created_at:string};
type AuditEntry={id:string;actor:string;action:string;entity:string;entity_id:string|null;changes:Record<string,unknown>;created_at:string};
function AdminPanel({mode}:{mode:'Pengguna'|'Riwayat aktivitas'}){
 const[scopeUser,setScopeUser]=useState<{id:string;name:string}|null>(null);const scopeGuard=useNavigationGuard();
 const[users,setUsers]=useState<AdminUser[]>([]),[entries,setEntries]=useState<AuditEntry[]>([]),[busy,setBusy]=useState(false),[message,setMessage]=useState('');
 const[roleAction,setRoleAction]=useState<ActionConfig|null>(null);
 const[form,setForm]=useState({name:'',email:'',password:'',role:'reporter'});
 async function reload(){setBusy(true);setMessage('');try{if(mode==='Pengguna')setUsers(await api('/admin/users'));else setEntries(await api('/admin/audit'))}catch(e){setMessage((e as Error).message)}finally{setBusy(false)}}
 useEffect(()=>{reload()},[mode]);
 async function create(e:React.FormEvent){e.preventDefault();setMessage('');try{await api('/admin/users',{method:'POST',body:JSON.stringify(form)});setForm({name:'',email:'',password:'',role:'reporter'});await reload()}catch(e){setMessage((e as Error).message)}}
 function changeRole(user:AdminUser,role:string){if(role===user.role)return;setRoleAction({title:'Ubah peran pengguna',description:`${user.name} akan menjadi ${role}. Sesi aktifnya akan berakhir.`,confirm:'Ubah peran',onSubmit:async()=>{await api('/admin/users/'+user.id+'/role',{method:'PATCH',body:JSON.stringify({role})});await reload()}})}
 function accountAction(user:AdminUser,action:'activate'|'deactivate'|'revoke_sessions'|'reset_password'){
  const title={activate:'Aktifkan akun',deactivate:'Nonaktifkan akun',revoke_sessions:'Akhiri semua sesi',reset_password:'Atur ulang kata sandi'}[action];
  setRoleAction({title,description:user.email,confirm:title,destructive:action!=='activate',
   fields:action==='reset_password'?[{name:'password',label:'Kata sandi baru',kind:'password',minLength:12,maxLength:72,required:true}]:[],
   onSubmit:async values=>{await api('/admin/users/'+user.id+'/account',{method:'POST',body:JSON.stringify({action,...values})});await reload()}});
 }
 if(scopeUser)return <AccessScopeEditor id={scopeUser.id} api={api} onClose={()=>scopeGuard.run(()=>setScopeUser(null))}/>;
 return <section className="admin-workspace"><ActionDialog config={roleAction} onClose={()=>setRoleAction(null)}/>{message&&<p role="alert" className="error">{message}</p>}{mode==='Pengguna'?<><form className="admin-create" onSubmit={create}><div><h2>Tambah pengguna</h2><p>Atur cakupan akses unit dan departemen setelah akun dibuat.</p></div><label>Nama lengkap<input required minLength={2} maxLength={120} value={form.name} onChange={e=>setForm({...form,name:e.target.value})}/></label><label>Email<input required type="email" value={form.email} onChange={e=>setForm({...form,email:e.target.value})}/></label><label>Kata sandi sementara<input required type="password" minLength={12} maxLength={72} autoComplete="new-password" value={form.password} onChange={e=>setForm({...form,password:e.target.value})}/></label><label>Peran<select value={form.role} onChange={e=>setForm({...form,role:e.target.value})}><option value="reporter">Pelapor</option><option value="staff">Staf aset</option><option value="admin">Administrator</option></select></label><button className="primary" disabled={busy}>Buat akun</button></form><UserRegister api={api} download={evidenceFile} refresh={users} onRole={changeRole} onAction={accountAction} onScopes={user=>setScopeUser(user)}/></>:<><div className="list-head"><div><h2>Audit trail</h2></div><button onClick={reload} disabled={busy}>Muat ulang</button></div><div className="table-scroll"><table><thead><tr><th>Waktu</th><th>Pelaku</th><th>Tindakan</th><th>Objek</th><th>Perubahan</th></tr></thead><tbody>{entries.map(entry=><tr key={entry.id}><td>{new Date(entry.created_at).toLocaleString('id-ID',{timeZone:'Asia/Makassar'})}</td><td>{entry.actor}</td><td>{entry.action}</td><td>{entry.entity}</td><td className="audit-changes">{Object.entries(entry.changes||{}).map(([key,value])=>`${key}: ${String(value)}`).join(' · ')||'—'}</td></tr>)}</tbody></table>{busy&&<p className="table-message">Memuat aktivitas…</p>}{!busy&&entries.length===0&&<p className="table-message">Belum ada aktivitas.</p>}</div></>}</section>
}
type Renewal={kind:string;old_due:string|null;new_due:string;cost:string;created_at:string};
function VehicleRenewals({id}:{id:string}){
 const[data,setData]=useState<{registered:false}|{registered:true;plate_no:string;odometer_km:number;annual_due:string|null;five_year_due:string|null;renewals:Renewal[]}|null>(null);
 const[form,setForm]=useState({kind:'annual',new_due:'',cost:''}),[error,setError]=useState('');
 const[reading,setReading]=useState(''),[meterReason,setMeterReason]=useState('');
 const[plate,setPlate]=useState(''),[busy,setBusy]=useState(false);
 async function reload(){try{setData(await api('/vehicles/'+id+'/renewals'))}catch(e){setError((e as Error).message)}}
 useEffect(()=>{reload()},[id]);
 async function save(e:React.FormEvent){
  e.preventDefault();if(busy)return;
  setBusy(true);setError('');
  try{
   if(data?.registered){
    await api('/vehicles/'+id+'/renewals',{method:'POST',body:JSON.stringify(form)});
    setForm({...form,new_due:'',cost:''});
   }else{
    await api('/vehicles/'+id+'/registration',{method:'POST',body:JSON.stringify({plate_no:plate})});
   }
   await reload();
  }catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 return <section className="vehicle-renewals"><h3>Legalitas kendaraan</h3>{error&&<p className="error" role="alert">{error}</p>}{data?.registered===false&&<form onSubmit={save}><label>Nomor plat<input required maxLength={24} value={plate} onChange={e=>setPlate(e.target.value)}/></label><button className="primary" disabled={busy}>Daftarkan plat</button></form>}{data?.registered&&<><dl><dt>Plat</dt><dd className="mono">{data.plate_no}</dd><dt>Odometer</dt><dd>{data.odometer_km.toLocaleString('id-ID')} km</dd><dt>Tahunan</dt><dd>{data.annual_due||'Belum tercatat'}</dd><dt>Lima tahunan</dt><dd>{data.five_year_due||'Belum tercatat'}</dd></dl><form onSubmit={async event=>{event.preventDefault();if(busy)return;setBusy(true);setError('');try{await api('/vehicles/'+id+'/odometer',{method:'POST',body:JSON.stringify({previous_km:data.odometer_km,reading_km:Number(reading),reason:meterReason})});setReading('');setMeterReason('');await reload()}catch(cause){setError((cause as Error).message)}finally{setBusy(false)}}}><label>Pembacaan baru (km)<input type="number" required min="0" max="999999999" value={reading} onChange={event=>setReading(event.target.value)}/></label><label>Catatan odometer<input value={meterReason} maxLength={1000} onChange={event=>setMeterReason(event.target.value)}/></label><button disabled={busy}>Catat odometer</button></form><form onSubmit={save}><label>Jenis<select value={form.kind} onChange={e=>setForm({...form,kind:e.target.value})}><option value="annual">Tahunan</option><option value="five_year">Lima tahunan</option></select></label><label>Jatuh tempo baru<input required type="date" value={form.new_due} onChange={e=>setForm({...form,new_due:e.target.value})}/></label><label>Biaya (Rp)<input inputMode="decimal" pattern={String.raw`[0-9]+(\.[0-9]{1,2})?`} value={form.cost} onChange={e=>setForm({...form,cost:e.target.value})}/></label><button className="primary" disabled={busy}>Catat perpanjangan</button></form><div className="renewal-history"><h3>Riwayat</h3>{data.renewals.map((item,i)=><p key={i}>{item.kind==='annual'?'Tahunan':'Lima tahunan'} · {item.old_due||'—'} → {item.new_due}{item.cost?' · '+rupiah(item.cost):''}</p>)}{data.renewals.length===0&&<p>Belum ada perpanjangan tercatat.</p>}</div></>}</section>
}
function Dashboard({go,role,unitsMaster,categories,locations}:{unitsMaster:Master[];categories:Master[];locations:Master[];go:(page:string,unit?:string)=>void;role:string}){
 const [filters,setFilters]=useState(initialDashboardFilters),[summary,setSummary]=useState<any>(null),[error,setError]=useState('');
 useEffect(()=>{
  const request=new AbortController();setSummary(null);setError('');
  api('/dashboard?'+new URLSearchParams(filters),{signal:request.signal})
   .then(result=>{if(!request.signal.aborted)setSummary(result)})
   .catch(err=>{if(!request.signal.aborted)setError(err.message)});
  return()=>request.abort();
 },[filters]);
 const kinds=summary?.kinds||[],units=summary?.units||[],conditions=summary?.conditions||[],activity=summary?.activity||[];
 const total=summary?.total_assets||0,healthy=conditions.find((x:{name:string})=>x.name==='baik')?.count||0;
 const health=total?Math.round(healthy/total*100):0,maxUnit=Math.max(1,...units.map((x:{count:number})=>x.count));
 return <div className="dashboard-v2">
  <AssetActivity units={unitsMaster} categories={categories} locations={locations} read={api} filters={filters} setFilters={setFilters}/>
  {error&&<p role="alert">{error}</p>}
  <button className="metric-card metric-assets" onClick={()=>go('Inventaris')}><span className="section-kicker">Aset aktif <ChevronRight size={15}/></span><strong className="metric-number tabular">{!summary?'—':total.toLocaleString('id-ID')}</strong><div className="mini-segments" aria-hidden="true">{kinds.map((k:{name:string;count:number},i:number)=><i key={k.name} style={{flex:k.count,background:['#3659D9','#8CA1E6','#B9C7F1','#DCE3F9','#E9EDF5'][i%5]}}/>)}</div><small>{kinds.map((k:{name:string;count:number})=>`${k.count} ${kindLabel[k.name]??k.name}`).join(' · ')}</small></button>
  <button className="metric-card metric-work" onClick={()=>go('Perawatan')}><span className="section-kicker">Tugas perbaikan terbuka <ChevronRight size={15}/></span><strong className="metric-number tabular">{summary?.open_work_orders??'—'}</strong><div className="work-inline"><span>{summary?.due_plans??'—'} jadwal perawatan dalam 30 hari</span></div></button>
  <section className="insight-card"><div className="card-heading"><h2>Stock opname aktif</h2><button onClick={()=>go('Stock opname')}>Lihat sesi</button></div>
   {summary?.verification_expected>0?<><strong>{summary.verification_done} / {summary.verification_expected}</strong><progress value={summary.verification_done} max={summary.verification_expected} aria-label="Aset diperiksa"/></>:<p>{summary?'Belum ada aset dalam sesi aktif pada pilihan ini.':'Memuat sesi…'}</p>}</section>
  <section className="insight-card condition-card"><div className="card-heading"><div><h2>Kondisi aset</h2></div><button onClick={()=>go('Inventaris')} aria-label="Lihat kondisi aset"><ChevronRight size={19}/></button></div><div className="condition-content"><div className="ring" style={{'--progress':`${summary?health+'%':'—'}`} as React.CSSProperties}><span><strong>{summary?health+'%':'—'}</strong><small>dalam kondisi baik</small></span></div><div className="condition-legend">{conditions.map((c:{name:string;count:number},i:number)=><div key={c.name}><i className={'dot dot-'+i}/><span>{label(c.name)}</span><strong>{c.count}</strong></div>)}</div></div></section>
  <section className="insight-card distribution-card"><div className="card-heading"><div><h2>Unit bisnis</h2></div></div><div className="distribution-list">{units.map((u:{name:string;count:number})=><button key={u.name} onClick={()=>go('Inventaris',u.name)} title={`Lihat aset ${u.name}`}><span>{u.name}</span><div className="bar-track"><i style={{width:`${u.count/maxUnit*100}%`}}/></div><strong>{u.count}</strong></button>)}</div></section>
  <section className="insight-card priorities-card"><div className="card-heading"><div><h2>Perlu ditindaklanjuti</h2><p>Laporan baru dan jatuh tempo 30 hari.</p></div></div><button onClick={()=>go('Laporan insiden')}><span>Laporan baru</span><strong>{summary?.open_reports??'—'}</strong><ChevronRight size={16}/></button><button onClick={()=>go('Disposal')}><span>Disposal perlu diperiksa</span><strong>{summary?.pending_disposals??'—'}</strong><ChevronRight size={16}/></button><button onClick={()=>go('Disposal')}><span>Disetujui, menunggu realisasi</span><strong>{summary?.approved_disposals??'—'}</strong><ChevronRight size={16}/></button><button onClick={()=>go('Kendaraan')}><span>Kendaraan perlu diperpanjang</span><strong>{summary?.due_vehicles??'—'}</strong><ChevronRight size={16}/></button><button onClick={()=>go('Dokumen')}><span>Dokumen segera habis masa berlaku</span><strong>{summary?.due_documents??'—'}</strong><ChevronRight size={16}/></button></section>
  {role==='admin'&&<section className="insight-card finance-card"><div><h2>Nilai aset · {summary?.financial_period||'—'}</h2></div><strong>{rupiah(summary?.book_value)}</strong><p>Nilai buku {summary?.financial_coverage??'—'} aset dengan profil lengkap. Akumulasi penyusutan {rupiah(summary?.accumulated_depreciation)}.</p><p>Harga perolehan aset aktif {rupiah(summary?.purchase_cost)}.</p><button onClick={()=>go('Penyusutan')}>Buka register <ChevronRight size={16}/></button></section>}
  <section className="insight-card activity-card"><div className="card-heading"><div><h2>Aktivitas terbaru</h2></div>{role==='admin'&&<button onClick={()=>go('Riwayat aktivitas')}>Lihat riwayat</button>}</div>{activity.length?activity.map((a:{action:string;entity:string;at:string},i:number)=><div className="activity-row" key={i}><i/><span>{auditLabel(a.action,a.entity)}</span><time>{date(a.at)}</time></div>):<p>Belum ada aktivitas terbaru.</p>}</section>
 </div>
}
function App(){
 const navigation=useNavigationGuard();
 const[assetPath,setAssetPath]=useState(window.location.pathname);
 const historyPosition=useRef({path:window.location.pathname,index:Number(window.history.state?.wblIndex)||0});
 const restoringHistory=useRef<number|null>(null),permittedHistory=useRef(false);
 useEffect(()=>{
  window.history.replaceState({...window.history.state,wblIndex:historyPosition.current.index},'',window.location.href);
  const update=()=>{
   const target={path:window.location.pathname,index:Number(window.history.state?.wblIndex)||0};
   if(restoringHistory.current!==null){const delta=restoringHistory.current;restoringHistory.current=null;navigation.run(()=>{permittedHistory.current=true;window.history.go(delta)});return}
   const delta=target.index-historyPosition.current.index;
   if(!permittedHistory.current&&navigation.pending()&&delta){restoringHistory.current=delta;window.history.go(-delta);return}
   permittedHistory.current=false;historyPosition.current=target;setAssetPath(target.path);
  };
  window.addEventListener('popstate',update);return()=>window.removeEventListener('popstate',update);
 },[navigation]);
 function applyAssetPath(path:string){const next={path,index:historyPosition.current.index+1};window.history.pushState({wblIndex:next.index},'',path);historyPosition.current=next;setAssetPath(path);if(path.startsWith('/assets/')&&!['Inventaris','Tanah dan bangunan','Kendaraan'].includes(page))setPage('Inventaris')}
 function goAssetPath(path:string){navigation.run(()=>applyAssetPath(path))}
 const[token,setToken]=useState(sessionStorage.getItem('wbl_token'));
 const [viewer,setViewer]=useState('');
 useEffect(()=>{if(!token){setViewer('');return}const req=new AbortController();api('/auth/me',{signal:req.signal}).then(me=>{if(!req.signal.aborted)setViewer(me.ID)}).catch(()=>{});return()=>req.abort()},[token]);
 const[role,setRole]=useState(sessionStorage.getItem('wbl_role')||'');
 const[page,setPage]=useState(()=>window.location.pathname.startsWith('/assets/')?'Inventaris':'Dashboard');
 const[locationView,setLocationView]=useState<'tree'|'list'|'map'>('tree');
 const[locationEditor,setLocationEditor]=useState<string|null>(null);
 const[assets,setAssets]=useState<Asset[]>([]),[summary,setSummary]=useState<any>(null),[categories,setCategories]=useState<Master[]>([]),[units,setUnits]=useState<Master[]>([]),[locations,setLocations]=useState<Master[]>([]);
 const[reports,setReports]=useState<Report[]>([]),[orders,setOrders]=useState<Order[]>([]),[plans,setPlans]=useState<Plan[]>([]),[documents,setDocuments]=useState<Document[]>([]),[notices,setNotices]=useState<Notice[]>([]);
 const[assetSort,setAssetSort]=useState('');
 const[assetFilters,setAssetFilters]=useState<InventoryFilters>(emptyInventoryFilters),[assetSize,setAssetSize]=useState(25);
 const[recordRevision,setRecordRevision]=useState(0);
 const[unitFilter,setUnitFilter]=useState('');
 const[query,setQuery]=useState(''),[assetPageNumber,setAssetPageNumber]=useState(1),[assetTotal,setAssetTotal]=useState(0),[loading,setLoading]=useState(false),[error,setError]=useState(''),[open,setOpen]=useState(false),[detail,setDetail]=useState<Asset|null>(null),[collapsed,setCollapsed]=useState(false);
 const[email,setEmail]=useState(''),[password,setPassword]=useState(''),[signingIn,setSigningIn]=useState(false);

 const[importFile,setImportFile]=useState<File|null>(null),[importReview,setImportReview]=useState<{rows:{inventory_no:string;name:string;error?:string}[];invalid:number;valid:number}|null>(null);
 const[incidentStart,setIncidentStart]=useState<Report|null>(null);
 const[disposalStart,setDisposalStart]=useState<Asset|null>(null),[docAsset,setDocAsset]=useState<Asset|null>(null);
  const[docOpen,setDocOpen]=useState(false),[docForm,setDocForm]=useState({number:'',title:'',category:'surat_masuk',sensitivity:'internal',expires_on:''}),[docDepartment,setDocDepartment]=useState(''),[docRevision,setDocRevision]=useState(0),[docFile,setDocFile]=useState<File|null>(null),[preview,setPreview]=useState(''),[previewMime,setPreviewMime]=useState('');
 const[gallery,setGallery]=useState('');
 const[periods,setPeriods]=useState<Period[]>([]),[policies,setPolicies]=useState<Policy[]>([]),[periodInput,setPeriodInput]=useState(new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Makassar',year:'numeric',month:'2-digit'}).format(new Date()));
 const[policyOpen,setPolicyOpen]=useState(false),[policyForm,setPolicyForm]=useState({category_id:'',method:'straight_line',life_months:'60',residual:'0.00',effective_on:''});
 const[action,setAction]=useState<ActionConfig|null>(null);
 const[qrData,setQrData]=useState('');
 const[registration,setRegistration]=useState<{updated_at:string;building:string|null;area:string|null;location_detail:string;serial_number:string;custodian:string;purchase_cost:string|null}|null>(null);
 const[assetImage,setAssetImage]=useState('');
 const[recordBusy,setRecordBusy]=useState(false),[recordError,setRecordError]=useState('');
 useEffect(()=>{
  if(!detail){setRegistration(null);setAssetImage('');return}
  const controller=new AbortController();
  let image='';
  setRegistration(null);setAssetImage('');setRecordBusy(true);setRecordError('');
  api('/assets/'+detail.id,{signal:controller.signal}).then(async record=>{
   if(controller.signal.aborted)return;
   setRegistration(record);
   if(!record.has_photo)return;
   const response=await fetch(apiBase+'/assets/'+detail.id+'/photo',{signal:controller.signal,
    headers:{Authorization:'Bearer '+sessionStorage.getItem('wbl_token')}});
   if(!response.ok)throw Error('Foto aset belum bisa dimuat.');
   {
    const file=await response.blob();
    if(!controller.signal.aborted){image=URL.createObjectURL(file);setAssetImage(image)}
   }
  }).catch((e:Error)=>{if(!controller.signal.aborted)setRecordError(e.message)})
   .finally(()=>{if(!controller.signal.aborted)setRecordBusy(false)});
  return()=>{controller.abort();if(image)URL.revokeObjectURL(image)};
 },[detail?.id]);
 const[locationNodes,setLocationNodes]=useState<LocationNode[]>([]),[selectedLocation,setSelectedLocation]=useState('');
 const sessionLoad=useRef(0);
 const menuTrigger=useRef<HTMLButtonElement>(null);
 const sidebar=useRef<HTMLElement>(null);
 const [compactNav,setCompactNav]=useState(()=>window.matchMedia('(max-width:620px)').matches);
 useEffect(()=>{
  const screen=window.matchMedia('(max-width:620px)');
  const update=()=>{setCompactNav(screen.matches);if(!screen.matches)setMobileMenu(false)};
  screen.addEventListener('change',update);
  return ()=>screen.removeEventListener('change',update);
 },[]);

 const[documentBusy,setDocumentBusy]=useState(false);
 const[commandOpen,setCommandOpen]=useState(false),[commandQuery,setCommandQuery]=useState(''),[mobileMenu,setMobileMenu]=useState(false);
 const [closedGroups,setClosedGroups]=useState<string[]>([]);
 const [commandAssets,setCommandAssets]=useState<Asset[]>([]);
 const [commandFeedback,setCommandFeedback]=useState('');
 const [assetSearch,setAssetSearch]=useState('');
 useEffect(()=>{
  const timer=setTimeout(()=>setAssetSearch(query.trim()),220);
  return()=>clearTimeout(timer);
 },[query]);
 useEffect(()=>{
  const term=commandQuery.trim();
  setCommandAssets([]);setCommandFeedback('');
  if(!commandOpen||!token||term.length<2)return;
  const request=new AbortController();
  setCommandFeedback('Mencari aset…');
  const timer=setTimeout(()=>api('/assets?q='+encodeURIComponent(term),{signal:request.signal})
   .then(data=>{if(!request.signal.aborted){setCommandAssets(data.items.slice(0,6));setCommandFeedback(data.total?'':'Aset tidak ditemukan.')}})
   .catch(err=>{if(!request.signal.aborted)setCommandFeedback(err.message)}),220);
  return()=>{clearTimeout(timer);request.abort()};
 },[token,commandOpen,commandQuery]);
 async function load(){if(!token)return;const loadId=++sessionLoad.current;setLoading(true);setError('');try{
  const kind=page==='Kendaraan'?'vehicle':page==='Tanah dan bangunan'?'property':'';
  const locationFilter=page==='Lokasi aset'?'&location_id='+selectedLocation:'';
  const assetQuery=page==='Lokasi aset'?'':assetSearch;
  const registerPage=['Inventaris','Kendaraan','Tanah dan bangunan'].includes(page);
  const assetParams=new URLSearchParams({q:assetQuery,page:String(assetPageNumber),page_size:String(registerPage?assetSize:25),kind,...(registerPage?assetFilters:emptyInventoryFilters),location_id:page==='Lokasi aset'?selectedLocation:registerPage?assetFilters.location_id:'',unit:registerPage?unitFilter:'',sort:registerPage?assetSort:''});
  const [a,s,c,u,l,rep,wo,pl,doc,nt]=await Promise.allSettled([api('/assets?'+assetParams),api('/dashboard'),api('/master/categories'),api('/master/units'),api('/master/locations'),api('/reports'),api('/maintenance/work-orders'),api('/maintenance/plans'),api('/documents'),api('/notifications')]);
  if(loadId!==sessionLoad.current)return;
  if(a.status==='fulfilled'){setAssets(a.value.items);setAssetTotal(a.value.total)}else{setAssets([]);setAssetTotal(0)}
  if(s.status==='fulfilled')setSummary(s.value);else setSummary(null);
  if(c.status==='fulfilled')setCategories(c.value);
  if(u.status==='fulfilled')setUnits(u.value);
  if(l.status==='fulfilled')setLocations(l.value);
  if(rep.status==='fulfilled')setReports(rep.value);
  if(wo.status==='fulfilled')setOrders(wo.value);
  if(pl.status==='fulfilled')setPlans(pl.value);
  if(doc.status==='fulfilled')setDocuments(doc.value);
  if(nt.status==='fulfilled')setNotices(nt.value);
  const failed=[a,s,c,u,l,rep,wo,pl,doc,nt].find(result=>result.status==='rejected');
  if(failed)setError(String(failed.reason?.message??'Sebagian data belum bisa dibuka. Coba muat ulang.'));
 }catch(e){if(loadId===sessionLoad.current)setError((e as Error).message)}finally{if(loadId===sessionLoad.current)setLoading(false)}}
 useEffect(()=>{load();return()=>{sessionLoad.current++}},[token,assetSearch,page,assetPageNumber,selectedLocation,unitFilter,assetSort,assetFilters,assetSize]);
 useEffect(()=>{const expired=()=>{clearSession();setError('Sesi Anda habis. Silakan masuk lagi.')};window.addEventListener('wbl:session-expired',expired);return()=>window.removeEventListener('wbl:session-expired',expired)},[]);
 useEffect(()=>{if(token&&page==='Lokasi aset')api('/locations/tree').then((v:LocationNode[])=>{setLocationNodes(v);if(!selectedLocation){const root=v.find(x=>!x.parent_id);if(root)setSelectedLocation(root.id)}}).catch(e=>setError((e as Error).message))},[token,page]);
 useEffect(()=>{if(token&&!role)api('/auth/me').then(v=>{setRole(v.Role);sessionStorage.setItem('wbl_role',v.Role)}).catch(()=>{})},[token,role]);
 useEffect(()=>{if(token&&page==='Penyusutan'&&role==='admin')loadDepreciation()},[token,page,role]);
 useEffect(()=>{
  let active=true;setQrData('');
  if(detail)import('qrcode').then(({default:qr})=>qr.toDataURL('WBL-ASSET:'+detail.inventory_no,{width:220,margin:2,color:{dark:'#171B24',light:'#FFFFFF'}}))
    .then(url=>{if(active)setQrData(url)}).catch(()=>{});
  return()=>{active=false};
 },[detail]);
 useEffect(()=>{const onKey=(e:KeyboardEvent)=>{if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='k'){e.preventDefault();setCommandOpen(v=>!v)}if(e.key==='Escape'){setCommandOpen(false);setMobileMenu(false)}};window.addEventListener('keydown',onKey);return()=>window.removeEventListener('keydown',onKey)},[]);
 async function login(e:React.FormEvent){
  e.preventDefault();
  if(signingIn)return;
  setSigningIn(true);setError('');
  try{
   const session=await api('/auth/login',{method:'POST',body:JSON.stringify({email,password,portal:'workspace'})});
   sessionStorage.setItem('wbl_token',session.token);sessionStorage.setItem('wbl_role',session.role);
   setRole(session.role);setToken(session.token);setPassword('');
  }catch(e){setError((e as Error).message)}finally{setSigningIn(false)}
 }
 function clearSession(){
  sessionLoad.current++;
  sessionStorage.removeItem('wbl_token');sessionStorage.removeItem('wbl_role');
  setToken(null);setRole('');setSummary(null);setPage('Dashboard');setPassword('');setDetail(null);
  setAssetPageNumber(1);setQuery('');setUnitFilter('');setOpen(false);setDocOpen(false);setDocAsset(null);setPolicyOpen(false);
  setCommandQuery('');setAssetSearch('');setAssets([]);setReports([]);setOrders([]);setDocuments([]);setNotices([]);setCommandOpen(false);setMobileMenu(false);
  setPreview(value=>{if(value)URL.revokeObjectURL(value);return ''});
  setGallery('');
 }
 function logout(){navigation.run(()=>void logoutConfirmed())}
 async function logoutConfirmed(){try{await api('/auth/logout',{method:'POST'})}catch{}finally{clearSession()}}
 useEffect(()=>{
  if(!mobileMenu||!compactNav)return;
  const trigger=menuTrigger.current;
  sidebar.current?.querySelector<HTMLButtonElement>('button[aria-current="page"], nav button')?.focus();
  return ()=>{if(trigger?.isConnected)trigger.focus()};
 },[mobileMenu,compactNav]);
 function navigate(next:string,unit=''){navigation.run(()=>{if(window.location.pathname!=='/')applyAssetPath('/');if(next!=='Disposal'){setIncidentStart(null);setDisposalStart(null)}setPage(next);setQuery('');setAssetFilters(emptyInventoryFilters);setAssetSize(25);setUnitFilter(unit);setAssetPageNumber(1);setDetail(null);setError('');setMobileMenu(false)})}

 async function loadDepreciation(){try{const [p,pol]=await Promise.all([api('/depreciation/periods'),api('/depreciation/policies')]);setPeriods(p);setPolicies(pol)}catch(e){setError((e as Error).message)}}
 async function generatePeriod(){setError('');try{await api('/depreciation/periods',{method:'POST',body:JSON.stringify({period:periodInput})});await loadDepreciation()}catch(e){setError((e as Error).message)}}
 function lockPeriod(id:string){setAction({title:'Kunci periode penyusutan',description:'Periode yang dikunci tidak dapat dihitung ulang.',confirm:'Kunci periode',onSubmit:async()=>{await api('/depreciation/periods/'+id+'/lock',{method:'POST'});await loadDepreciation()}})}
 async function savePolicy(e:React.FormEvent){e.preventDefault();setError('');try{await api('/depreciation/policies',{method:'POST',body:JSON.stringify({...policyForm,life_months:policyForm.method==='none'?null:Number(policyForm.life_months)})});setPolicyOpen(false);await loadDepreciation()}catch(e){setError((e as Error).message)}}

 async function startIncidentDisposal(report:Report){
  try {const record=await api('/assets/'+report.asset_id);setDisposalStart(record);setIncidentStart(report);navigate('Disposal')}
  catch(e){setError((e as Error).message)}
 }
 function startDisposal(){if(!detail)return;setDisposalStart(detail);navigate('Disposal')}
 function editAsset(){if(!detail||!registration)return;const id=detail.id;setAction({title:'Ubah aset',description:detail.inventory_no,confirm:'Simpan perubahan',fields:[{name:'name',label:'Nama aset',value:detail.name,required:true},{name:'condition',label:'Kondisi',kind:'select',value:detail.condition,required:true,options:[{value:'baik',label:'Baik'},{value:'perlu_perbaikan',label:'Perlu perbaikan'},{value:'rusak',label:'Rusak'}]},{name:'usage_status',label:'Status penggunaan',value:detail.usage_status,required:true}],onSubmit:async values=>{await api('/assets/'+id,{method:'PUT',body:JSON.stringify({...values,expected_updated_at:registration.updated_at})});setDetail(null);await load()}})}
 function transferAsset(asset:Asset|null=detail){navigation.run(()=>void openTransferAsset(asset))}
 async function openTransferAsset(asset:Asset|null){
  if(!asset)return;
  const id=asset.id;
  try{
   const[current,departments]=await Promise.all([api('/assets/'+id),api('/master/departments')]);
   setAction({title:'Pindahkan aset',description:asset.inventory_no+' · '+asset.name,confirm:'Simpan mutasi',
    context:<AssetCoordinateReference id={id} api={api}/>,
    fields:[{name:'unit_id',label:'Unit bisnis tujuan',kind:'combobox',required:true,value:current.unit_id,options:units.map(unit=>({value:unit.id,label:unit.name}))},
     {name:'department_id',label:'Departemen tujuan',kind:'combobox',value:current.department_id||'',options:[{value:'',label:'Tanpa departemen'},...departments.map((department:Master)=>({value:department.id,label:department.name}))]},
     {name:'location_id',label:'Lokasi tujuan',kind:'combobox',required:true,options:locations.map(location=>({value:location.id,label:location.name}))},
     {name:'reason',label:'Alasan pemindahan',kind:'textarea',required:true,minLength:8}],
    onSubmit:async values=>{await api('/assets/'+id+'/transfer',{method:'POST',body:JSON.stringify(values)});setDetail(null);setRecordRevision(value=>value+1);await load()}});
  }catch(cause){setError((cause as Error).message)}
 }
 async function exportAssets(ids:string[]=[]){try{const exportParams=new URLSearchParams({...assetFilters,q:query.trim(),unit:unitFilter,sort:assetSort,kind:page==='Kendaraan'?'vehicle':page==='Tanah dan bangunan'?'property':''});for(const id of ids)exportParams.append('id',id);const response=await fetch(apiBase+'/assets/export.xlsx?'+exportParams,{headers:{Authorization:'Bearer '+token}});if(!response.ok)throw Error('Ekspor gagal');const url=URL.createObjectURL(await response.blob());const a=document.createElement('a');a.href=url;a.download='wbl-aset-simulasi.xlsx';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000)}catch(e){setError((e as Error).message)}}
 async function importAssets(commit:boolean){if(!importFile)return;setError('');const body=new FormData();body.append('file',importFile);try{await checkUpload(importFile,'spreadsheet');const response=await fetch(apiBase+'/assets/import.xlsx'+(commit?'?commit=1':''),{method:'POST',headers:{Authorization:'Bearer '+token},body});const v=await response.json();if(v.rows)setImportReview(v);if(!response.ok)throw Error(v.error||'Import gagal');if(commit){setImportFile(null);setImportReview(null);await load()}}catch(e){setError((e as Error).message)}}
 function review(report:Report,accept:boolean){setAction({destructive:!accept,title:accept?'Terima laporan insiden':'Tolak laporan insiden',description:report.description,confirm:accept?'Terima laporan':'Tolak laporan',fields:accept?[...(report.incident_type==='unclassified'?[{name:'incident_type',label:'Jenis insiden',kind:'select' as const,required:true,options:[{value:'damage',label:'Kerusakan'},{value:'loss',label:'Kehilangan'},{value:'other',label:'Lainnya'}]}]:[]),...((report.incident_type==='damage'||report.incident_type==='unclassified')?[{name:'due_on',label:'Target selesai pekerjaan',kind:'date' as const,required:report.incident_type==='damage',value:new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Makassar',year:'numeric',month:'2-digit',day:'2-digit'}).format(new Date())}]:[]),...(report.asset_id?[]:[{name:'inventory_no',label:'Nomor inventaris aset',required:true}])]:[{name:'reason',label:'Alasan penolakan',kind:'textarea',required:true}],onSubmit:async values=>{let assetId=report.asset_id;if(accept&&!assetId){const number=values.inventory_no.trim();const found=await api('/reporting/assets?q='+encodeURIComponent(number));assetId=found.find((a:{id:string;inventory_no:string})=>a.inventory_no===number)?.id||null;if(!assetId)throw Error('Nomor inventaris ini belum terdaftar')}await api('/reports/'+report.id+'/review',{method:'POST',body:JSON.stringify({accept,incident_type:values.incident_type,reason:values.reason||'',due_on:values.due_on||'',asset_id:accept?assetId:null})});await load()}})}
 function changeOrder(order:Order,status:string){setAction({title:status==='verifikasi'?'Ajukan verifikasi pekerjaan':'Ubah status pekerjaan',description:order.asset,confirm:status==='verifikasi'?'Ajukan verifikasi':'Ubah status',fields:status==='verifikasi'?[{name:'diagnosis',label:'Diagnosis pekerjaan',kind:'textarea',required:true},{name:'action_taken',label:'Tindakan perbaikan',kind:'textarea',required:true}]:[],onSubmit:async values=>{await api('/maintenance/work-orders/'+order.id,{method:'PATCH',body:JSON.stringify({status,...values})});const [nextOrders,nextReports,nextNotices]=await Promise.all([api('/maintenance/work-orders'),api('/reports'),api('/notifications')]);setOrders(nextOrders);setReports(nextReports);setNotices(nextNotices)}})}
 async function readNotice(id:string){try{await api('/notifications/'+id+'/read',{method:'PATCH'});await load()}catch(e){setError((e as Error).message)}}
 async function saveDocument(e:React.FormEvent){
  e.preventDefault();
  if(!docFile||documentBusy)return;
  setError('');setDocumentBusy(true);
  try{
   const body=new FormData();
   body.append('metadata',JSON.stringify({...docForm,department:docDepartment,asset_id:docAsset?.id||'',expires_on:docForm.expires_on||null}));
   body.append('file',docFile);
   await api('/documents',{method:'POST',body});
   setDocOpen(false);setDocFile(null);setDocAsset(null);
   setDocDepartment('');setDocRevision(value=>value+1);
   setDocForm({number:'',title:'',category:'surat_masuk',sensitivity:'internal',expires_on:''});
   await load();
  }catch(e){setError((e as Error).message)}finally{setDocumentBusy(false)}
 }
 async function previewDocument(id:string,version?:string){setError('');try{const response=await fetch(apiBase+'/documents/'+id+'/file'+(version?'?version='+encodeURIComponent(version):''),{headers:{Authorization:'Bearer '+token}});if(!response.ok){const v=await response.json();throw Error(v.error||'Pratinjau gagal')}const blob=await response.blob();setPreview(previous=>{if(previous)URL.revokeObjectURL(previous);return URL.createObjectURL(blob)});setPreviewMime(blob.type)}catch(e){setError((e as Error).message)}}
 function closePreview(){setPreview(previous=>{if(previous)URL.revokeObjectURL(previous);return ''});setPreviewMime('')}
 function viewReportPhoto(id:string){setGallery('/reports/'+id+'/photos')}
 function viewDisposalPhotos(id:string){setGallery('/disposals/'+id+'/photos')}
 if(!token)return <WorkspaceLogin email={email} password={password} busy={signingIn} error={error} setEmail={setEmail} setPassword={setPassword} onSubmit={login}/>;
 const assetRoute=assetPath.match(/^\/assets\/([0-9a-f-]{36})(\/edit)?$/i);
 const assetPage=['Dashboard','Inventaris','Tanah dan bangunan','Kendaraan'].includes(page);
 const visibleNav=nav.filter(([label])=>!['Hak akses','Legalitas','Penyusutan','Revaluasi','Pengguna','Riwayat aktivitas'].includes(label)||role==='admin');
 const filtered=assets.filter(a=>page==='Kendaraan'?a.kind==='vehicle':page==='Tanah dan bangunan'?['land','building'].includes(a.kind):true);
 return <div className={'shell '+(collapsed?'collapsed ':'')+(mobileMenu?'mobile-open':'')}>
  {mobileMenu&&<button className="mobile-scrim" aria-label="Tutup navigasi" onClick={()=>setMobileMenu(false)}/>}
  <aside id="workspace-navigation" ref={sidebar} className="sidebar" inert={compactNav&&!mobileMenu} aria-label="Menu workspace">
   <div className="brand"><img src={wblLogo} alt="PT Wulandari Bangun Laksana" /><button className="rail-toggle" title={collapsed?'Tampilkan nama menu':'Sembunyikan nama menu'} aria-label={collapsed?'Perluas navigasi':'Ringkas navigasi'} onClick={()=>setCollapsed(!collapsed)}>{collapsed?<PanelLeftOpen size={19}/>:<PanelLeftClose size={19}/>}</button></div>
    <nav aria-label="Navigasi utama">{[...new Set(visibleNav.map(item=>item[2]))].map(group=><div key={group} className="navigation-group">
      <button type="button" className="nav-group-toggle" aria-label={'Grup '+group} aria-expanded={collapsed||!closedGroups.includes(group)}
       onClick={()=>setClosedGroups(old=>old.includes(group)?old.filter(value=>value!==group):[...old,group])}>{group}<ChevronRight size={14}/></button>
      {(collapsed||!closedGroups.includes(group))&&visibleNav.filter(item=>item[2]===group).map(([label,Icon])=><button key={label} title={label} aria-label={label} className={page===label?'active':''} aria-current={page===label?'page':undefined} onClick={()=>navigate(label)}>
       <AnimateIcon animateOnHover="path"><Icon size={21} strokeWidth={1.8}/></AnimateIcon><span>{label}</span></button>)}</div>)}</nav>
   <div className="sidebar-bottom"><Popover><PopoverTrigger className="profile" aria-label="Menu profil"><Avatar><AvatarFallback>{role==='admin'?'AD':'AS'}</AvatarFallback></Avatar><span><strong>{role==='admin'?'Administrator':'Staf aset'}</strong></span></PopoverTrigger>
     <PopoverPopup side="top"><button type="button" onClick={logout}><LogOut size={18}/> Keluar</button></PopoverPopup></Popover></div>
  </aside>
  <main className="main" inert={compactNav&&mobileMenu}>
   <header className="topbar"><div className="topbar-left"><button ref={menuTrigger} aria-controls="workspace-navigation" className="mobile-menu" aria-label="Buka navigasi" aria-expanded={mobileMenu} onClick={()=>setMobileMenu(true)}><Menu size={22}/></button><nav className="breadcrumb" aria-label="Jejak navigasi"><span>{visibleNav.find(item=>item[0]===page)?.[2]}</span><ChevronRight size={14} aria-hidden="true"/>{assetRoute?<><button onClick={()=>navigation.run(()=>applyAssetPath('/'))}>{page}</button><ChevronRight size={14} aria-hidden="true"/><strong aria-current="page">{assetRoute[2]?'Ubah aset':'Detail aset'}</strong></>:<strong aria-current="page">{page}</strong>}</nav></div><div className="topbar-right"><button className="global-search" aria-label="Cari aset atau halaman" onClick={()=>setCommandOpen(true)}><Search size={18}/><span>Cari aset atau halaman</span><kbd>{/Mac|iPhone|iPad/.test(navigator.platform)?'⌘ K':'Ctrl K'}</kbd></button><button className="icon-button" aria-label="Notifikasi" title="Notifikasi" onClick={()=>navigate('Notifikasi')}><Bell size={20}/>{notices.some(n=>!n.read_at)&&<i/>}</button></div></header>
   <React.Suspense fallback={<p role="status">Memuat halaman…</p>}><section className="content"><div className="heading"><div><h1>{page==='Dashboard'?'Ringkasan aset':page}</h1></div>{assetPage&&<button className="primary" onClick={()=>setOpen(true)}><Plus size={18}/> Tambah aset</button>}</div>{error&&<p className="error" role="alert">{error}</p>}
 {page==='Dashboard'&&<Dashboard unitsMaster={units} categories={categories} locations={locations} go={navigate} role={role}/>}
 {page==='Pusat laporan'&&<ReportingCenter api={api} download={evidenceFile} locations={locations} onAsset={id=>goAssetPath('/assets/'+id)}/>}
 {page==='Pengguna'&&role==='admin'&&<AdminPanel mode="Pengguna"/>}
 {page==='Riwayat aktivitas'&&role==='admin'&&<ActivityTimeline api={api}/>}
 {page==='Tanah dan bangunan'&&<section className="property-showcase"><div><h2>Aset properti</h2><p>{summary?.kinds?.find((x:{name:string})=>x.name==='land')?.count??'—'} bidang tanah · {summary?.kinds?.find((x:{name:string})=>x.name==='building')?.count??'—'} bangunan tercatat</p><small>PAM Tower, foto WBL</small></div><img src="/images/pam-tower.jpg" alt="Eksterior PAM Tower di Balikpapan Superblock, sumber WBL"/></section>}
 {page==='Lokasi aset'&&role==='admin'&&locationEditor!==null&&<section className="location-metadata-editor"><Button variant="ghost" onClick={()=>navigation.run(()=>setLocationEditor(null))}>Kembali ke daftar lokasi</Button><h2>{locationEditor?'Ubah metadata lokasi':'Tambah lokasi'}</h2><LocationRegistration key={locationEditor||'new'} api={api} units={units} locations={locationNodes} editingId={locationEditor||undefined} onSaved={id=>{api('/locations/tree').then(setLocationNodes).catch(cause=>setError(cause.message));setSelectedLocation(id);setAssetPageNumber(1)}}/></section>}
 {page==='Lokasi aset'&&role==='admin'&&locationEditor===null&&<div className="row-actions" aria-label="Mode lokasi"><Button variant={locationView==='tree'?'default':'outline'} onClick={()=>setLocationView('tree')}>Hierarki</Button><Button variant={locationView==='list'?'default':'outline'} onClick={()=>setLocationView('list')}>Daftar koordinat</Button><Button variant={locationView==='map'?'default':'outline'} onClick={()=>setLocationView('map')}>Peta</Button></div>}
 {page==='Lokasi aset'&&role==='admin'&&locationEditor===null&&locationView!=='tree'&&<AssetMap mode={locationView} api={api}/>}
 {page==='Lokasi aset'&&locationEditor===null&&(role!=='admin'||locationView==='tree')&&<div className="mapping-workspace"><aside className="mapping-tree"><div className="card-heading"><div><h2>Unit dan area</h2></div><MapPinned size={18}/></div>{role==='admin'&&<div className="row-actions"><Button variant="outline" onClick={()=>navigation.run(()=>setLocationEditor(''))}>Tambah lokasi</Button><Button variant="outline" disabled={!selectedLocation} onClick={()=>navigation.run(()=>setLocationEditor(selectedLocation))}>Ubah metadata lokasi</Button></div>}<LocationBrowser nodes={locationNodes} selected={selectedLocation} choose={id=>{setSelectedLocation(id);setAssetPageNumber(1)}}/></aside><section className="mapping-detail"><div className="mapping-detail-head"><div><h2>{locationNodes.find(n=>n.id===selectedLocation)?.name||'Pilih lokasi'}</h2>{selectedLocation&&<p>{assetTotal} aset</p>}</div>{locationNodes.find(n=>n.id===selectedLocation)?.unit==='PAM Tower'&&<img src="/images/pam-tower.jpg" alt="PAM Tower, foto kawasan WBL"/>}</div><div className="table-scroll"><table><thead><tr><th>Nomor inventaris</th><th>Nama aset</th><th>Kategori</th><th>Kondisi</th></tr></thead><tbody>{assets.map(a=><tr key={a.id} tabIndex={0} onClick={()=>setDetail(a)} onKeyDown={e=>{if(e.key==='Enter')setDetail(a)}}><td className="mono">{a.inventory_no}</td><td><strong>{a.name}</strong></td><td>{a.category}</td><td>{label(a.condition)}</td></tr>)}</tbody></table>{!loading&&assets.length===0&&<p className="table-message">Belum ada aset pada lokasi ini.</p>}</div><div className="pagination"><span>{assetTotal} aset · Halaman {assetPageNumber}</span><div className="row-actions"><button disabled={assetPageNumber===1} onClick={()=>setAssetPageNumber(n=>n-1)}>Sebelumnya</button><button disabled={assetPageNumber*25>=assetTotal} onClick={()=>setAssetPageNumber(n=>n+1)}>Berikutnya</button></div></div></section></div>}
 {['Inventaris','Tanah dan bangunan','Kendaraan'].includes(page)&&<Inventory api={api} getFile={evidenceFile} filters={assetFilters} onFilters={filters=>{setAssetFilters(filters);setAssetPageNumber(1)}} pageSize={assetSize} onPageSize={size=>{setAssetSize(size);setAssetPageNumber(1)}} key={viewer+page} preferenceKey={viewer?"wbl.register."+viewer+"."+page:""} sort={assetSort} onSort={sort=>{setAssetSort(sort);setAssetPageNumber(1)}} onExport={exportAssets} onGroup={ids=>setAction({title:'Siapkan pengajuan disposal',description:ids.length+' aset akan disimpan dalam satu kelompok draf.',confirm:'Buat draf',onSubmit:async()=>{await api('/disposals/groups',{method:'POST',body:JSON.stringify({assets:ids})});setDisposalStart(null);navigate('Disposal')}})} assets={assets} units={units} unit={unitFilter} query={query}
  page={assetPageNumber} total={assetTotal} loading={loading} failed={!!error} canSeeCost={role==='admin'}
  onUnit={value=>{setUnitFilter(value);setAssetPageNumber(1)}} onQuery={value=>{setQuery(value);setAssetPageNumber(1)}}
  onPage={setAssetPageNumber} onOpen={setDetail} onOpenPage={asset=>{setDetail(null);goAssetPath('/assets/'+asset.id)}} excel={<section className="import-panel"><div><h2>Excel inventaris</h2><p>Simpan nomor inventaris sebagai teks agar nol di depan tidak hilang.</p></div><div className="row-actions"><button onClick={()=>exportAssets()}>Unduh Excel</button><label>File XLSX<input type="file" accept=".xlsx" onChange={e=>{setImportFile(e.target.files?.[0]||null);setImportReview(null)}}/></label><button disabled={!importFile} onClick={()=>importAssets(false)}>Cek file</button></div>{importReview&&<div className="import-review"><strong>{importReview.valid} valid · {importReview.invalid} bermasalah</strong><div className="table-scroll"><table><thead><tr><th>Nomor</th><th>Nama</th><th>Hasil</th></tr></thead><tbody>{importReview.rows.map((r,i)=><tr key={i}><td className="mono">{r.inventory_no}</td><td>{r.name}</td><td>{r.error||'Siap impor'}</td></tr>)}</tbody></table></div><button className="primary" disabled={importReview.invalid>0} onClick={()=>importAssets(true)}>Impor {importReview.valid} aset</button></div>}</section>}/> }
 {page==='Dashboard'&&<><div className="list-head"><div><h2>{page==='Dashboard'?'Aset terbaru':'Daftar aset'}</h2></div><div className="asset-list-filters"><label className="search"><Search size={18}/><span className="sr-only">Cari aset</span><input placeholder="Cari nomor atau nama aset" value={query} onChange={e=>{setQuery(e.target.value);setAssetPageNumber(1)}}/></label></div></div><div className="table-scroll"><table><thead><tr><th>Nomor inventaris</th><th>Nama aset</th><th>Kategori</th><th>Unit bisnis</th><th>Kondisi</th><th>Status</th></tr></thead><tbody>{filtered.map(a=><tr key={a.id} onClick={()=>setDetail(a)} tabIndex={0} onKeyDown={e=>{if(e.key==='Enter')setDetail(a)}}><td className="mono">{a.inventory_no}</td><td><strong>{a.name}</strong></td><td>{a.category}</td><td>{a.unit}</td><td>{label(a.condition)}</td><td>{label(a.usage_status)}</td></tr>)}</tbody></table>{loading&&<p className="table-message">Memuat aset…</p>}{!loading&&filtered.length===0&&<p className="table-message">Tidak ada aset pada halaman ini.</p>}</div><div className="pagination"><span>{assetTotal} aset · Halaman {assetPageNumber} dari {Math.max(1,Math.ceil(assetTotal/25))}</span><div className="row-actions"><button disabled={assetPageNumber===1} onClick={()=>setAssetPageNumber(n=>n-1)}>Sebelumnya</button><button disabled={assetPageNumber*25>=assetTotal} onClick={()=>setAssetPageNumber(n=>n+1)}>Berikutnya</button></div></div></>}
 {page==='Hak akses'&&role==='admin'&&<><Responsibilities api={api} units={units}/><section aria-label="Kewenangan maintenance"><h2>Kewenangan maintenance</h2><Responsibilities kind="maintenance" api={api} units={units}/></section></>}
 {page==='Legalitas'&&role==='admin'&&<PropertyLegal api={api} download={evidenceFile}/>}
 {page==='Stock opname'&&<VerificationWorkspace onPhotos={setGallery} api={api} role={role} viewer={viewer} units={units}/>}
 {page==='Disposal'&&<DisposalPanel units={units} api={api} download={evidenceFile} role={role} initialAsset={disposalStart} initialIncident={incidentStart} onIncidentPhotos={viewReportPhoto} onPreview={previewDocument} onPhotos={id=>{void viewDisposalPhotos(id)}} onDone={load}/>}
  {page==='Revaluasi'&&role==='admin'&&<RevaluationPanel api={api}/>}
 {page==='Penyusutan'&&role==='admin'&&<MovementPanel api={api} units={units}/>}
 {page==='Penyusutan'&&role==='admin'&&<details className="legacy-ledger"><summary>Simulasi penyusutan sebelumnya</summary><section className="depreciation"><div className="simulation-note"><p className="eyebrow">SIMULASI · BUKAN KEBIJAKAN RESMI WBL</p><h2>Buku penyusutan</h2><p>Periode terkunci tidak bisa dihitung ulang.</p><div className="row-actions"><label>Periode<input type="month" min="2026-11" value={periodInput} onChange={e=>setPeriodInput(e.target.value)}/></label><button className="primary" onClick={generatePeriod}>Hitung periode</button></div></div><div className="list-head"><h2>Riwayat periode</h2></div><div className="work-list">{periods.map(p=><article key={p.id}><div><p className="eyebrow">{p.locked?'TERKUNCI':'TERBUKA'}</p><h2>{p.period}</h2><p>{p.entries} aset · Beban {rupiah(p.charge)}</p></div>{!p.locked&&<button onClick={()=>lockPeriod(p.id)}>Kunci</button>}</article>)}{periods.length===0&&<p>Belum ada periode penyusutan.</p>}</div><div className="list-head"><h2>Kebijakan simulasi</h2><button className="primary" onClick={()=>setPolicyOpen(true)}><Plus size={16}/> Versi baru</button></div><div className="table-scroll"><table><thead><tr><th>Kategori</th><th>Versi</th><th>Metode</th><th>Umur manfaat</th><th>Residu</th><th>Berlaku</th></tr></thead><tbody>{policies.map(p=><tr key={p.id}><td>{p.category}</td><td>{p.version}</td><td>{p.method}</td><td>{p.life_months??'—'} bulan</td><td>{rupiah(p.residual)}</td><td>{p.effective_on}</td></tr>)}</tbody></table></div></section></details>}
 {page==='Laporan insiden'&&<OperationRegister remote={{api,path:'/registers/incidents',download:evidenceFile,refresh:reports}} title="Daftar insiden" items={reports} loading={loading} searchText={r=>[r.location,r.description,r.status,r.urgency].join(' ')} columns={[
  {name:'Lokasi dan kejadian',render:r=><><strong>{r.location}</strong><p>{r.description}</p></>},
  {name:'Status',render:r=>label(r.status)},{name:'Urgensi',render:r=>label(r.urgency)},{name:'Dilaporkan',render:r=>localDate(r.created_at)},
  {name:'Tindakan',render:r=><div className="row-actions">{r.has_photo&&<button onClick={()=>viewReportPhoto(r.id)}>Lihat foto</button>}{r.status==='diterima'&&r.asset_id&&(r.incident_type==='loss'||(r.incident_type==='damage'&&r.has_photo))&&<button onClick={()=>void startIncidentDisposal(r)}>Ajukan disposal</button>}{r.status==='baru'&&<><button onClick={()=>review(r,true)}>Terima laporan</button><button onClick={()=>review(r,false)}>Tolak</button></>}</div>}
 ]}/>}
 {page==='Perawatan'&&<MaintenanceWorkspace api={api} download={evidenceFile} units={units} orders={orders} plans={plans} onSaved={load} onStatus={changeOrder} onAsset={id=>goAssetPath('/assets/'+id)}/>}
 {page==='Dokumen'&&<><DocumentBrowser key={docRevision} api={api} onCreate={()=>setDocOpen(true)} onPreview={(id,version)=>void previewDocument(id,version)}/>{preview&&<section className="document-preview"><button onClick={closePreview}>Tutup pratinjau</button><a href={preview} download="dokumen">Unduh dokumen</a><iframe title="Pratinjau dokumen" src={preview}/></section>}</>}
 {page==='Notifikasi'&&role==='admin'&&<WorkerMonitor api={api}/>}
 {page==='Notifikasi'&&<OperationRegister remote={{api,path:'/registers/notifications',download:evidenceFile,refresh:notices}} title="Kotak masuk" items={notices} loading={loading} searchText={n=>n.title+' '+n.body} columns={[
  {name:'Pemberitahuan',render:n=><><strong>{n.title}</strong><p>{n.body}</p></>},{name:'Diterima',render:n=>localDate(n.created_at,true)},
  {name:'Status',render:n=>n.read_at?'Sudah dibaca':<button onClick={()=>readNotice(n.id)}>Tandai sudah dibaca</button>}
 ]}/>}
 {assetRoute&&<div className="full-record"><h1 className="sr-only">{assetRoute[2]?'Ubah aset':'Detail aset'}</h1><AssetRecordPage key={assetPath+':'+recordRevision} id={assetRoute[1]} editing={!!assetRoute[2]} onMove={transferAsset} api={api} go={goAssetPath} admin={role==='admin'} getFile={evidenceFile} vehicle={role==='admin'?<VehicleDocuments asset={assetRoute[1]} api={api} download={evidenceFile}/>:undefined} onBack={()=>navigation.run(()=>{applyAssetPath('/');setDetail(null);void load()})}/></div>}
 </section></React.Suspense></main>
 <React.Suspense fallback={<p role="status">Memuat detail…</p>}>
 <ActionDialog config={action} onClose={()=>setAction(null)}/>
 {page==='Disposal'&&preview&&<div className="overlay document-modal" onMouseDown={closePreview}><div className="document-modal-content" role="dialog" aria-modal="true" aria-label="Pratinjau dokumen disposal" onMouseDown={event=>event.stopPropagation()}><div><strong>Dokumen pendukung</strong><div><a href={preview} download={'bukti-disposal'+(previewMime==='application/pdf'?'.pdf':previewMime==='image/png'?'.png':'.jpg')}>Unduh</a><button onClick={closePreview}>Tutup</button></div></div><iframe title="Pratinjau dokumen disposal" src={preview}/></div></div>}
  <Dialog.Root open={commandOpen} onOpenChange={setCommandOpen}><Dialog.Portal><Dialog.Backdrop className="command-backdrop"/><div className="command-viewport"><Dialog.Popup className="command-dialog" aria-label="Cari halaman atau aset"><div className="command-input"><Search size={21}/><input autoFocus aria-label="Cari aset atau buka modul" placeholder="Cari aset atau buka modul…" value={commandQuery} onChange={e=>setCommandQuery(e.target.value)}/><button aria-label="Tutup pencarian" onClick={()=>setCommandOpen(false)}><X size={18}/></button></div>{commandQuery.length>1&&<button className="command-result" onClick={()=>{navigate('Inventaris');setQuery(commandQuery);setCommandOpen(false)}}><Search size={18}/> Cari “{commandQuery}” di inventaris <ChevronRight size={16}/></button>}{commandAssets.map(asset=><button className="command-result" key={asset.id} onClick={()=>{navigate('Inventaris');setDetail(asset);setCommandOpen(false);setCommandQuery('')}}><Package size={18}/><span>{asset.name} · {asset.inventory_no}</span><ChevronRight size={16}/></button>)}{commandFeedback&&<p role="status">{commandFeedback}</p>}<div className="command-section">Halaman</div>{visibleNav.filter(([label])=>label.toLowerCase().includes(commandQuery.toLowerCase())).map(([label,Icon])=><button key={label} className="command-result" onClick={()=>{navigate(label);setCommandOpen(false);setCommandQuery('')}}><Icon size={18}/>{label}<ChevronRight size={16}/></button>)}<div className="command-footer"><Command size={14}/> Ctrl/Cmd + K untuk membuka · Esc untuk menutup</div></Dialog.Popup></div></Dialog.Portal></Dialog.Root>
 {gallery && <EvidenceGallery key={gallery} path={gallery} read={api} getFile={evidenceFile} onClose={()=>setGallery('')}/>}
 {detail&&!assetRoute&&<AssetDetail key={detail.id} asset={detail} record={registration} photo={assetImage} qr={qrData} onOpenPage={()=>goAssetPath('/assets/'+detail.id)}
  busy={recordBusy} error={recordError||error} onClose={()=>setDetail(null)} onEdit={editAsset}
  onMove={()=>transferAsset()} onArchive={startDisposal} onDocument={()=>{setDocAsset(detail);setDocOpen(true)}} getHistory={transferHistory}
  vehicle={detail.kind==='vehicle'?<><VehicleRenewals id={detail.id}/>{role==='admin'&&<VehicleDocuments key={detail.id} asset={detail.id} api={api} download={evidenceFile}/>}</>:undefined}/>}
 {open&&<AssetRegistration api={api} units={units} onClose={()=>setOpen(false)} onSaved={()=>{setOpen(false);if(page==='Inventaris'&&!query&&!unitFilter&&assetPageNumber===1){void load()}else navigate('Inventaris')}}/>}
 {docOpen&&<div className="overlay" onMouseDown={()=>{if(!documentBusy){setDocOpen(false);setDocAsset(null)}}}><form className="drawer" onMouseDown={e=>e.stopPropagation()} onSubmit={saveDocument}><button disabled={documentBusy} type="button" className="close" onClick={()=>{setDocOpen(false);setDocAsset(null)}} aria-label="Tutup form">×</button><h2>Tambah dokumen</h2>{docAsset&&<p>Untuk aset <strong>{docAsset.name}</strong> · {docAsset.inventory_no}</p>}{docAsset&&<label>Nomor dokumen<Input nativeInput value={docForm.number} onChange={e=>setDocForm({...docForm,number:e.target.value})}/></label>}<label>Nama dokumen<Input nativeInput required value={docForm.title} onChange={e=>setDocForm({...docForm,title:e.target.value})}/></label><label>Jenis dokumen<select value={docForm.category} onChange={e=>setDocForm({...docForm,category:e.target.value})}><option value="surat_masuk">Surat masuk</option><option value="surat_keluar">Surat keluar</option><option value="kontrak">Kontrak</option><option value="legalitas">Legalitas</option><option value="berita_acara">Berita acara</option></select></label><label>Departemen<select required={!docAsset} value={docDepartment} onChange={e=>setDocDepartment(e.target.value)}><option value="">Pilih departemen</option>{['Developer','Estate','CNC','Ewalk','Pentacity'].map(name=><option key={name}>{name}</option>)}</select></label><label>Klasifikasi<select value={docForm.sensitivity} onChange={e=>setDocForm({...docForm,sensitivity:e.target.value})}><option value="internal">Internal</option>{role==='admin'&&<option value="sensitive">Sensitif</option>}</select></label>{docAsset&&<label>Berlaku sampai<Input nativeInput type="date" value={docForm.expires_on} onChange={e=>setDocForm({...docForm,expires_on:e.target.value})}/></label>}<label>File PDF, JPEG, atau PNG<Input nativeInput required type="file" accept=".pdf,.jpg,.jpeg,.png" onChange={e=>setDocFile(e.target.files?.[0]||null)}/></label>{error&&<p role="alert" className="error">{error}</p>}<Button type="submit" loading={documentBusy}>Simpan dokumen</Button></form></div>}
 {policyOpen&&<div className="overlay" onMouseDown={()=>setPolicyOpen(false)}><form className="drawer" onMouseDown={e=>e.stopPropagation()} onSubmit={savePolicy}><button type="button" className="close" onClick={()=>setPolicyOpen(false)} aria-label="Tutup kebijakan">×</button><h2>Versi kebijakan simulasi</h2><p>Berlaku setelah periode terakhir yang dikunci.</p><label>Kategori<select required value={policyForm.category_id} onChange={e=>setPolicyForm({...policyForm,category_id:e.target.value})}><option value="">Pilih kategori</option>{categories.map(c=><option key={c.id} value={c.id}>{c.name}</option>)}</select></label><label>Metode<select value={policyForm.method} onChange={e=>setPolicyForm({...policyForm,method:e.target.value})}><option value="straight_line">Garis lurus</option><option value="declining">Saldo menurun</option><option value="double_declining">Saldo menurun ganda</option><option value="none">Tanpa penyusutan</option></select></label>{policyForm.method!=='none'&&<label>Umur manfaat (bulan)<input required type="number" min="1" value={policyForm.life_months} onChange={e=>setPolicyForm({...policyForm,life_months:e.target.value})}/></label>}<label>Nilai residu (Rp)<input required inputMode="decimal" value={policyForm.residual} onChange={e=>setPolicyForm({...policyForm,residual:e.target.value})}/></label><label>Berlaku mulai<input required type="date" value={policyForm.effective_on} onChange={e=>setPolicyForm({...policyForm,effective_on:e.target.value})}/></label>{error&&<p className="error" role="alert">{error}</p>}<button className="primary">Simpan versi simulasi</button></form></div>}
 </React.Suspense></div>;
}
createRoot(document.getElementById('root')!).render(<NavigationGuardProvider><App/></NavigationGuardProvider>);
