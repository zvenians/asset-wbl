import {useEffect,useRef,useState} from 'react';
import type {FormEvent} from 'react';

type Api=(path:string, options?:RequestInit)=>Promise<any>;
type Option={id:string;name:string};
type Category=Option&{kind:string;life_months:number};
type Location=Option&{parent_id:string|null;unit_id:string};
type SearchAsset={id:string;name:string;inventory_no:string};
type MovementRow=SearchAsset&{category:string;unit:string;begins_on:string|null;months:number|null;
 cost:string|null;basis:string|null;expense:string|null;accumulated:string|null;closing_value:string|null;revaluation_delta:string|null};
type Movement={total:number;incomplete:number;expense:string;accumulated:string;closing_value:string;revaluation_delta:string;rows:MovementRow[]};
type Revaluation={id:string;asset:string;inventory_no:string;reference_no:string;appraisal_on:string;applies_from:string;
 proposed_value:string;previous_value:string|null;adjustment:string|null;remaining_months:number;approved_at:string|null};

const monthNow=()=>new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Makassar',year:'numeric',month:'2-digit'}).format(new Date());
function startMonth(date:string){
 if(!date)return '';
 const [year,month,day]=date.split('-').map(Number);
 return new Date(Date.UTC(year,month-1+(day>15?1:0),1)).toISOString().slice(0,7);
}
function rupiah(value:string|null|undefined){
 if(value==null)return '—';
 const negative=value.startsWith('-');
 const [whole,fraction='00']=value.replace(/^-/, '').split('.');
 return (negative?'−':'')+'Rp '+BigInt(whole).toLocaleString('id-ID')+','+fraction.padEnd(2,'0').slice(0,2);
}
function firstCharge(cost:string,residual:string,months:number){
 const amount=(value:string)=>{
  if(!/^\d+(\.\d{1,2})?$/.test(value))return null;
  const [whole,fraction='']=value.split('.');
  return BigInt(whole)*100n+BigInt(fraction.padEnd(2,'0'));
 };
 const purchase=amount(cost),salvage=amount(residual);
 if(purchase===null||salvage===null||salvage>purchase||months<0||!Number.isInteger(months))return null;
 const charge=months===0?0n:((purchase-salvage)*2n+BigInt(months))/(2n*BigInt(months));
 return (charge/100n)+'.'+String(charge%100n).padStart(2,'0');
}

