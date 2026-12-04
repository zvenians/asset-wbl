import {photoPurposes} from './components/EvidenceGallery';
import {Facts,RecordHeader} from './components/RecordLayout';
import {DisposalStatement} from './components/DisposalStatement';
import {DecisionTimeline} from './components/DecisionTimeline';
import {rupiah,localDate} from './format';
import {DisposalAnalytics} from './components/DisposalAnalytics';
import {DisposalGroupDetail} from './components/DisposalGroupDetail';
import {Tabs,TabsList,TabsTab,TabsPanel} from './components/coss/tabs';
import {EvidenceUpload} from './components/EvidenceUpload';
import {useEffect,useState} from 'react';
import type {FormEvent} from 'react';
import {ArrowRight,FileText,Search} from 'lucide-react';
import type {Asset} from './inventory';
import {Badge} from './components/coss/badge';
import {Button} from './components/coss/button';

type API=(path:string,options?:RequestInit)=>Promise<any>;
type Evidence={documents:{id:string;title:string;version_id:string;category:string}[];reports:{id:string;description:string;has_photo:boolean;incident_type:string;status:string}[]};
export type Request={group_no:string|null;available_actions:string[];id:string;asset_id:string;requested_by:string;inventory_no:string;asset:string;reason:string;status:string;explanation:string;recommendation:string;estimated_proceeds:string|null;disposal_method:string|null;actual_proceeds:string|null;request_no:string;created_at:string;review_note:string;document_count:number;report_id:string|null;effective_on:string|null;realized_on:string|null};
type Detail={group?:{id?:string;number:string;total:number;completed:number;open:number};unit:string;department:string|null;applicant:string;financial_projection?:Record<string,string|null>|null;financial_snapshot?:Record<string,string|null>|null;approved_documents:{event_id:string;id:string;title:string;version_id:string;at:string;version_no:number}[];documents:{id:string;title:string;version_id:string|null}[];events:{id:string;role:string|null;from:string|null;to:string;note:string;at:string;actor:string}[]};
type DisposalPhoto={purpose:string|null;id:string;caption:string;filename:string;created_at:string};
const statuses:Record<string,string>={draft:'Draf',submitted:'Menunggu pemeriksaan',accounting:'Review Accounting',pending_approval:'Menunggu persetujuan',revision:'Perlu revisi',rejected:'Ditolak',approved:'Disetujui, belum direalisasi',completed:'Selesai',cancelled:'Dibatalkan'};
const reasons:Record<string,string>={rusak_berat:'Rusak berat',hilang:'Hilang',tidak_layak:'Tidak layak digunakan',tidak_ekonomis:'Tidak ekonomis diperbaiki',usang:'Usang',dijual:'Dijual',dimusnahkan:'Dimusnahkan',dipindahtangankan:'Dipindahtangankan keluar',lainnya:'Lainnya',rusak:'Rusak (data lama)',hibah:'Hibah (data lama)'};
const methods:Record<string,string>={dijual:'Dijual',dimusnahkan:'Dimusnahkan',hibah:'Hibah',dihapuskan:'Dihapuskan',lainnya:'Lainnya'};
const actions:Record<string,string>={verify:'Verifikasi aset',account:'Selesaikan review Accounting',approve:'Setujui',request_revision:'Minta revisi',reject:'Tolak',resubmit:'Kirim ulang',complete:'Realisasikan',cancel:'Batalkan'};
const documentCategories:Record<string,string>={berita_acara_kerusakan:'Berita acara kerusakan',berita_acara_kehilangan:'Berita acara kehilangan',hasil_pemeriksaan_teknis:'Hasil pemeriksaan teknis',berita_acara_penghapusan:'Berita acara penghapusan',dokumen_persetujuan:'Dokumen persetujuan',berita_acara_pemusnahan:'Berita acara pemusnahan',dokumen_penjualan:'Dokumen penjualan',dokumen_serah_terima:'Dokumen serah terima',dokumen_lainnya:'Dokumen lainnya'};
export function DisposalPanel({api,role,units,initialAsset,initialIncident,onIncidentPhotos,onPreview,onPhotos,onDone}:{api:API;role:string;units:{id:string;name:string}[];initialAsset:Asset|null;initialIncident:{id:string;asset_id:string|null;incident_type:string;description:string}|null;onIncidentPhotos:(id:string)=>void;onPreview:(id:string,version:string)=>void;onPhotos:(id:string)=>void;onDone:()=>void}) {
 const [items,setItems]=useState<Request[]>([]),[total,setTotal]=useState(0),[pageNumber,setPageNumber]=useState(1),[filterStatus,setFilterStatus]=useState(''),[filterQuery,setFilterQuery]=useState('');
 const [userID,setUserID]=useState('');
 const [busy,setBusy]=useState(false),[error,setError]=useState(''),[notice,setNotice]=useState('');
 const [asset,setAsset]=useState<Asset|null>(initialAsset),[search,setSearch]=useState(''),[options,setOptions]=useState<Asset[]>([]);
 const [reason,setReason]=useState(initialIncident?.incident_type==='loss'?'hilang':'rusak_berat'),[explanation,setExplanation]=useState(initialIncident?.description??''),[recommendation,setRecommendation]=useState(''),[estimate,setEstimate]=useState(''),[evidence,setEvidence]=useState<Evidence>({documents:[],reports:[]});
 const [documents,setDocuments]=useState<string[]>([]),[report,setReport]=useState('');
 const [selected,setSelected]=useState<Request|null>(null),[detail,setDetail]=useState<Detail|null>(null);
 const [groupID,setGroupID]=useState<string|null>(null);
 const [photos,setPhotos]=useState<DisposalPhoto[]>([]);
 const [costs,setCosts]=useState('');
 const [realizationVersions,setRealizationVersions]=useState<string[]>([]);
 const [action,setAction]=useState(''),[note,setNote]=useState(''),[effective,setEffective]=useState(''),[method,setMethod]=useState(''),[actual,setActual]=useState('');
 const [revision,setRevision]=useState({reason:'rusak_berat',explanation:'',recommendation:'',estimated_proceeds:'',report_id:''}),[revisionDocs,setRevisionDocs]=useState<string[]>([]),[revisionEvidence,setRevisionEvidence]=useState<Evidence>({documents:[],reports:[]});
 async function refresh(){try{const result:{items:Request[];total:number}=await api('/disposals?page='+pageNumber+'&q='+encodeURIComponent(filterQuery)+'&status='+filterStatus);setItems(result.items);setTotal(result.total);return result}catch(e){setError((e as Error).message)}}
 function documentUpload(assetID:string,mode:'application'|'revision'|'realization') {
  const isNew=mode==='application';
  const reasonValue=isNew?reason:revision.reason;
  const selectedCount=isNew?documents.length:mode==='revision'?revisionDocs.length:realizationVersions.length;
  return <EvidenceUpload key={mode+'-'+(isNew?assetID:selected?.id)} api={api} assetID={assetID} categories={documentCategories}
    defaultCategory={mode==='realization'?'berita_acara_penghapusan':reasonValue==='hilang'?'berita_acara_kehilangan':'berita_acara_kerusakan'}
    remaining={12-selectedCount} onSaved={async(id,signal)=>{
      const updated:Evidence=await api('/assets/'+assetID+'/disposal-evidence',{signal});
      if(signal.aborted)return;
      if(isNew){setEvidence(updated);setDocuments(current=>[...current,id])}
      else {setRevisionEvidence(updated);if(mode==='revision')setRevisionDocs(current=>[...current,id]);
       else{const doc=updated.documents.find(d=>d.id===id);if(doc)setRealizationVersions(current=>[...current,doc.version_id])}}
    }}/>;
 }
 useEffect(()=>{if(selected)document.getElementById('disposal-review')?.focus()},[selected?.id]);
 useEffect(()=>{void refresh()},[pageNumber,filterQuery,filterStatus]);
 useEffect(()=>{api('/auth/me').then((user:{ID:string})=>setUserID(user.ID)).catch((e:Error)=>setError(e.message))},[]);
 useEffect(()=>{if(initialAsset)setAsset(initialAsset)},[initialAsset]);
 useEffect(()=>{setEvidence({documents:[],reports:[]});setDocuments([]);setReport('');if(!asset)return;
  let active=true;api('/assets/'+asset.id+'/disposal-evidence').then((data:Evidence)=>{if(active){setEvidence(data);if(initialIncident?.asset_id===asset.id&&data.reports.some(r=>r.id===initialIncident.id))setReport(initialIncident.id)}}).catch((e:Error)=>{if(active)setError(e.message)});
  return()=>{active=false};
 },[asset?.id]);
 useEffect(()=>{if(search.trim().length<2){setOptions([]);return}
  let active=true;const timer=window.setTimeout(()=>api('/assets?q='+encodeURIComponent(search.trim())).then((result:{items:Asset[]})=>{if(active)setOptions(result.items)}).catch((e:Error)=>{if(active)setError(e.message)}),250);
  return()=>{active=false;clearTimeout(timer)};
 },[search]);
 useEffect(()=>{setDetail(null);setCosts('');setActual('');setMethod('');setEffective('');setRealizationVersions([]);setRevisionDocs([]);setRevisionEvidence({documents:[],reports:[]});if(!selected)return;let active=true;
  setPhotos([]);api('/disposals/'+selected.id+'/photos').then((data:DisposalPhoto[])=>{if(active)setPhotos(data)}).catch((cause:Error)=>{if(active)setError(cause.message)});
  setRevision({reason:selected.reason,explanation:selected.explanation,recommendation:selected.recommendation,estimated_proceeds:selected.estimated_proceeds||'',report_id:selected.report_id||''});
  api('/disposals/'+selected.id).then((data:Detail)=>{if(active){setDetail(data);setRevisionDocs(data.documents.map(doc=>doc.id))}}).catch((e:Error)=>{if(active)setError(e.message)});
  api('/assets/'+selected.asset_id+'/disposal-evidence').then((data:Evidence)=>{if(active)setRevisionEvidence(data)}).catch((e:Error)=>{if(active)setError(e.message)});
  return()=>{active=false};
 },[selected?.id,selected?.status]);
 async function create(e:FormEvent,draft=false){e.preventDefault();if(!asset||busy)return;setBusy(true);setError('');setNotice('');
  try{
   const created:{id:string}=await api('/disposals',{method:'POST',body:JSON.stringify({draft,asset_id:asset.id,reason,explanation,recommendation,estimated_proceeds:estimate||null,document_ids:documents,report_id:report||null})});
   setNotice(draft?'Draf tersimpan. Anda dapat melanjutkannya dari riwayat pengajuan.':'Pengajuan terkirim untuk diperiksa.');
   setAsset(null);setExplanation('');setRecommendation('');setEstimate('');setSearch('');const updated=await refresh();setSelected(updated?.items.find(item=>item.id===created.id)??null);
  }catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 async function saveRevision(e:FormEvent,submitDraft=false){e.preventDefault();if(!selected||busy)return;
  setBusy(true);setError('');setNotice('');
  try{await api('/disposals/'+selected.id+(selected.status==='draft'?'/draft':''),{method:selected.status==='draft'?'PUT':'PATCH',body:JSON.stringify({draft:!submitDraft,asset_id:selected.asset_id,...revision,estimated_proceeds:revision.estimated_proceeds||null,report_id:revision.report_id||null,document_ids:revisionDocs})});
   setNotice(selected.status==='draft'?(submitDraft?'Pengajuan terkirim untuk diperiksa.':'Draf tersimpan.'):'Perubahan tersimpan. Buka lagi pengajuan untuk mengirim ulang.');
   setSelected(null);await refresh();
  }catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 async function transition(e:FormEvent){e.preventDefault();if(!selected||!action||busy)return;
  setBusy(true);setError('');setNotice('');
  try{await api('/disposals/'+selected.id+'/transition',{method:'POST',body:JSON.stringify({action,note,costs:costs||null,realization_versions:realizationVersions,effective_on:effective,method,actual_proceeds:actual||null})});
   setNotice('Status pengajuan berhasil diperbarui.');setSelected(null);setAction('');setNote('');setEffective('');setMethod('');setActual('');
   await refresh();if(action==='complete')onDone();
  }catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 if(groupID)return <div className="disposal-page"><DisposalGroupDetail api={api} groupID={groupID} statuses={statuses} actions={actions} onPreview={onPreview}
  onBack={()=>{setGroupID(null);requestAnimationFrame(()=>document.getElementById('disposal-group-open')?.focus())}}
  onOpen={member=>{setGroupID(null);setSelected(member);setAction('');setNote('');requestAnimationFrame(()=>document.getElementById('disposal-review')?.focus())}}/></div>;
 return <div className="disposal-page">
  <Tabs defaultValue="requests"><TabsList aria-label="Tampilan disposal"><TabsTab value="requests">Pengajuan</TabsTab><TabsTab value="analytics">Analisis</TabsTab></TabsList>
  <TabsPanel value="analytics"><DisposalAnalytics read={api} units={units} reasons={reasons} statuses={statuses}/></TabsPanel>
  <TabsPanel value="requests">
  {error&&<p className="error" role="alert">{error}</p>}{notice&&<p className="disposal-success" role="status">{notice}</p>}
  {selected&&<section className="disposal-review" id="disposal-review" tabIndex={-1} aria-label="Detail pengajuan" key={selected.id}><RecordHeader reference={selected.request_no} title={selected.asset} status={<Badge variant="secondary">{statuses[selected.status]}</Badge>}>
    <span className="mono">{selected.inventory_no}</span>{detail?.group&&<p>{detail.group.number} · {detail.group.total} aset terlihat · {detail.group.completed} selesai · {detail.group.open} sedang diproses <Button id="disposal-group-open" type="button" variant="outline" onClick={()=>setGroupID(detail.group!.id??detail.group!.number)}>Buka kelompok<ArrowRight size={15}/></Button></p>}
  </RecordHeader>
  <Tabs defaultValue="workflow"><TabsList aria-label="Bagian pengajuan"><TabsTab value="workflow">Ringkasan</TabsTab><TabsTab value="evidence">Dokumen dan foto</TabsTab>{(detail?.financial_snapshot||detail?.financial_projection)&&<TabsTab value="finance">{detail.financial_snapshot?'Snapshot realisasi':'Proyeksi peninjauan'}</TabsTab>}<TabsTab value="history">Riwayat</TabsTab></TabsList>
  <TabsPanel value="evidence"><div className="record-evidence-grid">
   <div className="disposal-evidence"><h4>Bukti terhubung</h4>{detail?.documents.map(doc=>doc.version_id ? <button key={doc.id} type="button" onClick={()=>onPreview(doc.id,doc.version_id!)}><FileText size={16}/>{doc.title}</button> : <p key={doc.id}>{doc.title} · Versi perlu diverifikasi</p>)}</div>
   <div className="disposal-photos"><div><h4>Foto bukti</h4>{selected.report_id&&<button type="button" onClick={()=>onIncidentPhotos(selected.report_id!)}>Foto laporan insiden</button>}{photos.length>0&&<button type="button" onClick={()=>onPhotos(selected.id)}>Lihat {photos.length} foto</button>}</div>{photos.length===0&&<p>Belum ada foto tambahan pada pengajuan ini.</p>}{photos.map(photo=><p key={photo.id}>{photo.caption||photo.filename}<small>{photo.purpose && photoPurposes[photo.purpose]+' · '}{new Date(photo.created_at).toLocaleString('id-ID',{timeZone:'Asia/Makassar'})}</small></p>)}{((selected.requested_by===userID&&['draft','submitted','revision'].includes(selected.status))||selected.available_actions.includes('complete'))&&<EvidenceUpload realization={selected.status==='approved'} key={selected.id+'-'+selected.status} requestID={selected.id} assetID={selected.asset_id} api={api} categories={documentCategories} defaultCategory="" remaining={20-photos.length}
 onSaved={async(_,signal)=>{const list=await api('/disposals/'+selected.id+'/photos',{signal});if(!signal.aborted)setPhotos(list)}}/>}</div>
   {Boolean(detail?.approved_documents?.length)&&<div className="disposal-evidence"><h4>Dokumen keputusan</h4>{detail?.approved_documents.map(doc=><button key={doc.at+doc.id} type="button" onClick={()=>onPreview(doc.id,doc.version_id)}>{doc.title} · Versi {doc.version_no} · {new Date(doc.at).toLocaleDateString('id-ID')}</button>)}</div>}
  </div></TabsPanel>
  {(detail?.financial_snapshot||detail?.financial_projection)&&<TabsPanel value="finance">
   {detail.financial_snapshot?<>
    <p>Snapshot realisasi final · Catatan historis yang tidak dapat diubah.</p>
    <DisposalStatement snapshot={detail.financial_snapshot}/>
   </>:<section className="record-statement" aria-label="Proyeksi peninjauan">
    <header><h3>Proyeksi peninjauan</h3><span>Simulasi · {localDate(detail.financial_projection!.effective_on)}</span></header>
    <p>Nilai untuk peninjauan saat ini, bukan catatan historis realisasi. Nilai final dicatat saat disposal direalisasikan.</p>
    <div className="statement-balances">
     <div><span>Harga perolehan</span><strong>{rupiah(detail.financial_projection!.acquisition)}</strong></div>
     <div><span>Proyeksi nilai buku</span><strong>{rupiah(detail.financial_projection!.book_value)}</strong></div>
    </div>
    <Facts items={Object.entries({basis:'Dasar penyusutan',accumulated:'Akumulasi penyusutan',residual:'Nilai residu',revaluation_delta:'Penyesuaian revaluasi'})
     .map(([key,label])=>[label,rupiah(detail.financial_projection![key])])}/>
    <footer>Kebijakan nilai awal bulan · <code>{detail.financial_projection!.policy_version}</code></footer>
   </section>}
  </TabsPanel>}
  <TabsPanel value="history">{detail&&<DecisionTimeline labels={statuses} events={detail.events} documents={detail.approved_documents} open={onPreview}/>}</TabsPanel>
  <TabsPanel value="workflow"><div className="workflow-summary"><section><h3>Pengajuan</h3><p>{selected.explanation||'Uraian belum diisi.'}</p>{selected.recommendation&&<p>{selected.recommendation}</p>}</section>
  <Facts items={[[ 'Unit bisnis',detail?.unit],['Departemen',detail?.department],['Pemohon',detail?.applicant],['Tanggal pengajuan',localDate(selected.created_at)],['Alasan',reasons[selected.reason]],...(selected.disposal_method?[['Metode realisasi',methods[selected.disposal_method]],['Hasil penjualan',rupiah(selected.actual_proceeds)]] as [string,string][]:[])]}/></div>
   {['draft','revision'].includes(selected.status)&&selected.requested_by===userID&&detail&&<form className="disposal-revision" onSubmit={e=>saveRevision(e,selected.status==='draft')}><h4>{selected.status==='draft'?'Lanjutkan draf':'Perbaiki pengajuan'}</h4>
    <label>Alasan<select value={revision.reason} onChange={e=>{setRevision({...revision,reason:e.target.value})}}>{Object.entries(reasons).map(([value,title])=><option value={value} key={value}>{title}</option>)}</select></label>
    <label>Uraian<textarea required minLength={12} maxLength={4000} value={revision.explanation} onChange={e=>setRevision({...revision,explanation:e.target.value})}/></label>
    <label>Rekomendasi<textarea maxLength={2000} value={revision.recommendation} onChange={e=>setRevision({...revision,recommendation:e.target.value})}/></label>
    <label>Estimasi hasil penjualan (Rp, jika ada)<input inputMode="decimal" pattern="[0-9]+(\.[0-9]{1,2})?" value={revision.estimated_proceeds} onChange={e=>setRevision({...revision,estimated_proceeds:e.target.value})}/></label>
    <fieldset><legend>Dokumen aset</legend>{revisionEvidence.documents.map(doc=><label className="disposal-check" key={doc.id}><input type="checkbox" checked={revisionDocs.includes(doc.id)} onChange={e=>setRevisionDocs(prev=>e.target.checked?[...prev,doc.id]:prev.filter(id=>id!==doc.id))}/>{doc.title}</label>)}</fieldset>
    {documentUpload(selected.asset_id,'revision')}
    {['rusak','rusak_berat','hilang'].includes(revision.reason)&&<label>{revision.reason==='hilang'?'Laporan kehilangan':'Laporan dengan foto kerusakan'}<select required value={revision.report_id} onChange={e=>setRevision({...revision,report_id:e.target.value})}><option value="">Pilih laporan</option>{revisionEvidence.reports.filter(report=>revision.reason==='hilang'?(report.incident_type==='loss'&&report.status==='diterima'):(report.incident_type==='damage'&&report.has_photo)).map(report=><option key={report.id} value={report.id}>{report.description.slice(0,80)}</option>)}</select></label>}
     {selected.status==='draft'&&<Button type="button" variant="outline" disabled={busy} onClick={e=>saveRevision(e)}>Simpan draf</Button>}
    <button className="primary" disabled={busy||revisionDocs.length===0}>{selected.status==='draft'?'Kirim draf':'Simpan perbaikan'}</button></form>}
   {selected.available_actions.length>0&&<form onSubmit={transition} className="disposal-decision"><label>Tindakan<select required value={action} onChange={e=>setAction(e.target.value)}><option value="">Pilih tindakan</option>{selected.available_actions.map(value=><option key={value} value={value}>{actions[value]}</option>)}</select></label>{action&&<label>Catatan<textarea required={action!=='approve'} minLength={action==='approve'?0:8} maxLength={2000} value={note} onChange={e=>setNote(e.target.value)} placeholder="Tulis alasan keputusan atau hasil realisasi"/></label>}{action==='complete'&&<><fieldset><legend>Bukti realisasi</legend>{documentUpload(selected.asset_id,'realization')}{revisionEvidence.documents.map(doc=><label className="disposal-check" key={doc.version_id}><input type="checkbox" checked={realizationVersions.includes(doc.version_id)} onChange={e=>setRealizationVersions(current=>e.target.checked?[...current,doc.version_id]:current.filter(id=>id!==doc.version_id))}/>{doc.title} · {documentCategories[doc.category]??doc.category}</label>)}</fieldset><label>Tanggal efektif<input type="date" required max={new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Makassar',year:'numeric',month:'2-digit',day:'2-digit'}).format(new Date())} value={effective} onChange={e=>setEffective(e.target.value)}/></label><label>Metode disposal<select required value={method} onChange={e=>setMethod(e.target.value)}><option value="">Pilih metode</option>{Object.entries(methods).map(([key,value])=><option key={key} value={key}>{value}</option>)}</select></label><label>Biaya disposal (Rp)<input inputMode="decimal" value={costs} onChange={e=>setCosts(e.target.value)}/></label><label>Hasil aktual (Rp)<input required={method==='dijual'} inputMode="decimal" pattern="[0-9]+(\.[0-9]{1,2})?" value={actual} onChange={e=>setActual(e.target.value)}/></label></>}<button className="primary" disabled={busy||!action}>{busy?'Menyimpan…':actions[action]||'Simpan'}</button></form>}
  </TabsPanel></Tabs></section>}
  <div className="disposal-layout"><form className="disposal-form" onSubmit={create}>
   <div className="disposal-section-heading"><h3>Ajukan aset</h3><p>Aset tetap aktif hingga realisasi selesai.</p></div>
   {asset?<div className="disposal-selected"><div><strong>{asset.name}</strong><small className="mono">{asset.inventory_no}</small></div><button type="button" onClick={()=>{setAsset(null);setExplanation('');setReport('')}}>Ganti</button></div>:
    <div className="disposal-asset-search"><label htmlFor="disposal-search">Cari nomor atau nama aset</label><div className="search"><Search size={17}/><input id="disposal-search" value={search} onChange={e=>setSearch(e.target.value)} placeholder="Minimal 2 karakter"/></div>{options.length>0&&<div className="disposal-options">{options.map(item=><button type="button" key={item.id} onClick={()=>{setAsset(item);setOptions([]);setSearch('')}}><strong>{item.name}</strong><span className="mono">{item.inventory_no}</span></button>)}</div>}</div>}
   <label>Alasan<select value={reason} onChange={e=>{setReason(e.target.value)}}>{Object.entries(reasons).map(([value,text])=><option value={value} key={value}>{text}</option>)}</select></label>
   <label>Uraian<input required minLength={12} maxLength={4000} value={explanation} onChange={e=>setExplanation(e.target.value)} placeholder="Apa yang terjadi pada aset ini?"/></label>
   <label>Rekomendasi tindakan<textarea maxLength={2000} value={recommendation} onChange={e=>setRecommendation(e.target.value)} placeholder="Langkah yang disarankan setelah pemeriksaan"/></label>
   <label>Estimasi hasil penjualan (Rp, jika ada)<input inputMode="decimal" pattern="[0-9]+(\.[0-9]{1,2})?" value={estimate} onChange={e=>setEstimate(e.target.value)}/></label>
   <fieldset><legend>Dokumen pendukung</legend>{evidence.documents.map(doc=><label className="disposal-check" key={doc.id}><input type="checkbox" checked={documents.includes(doc.id)} onChange={e=>setDocuments(prev=>e.target.checked?[...prev,doc.id]:prev.filter(id=>id!==doc.id))}/>{doc.title}</label>)}{asset&&evidence.documents.length===0&&<p className="disposal-hint">Belum ada dokumen dengan file yang terhubung ke aset ini.</p>}</fieldset>
   {asset&&documentUpload(asset.id,'application')}
   {['rusak','rusak_berat','hilang'].includes(reason)&&<label>{reason==='hilang'?'Laporan kehilangan':'Laporan dengan foto kerusakan'}<select required value={report} onChange={e=>setReport(e.target.value)}><option value="">Pilih laporan aset</option>{evidence.reports.filter(item=>reason==='hilang'?(item.incident_type==='loss'&&item.status==='diterima'):(item.incident_type==='damage'&&item.has_photo)).map(item=><option value={item.id} key={item.id}>{item.description.slice(0,80)}</option>)}</select></label>}
   <Button type="button" variant="outline" disabled={busy||!asset} onClick={e=>create(e,true)}>Simpan draf</Button>
   <Button type="submit" className="primary" loading={busy} disabled={!asset||documents.length===0}>Kirim pengajuan <ArrowRight size={16}/></Button>
  </form>
  <section className="disposal-register"><div className="disposal-section-heading"><h3>Riwayat pengajuan</h3><p>{total} pengajuan sesuai filter</p></div>
   <div className="disposal-filters"><label>Cari pengajuan<input type="search" value={filterQuery} placeholder="Nomor, aset, atau inventaris" onChange={e=>{setFilterQuery(e.target.value);setPageNumber(1)}}/></label><label>Status<select value={filterStatus} onChange={e=>{setFilterStatus(e.target.value);setPageNumber(1)}}><option value="">Semua status</option>{Object.entries(statuses).map(([key,value])=><option value={key} key={key}>{value}</option>)}</select></label></div>
   {items.length===0&&<p className="disposal-hint">Belum ada pengajuan disposal.</p>}
   {items.map(item=><button type="button" className={'disposal-row'+(selected?.id===item.id?' selected':'')} key={item.id} onClick={()=>{setSelected(item);setAction('');setNote('')}}><span><strong>{item.asset}</strong><small className="mono">{item.group_no&&item.group_no+' / '}{item.request_no} · {item.inventory_no} · {reasons[item.reason]}</small></span><Badge variant={item.status==='completed'?'success':item.status==='rejected'?'error':'secondary'} className={'disposal-status status-'+item.status}>{statuses[item.status]??item.status}</Badge><ArrowRight size={16}/></button>)}
   {total>25&&<div className="disposal-pagination"><span>Halaman {pageNumber} dari {Math.ceil(total/25)}</span><div><button type="button" disabled={pageNumber===1} onClick={()=>setPageNumber(p=>p-1)}>Sebelumnya</button><button type="button" disabled={pageNumber*25>=total} onClick={()=>setPageNumber(p=>p+1)}>Berikutnya</button></div></div>}
  </section></div>
 </TabsPanel></Tabs></div>;
}
