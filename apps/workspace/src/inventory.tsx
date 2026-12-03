import {Accordion,AccordionItem,AccordionTrigger,AccordionPanel} from './components/coss/accordion';
import {rupiah} from './format';
import {InventoryFilterBar,emptyInventoryFilters,type InventoryFilters} from './components/InventoryFilterBar';
import {AssetThumbnail} from './components/AssetThumbnail';
import {RecordHeader,Facts} from './components/RecordLayout';
import {useEffect,useRef,useState} from 'react';
import {getCoreRowModel, useReactTable, type ColumnDef} from '@tanstack/react-table';
import {Checkbox} from './components/coss/checkbox';
import {Switch} from './components/coss/switch';
import {Table,TableHeader,TableHead,TableBody,TableRow,TableCell} from './components/coss/table';
import {Skeleton} from './components/coss/skeleton';
import type {ReactNode} from 'react';
import {ChevronRight,Columns3,Image as ImageIcon,Search,X} from 'lucide-react';

export type Asset={
 id:string;inventory_no:string;name:string;category:string;kind:string;unit:string;
 condition:string;usage_status:string;building?:string|null;area?:string|null;location_detail?:string;
 custodian?:string;purchase_cost?:string|null;book_value?:string|null;has_photo?:boolean;
};

type Transfer={id:string;from:string;to:string;reason:string;actor:string;created_at:string};
type Registration=Pick<Asset,'building'|'area'|'location_detail'|'custodian'|'purchase_cost'>&{serial_number:string;can_write?:boolean};

const columns=[
 {key:'category',title:'Kategori'},
 {key:'unit',title:'Unit bisnis'},
 {key:'location',title:'Lokasi'},
 {key:'condition',title:'Kondisi'},
 {key:'usage_status',title:'Status'},
 {key:'custodian',title:'PIC'},
 {key:'purchase_cost',title:'Harga perolehan'},
 {key:'book_value',title:'Nilai buku terkini'},
] as const;

type Column=typeof columns[number]['key'];
const defaults:Column[]=['category','unit','location','condition'];
const label=(v:string)=>v.replaceAll('_',' ').replace(/^./,c=>c.toUpperCase());
const location=(asset:Partial<Asset>)=>[asset.building,asset.area,asset.location_detail].filter(Boolean).join(' / ');
type View={visible:Column[];compact:boolean;widths:Record<string,number>;unit:string;query:string;sort:string;filters?:InventoryFilters;pageSize?:number};
function readStored<T>(key:string,fallback:T):T{
 try{return JSON.parse(localStorage.getItem(key)??'null')??fallback}catch{return fallback}
}
function remember(key:string,value:unknown){if(key)try{localStorage.setItem(key,JSON.stringify(value))}catch{/* Storage can be disabled. */}}