export function AssetRegistration({api,units,onClose,onSaved}:{api:Api;units:Option[];onClose:()=>void;onSaved:()=>void}){
 const[categories,setCategories]=useState<Category[]>([]),[locations,setLocations]=useState<Location[]>([]);
 const[form,setForm]=useState({inventory_no:'',name:'',category_id:'',unit_id:'',building_id:'',location_id:'',location_detail:'',
  acquired_on:'',purchase_cost:'',life_months:'',residual:'0',serial_number:'',custodian:'',condition:'baik'});
 const[photo,setPhoto]=useState<File|null>(null),[busy,setBusy]=useState(false),[error,setError]=useState('');
 useEffect(()=>{
  let active=true;
  Promise.all([api('/asset-accounting/categories'),api('/locations/tree')])
   .then(([cats,tree])=>{if(active){setCategories(cats);setLocations(tree)}})
   .catch((e:Error)=>{if(active)setError(e.message)});
  return()=>{active=false};
 },[api]);
 const category=categories.find(c=>c.id===form.category_id);
 const buildings=locations.filter(item=>item.unit_id===form.unit_id&&!item.parent_id);
 const areas=locations.filter(item=>item.unit_id===form.unit_id&&item.parent_id===form.building_id);
 const charge=category?firstCharge(form.purchase_cost,form.residual,Number(form.life_months)):null;
 function field(key:keyof typeof form,value:string){setForm(current=>({...current,[key]:value}))}
 async function save(e:FormEvent){
  e.preventDefault();if(busy)return;
  setBusy(true);setError('');
  try{
   const metadata=JSON.stringify({...form,life_months:Number(form.life_months),location_detail:form.location_detail.trim()});
   if(photo){
    const body=new FormData();body.append('metadata',metadata);body.append('file',photo);
    await api('/assets',{method:'POST',body});
   }else await api('/assets',{method:'POST',body:metadata});
   onSaved();
  }catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 return <div className="overlay" onMouseDown={()=>{if(!busy)onClose()}}>
  <form className="drawer asset-registration" onMouseDown={e=>e.stopPropagation()} onSubmit={save}>
   <button type="button" className="close" disabled={busy} onClick={onClose} aria-label="Tutup form">×</button>
   <h2>Tambah aset</h2>
   <fieldset disabled={busy}><legend>Identitas aset</legend>
    <label>Nomor inventaris<input value={form.inventory_no} onChange={e=>field('inventory_no',e.target.value)} required/></label>
    <label>Nama aset<input value={form.name} onChange={e=>field('name',e.target.value)} required/></label>
    <label>Kategori<select value={form.category_id} required onChange={e=>{
     const selected=categories.find(c=>c.id===e.target.value);
     setForm({...form,category_id:e.target.value,life_months:selected?String(selected.life_months):'',residual:'0'});
    }}><option value="">Pilih kategori</option>{categories.map(c=><option key={c.id} value={c.id}>{c.name}</option>)}</select></label>
    <label>Nomor seri<input value={form.serial_number} onChange={e=>field('serial_number',e.target.value)}/></label>
    <label>PIC / Pengguna<input value={form.custodian} onChange={e=>field('custodian',e.target.value)}/></label>
    <label>Kondisi<select value={form.condition} onChange={e=>field('condition',e.target.value)}>
     <option value="baik">Baik</option><option value="perlu_perbaikan">Perlu perbaikan</option><option value="rusak">Rusak</option>
    </select></label>
    <label>Foto aset (JPEG atau PNG, maksimal 8 MB)<input type="file" accept="image/jpeg,image/png" onChange={e=>setPhoto(e.target.files?.[0]??null)}/></label>
   </fieldset>
   <fieldset disabled={busy}><legend>Lokasi aset</legend>
    <label>Unit bisnis<select value={form.unit_id} required onChange={e=>setForm({...form,unit_id:e.target.value,building_id:'',location_id:''})}>
     <option value="">Pilih unit</option>{units.map(u=><option key={u.id} value={u.id}>{u.name}</option>)}</select></label>
    <label>Bangunan (kelas 1)<select required value={form.building_id} disabled={!form.unit_id} onChange={e=>setForm({...form,building_id:e.target.value,location_id:''})}>
     <option value="">Pilih bangunan</option>{buildings.map(l=><option key={l.id} value={l.id}>{l.name}</option>)}</select></label>
    {form.unit_id&&buildings.length===0&&<p>Unit ini belum memiliki bangunan pada master lokasi.</p>}
    <label>Lantai atau area (kelas 2)<select required value={form.location_id} disabled={!form.building_id} onChange={e=>field('location_id',e.target.value)}>
     <option value="">Pilih lantai atau area</option>{areas.map(l=><option key={l.id} value={l.id}>{l.name}</option>)}</select></label>
    <label>Lokasi spesifik (kelas 3)<input placeholder="Contoh: Ruang panel, rak sebelah pintu" value={form.location_detail} onChange={e=>field('location_detail',e.target.value)}/></label>
   </fieldset>
   <fieldset disabled={busy}><legend>Perolehan dan penyusutan</legend>
    <label>Tanggal perolehan<input type="date" min="1900-01-01" max="9999-12-31" required value={form.acquired_on} onChange={e=>field('acquired_on',e.target.value)}/></label>
    <label>Harga perolehan (Rp)<input required inputMode="decimal" value={form.purchase_cost} onChange={e=>field('purchase_cost',e.target.value)}/></label>
    {category?.kind!=='land'&&<>
     <label>Umur manfaat (bulan)<input type="number" required min="1" max="1200" value={form.life_months} onChange={e=>field('life_months',e.target.value)}/></label>
     <label>Nilai residu (Rp)<input required inputMode="decimal" value={form.residual} onChange={e=>field('residual',e.target.value)}/></label>
    </>}
    <div className="calculation-note">
     {category?.kind==='land'?<strong>Tanah tidak disusutkan.</strong>:<><span>Mulai penyusutan {startMonth(form.acquired_on)||'—'}</span><strong>{rupiah(charge)} untuk bulan pertama</strong></>}
    </div>
   </fieldset>
   {error&&<p role="alert" className="error">{error}</p>}
   <button className="primary" disabled={busy||!form.location_id||charge===null}>{busy?'Menyimpan…':'Simpan aset'}</button>
  </form>
 </div>;
}

export function MovementPanel({api,units}:{api:Api;units:Option[]}){
 const[period,setPeriod]=useState(monthNow),[unit,setUnit]=useState(''),[category,setCategory]=useState('');
 const[categories,setCategories]=useState<Category[]>([]),[data,setData]=useState<Movement|null>(null);
 const[page,setPage]=useState(1),[error,setError]=useState(''),[loading,setLoading]=useState(false),[refresh,setRefresh]=useState(0);
 useEffect(()=>{api('/asset-accounting/categories').then(setCategories).catch((e:Error)=>setError(e.message))},[api]);
 useEffect(()=>{
  if(!period){setData(null);return}
  const controller=new AbortController();
  const params=new URLSearchParams({period,unit,category});
  setLoading(true);setError('');
  const load=()=>api('/asset-accounting/movement?'+params,{signal:controller.signal})
   .then((value:Movement)=>{if(!controller.signal.aborted){setData(value);setError('')}})
   .catch((e:Error)=>{if(!controller.signal.aborted){setError(e.message);setData(null)}})
   .finally(()=>{if(!controller.signal.aborted)setLoading(false)});
  void load();
  const interval=window.setInterval(()=>{if(document.visibilityState==='visible')void load()},15000);
  return()=>{controller.abort();window.clearInterval(interval)};
 },[api,period,unit,category,refresh]);
 const maxPage=Math.max(1,Math.ceil((data?.rows.length??0)/30));
 const currentPage=Math.min(page,maxPage),offset=(currentPage-1)*30;
 return <section className="asset-accounting depreciation-report">
  <div className="accounting-filters">
   <label>Bulan dan tahun<input type="month" required value={period} onChange={e=>{setPeriod(e.target.value);setPage(1)}}/></label>
   <label>Unit bisnis<select value={unit} onChange={e=>{setUnit(e.target.value);setPage(1)}}><option value="">Semua unit</option>
    {units.map(u=><option key={u.id} value={u.id}>{u.name}</option>)}</select></label>
   <label>Kategori aset<select value={category} onChange={e=>{setCategory(e.target.value);setPage(1)}}><option value="">Semua kategori</option>
    {categories.map(c=><option key={c.id} value={c.id}>{c.name}</option>)}</select></label>
   <button onClick={()=>setRefresh(v=>v+1)} disabled={loading||!period}>Muat ulang</button>
  </div>
  {error&&<p className="error" role="alert">{error}</p>}
  {loading&&<p role="status" className="table-message">Memuat pergerakan aset…</p>}
  {data&&!loading&&<>
   <div className="accounting-totals">
    <div><span>Jumlah aset</span><strong>{data.total.toLocaleString('id-ID')}</strong></div>
    <div><span>Beban periode ini</span><strong>{rupiah(data.expense)}</strong></div>
    <div><span>Akumulasi akhir bulan</span><strong>{rupiah(data.accumulated)}</strong></div>
    <div><span>Nilai buku akhir bulan</span><strong>{rupiah(data.closing_value)}</strong></div>
    <div><span>Selisih revaluasi bulan ini</span><strong>{rupiah(data.revaluation_delta)}</strong></div>
   </div>
   {data.incomplete>0&&<p className="accounting-hint">{data.incomplete.toLocaleString('id-ID')} aset tanpa profil lengkap dihitung dalam jumlah aset. Nilai keuangannya belum masuk total.</p>}
   <div className="table-scroll depreciation-scroll" role="region" tabIndex={0} aria-label="Tabel penyusutan bulanan"><table><thead><tr>
    <th scope="col">Aset</th><th>Unit bisnis</th><th>Kategori</th><th>Mulai dihitung</th><th>Umur (bulan)</th>
    <th>Harga perolehan</th><th>Dasar hitung</th><th>Beban periode ini</th><th>Akumulasi</th><th>Revaluasi</th><th>Nilai buku akhir</th>
   </tr></thead><tbody>{data.rows.slice(offset,offset+30).map(row=><tr key={row.id}>
    <th scope="row"><strong>{row.name}</strong><span className="tabular">{row.inventory_no}</span></th><td>{row.unit}</td><td>{row.category}</td><td>{row.begins_on?.slice(0,7)??'—'}</td><td>{row.months??'—'}</td>
    <td>{rupiah(row.cost)}</td><td>{rupiah(row.basis)}</td><td>{rupiah(row.expense)}</td><td>{rupiah(row.accumulated)}</td><td>{rupiah(row.revaluation_delta)}</td><td>{rupiah(row.closing_value)}</td>
   </tr>)}</tbody></table>{!data.rows.length&&<p className="table-message">Tidak ada aset pada filter ini.</p>}</div>
   <div className="pagination"><span>{data.total.toLocaleString('id-ID')} aset · Halaman {currentPage} dari {maxPage}</span><div className="row-actions">
    <button disabled={currentPage<=1} onClick={()=>setPage(currentPage-1)}>Sebelumnya</button>
    <button disabled={currentPage>=maxPage} onClick={()=>setPage(currentPage+1)}>Berikutnya</button>
   </div></div>
  </>}
 </section>;
}

const revaluationsPath='/asset-accounting/revaluations';

export function RevaluationPanel({api}:{api:Api}){
 const[items,setItems]=useState<Revaluation[]>([]),[search,setSearch]=useState(''),[matches,setMatches]=useState<SearchAsset[]>([]);
 const[selected,setSelected]=useState<SearchAsset|null>(null),[busy,setBusy]=useState(false),[error,setError]=useState('');
 const confirmation=useRef<HTMLDialogElement>(null);
 const[proposal,setProposal]=useState<Revaluation|null>(null);
 useEffect(()=>{if(proposal)confirmation.current?.showModal()},[proposal]);
 const[form,setForm]=useState({reference_no:'',appraisal_on:'',proposed_value:'',residual:'0',remaining_months:'96'});

 async function reload(){try{setItems(await api(revaluationsPath))}catch(e){setError((e as Error).message)}}
 useEffect(()=>{void reload()},[api]);
 useEffect(()=>{
  const controller=new AbortController();
  if(selected||search.trim().length<2){setMatches([]);return}
  const timeout=window.setTimeout(()=>{
   api('/reporting/assets?q='+encodeURIComponent(search.trim()),{signal:controller.signal})
    .then((results:SearchAsset[])=>{if(!controller.signal.aborted)setMatches(results)})
    .catch((e:Error)=>{if(!controller.signal.aborted)setError(e.message)});
  },220);
  return()=>{window.clearTimeout(timeout);controller.abort()};
 },[api,search,selected]);
 async function save(e:FormEvent){
  e.preventDefault();if(busy||!selected)return;
  setBusy(true);setError('');
  try{
   await api(revaluationsPath,{method:'POST',body:JSON.stringify({...form,asset_id:selected.id,remaining_months:Number(form.remaining_months)})});
   setSelected(null);setSearch('');setForm({reference_no:'',appraisal_on:'',proposed_value:'',residual:'0',remaining_months:'96'});
   await reload();
  }catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 async function approve(row:Revaluation){
  if(busy||row.previous_value==null)return;
  confirmation.current?.close();
  setBusy(true);setError('');
  try{await api(revaluationsPath+'/'+row.id+'/approve',{method:'POST',body:JSON.stringify({expected_previous_value:row.previous_value})});await reload()}
  catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 return <section className="asset-accounting">
  <form className="revaluation-form" onSubmit={save}>
   <div><h2>Buat usulan revaluasi</h2><p>Isi dari laporan KJPP. Usulan baru mengubah nilai setelah Anda menerapkannya.</p></div>
   <label>Cari aset<input value={search} onChange={e=>{setSearch(e.target.value);setSelected(null);setMatches([])}} placeholder="Nomor inventaris atau nama aset"/></label>
   {matches.length>0&&<div className="revaluation-matches">{matches.map(asset=><button type="button" key={asset.id} onClick={()=>{setSelected(asset);setSearch(asset.inventory_no+' · '+asset.name)}}>
    {asset.inventory_no} · {asset.name}</button>)}</div>}
   <div className="accounting-filters">
    <label>Nomor laporan KJPP<input required value={form.reference_no} onChange={e=>setForm({...form,reference_no:e.target.value})}/></label>
    <label>Tanggal penilaian<input type="date" required value={form.appraisal_on} onChange={e=>setForm({...form,appraisal_on:e.target.value})}/></label>
    <label>Nilai wajar (Rp)<input required inputMode="decimal" value={form.proposed_value} onChange={e=>setForm({...form,proposed_value:e.target.value})}/></label>
    <label>Sisa umur (bulan)<input type="number" min="0" max="1200" required value={form.remaining_months} onChange={e=>setForm({...form,remaining_months:e.target.value})}/></label>
    <label>Residu (Rp)<input required inputMode="decimal" value={form.residual} onChange={e=>setForm({...form,residual:e.target.value})}/></label>
    <button className="primary" disabled={busy||!selected}>Simpan usulan</button>
   </div>
  </form>
  {error&&<p className="error" role="alert">{error}</p>}
  <div className="table-scroll"><table><thead><tr><th>Aset</th><th>Laporan KJPP</th><th>Tanggal penilaian</th><th>Berlaku mulai</th><th>Nilai buku sebelum</th><th>Nilai wajar</th><th>Selisih</th><th>Sisa umur</th><th>Status</th></tr></thead>
   <tbody>{items.map(row=><tr key={row.id}><td>{row.inventory_no} · {row.asset}</td><td>{row.reference_no}</td><td>{row.appraisal_on}</td><td>{row.applies_from.slice(0,7)}</td>
   <td>{rupiah(row.previous_value)}</td><td>{rupiah(row.proposed_value)}</td><td>{rupiah(row.adjustment)}</td><td>{row.remaining_months} bulan</td>
   <td>{row.approved_at?'Diterapkan':<>Draf <button disabled={busy||row.previous_value==null} onClick={()=>setProposal(row)}>Terapkan usulan</button></>}</td></tr>)}</tbody></table>
   {!items.length&&<p className="table-message">Belum ada usulan revaluasi.</p>}
  </div>
  <dialog ref={confirmation} className="revaluation-confirmation" onClose={()=>setProposal(null)} aria-labelledby="revaluation-confirmation-title">
   {proposal&&<>
    <h2 id="revaluation-confirmation-title">Terapkan revaluasi?</h2>
    <p>{proposal.inventory_no} · {proposal.asset}</p>
    <dl>
     <dt>Nilai buku sebelum</dt><dd>{rupiah(proposal.previous_value)}</dd>
     <dt>Nilai wajar</dt><dd>{rupiah(proposal.proposed_value)}</dd>
     <dt>Selisih</dt><dd>{rupiah(proposal.adjustment)}</dd>
     <dt>Berlaku mulai</dt><dd>{proposal.applies_from.slice(0,7)}</dd>
    </dl>
    <div className="confirmation-actions">
     <button autoFocus onClick={()=>confirmation.current?.close()}>Batal</button>
     <button className="primary" onClick={()=>approve(proposal)}>Terapkan revaluasi</button>
    </div>
   </>}
  </dialog>
 </section>;
}


export function LocationRegistration({api,units,locations,onSaved}:{api:Api;units:Option[];locations:Location[];onSaved:(id:string)=>void}){
 const[unit,setUnit]=useState(''),[parent,setParent]=useState(''),[name,setName]=useState('');
 const[error,setError]=useState(''),[busy,setBusy]=useState(false);
 async function save(e:FormEvent){
  e.preventDefault();if(busy)return;
  setBusy(true);setError('');
  try{
   const result=await api('/locations',{method:'POST',body:JSON.stringify({name,unit_id:unit,parent_id:parent})});
   setName('');onSaved(result.id);
  }catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 return <details className="location-registration">
  <summary>Tambah bangunan atau area</summary>
  <form onSubmit={save}>
   <label>Unit bisnis<select required value={unit} onChange={e=>{setUnit(e.target.value);setParent('')}}>
    <option value="">Pilih unit</option>{units.map(item=><option value={item.id} key={item.id}>{item.name}</option>)}
   </select></label>
   <label>Bangunan induk<select value={parent} onChange={e=>setParent(e.target.value)}>
    <option value="">Tambah bangunan baru</option>
    {locations.filter(l=>!l.parent_id&&l.unit_id===unit).map(item=><option value={item.id} key={item.id}>{item.name}</option>)}
   </select></label>
   <label>{parent?'Nama lantai atau area':'Nama bangunan'}<input required maxLength={160} value={name} onChange={e=>setName(e.target.value)}/></label>
   {error&&<p role="alert" className="error">{error}</p>}
   <button className="primary" disabled={busy}>Simpan lokasi</button>
  </form>
 </details>;
}
