import {Archive,Check,FilePenLine,RotateCcw,Send,X} from 'lucide-react';
import {Fade} from '@animate-ui/react/primitives/effects/fade';
import {useReducedMotion} from 'motion/react';
import {localDate} from '../format';
type Decision={id:string;from:string|null;to:string;note:string;at:string;actor:string;role?:string|null};
type Evidence={event_id:string;id:string;title:string;version_id:string;version_no:number};
export function DecisionTimeline({events,labels,documents,open}:{events:Decision[];labels:Record<string,string>;documents:Evidence[];open:(id:string,version:string)=>void}){
 const reduced=useReducedMotion();
 const icons:Record<string,typeof Check>={draft:FilePenLine,submitted:Send,approved:Check,completed:Archive,revision:RotateCcw,rejected:X,cancelled:X};
 return <section className="decision-history disposal-timeline"><h3>Riwayat keputusan</h3><Fade initialOpacity={reduced?1:0.7} transition={{duration:reduced?0:0.16}}><ol>{events.map((event,index)=>{
   const Icon=icons[event.to]??FilePenLine;
   return <li key={event.id} aria-current={index===events.length-1?'step':undefined}><Icon size={18} aria-hidden="true"/><div>
    <header><strong>{labels[event.to]??event.to}</strong><time dateTime={event.at}>{localDate(event.at,true)} WITA</time></header>
    <span>{event.actor}{event.role?' · '+event.role:''}</span>
    {event.from&&<small>Dari {labels[event.from]?.toLowerCase()??event.from}</small>}
    {event.note&&<p>{event.note}</p>}{documents.filter(doc=>doc.event_id===event.id).map(doc=>
    <button type="button" key={doc.version_id} onClick={()=>open(doc.id,doc.version_id)}>{doc.title} · v{doc.version_no}</button>)}</div></li>;
 })}</ol></Fade></section>;
}
