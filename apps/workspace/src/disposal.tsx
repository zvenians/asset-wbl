import {useEffect,useState} from 'react';
import type {FormEvent} from 'react';
import {Archive,ArrowRight,FileText,Search,ShieldCheck} from 'lucide-react';
import type {Asset} from './inventory';
import {Badge} from './components/coss/badge';
import {Button} from './components/coss/button';

type API=(path:string,options?:RequestInit)=>Promise<any>;
type Evidence={documents:{id:string;title:string}[];reports:{id:string;description:string;has_photo:boolean}[]};
type Request={id:string;asset_id:string;requested_by:string;inventory_no:string;asset:string;reason:string;status:string;explanation:string;recommendation:string;estimated_proceeds:string|null;disposal_method:string|null;actual_proceeds:string|null;request_no:string;created_at:string;review_note:string;document_count:number;report_id:string|null;effective_on:string|null;realized_on:string|null};
type Detail={documents:{id:string;title:string}[];events:{from:string|null;to:string;note:string;at:string;actor:string}[]};
type DisposalPhoto={id:string;caption:string;filename:string;created_at:string};
const statuses:Record<string,string>={submitted:'Menunggu pemeriksaan',revision:'Perlu revisi',rejected:'Ditolak',approved:'Disetujui, belum direalisasi',completed:'Selesai',cancelled:'Dibatalkan'};
const reasons:Record<string,string>={rusak_berat:'Rusak berat',hilang:'Hilang',tidak_layak:'Tidak layak digunakan',tidak_ekonomis:'Tidak ekonomis diperbaiki',usang:'Usang',dijual:'Dijual',dimusnahkan:'Dimusnahkan',dipindahtangankan:'Dipindahtangankan keluar',lainnya:'Lainnya',rusak:'Rusak (data lama)',hibah:'Hibah (data lama)'};
const methods:Record<string,string>={dijual:'Dijual',dimusnahkan:'Dimusnahkan',hibah:'Hibah',dihapuskan:'Dihapuskan',lainnya:'Lainnya'};
const actions:Record<string,string>={approve:'Setujui',request_revision:'Minta revisi',reject:'Tolak',resubmit:'Kirim ulang',complete:'Realisasikan',cancel:'Batalkan'};
const documentCategories:Record<string,string>={berita_acara_kerusakan:'Berita acara kerusakan',berita_acara_kehilangan:'Berita acara kehilangan',hasil_pemeriksaan_teknis:'Hasil pemeriksaan teknis',berita_acara_penghapusan:'Berita acara penghapusan',dokumen_persetujuan:'Dokumen persetujuan',berita_acara_pemusnahan:'Berita acara pemusnahan',dokumen_penjualan:'Dokumen penjualan',dokumen_serah_terima:'Dokumen serah terima',dokumen_lainnya:'Dokumen lainnya'};
export function DisposalPanel({api,role,initialAsset,onPreview,onPhotos,onDone}:{api:API;role:string;initialAsset:Asset|null;onPreview:(id:string)=>void;onPhotos:(id:string)=>void;onDone:()=>void}) {
 const [items,setItems]=useState<Request[]>([]),[total,setTotal]=useState(0),[pageNumber,setPageNumber]=useState(1),[filterStatus,setFilterStatus]=useState(''),[filterQuery,setFilterQuery]=useState('');
 const [userID,setUserID]=useState('');
 const [busy,setBusy]=useState(false),[error,setError]=useState(''),[notice,setNotice]=useState('');
 const [asset,setAsset]=useState<Asset|null>(initialAsset),[search,setSearch]=useState(''),[options,setOptions]=useState<Asset[]>([]);
 const [reason,setReason]=useState('rusak_berat'),[explanation,setExplanation]=useState(''),[recommendation,setRecommendation]=useState(''),[estimate,setEstimate]=useState(''),[evidence,setEvidence]=useState<Evidence>({documents:[],reports:[]});
 const [documents,setDocuments]=useState<string[]>([]),[report,setReport]=useState('');
 const [uploadTitle,setUploadTitle]=useState(''),[uploadCategory,setUploadCategory]=useState('berita_acara_kerusakan'),[uploadFile,setUploadFile]=useState<File|null>(null),[uploadBusy,setUploadBusy]=useState(false),[uploadKey,setUploadKey]=useState(0);
 const [selected,setSelected]=useState<Request|null>(null),[detail,setDetail]=useState<Detail|null>(null);
 const [photos,setPhotos]=useState<DisposalPhoto[]>([]),[photoFiles,setPhotoFiles]=useState<File[]>([]),[photoCaption,setPhotoCaption]=useState(''),[photoBusy,setPhotoBusy]=useState(false),[photoProgress,setPhotoProgress]=useState(0),[photoKey,setPhotoKey]=useState(0);
 const [action,setAction]=useState(''),[note,setNote]=useState(''),[effective,setEffective]=useState(''),[method,setMethod]=useState(''),[actual,setActual]=useState('');
 const [revision,setRevision]=useState({reason:'rusak_berat',explanation:'',recommendation:'',estimated_proceeds:'',report_id:''}),[revisionDocs,setRevisionDocs]=useState<string[]>([]),[revisionEvidence,setRevisionEvidence]=useState<Evidence>({documents:[],reports:[]});
 async function refresh(){try{const result:{items:Request[];total:number}=await api('/disposals?page='+pageNumber+'&q='+encodeURIComponent(filterQuery)+'&status='+filterStatus);setItems(result.items);setTotal(result.total);return result}catch(e){setError((e as Error).message)}}
 async function uploadPhotos(){if(!selected||photoBusy||photoFiles.length===0)return;setPhotoBusy(true);setPhotoProgress(0);setError('');try{for(const [index,file] of photoFiles.entries()){const body=new FormData();body.append('file',file);body.append('caption',photoCaption.trim());await api('/disposals/'+selected.id+'/photos',{method:'POST',body});setPhotoProgress(index+1);setPhotoFiles(current=>current.slice(1))}setPhotoCaption('');setPhotoKey(current=>current+1);setNotice('Foto bukti tersimpan secara privat.')}catch(cause){setError((cause as Error).message)}finally{setPhotos(await api('/disposals/'+selected.id+'/photos').catch(()=>[]));setPhotoBusy(false)}}
 async function uploadEvidence(assetID:string,revisionMode:boolean){if(!uploadFile||!uploadTitle.trim()||uploadBusy)return;setUploadBusy(true);setError('');setNotice('');try{const body=new FormData();body.append('metadata',JSON.stringify({title:uploadTitle.trim(),category:uploadCategory,sensitivity:'internal',asset_id:assetID}));body.append('file',uploadFile);const uploaded:{id:string}=await api('/documents',{method:'POST',body});const updated:Evidence=await api('/assets/'+assetID+'/disposal-evidence');if(revisionMode){setRevisionEvidence(updated);setRevisionDocs(current=>[...current,uploaded.id])}else{setEvidence(updated);setDocuments(current=>[...current,uploaded.id])}setUploadTitle('');setUploadFile(null);setUploadKey(current=>current+1);setNotice('Dokumen tersimpan sebagai file privat dan dipilih untuk pengajuan.')}catch(cause){setError((cause as Error).message)}finally{setUploadBusy(false)}}
 function uploadFields(assetID:string,revisionMode:boolean){return <div className="disposal-upload"><h4>Unggah dokumen pendukung</h4><label>Judul dokumen<input value={uploadTitle} maxLength={180} onChange={event=>setUploadTitle(event.target.value)}/></label><label>Kategori<select value={uploadCategory} onChange={event=>setUploadCategory(event.target.value)}>{Object.entries(documentCategories).map(([value,name])=><option key={value} value={value}>{name}</option>)}</select></label><label>File PDF atau foto (maks. 20 MB)<input key={uploadKey} type="file" accept=".pdf,.jpg,.jpeg,.png" onChange={event=>setUploadFile(event.target.files?.[0]||null)}/></label><Button type="button" variant="outline" loading={uploadBusy} disabled={!uploadFile||!uploadTitle.trim()||(revisionMode?revisionDocs.length:documents.length)>=12} onClick={()=>uploadEvidence(assetID,revisionMode)}>Unggah dan pilih dokumen</Button></div>}
 useEffect(()=>{void refresh()},[pageNumber,filterQuery,filterStatus]);
 useEffect(()=>{api('/auth/me').then((user:{ID:string})=>setUserID(user.ID)).catch((e:Error)=>setError(e.message))},[]);
 useEffect(()=>{if(initialAsset)setAsset(initialAsset)},[initialAsset]);
 useEffect(()=>{setEvidence({documents:[],reports:[]});setDocuments([]);setReport('');if(!asset)return;
  let active=true;api('/assets/'+asset.id+'/disposal-evidence').then((data:Evidence)=>{if(active)setEvidence(data)}).catch((e:Error)=>{if(active)setError(e.message)});
  return()=>{active=false};
 },[asset?.id]);
 useEffect(()=>{if(search.trim().length<2){setOptions([]);return}
  let active=true;const timer=window.setTimeout(()=>api('/assets?q='+encodeURIComponent(search.trim())).then((result:{items:Asset[]})=>{if(active)setOptions(result.items)}).catch((e:Error)=>{if(active)setError(e.message)}),250);
  return()=>{active=false;clearTimeout(timer)};
 },[search]);
 useEffect(()=>{setDetail(null);if(!selected)return;let active=true;
  setPhotos([]);api('/disposals/'+selected.id+'/photos').then((data:DisposalPhoto[])=>{if(active)setPhotos(data)}).catch((cause:Error)=>{if(active)setError(cause.message)});
  setRevision({reason:selected.reason,explanation:selected.explanation,recommendation:selected.recommendation,estimated_proceeds:selected.estimated_proceeds||'',report_id:selected.report_id||''});
  api('/disposals/'+selected.id).then((data:Detail)=>{if(active){setDetail(data);setRevisionDocs(data.documents.map(doc=>doc.id))}}).catch((e:Error)=>{if(active)setError(e.message)});
  api('/assets/'+selected.asset_id+'/disposal-evidence').then((data:Evidence)=>{if(active)setRevisionEvidence(data)}).catch((e:Error)=>{if(active)setError(e.message)});
  return()=>{active=false};
 },[selected?.id,selected?.status]);
 async function create(e:FormEvent){e.preventDefault();if(!asset||busy)return;setBusy(true);setError('');setNotice('');
  try{
   const created:{id:string}=await api('/disposals',{method:'POST',body:JSON.stringify({asset_id:asset.id,reason,explanation,recommendation,estimated_proceeds:estimate||null,document_ids:documents,report_id:report||null})});
   setNotice('Pengajuan tersimpan. Aset masih aktif sampai realisasi diselesaikan.');
   setAsset(null);setExplanation('');setRecommendation('');setEstimate('');setSearch('');const updated=await refresh();setSelected(updated?.items.find(item=>item.id===created.id)??null);
  }catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 async function saveRevision(e:FormEvent){e.preventDefault();if(!selected||busy)return;
  setBusy(true);setError('');setNotice('');
  try{await api('/disposals/'+selected.id,{method:'PATCH',body:JSON.stringify({...revision,estimated_proceeds:revision.estimated_proceeds||null,report_id:revision.report_id||null,document_ids:revisionDocs})});
   setNotice('Perubahan tersimpan. Buka lagi pengajuan untuk mengirim ulang.');
   setSelected(null);await refresh();
  }catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 async function transition(e:FormEvent){e.preventDefault();if(!selected||!action||busy)return;
  setBusy(true);setError('');setNotice('');
  try{await api('/disposals/'+selected.id+'/transition',{method:'POST',body:JSON.stringify({action,note,effective_on:effective,method,actual_proceeds:actual||null})});
   setNotice('Status pengajuan berhasil diperbarui.');setSelected(null);setAction('');setNote('');setEffective('');setMethod('');setActual('');
   await refresh();if(action==='complete')onDone();
  }catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 const possible=(item:Request)=>{
  if(!userID)return [];
  const own=item.requested_by===userID;
  if(item.status==='revision'&&own)return ['resubmit','cancel'];
  if(item.status==='submitted')return role==='admin'?(own?['cancel']:['approve','request_revision','reject']):(own?['cancel']:[]);
  if(item.status==='approved'&&role==='admin'&&!own)return ['complete'];
  return [];
 };
 return <div className="disposal-page">
  <section className="disposal-intro"><div><p className="eyebrow">SIKLUS HIDUP ASET</p><h2>Disposal</h2><p>Ajukan, periksa, lalu catat realisasi. Aset tetap aktif sampai proses selesai.</p></div><Archive size={30} strokeWidth={1.7} aria-hidden="true"/></section>
  {error&&<p className="error" role="alert">{error}</p>}{notice&&<p className="disposal-success" role="status">{notice}</p>}
  <div className="disposal-layout"><form className="disposal-form" onSubmit={create}>
   <div className="disposal-section-heading"><span>01 / PENGAJUAN</span><h3>Ajukan aset</h3></div>
   {asset?<div className="disposal-selected"><div><strong>{asset.name}</strong><small className="mono">{asset.inventory_no}</small></div><button type="button" onClick={()=>setAsset(null)}>Ganti</button></div>:
    <div className="disposal-asset-search"><label htmlFor="disposal-search">Cari nomor atau nama aset</label><div className="search"><Search size={17}/><input id="disposal-search" value={search} onChange={e=>setSearch(e.target.value)} placeholder="Minimal 2 karakter"/></div>{options.length>0&&<div className="disposal-options">{options.map(item=><button type="button" key={item.id} onClick={()=>{setAsset(item);setOptions([]);setSearch('')}}><strong>{item.name}</strong><span className="mono">{item.inventory_no}</span></button>)}</div>}</div>}
   <label>Alasan<select value={reason} onChange={e=>{setReason(e.target.value);if(e.target.value==='hilang')setUploadCategory('berita_acara_kehilangan');else if(e.target.value==='rusak'||e.target.value==='rusak_berat')setUploadCategory('berita_acara_kerusakan')}}>{Object.entries(reasons).map(([value,text])=><option value={value} key={value}>{text}</option>)}</select></label>
   <label>Uraian<input required minLength={12} maxLength={4000} value={explanation} onChange={e=>setExplanation(e.target.value)} placeholder="Apa yang terjadi pada aset ini?"/></label>
   <label>Rekomendasi tindakan<textarea maxLength={2000} value={recommendation} onChange={e=>setRecommendation(e.target.value)} placeholder="Langkah yang disarankan setelah pemeriksaan"/></label>
   <label>Estimasi hasil penjualan (Rp, jika ada)<input inputMode="decimal" pattern="[0-9]+(\.[0-9]{1,2})?" value={estimate} onChange={e=>setEstimate(e.target.value)}/></label>
   <fieldset><legend>Dokumen pendukung</legend>{evidence.documents.map(doc=><label className="disposal-check" key={doc.id}><input type="checkbox" checked={documents.includes(doc.id)} onChange={e=>setDocuments(prev=>e.target.checked?[...prev,doc.id]:prev.filter(id=>id!==doc.id))}/>{doc.title}</label>)}{asset&&evidence.documents.length===0&&<p className="disposal-hint">Belum ada dokumen dengan file yang terhubung ke aset ini.</p>}</fieldset>
   {asset&&uploadFields(asset.id,false)}
   {['rusak','rusak_berat','hilang'].includes(reason)&&<label>{reason==='hilang'?'Laporan kehilangan':'Laporan dengan foto kerusakan'}<select required value={report} onChange={e=>setReport(e.target.value)}><option value="">Pilih laporan aset</option>{evidence.reports.filter(item=>reason==='hilang'||item.has_photo).map(item=><option value={item.id} key={item.id}>{item.description.slice(0,80)}</option>)}</select></label>}
   <Button type="submit" className="primary" loading={busy} disabled={!asset||documents.length===0}>Kirim pengajuan <ArrowRight size={16}/></Button>
  </form>
  <section className="disposal-register"><div className="disposal-section-heading"><span>02 / PEMERIKSAAN</span><h3>Riwayat pengajuan</h3><p>{total} pengajuan sesuai filter</p></div>
   <div className="disposal-filters"><label>Cari pengajuan<input type="search" value={filterQuery} placeholder="Nomor, aset, atau inventaris" onChange={e=>{setFilterQuery(e.target.value);setPageNumber(1)}}/></label><label>Status<select value={filterStatus} onChange={e=>{setFilterStatus(e.target.value);setPageNumber(1)}}><option value="">Semua status</option>{Object.entries(statuses).map(([key,value])=><option value={key} key={key}>{value}</option>)}</select></label></div>
   {items.length===0&&<p className="disposal-hint">Belum ada pengajuan disposal.</p>}
   {items.map(item=><button type="button" className={'disposal-row'+(selected?.id===item.id?' selected':'')} key={item.id} onClick={()=>{setSelected(item);setAction('');setNote('')}}><span><strong>{item.asset}</strong><small className="mono">{item.request_no} · {item.inventory_no} · {reasons[item.reason]}</small></span><Badge variant={item.status==='completed'?'success':item.status==='rejected'?'error':'secondary'} className={'disposal-status status-'+item.status}>{statuses[item.status]??item.status}</Badge><ArrowRight size={16}/></button>)}
   {total>25&&<div className="disposal-pagination"><span>Halaman {pageNumber} dari {Math.ceil(total/25)}</span><div><button type="button" disabled={pageNumber===1} onClick={()=>setPageNumber(p=>p-1)}>Sebelumnya</button><button type="button" disabled={pageNumber*25>=total} onClick={()=>setPageNumber(p=>p+1)}>Berikutnya</button></div></div>}
  </section></div>
  {selected&&<section className="disposal-review"><div className="disposal-section-heading"><span>03 / DETAIL</span><h3>{selected.asset}</h3></div><p className="mono">{selected.request_no} · {selected.inventory_no}</p><p>{selected.explanation}</p>{selected.recommendation&&<p><strong>Rekomendasi:</strong> {selected.recommendation}</p>}<p><strong>Status:</strong> {statuses[selected.status]??selected.status}</p>{selected.disposal_method&&<p><strong>Metode realisasi:</strong> {methods[selected.disposal_method]}{selected.actual_proceeds?' · Rp '+Number(selected.actual_proceeds).toLocaleString('id-ID'):''}</p>}{selected.review_note&&<p><strong>Catatan:</strong> {selected.review_note}</p>}
   <div className="disposal-evidence"><h4>Bukti terhubung</h4>{detail?.documents.map(doc=><button key={doc.id} type="button" onClick={()=>onPreview(doc.id)}><FileText size={16}/>{doc.title}</button>)}</div>
   <div className="disposal-photos"><div><h4>Foto bukti</h4>{photos.length>0&&<button type="button" onClick={()=>onPhotos(selected.id)}>Lihat {photos.length} foto</button>}</div>{photos.length===0&&<p>Belum ada foto tambahan pada pengajuan ini.</p>}{photos.map(photo=><p key={photo.id}>{photo.caption||photo.filename}<small>{new Date(photo.created_at).toLocaleString('id-ID',{timeZone:'Asia/Makassar'})}</small></p>)}{((selected.requested_by===userID&&['submitted','revision'].includes(selected.status))||(role==='admin'&&selected.requested_by!==userID&&selected.status==='approved'))&&<div className="disposal-photo-upload"><label>Tambah foto JPEG/PNG (maks. 8 MB per foto)<input key={photoKey} type="file" accept="image/jpeg,image/png" capture="environment" multiple onChange={event=>setPhotoFiles(Array.from(event.target.files||[]))}/></label><label>Keterangan foto<input maxLength={300} value={photoCaption} onChange={event=>setPhotoCaption(event.target.value)}/></label><Button type="button" variant="outline" loading={photoBusy} disabled={photoFiles.length===0||photos.length+photoFiles.length>20} onClick={uploadPhotos}>Unggah {photoFiles.length||''} foto</Button>{photoBusy&&<small>{photoProgress} dari {photoFiles.length} foto tersimpan</small>}</div>}</div>
   <div className="disposal-timeline"><h4>Riwayat keputusan</h4>{detail?.events.map((event,index)=><p key={index}><ShieldCheck size={16}/><span><strong>{statuses[event.to]??event.to}</strong> · {event.actor}<small>{new Date(event.at).toLocaleString('id-ID',{timeZone:'Asia/Makassar'})}{event.note?' · '+event.note:''}</small></span></p>)}</div>
   {selected.status==='revision'&&selected.requested_by===userID&&<form className="disposal-revision" onSubmit={saveRevision}><h4>Perbaiki pengajuan</h4>
    <label>Alasan<select value={revision.reason} onChange={e=>{setRevision({...revision,reason:e.target.value});if(e.target.value==='hilang')setUploadCategory('berita_acara_kehilangan');else if(e.target.value==='rusak'||e.target.value==='rusak_berat')setUploadCategory('berita_acara_kerusakan')}}>{Object.entries(reasons).map(([value,title])=><option value={value} key={value}>{title}</option>)}</select></label>
    <label>Uraian<textarea required minLength={12} maxLength={4000} value={revision.explanation} onChange={e=>setRevision({...revision,explanation:e.target.value})}/></label>
    <label>Rekomendasi<textarea maxLength={2000} value={revision.recommendation} onChange={e=>setRevision({...revision,recommendation:e.target.value})}/></label>
    <label>Estimasi hasil penjualan (Rp, jika ada)<input inputMode="decimal" pattern="[0-9]+(\.[0-9]{1,2})?" value={revision.estimated_proceeds} onChange={e=>setRevision({...revision,estimated_proceeds:e.target.value})}/></label>
    <fieldset><legend>Dokumen aset</legend>{revisionEvidence.documents.map(doc=><label className="disposal-check" key={doc.id}><input type="checkbox" checked={revisionDocs.includes(doc.id)} onChange={e=>setRevisionDocs(prev=>e.target.checked?[...prev,doc.id]:prev.filter(id=>id!==doc.id))}/>{doc.title}</label>)}</fieldset>
    {uploadFields(selected.asset_id,true)}
    {['rusak','rusak_berat','hilang'].includes(revision.reason)&&<label>{revision.reason==='hilang'?'Laporan kehilangan':'Laporan dengan foto kerusakan'}<select required value={revision.report_id} onChange={e=>setRevision({...revision,report_id:e.target.value})}><option value="">Pilih laporan</option>{revisionEvidence.reports.filter(report=>revision.reason==='hilang'||report.has_photo).map(report=><option key={report.id} value={report.id}>{report.description.slice(0,80)}</option>)}</select></label>}
    <button className="primary" disabled={busy||revisionDocs.length===0}>Simpan perbaikan</button></form>}
   {possible(selected).length>0&&<form onSubmit={transition} className="disposal-decision"><label>Tindakan<select required value={action} onChange={e=>setAction(e.target.value)}><option value="">Pilih tindakan</option>{possible(selected).map(value=><option key={value} value={value}>{actions[value]}</option>)}</select></label>{action&&<label>Catatan<textarea required={action!=='approve'} minLength={action==='approve'?0:8} maxLength={2000} value={note} onChange={e=>setNote(e.target.value)} placeholder="Tulis alasan keputusan atau hasil realisasi"/></label>}{action==='complete'&&<><label>Tanggal efektif<input type="date" required max={new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Makassar',year:'numeric',month:'2-digit',day:'2-digit'}).format(new Date())} value={effective} onChange={e=>setEffective(e.target.value)}/></label><label>Metode disposal<select required value={method} onChange={e=>setMethod(e.target.value)}><option value="">Pilih metode</option>{Object.entries(methods).map(([key,value])=><option key={key} value={key}>{value}</option>)}</select></label><label>Hasil penjualan aktual (Rp, jika ada)<input inputMode="decimal" pattern="[0-9]+(\.[0-9]{1,2})?" value={actual} onChange={e=>setActual(e.target.value)}/></label></>}<button className="primary" disabled={busy||!action}>{busy?'Menyimpan…':actions[action]||'Simpan'}</button></form>}
  </section>}
 </div>;
}