export function Inventory({preferenceKey,assets,units,unit,query,page,total,loading,failed,canSeeCost,onUnit,onQuery,onPage,onOpen,onOpenPage,excel,sort,onSort,onExport,onGroup,filters,onFilters,pageSize,onPageSize,api,getFile}:{
 filters:InventoryFilters;onFilters:(value:InventoryFilters)=>void;pageSize:number;onPageSize:(value:number)=>void;api:(path:string,options?:RequestInit)=>Promise<any>;getFile:(path:string,signal:AbortSignal)=>Promise<Blob>;
 preferenceKey:string;assets:Asset[];units:{id:string;name:string}[];unit:string;query:string;page:number;total:number;loading:boolean;
 failed:boolean;canSeeCost:boolean;onUnit:(value:string)=>void;onQuery:(value:string)=>void;onPage:(value:number)=>void;
 onGroup:(ids:string[])=>void;sort:string;onSort:(value:string)=>void;onExport:(ids:string[])=>void;onOpen:(asset:Asset)=>void;onOpenPage:(asset:Asset)=>void;excel:ReactNode;
}){
 const [visible,setVisible]=useState<Column[]>(()=>readStored(preferenceKey+'.columns',defaults));
 const [widths,setWidths]=useState<Record<string,number>>(()=>readStored(preferenceKey+'.widths',{}));
 const [views,setViews]=useState<Record<string,View>>(()=>readStored(preferenceKey+'.views',{}));
 const [viewName,setViewName]=useState('');
 const available=columns.filter(col=>canSeeCost||!['purchase_cost','book_value'].includes(col.key));
 const selected=available.filter(col=>visible.includes(col.key));
 const lastPage=Math.max(1,Math.ceil(total/pageSize));
 function value(asset:Asset,key:Column){
  if(key==='location')return location(asset)||'Belum dicatat';
  if(key==='purchase_cost'||key==='book_value')return asset[key]==null?'—':rupiah(asset[key]);
  if(key==='condition'||key==='usage_status')return label(asset[key]);
  return asset[key]||'—';
 }
 const [compact,setCompact]=useState(()=>readStored(preferenceKey+'.compact',false));
 useEffect(()=>{if(preferenceKey){remember(preferenceKey+'.compact',compact);remember(preferenceKey+'.columns',visible);remember(preferenceKey+'.widths',widths)}},[preferenceKey,compact,visible,widths]);
 function applyView(view:View){setCompact(view.compact);setVisible(view.visible);setWidths(view.widths);onUnit(view.unit);onQuery(view.query);onSort(view.sort);onFilters(view.filters||emptyInventoryFilters);onPageSize(view.pageSize||25);onPage(1)}

 const [selection,setSelection]=useState<Record<string,boolean>>({});
 const definitions:ColumnDef<Asset>[]=[{id:'name',header:'Aset',size:245,minSize:160},
   ...selected.map(col=>({id:col.key,header:col.title,size:col.key==='location'?230:150,minSize:105}))];
 const table=useReactTable({data:assets,columns:definitions,getCoreRowModel:getCoreRowModel(),getRowId:row=>row.id,
  columnResizeMode:'onChange',state:{columnSizing:widths,rowSelection:selection},onColumnSizingChange:setWidths,onRowSelectionChange:setSelection,manualSorting:true});
 const selectedIds=table.getSelectedRowModel().rows.map(row=>row.id);
 useEffect(()=>setSelection({}),[page,unit,query,sort,pageSize,filters]);
 return <section className={compact?"inventory-register compact":"inventory-register"} aria-label="Daftar inventaris">
  <div className="inventory-toolbar">
   <label className="search"><Search size={17} aria-hidden="true"/><span className="sr-only">Cari aset</span>
    <input placeholder="Cari nomor atau nama aset" value={query} onChange={e=>onQuery(e.target.value)}/>
   </label>
   <label className="inventory-unit"><span className="sr-only">Filter unit bisnis</span>
    <select value={unit} onChange={e=>onUnit(e.target.value)}>
     <option value="">Semua unit bisnis</option>{units.map(item=><option value={item.name} key={item.id}>{item.name}</option>)}
    </select>
   </label>
   <div className="inventory-tools">
    <details className="inventory-columns">
     <summary><Columns3 size={16} aria-hidden="true"/> Kolom</summary>
     <fieldset><legend>Kolom yang ditampilkan</legend>
      {available.map(col=><label key={col.key}><input type="checkbox" checked={visible.includes(col.key)} onChange={e=>{
       const enabled=e.target.checked;
       setVisible(previous=>enabled?[...previous,col.key]:previous.filter(key=>key!==col.key));
      }}/>{col.title}</label>)}
      <button type="button" onClick={()=>setVisible(defaults)}>Atur ulang</button>
     </fieldset>
    </details>
    <label className="register-density"><Switch checked={compact} onCheckedChange={setCompact}/> Rapat</label>
    {preferenceKey&&<details className="inventory-columns"><summary>Tampilan</summary><fieldset><legend>Tampilan tersimpan</legend>
      {Object.entries(views).map(([name,view])=><button type="button" key={name} onClick={()=>applyView(view)}>{name}</button>)}
      <label>Nama tampilan<input value={viewName} maxLength={60} onChange={e=>setViewName(e.target.value)}/></label>
      <button type="button" disabled={!viewName.trim()} onClick={()=>{const next={...views,[viewName.trim()]:{compact,visible,widths,unit,query,sort,filters,pageSize}};remember(preferenceKey+'.views',next);setViews(next);setViewName('')}}>Simpan tampilan</button>
    </fieldset></details>}<details className="inventory-excel"><summary>Excel</summary>{excel}</details>
   </div>
  </div>
  <InventoryFilterBar filters={filters} onChange={onFilters} api={api}/>
  <div className="inventory-meta">
   <span>{loading?'Memuat aset…':failed?'Sebagian data gagal dimuat':total.toLocaleString('id-ID')+' aset'}</span>
   {(unit||query)&&<button onClick={()=>{onUnit('');onQuery('')}}>Hapus filter</button>}
  </div>
  <div className="table-scroll inventory-scroll" tabIndex={0} aria-label="Tabel inventaris" aria-busy={loading}>
   {selectedIds.length>0&&<button className="register-bulk" onClick={()=>onExport(selectedIds)}>Ekspor {selectedIds.length} aset terpilih</button>}
   {selectedIds.length>=2&&<button className="register-bulk" onClick={()=>onGroup(selectedIds)}>Siapkan disposal untuk {selectedIds.length} aset</button>}
   <Table style={{width:table.getTotalSize()+46,tableLayout:'fixed'}}>
    <TableHeader>{table.getHeaderGroups().map(group=><TableRow key={group.id}>
      <TableHead style={{width:46}}><Checkbox disabled={loading} aria-label="Pilih semua aset pada halaman ini" checked={table.getIsAllRowsSelected()} indeterminate={table.getIsSomeRowsSelected()} onCheckedChange={checked=>table.toggleAllRowsSelected(checked)}/></TableHead>
      {group.headers.map(header=><TableHead key={header.id} style={{width:header.getSize(),position:'relative'}} aria-sort={sort===header.id?'ascending':sort==='-'+header.id?'descending':'none'}>
        <button onClick={()=>onSort(sort===header.id?'-'+header.id:header.id)}>{String(header.column.columnDef.header)} {sort===header.id?'↑':sort==='-'+header.id?'↓':''}</button>
        <span className="register-resizer" role="separator" aria-label={'Lebar '+header.column.columnDef.header} aria-orientation="vertical" aria-valuenow={header.getSize()} tabIndex={0}
          onMouseDown={header.getResizeHandler()} onTouchStart={header.getResizeHandler()} onKeyDown={e=>{
            if(e.key!=='ArrowLeft'&&e.key!=='ArrowRight')return;e.preventDefault();
            table.setColumnSizing(old=>({...old,[header.id]:Math.max(header.column.columnDef.minSize??100,header.getSize()+(e.key==='ArrowLeft'?-12:12))}));
          }}/>
      </TableHead>)}
    </TableRow>)}</TableHeader>
    <TableBody>{table.getRowModel().rows.map(row=><TableRow key={row.id} onClick={()=>{if(!loading)onOpen(row.original)}}>
      <TableCell onClick={event=>event.stopPropagation()}><Checkbox disabled={loading} aria-label={'Pilih '+row.original.inventory_no} checked={row.getIsSelected()} onCheckedChange={checked=>row.toggleSelected(checked)}/></TableCell>
      <th scope="row" className="register-pinned"><a className="inventory-asset" href={'/assets/'+row.original.id} onClick={e=>{e.stopPropagation();if(!e.ctrlKey&&!e.metaKey&&!e.shiftKey){e.preventDefault();onOpenPage(row.original)}}}>
        <AssetThumbnail asset={row.original} getFile={getFile}/><span className="inventory-asset-name"><strong>{row.original.name}</strong><span className="mono">{row.original.inventory_no}</span></span></a><button disabled={loading} className="inventory-preview" onClick={e=>{e.stopPropagation();onOpen(row.original)}} aria-label={'Pratinjau '+row.original.inventory_no}>Pratinjau</button></th>
      {selected.map(col=><TableCell key={col.key} className={['purchase_cost','book_value'].includes(col.key)?'numeric tabular':''}>{value(row.original,col.key)}</TableCell>)}
    </TableRow>)}</TableBody>
   </Table>
   {loading && assets.length===0 && <Skeleton className="h-12 w-full" aria-label="Memuat aset"/>}
   {!loading&&!assets.length&&<p className="table-message">{failed?'Coba muat ulang halaman.':'Tidak ada aset yang cocok dengan filter ini.'}</p>}
  </div>
  <div className="pagination"><label>Baris per halaman<select aria-label="Baris per halaman inventaris" value={pageSize} onChange={event=>onPageSize(Number(event.target.value))}>{[10,25,50,100].map(value=><option key={value}>{value}</option>)}</select></label><span>Halaman {Math.min(page,lastPage)} dari {lastPage}</span><div className="row-actions">
   <button disabled={page<=1||loading} onClick={()=>onPage(page-1)}>Sebelumnya</button>
   <button disabled={page>=lastPage||loading} onClick={()=>onPage(page+1)}>Berikutnya</button>
  </div></div>
 </section>;
}

