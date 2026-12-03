import {useState} from 'react';
import {Input} from './coss/input';
type Node={id:string;name:string;parent_id:string|null;unit:string;asset_count:number};
export function LocationBrowser({nodes,selected,choose}:{nodes:Node[];selected:string;choose:(id:string)=>void}){
 const [query,setQuery]=useState(''),[folded,setFolded]=useState<string[]>([]);
 const children=new Map<string,Node[]>();
 for(const node of nodes){const key=node.parent_id??'unit:'+node.unit;children.set(key,[...(children.get(key)??[]),node])}
 const term=query.trim().toLocaleLowerCase('id');
 function branch(node:Node,ancestors:string[]):React.ReactNode{
  if(ancestors.includes(node.id))return null;
  const descendants=(children.get(node.id)??[]).map(child=>branch(child,[...ancestors,node.id])).filter(Boolean);
  if(term&&!descendants.length&&!node.name.toLocaleLowerCase('id').includes(term)&&!node.unit.toLocaleLowerCase('id').includes(term))return null;
  const open=Boolean(term)||!folded.includes(node.id);
  return <li key={node.id}><div>{descendants.length>0&&<button aria-expanded={open} aria-label={'Turunan '+node.name} onClick={()=>setFolded(v=>open?[...v,node.id]:v.filter(id=>id!==node.id))}>{open?'−':'+'}</button>}
   <button aria-pressed={selected===node.id} onClick={()=>choose(node.id)}>{node.name}<strong>{node.asset_count}</strong></button></div>{open&&descendants.length>0&&<ul>{descendants}</ul>}</li>;
 }
 return <div className="location-browser"><Input nativeInput aria-label="Cari unit atau lokasi" placeholder="Cari unit atau lokasi" value={query} onChange={e=>setQuery(e.target.value)}/>
 {[...new Set(nodes.map(n=>n.unit))].map(unit=>{const tree=children.get('unit:'+unit)?.map(n=>branch(n,[])).filter(Boolean);return tree?.length?<section key={unit}><h3>{unit}</h3><ul>{tree}</ul></section>:null})}</div>;
}
