import {useState,type ReactNode} from 'react';
import {Input} from './coss/input';
import {Button} from './coss/button';
import {Table,TableHeader,TableHead,TableBody,TableRow,TableCell} from './coss/table';
import {EnterpriseDataTable,type RemoteRegister} from './EnterpriseDataTable';
type Column<T>={name:string;render:(item:T)=>ReactNode};
type Props<T extends {id:string}>={title:string;items:T[];columns:Column<T>[];searchText:(item:T)=>string;loading:boolean;remote?:RemoteRegister};
export function OperationRegister<T extends {id:string}>(props:Props<T>){return props.remote?<EnterpriseDataTable title={props.title} columns={props.columns} remote={props.remote}/>:<LocalOperationRegister {...props}/>}
function LocalOperationRegister<T extends {id:string}>({title,items,columns,searchText,loading}:Props<T>){
 const [query,setQuery]=useState(''),[page,setPage]=useState(1);
 const rows=items.filter(item=>searchText(item).toLocaleLowerCase('id').includes(query.trim().toLocaleLowerCase('id')));
 const pages=Math.max(1,Math.ceil(rows.length/15)),current=Math.min(pages,page);
 return <section className="operation-register"><header><h2>{title}</h2><Input nativeInput type="search" aria-label={'Cari di '+title} placeholder="Cari dalam daftar" value={query} onChange={e=>{setQuery(e.target.value);setPage(1)}}/></header>
 <Table><TableHeader><TableRow>{columns.map(c=><TableHead key={c.name}>{c.name}</TableHead>)}</TableRow></TableHeader>
 <TableBody>{rows.slice((current-1)*15,current*15).map(item=><TableRow key={item.id}>{columns.map(c=><TableCell key={c.name}>{c.render(item)}</TableCell>)}</TableRow>)}</TableBody></Table>
 {rows.length===0&&<p role="status">{loading?'Memuat daftar…':query?'Tidak ada hasil yang cocok.':'Belum ada catatan.'}</p>}
 <footer><span>{rows.length} catatan dalam daftar</span>{pages>1&&<div><Button variant="outline" disabled={current===1} onClick={()=>setPage(current-1)}>Sebelumnya</Button> <span>{current} / {pages}</span> <Button variant="outline" disabled={current===pages} onClick={()=>setPage(current+1)}>Berikutnya</Button></div>}</footer></section>;
}