export function AssetDetail({asset,record,photo,qr,busy,error,onClose,onEdit,onMove,onArchive,onDocument,getHistory,vehicle,onOpenPage}:{
 asset:Asset;record:Registration|null;photo:string;qr:string;busy:boolean;error:string;onClose:()=>void;
 onEdit:()=>void;onMove:()=>void;onArchive:()=>void;onDocument:()=>void;getHistory:(id:string,signal:AbortSignal)=>Promise<Transfer[]>;vehicle?:ReactNode;onOpenPage:()=>void;
}){
 const[historyOpen,setHistoryOpen]=useState(false);
 const[history,setHistory]=useState<Transfer[]|null>(null);
 const[historyError,setHistoryError]=useState('');
 const panel=useRef<HTMLElement>(null);
 useEffect(()=>{
  const previous=document.activeElement;
  panel.current?.focus();
  return()=>{if(previous instanceof HTMLElement&&previous.isConnected)previous.focus()};
 },[]);
 useEffect(()=>{
  if(!historyOpen)return;
  const controller=new AbortController();
  setHistory(null);setHistoryError('');
  getHistory(asset.id,controller.signal).then(items=>{if(!controller.signal.aborted)setHistory(items)})
   .catch((err:Error)=>{if(!controller.signal.aborted)setHistoryError(err.message)});
  return()=>controller.abort();
 },[asset.id,getHistory,historyOpen]);
 const details=record??asset;
 const facts=[
  ['Kategori',asset.category],['Unit bisnis',asset.unit],['Kondisi',label(asset.condition)],
  ['Status',label(asset.usage_status)],['Nomor seri',record?.serial_number],['PIC',details.custodian],
  ['Harga perolehan',record?.purchase_cost!=null?rupiah(record.purchase_cost):null],
 ];
 return <div className="overlay" onMouseDown={onClose}>
  <aside className="drawer inventory-detail" ref={panel} tabIndex={-1} role="dialog" aria-modal="true" aria-label={asset.name}
   onMouseDown={event=>event.stopPropagation()} onKeyDown={event=>{if(event.key==='Escape'){event.stopPropagation();onClose()}}}>
   <RecordHeader reference={asset.inventory_no} title={asset.name} status={<button type="button" className="close" onClick={onClose} aria-label="Tutup detail"><X size={22}/></button>}/>
   <a href={'/assets/'+asset.id} onClick={event=>{if(!event.ctrlKey&&!event.metaKey&&!event.shiftKey){event.preventDefault();onOpenPage()}}}>Buka halaman detail</a>
   <div className="asset-detail-tabs" aria-label="Tampilan detail">
    <button aria-pressed={!historyOpen} onClick={()=>setHistoryOpen(false)}>Ringkasan</button>
    <button aria-pressed={historyOpen} onClick={()=>setHistoryOpen(true)}>Riwayat lokasi</button>
   </div>
   {historyOpen?<section className="asset-transfer-history" aria-label="Riwayat lokasi">
    {historyError?<p role="alert" className="error">{historyError}</p>:history===null?<p role="status">Memuat riwayat…</p>:history.length===0?<p>Aset ini belum pernah dipindahkan.</p>:
     <ol>{history.map(move=><li key={move.id}><strong>{move.to}</strong><span>Dari {move.from||'lokasi yang belum tercatat'}</span>
      <p>{move.reason}</p><time dateTime={move.created_at}>{new Date(move.created_at).toLocaleString('id-ID',{timeZone:'Asia/Makassar',dateStyle:'medium',timeStyle:'short'})}</time><span>{move.actor}</span>
     </li>)}</ol>}
   </section>:<>
    {error&&<p role="alert" className="error">{error}</p>}
    {photo?<img className="asset-record-photo" src={photo} alt={'Foto '+asset.name}/>:!busy&&!error&&
     <div className="asset-no-photo"><ImageIcon size={16} aria-hidden="true"/> Belum ada foto</div>}
    <section className="asset-detail-location"><h3>Lokasi saat ini</h3><p>{location(details)||'Lokasi belum dicatat.'}</p></section>
    <Facts items={facts.filter(([,v])=>v).map(([key,value])=>[String(key),value])}/>
    {vehicle}
    {qr&&<Accordion className="asset-detail-qr"><AccordionItem><AccordionTrigger>Label QR</AccordionTrigger><AccordionPanel><div className="qr-label">
     <img src={qr} alt={'QR aset '+asset.inventory_no}/><a href={qr} download={asset.inventory_no+'-qr.png'}>Unduh label QR</a>
    </div></AccordionPanel></AccordionItem></Accordion>}
   </>}
   <footer className="asset-detail-actions row-actions">{record?.can_write&&<><button onClick={onEdit}>Ubah data</button><button onClick={onMove}>Pindahkan aset</button><button onClick={onDocument}>Unggah dokumen</button></>}<button className="danger" onClick={onArchive}>Ajukan disposal</button></footer>
  </aside>
 </div>;
}
