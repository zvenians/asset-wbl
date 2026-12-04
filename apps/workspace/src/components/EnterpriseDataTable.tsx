import {useEffect,useLayoutEffect,useRef,useState,type CSSProperties,type ReactNode} from 'react';
import {getCoreRowModel,useReactTable,type ColumnDef,type VisibilityState,type ColumnSizingState} from '@tanstack/react-table';
import {Button} from './coss/button';
import {Input} from './coss/input';
import {Checkbox} from './coss/checkbox';
import {Table,TableHeader,TableHead,TableBody,TableRow,TableCell} from './coss/table';
import './enterprise-data-table.css';
export type EnterpriseColumn<T>={name:string;render:(record:T)=>ReactNode;sort?:string};
export type RemoteRegister={api:(path:string,options?:RequestInit)=>Promise<any>;path:string;download:(path:string,signal:AbortSignal)=>Promise<Blob>;refresh?:unknown;query?:Record<string,string>;pdf?:boolean};
type Filters={q:string;unit:string;category:string;department:string;status:string;from:string;to:string};
const empty:Filters={q:'',unit:'',category:'',department:'',status:'',from:'',to:''};
const selectionWidth = 46;
const minColumnWidth = 110;
const maxColumnWidth = 640;
function read<T>(key:string,fallback:T):T{try{const value=JSON.parse(localStorage.getItem(key)||'null');return value&&typeof value==='object'?value:fallback}catch{return fallback}}
function write(key:string,value:unknown){try{localStorage.setItem(key,JSON.stringify(value))}catch{}}
export function EnterpriseDataTable<T extends {id:string}>({title,columns,remote}:{title:string;columns:EnterpriseColumn<T>[];remote:RemoteRegister}){
 const preference='wbl.enterprise.'+(sessionStorage.getItem('wbl_role')||'')+'.'+remote.path;
 const[filters,setFilters]=useState<Filters>(empty),[search,setSearch]=useState(''),[page,setPage]=useState(1),[size,setSize]=useState(25),[sort,setSort]=useState('-record_date'),[busy,setBusy]=useState(true),[error,setError]=useState(''),[retry,setRetry]=useState(0),[exporting,setExporting]=useState(false),[selection,setSelection]=useState<Record<string,boolean>>({});
 const[data,setData]=useState<{items:T[];total:number;facets:Record<string,string[]>}>({items:[],total:0,facets:{}});
 const[visibility,setVisibility]=useState<VisibilityState>(()=>read(preference+'.columns',{})),[sizing,setSizing]=useState<ColumnSizingState>(()=>read(preference+'.widths',{})),[compact,setCompact]=useState(false),[views,setViews]=useState<Record<string,{filters:Filters;sort:string;size:number}>>(()=>read(preference+'.views',{})),[viewName,setViewName]=useState('');
 useEffect(()=>{const timer=setTimeout(()=>{setSearch(filters.q);setPage(1)},300);return()=>clearTimeout(timer)},[filters.q]);
 useEffect(()=>setSelection({}),[search,filters.unit,filters.category,filters.department,filters.status,filters.from,filters.to]);
 const queryKey=JSON.stringify(remote.query||{});
 const params=new URLSearchParams({...filters,...remote.query,q:search,page:String(page),page_size:String(size),sort});
 useEffect(()=>{const controller=new AbortController();setBusy(true);setError('');remote.api(remote.path+'?'+params,{signal:controller.signal}).then(setData).catch(cause=>{if(!controller.signal.aborted)setError(cause.message)}).finally(()=>{if(!controller.signal.aborted)setBusy(false)});return()=>controller.abort()},[search,filters.unit,filters.category,filters.department,filters.status,filters.from,filters.to,page,size,sort,retry,remote.refresh,remote.path,queryKey]);
 useEffect(()=>write(preference+'.columns',visibility),[visibility]);useLayoutEffect(()=>write(preference+'.widths',sizing),[sizing]);
 const definitions:ColumnDef<T>[] = columns.map((column,index)=>({id:String(index),header:column.name,size:index===0?250:180,minSize:minColumnWidth,maxSize:maxColumnWidth,enableHiding:index!==0}));
 const table=useReactTable({data:data.items,columns:definitions,getRowId:record=>record.id,getCoreRowModel:getCoreRowModel(),manualPagination:true,manualSorting:true,columnResizeMode:'onChange',state:{columnVisibility:visibility,columnSizing:sizing,rowSelection:selection},onRowSelectionChange:setSelection,onColumnVisibilityChange:setVisibility,onColumnSizingChange:setSizing});
 const scrollRef = useRef<HTMLDivElement>(null);
 const [scrollWidth, setScrollWidth] = useState(0);
 useEffect(() => {
   const region = scrollRef.current;
   if (!region) return;
   const observer = new ResizeObserver(() => setScrollWidth(region.clientWidth));
   observer.observe(region);
   return () => observer.disconnect();
 }, []);
 const drag = useRef<{pointer: number; start: number; width: number} | null>(null);
 function resizeColumn(id: string, width: number) {
   const bounded = Math.max(minColumnWidth, Math.min(maxColumnWidth, Math.round(width)));
   setSizing(previous => ({...previous, [id]: bounded}));
 }
 const primaryWidth = table.getColumn('0')?.getSize() ?? 0;
 const pinPrimary = scrollWidth >= selectionWidth + primaryWidth + minColumnWidth;
 function filter(key:keyof Filters,value:string){setFilters(previous=>({...previous,[key]:value}));setPage(1)}
 async function exportRows(selected=false,format:'xlsx'|'pdf'='xlsx'){if(exporting)return;setExporting(true);setError('');try{const exportParams=new URLSearchParams(params);if(selected)for(const [id,checked]of Object.entries(selection))if(checked)exportParams.append('id',id);const blob=await remote.download(remote.path+'?'+exportParams+'&format='+format,new AbortController().signal),url=URL.createObjectURL(blob),link=document.createElement('a');link.href=url;link.download='wbl-'+remote.path.split('/').at(-1)+'.'+format;link.click();setTimeout(()=>URL.revokeObjectURL(url),30000)}catch(cause){setError((cause as Error).message)}finally{setExporting(false)}}
 return <section className={'enterprise-table'+(compact?' compact':'')} aria-label={title}><header><div><h2>{title}</h2><p>{data.total.toLocaleString('id-ID')} record sesuai filter</p></div><div className="row-actions"><Button variant="outline" onClick={()=>setRetry(value=>value+1)}>Muat ulang</Button><Button variant="outline" loading={exporting} onClick={()=>exportRows()}>Ekspor hasil filter</Button>{remote.pdf&&<Button variant="outline" disabled={exporting} onClick={()=>exportRows(false,'pdf')}>Ekspor PDF</Button>}</div></header><div className="enterprise-toolbar"><label>Cari<Input nativeInput type="search" placeholder="Nama, kode atau uraian" value={filters.q} onChange={event=>filter('q',event.target.value)}/></label>{([['unit','Unit bisnis'],['category','Kategori'],['department','Departemen'],['status','Tahap / status']] as const).map(([key,label])=>(data.facets[key]?.length>0||filters[key])&&<label key={key}>{label}<select aria-label={label} value={filters[key]} onChange={event=>filter(key,event.target.value)}><option value="">Semua</option>{data.facets[key]?.map(value=><option key={value} value={value}>{value.replaceAll('_',' ')}</option>)}</select></label>)}<label>Dari tanggal<Input nativeInput type="date" value={filters.from} onChange={event=>filter('from',event.target.value)}/></label><label>Sampai tanggal<Input nativeInput type="date" value={filters.to} min={filters.from||undefined} onChange={event=>filter('to',event.target.value)}/></label></div><div className="enterprise-options"><details><summary>Kolom</summary><fieldset><legend>Kolom yang ditampilkan</legend>{table.getAllLeafColumns().map(column=><label key={column.id}><Checkbox disabled={!column.getCanHide()} checked={column.getIsVisible()} onCheckedChange={value=>column.toggleVisibility(value)}/>Tampilkan {String(column.columnDef.header)}</label>)}</fieldset></details><details><summary>Tampilan tersimpan</summary><fieldset><legend>Filter dan pengurutan</legend>{Object.entries(views).map(([name,view])=><Button key={name} variant="ghost" onClick={()=>{setFilters({...empty,...view.filters});setSort(view.sort);setSize(view.size);setPage(1)}}>{name}</Button>)}<label>Nama tampilan<Input nativeInput maxLength={60} value={viewName} onChange={event=>setViewName(event.target.value)}/></label><Button variant="outline" disabled={!viewName.trim()} onClick={()=>{const next={...views,[viewName.trim()]:{filters,sort,size}};setViews(next);write(preference+'.views',next);setViewName('')}}>Simpan tampilan</Button></fieldset></details><label><Checkbox checked={compact} onCheckedChange={setCompact}/>Tampilan rapat</label></div>{Object.entries(filters).some(([,value])=>value)&&<div className="enterprise-filter-chips" aria-label="Filter aktif">{Object.entries(filters).filter(([,value])=>value).map(([key,value])=><Button key={key} size="sm" variant="outline" onClick={()=>filter(key as keyof Filters,'')}>{({q:'Cari',unit:'Unit',category:'Kategori',department:'Departemen',status:'Tahap',from:'Dari',to:'Sampai'} as Record<string,string>)[key]}: {value} ×</Button>)}<Button variant="ghost" size="sm" onClick={()=>{setFilters(empty);setPage(1)}}>Reset filter</Button></div>}{error&&<p role="alert" className="error">{error}</p>}{Object.values(selection).some(Boolean)&&<div className="enterprise-bulk"><span>{Object.values(selection).filter(Boolean).length} record terpilih</span><Button variant="outline" disabled={exporting} onClick={()=>exportRows(true)}>Ekspor pilihan</Button><Button variant="ghost" onClick={()=>setSelection({})}>Batalkan pilihan</Button></div>}<div style={{'--enterprise-selection-width':selectionWidth+'px'} as CSSProperties} ref={scrollRef} className="table-scroll enterprise-scroll" role="region" tabIndex={0} aria-label={'Tabel '+title} aria-busy={busy}>
   <Table aria-label={title} style={{width:table.getTotalSize()+selectionWidth,tableLayout:'fixed'}}>
     <TableHeader>{table.getHeaderGroups().map(group => <TableRow key={group.id}>
       <TableHead scope="col" data-pinned="selection" style={{width:selectionWidth}}>
         <Checkbox aria-label="Pilih semua record di halaman ini" checked={table.getIsAllRowsSelected()} indeterminate={table.getIsSomeRowsSelected()} onCheckedChange={value=>table.toggleAllRowsSelected(value)}/>
       </TableHead>
       {group.headers.map(header => {
         const column = columns[Number(header.id)];
         const key = column.sort || ({'Aset':'title','Pekerjaan':'title','Tahap':'status','Status':'status','Dibuat':'record_date','Diterima':'record_date','Jatuh tempo':'record_date'} as Record<string,string>)[column.name];
         const width = header.getSize();
         return <TableHead key={header.id} scope="col" data-pinned={pinPrimary && header.id === '0' ? 'primary' : undefined} style={{width}} aria-sort={sort===key?'ascending':sort==='-'+key?'descending':undefined}>
           {key ? <button onClick={()=>{setSort(sort===key?'-'+key:key);setPage(1)}}>{column.name} <span aria-hidden="true">{sort===key?'↑':sort==='-'+key?'↓':''}</span></button> : column.name}
           <span role="separator" aria-label={'Lebar '+column.name} aria-orientation="vertical"
             aria-valuemin={minColumnWidth} aria-valuemax={maxColumnWidth} aria-valuenow={width} aria-valuetext={width+' piksel'}
             tabIndex={0} className="enterprise-resizer"
             onPointerDown={event => {
               if (event.button !== 0 || !event.isPrimary) return;
               event.currentTarget.setPointerCapture(event.pointerId);
               drag.current = {pointer: event.pointerId, start: event.clientX, width};
             }}
             onPointerMove={event => {
               const active = drag.current;
               if (active?.pointer === event.pointerId && event.currentTarget.hasPointerCapture(event.pointerId)) {
                 resizeColumn(header.id, active.width + event.clientX - active.start);
               }
             }}
             onPointerUp={event => {
               const active = drag.current;
               if (active?.pointer === event.pointerId) resizeColumn(header.id, active.width + event.clientX - active.start);
             }}
             onLostPointerCapture={() => { drag.current = null; }}
             onKeyDown={event => {
               let nextWidth;
               switch (event.key) {
                 case 'ArrowLeft': nextWidth = width - 16; break;
                 case 'ArrowRight': nextWidth = width + 16; break;
                 case 'Home': nextWidth = minColumnWidth; break;
                 case 'End': nextWidth = maxColumnWidth; break;
                 default: return;
               }
               event.preventDefault();
               resizeColumn(header.id, nextWidth);
             }}/>
         </TableHead>;
       })}
     </TableRow>)}</TableHeader>
     <TableBody>{table.getRowModel().rows.map(row => <TableRow key={row.id}>
       <TableCell data-pinned="selection"><Checkbox aria-label={'Pilih record '+row.id} checked={row.getIsSelected()} onCheckedChange={value=>row.toggleSelected(value)}/></TableCell>
       {row.getVisibleCells().map(cell => <TableCell key={cell.id} data-pinned={pinPrimary && cell.column.id === '0' ? 'primary' : undefined}>
         {columns[Number(cell.column.id)].render(row.original)}
       </TableCell>)}
     </TableRow>)}</TableBody>
   </Table>{busy&&<p role="status">Memuat record…</p>}{!busy&&!error&&!data.items.length&&<p>Tidak ada record yang sesuai. Ubah atau reset filter.</p>}</div><footer><label>Baris per halaman<select aria-label="Baris per halaman" value={size} onChange={event=>{setSize(Number(event.target.value));setPage(1)}}>{[10,25,50,100].map(value=><option key={value}>{value}</option>)}</select></label><span>Halaman {page} dari {Math.max(1,Math.ceil(data.total/size))}</span><div className="row-actions"><Button variant="outline" disabled={busy||page===1} onClick={()=>setPage(value=>value-1)}>Sebelumnya</Button><Button variant="outline" disabled={busy||page*size>=data.total} onClick={()=>setPage(value=>value+1)}>Berikutnya</Button></div></footer></section>
}
