import {useEffect, useState} from 'react';
import {Select, SelectItem, SelectPopup, SelectTrigger, SelectValue} from './coss/select';
import {Input} from './coss/input';
import './asset-activity.css';

type Option = {id: string; name: string};
type Month = {month: string; additions: number; disposals: number};
type Read = (path: string, options?: RequestInit) => Promise<any>;
const series = [{key:'additions', label:'Perolehan'}, {key:'disposals', label:'Disposal'}] as const;
const labelMonth = new Intl.DateTimeFormat('id-ID', {month:'short', year:'numeric', timeZone:'UTC'});

export const initialDashboardFilters={unit:'',category:'',department:'',location:'',condition:'',status:'',from:'',to:''};
export function AssetActivity({units,categories,locations,read,filters,setFilters}: {units:Option[]; categories:Option[];locations:Option[];read:Read;filters:typeof initialDashboardFilters;setFilters:React.Dispatch<React.SetStateAction<typeof initialDashboardFilters>>}) {
  const [options,setOptions] = useState<{department:Option[];condition:Option[];status:Option[]}>({department:[],condition:[],status:[]});
  const [optionError,setOptionError] = useState('');
  useEffect(() => {
    const controller = new AbortController();
    Promise.all(['departments','conditions','usage-status'].map(key=>read('/master/'+key,{signal:controller.signal})))
      .then(([department,condition,status])=>{if(!controller.signal.aborted)setOptions({department,condition,status})})
      .catch(cause=>{if(!controller.signal.aborted)setOptionError(cause.message)});
    return () => controller.abort();
  },[read]);
  const [months,setMonths] = useState<Month[] | null>(null);
  const [error,setError] = useState('');
  const [shown,setShown] = useState({additions:true,disposals:true});
  const [active,setActive] = useState('');
  useEffect(() => {
    const controller = new AbortController();
    setError(''); setMonths(null); setActive('');
    read('/dashboard/activity?' + new URLSearchParams(filters),{signal:controller.signal})
      .then(data => {if (!controller.signal.aborted) setMonths(data)})
      .catch(cause => {if (!controller.signal.aborted) setError(cause.message)});
    return () => controller.abort();
  },[filters,read]);
  const maximum = Math.max(1,...(months ?? []).map(m => series.reduce((sum,s) => sum + (shown[s.key] ? m[s.key] : 0),0)));
  const selected = months?.find(m => m.month === active) ?? months?.at(-1);
  return <section className="activity-analysis" aria-labelledby="activity-title">
    <header><h2 id="activity-title">Pergerakan aset</h2><span>Tanggal perolehan dan realisasi · per bulan</span></header>
    <div className="activity-controls">
      {([{key:'unit',label:'Unit bisnis',options:units},{key:'category',label:'Kategori',options:categories},{key:'location',label:'Lokasi',options:locations},{key:'department',label:'Departemen',options:options.department},{key:'condition',label:'Kondisi',options:options.condition},{key:'status',label:'Status penggunaan',options:options.status}] as const).map(({key,label,options}) => {
        const items = [{value:'',label:'Semua'}, ...options.map(o=>({value:o.id,label:o.name}))];
        return <div key={key}><label htmlFor={'activity-'+key}>{label}</label>
          <Select items={items} value={filters[key]} onValueChange={value=>setFilters(v=>({...v,[key]:value ?? ''}))}>
            <SelectTrigger id={'activity-'+key}><SelectValue/></SelectTrigger>
            <SelectPopup>{items.map(item=><SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>)}</SelectPopup>
          </Select></div>;
      })}
      {(['from','to'] as const).map(key=><div key={key}><label htmlFor={'activity-'+key}>{key==='from'?'Dari tanggal':'Sampai tanggal'}</label>
        <Input id={'activity-'+key} nativeInput type="date" value={filters[key]} min={key==='to'?filters.from:undefined} max={key==='from'?filters.to:undefined}
          onChange={event=>setFilters(v=>({...v,[key]:event.target.value}))}/></div>)}
    </div>
    {optionError && <p role="alert">{optionError}</p>}
    <div className="activity-legend">{series.map(s=><button key={s.key} aria-pressed={shown[s.key]} onClick={()=>setShown(v=>({...v,[s.key]:!v[s.key]}))}><i className={s.key}/>{s.label}</button>)}</div>
    {error ? <p role="alert">{error}</p> : !months ? <p role="status">Memuat riwayat…</p> : !months.length ? <p role="status">Tidak ada perolehan atau disposal pada pilihan ini.</p> :
    <><div className="activity-plot" aria-label="Pergerakan per bulan">{months.map(m=>{
      const label=labelMonth.format(new Date(m.month+'-01T00:00:00Z'));
      const summary=label+' · '+m.additions+' perolehan, '+m.disposals+' disposal';
      return <button key={m.month} aria-label={summary} title={summary} onFocus={()=>setActive(m.month)} onPointerEnter={()=>setActive(m.month)} onClick={()=>setActive(m.month)}>
        <span className="activity-stack">{series.map(s=>shown[s.key] && <i key={s.key} className={s.key} style={{height:(100*m[s.key]/maximum)+'%'}}/>)}</span>
      </button>})}</div>
      <div className="activity-period"><span>{months[0].month}</span><span>{months[months.length-1].month}</span></div>
      {selected && <p><strong>{labelMonth.format(new Date(selected.month+'-01T00:00:00Z'))}</strong> · {selected.additions} perolehan · {selected.disposals} disposal</p>}
    </>}
  </section>;
}
