import {ReportDownloads} from './ReportDownloads';
import {rupiah} from '../format';
import {useEffect, useState} from 'react';
import {Input} from './coss/input';
import {Select, SelectItem, SelectPopup, SelectTrigger, SelectValue} from './coss/select';

type Labels = Record<string,string>;
type Counts = Record<string,number>;
type Summary = {total:number;statuses:Counts;units:Counts;reasons:Counts;months:Counts;
  finance:null|{snapshots:number;book:string|null;proceeds:string|null;costs:string|null}};
const monthName = new Intl.DateTimeFormat('id-ID',{month:'short',year:'numeric',timeZone:'UTC'});

function Distribution({title,counts,labels,monthly=false}:{title:string;counts:Counts;labels?:Labels;monthly?:boolean}){
  const entries = Object.entries(counts).sort(([a,n],[b,m])=>monthly ? b.localeCompare(a) : m-n || a.localeCompare(b));
  const maximum = Math.max(1,...entries.map(([,n])=>n));
  return <section className="disposal-breakdown"><h3>{title}</h3><ul>{entries.map(([key,n])=>
    <li key={key}><span>{monthly?monthName.format(new Date(key+'-01T00:00:00Z')):labels?.[key]??key}</span>
      <strong>{n.toLocaleString('id-ID')}</strong><i aria-hidden="true" style={{width:(100*n/maximum)+'%'}}/></li>)}</ul></section>;
}

export function DisposalAnalytics({read,units,reasons,statuses}:{read:(path:string,options?:RequestInit)=>Promise<Summary>;
  units:{id:string;name:string}[];reasons:Labels;statuses:Labels}){
  const [filters,setFilters]=useState({from:'',to:'',unit:'',reason:'',status:''});
  const [summary,setSummary]=useState<Summary|null>(null);
  const [error,setError]=useState('');
  useEffect(()=>{
    const request=new AbortController();
    setSummary(null);setError('');
    read('/disposals/analytics?'+new URLSearchParams(filters),{signal:request.signal})
      .then(data=>{if(!request.signal.aborted)setSummary(data)})
      .catch(err=>{if(!request.signal.aborted)setError(err.message)});
    return ()=>request.abort();
  },[read,filters]);
  return <section className="activity-analysis disposal-analytics" aria-label="Analisis disposal">
    <header><h2>Ringkasan pengajuan</h2><span>Menurut tanggal pengajuan · WITA</span></header>
    <div className="activity-controls">
      {(['from','to'] as const).map(key=><label key={key}>{key==='from'?'Dari tanggal':'Sampai tanggal'}
        <Input nativeInput type="date" value={filters[key]} max={key==='from'?filters.to:undefined} min={key==='to'?filters.from:undefined}
          onChange={e=>setFilters({...filters,[key]:e.target.value})}/></label>)}
      {([{key:'unit',label:'Unit bisnis',values:Object.fromEntries(units.map(u=>[u.id,u.name]))},
         {key:'reason',label:'Alasan',values:reasons},{key:'status',label:'Status',values:statuses}] as const).map(({key,label,values})=>{
        const items=[{value:'',label:'Semua'},...Object.entries(values).map(([value,label])=>({value,label}))];
        return <div key={key}><label htmlFor={'summary-'+key}>{label}</label><Select items={items} value={filters[key]}
          onValueChange={v=>setFilters({...filters,[key]:v??''})}><SelectTrigger id={'summary-'+key}><SelectValue/></SelectTrigger>
          <SelectPopup>{items.map(i=><SelectItem key={i.value} value={i.value}>{i.label}</SelectItem>)}</SelectPopup></Select></div>;
      })}
    </div>
    <ReportDownloads kind="disposal" filters={filters}/>
    {error?<p role="alert">{error}</p>:!summary?<p role="status">Memuat ringkasan…</p>:<>
      <dl className="disposal-kpis">{[['Total pengajuan',summary.total],...Object.entries(statuses).map(([key,label])=>[label,summary.statuses[key]??0])].map(([label,n])=>
        <div key={label}><dt>{label}</dt><dd>{n.toLocaleString('id-ID')}</dd></div>)}</dl>
      {summary.total===0?<p role="status">Tidak ada pengajuan pada pilihan ini.</p>:<div className="disposal-breakdowns">
        <Distribution title="Unit bisnis" counts={summary.units}/><Distribution title="Alasan pengajuan" counts={summary.reasons} labels={reasons}/>
        <Distribution title="Bulan pengajuan" counts={summary.months} monthly/></div>}
      {summary.finance&&<section><h3>Nilai saat realisasi</h3><p>{summary.finance.snapshots} snapshot keuangan simulasi dalam pilihan ini</p>
        <dl className="disposal-kpis">{([['book','Nilai buku'],['proceeds','Hasil aktual tercatat'],['costs','Biaya tercatat']] as const).map(([key,label])=>{
          const value=summary.finance![key];return <div key={key}><dt>{label}</dt><dd>{value===null?'—':rupiah(value)}</dd></div>;
        })}</dl></section>}
    </>}
  </section>;
}
