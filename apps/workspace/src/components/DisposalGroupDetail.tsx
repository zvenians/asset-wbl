import {useEffect, useRef, useState} from 'react';
import {motion, useReducedMotion} from 'motion/react';
import {ArrowLeft, ArrowRight, FileText} from 'lucide-react';
import type {Request as DisposalRequest} from '../disposal';
import {Button} from './coss/button';
import {Badge} from './coss/badge';
import {RecordHeader} from './RecordLayout';
import './disposal-group-detail.css';

type Member = DisposalRequest & {unit:string;documents:{id:string;title:string;version_id:string|null;version_no:number|null;stage:string|null}[]};
type Group = {id:string;number:string;items:Member[];progress:{total:number;completed:number;open:number;statuses:Record<string,number>}};

export function DisposalGroupDetail({api,groupID,statuses,actions,onOpen,onPreview,onBack}:{
  api:(path:string,options?:RequestInit)=>Promise<Group>;groupID:string;statuses:Record<string,string>;actions:Record<string,string>;
  onOpen:(member:DisposalRequest)=>void;onPreview:(id:string,version:string)=>void;onBack:()=>void;
}) {
  const [result,setResult]=useState<{key:string;data?:Group;error?:string}|null>(null);
  const [attempt,setAttempt]=useState(0);
  const heading=useRef<HTMLElement>(null);
  const reduced=useReducedMotion();
  useEffect(()=>{heading.current?.focus()},[]);
  useEffect(()=>{
    const controller=new AbortController();
    setResult(null);
    api('/disposals/groups/'+encodeURIComponent(groupID),{signal:controller.signal})
      .then(data=>{if(!controller.signal.aborted)setResult({key:groupID,data})})
      .catch((error:Error)=>{if(!controller.signal.aborted)setResult({key:groupID,error:error.message||'Detail kelompok belum bisa dimuat.'})});
    return()=>controller.abort();
  },[api,groupID,attempt]);
  const current=result?.key===groupID?result:null;
  const group=current?.data;
  return <motion.section ref={heading} tabIndex={-1} className="disposal-group-detail" aria-label="Detail kelompok disposal"
    initial={reduced?false:{opacity:0}} animate={{opacity:1}} transition={{duration:.15}}>
    <Button type="button" variant="outline" onClick={onBack}><ArrowLeft size={16}/>Kembali ke pengajuan</Button>
    <RecordHeader reference={group?.number??'Kelompok disposal'} title="Status setiap aset"/>
    {!current?<p role="status">Memuat aset dan bukti kelompok…</p>:current.error?<div role="alert"><p>{current.error}</p>
      <Button type="button" variant="outline" onClick={()=>setAttempt(n=>n+1)}>Coba lagi</Button></div>:group&&<>
      <div className="disposal-group-progress"><label htmlFor="disposal-group-progress">{group.progress.completed} dari {group.progress.total} aset terlihat selesai</label>
        <progress id="disposal-group-progress" value={group.progress.completed} max={Math.max(1,group.progress.total)}/>
        <p>{group.progress.open} sedang diproses. Ringkasan hanya mencakup aset yang dapat Anda akses.</p>
        <ul aria-label="Status aset terlihat">{Object.entries(group.progress.statuses).map(([status,count])=><li key={status}>{statuses[status]??status}: <strong>{count}</strong></li>)}</ul>
      </div>
      {group.items.length===0?<p role="status">Tidak ada aset yang dapat diakses. Kembali ke pengajuan untuk memilih kelompok lain.</p>:
      <div className="disposal-group-table" role="region" aria-label="Aset dalam kelompok" tabIndex={0}><table>
        <caption>Pengajuan dan bukti per aset</caption>
        <thead><tr><th scope="col">Aset / inventaris</th><th scope="col">Unit bisnis</th><th scope="col">Status</th><th scope="col">Bukti terhubung</th><th scope="col">Review pengajuan</th></tr></thead>
        <tbody>{group.items.map(member=><tr key={member.id}>
          <th scope="row"><strong>{member.asset}</strong><span className="mono">{member.inventory_no}</span><span className="mono">{member.request_no}</span></th>
          <td>{member.unit}</td><td><Badge variant={member.status==='completed'?'success':member.status==='rejected'?'error':'secondary'}>{statuses[member.status]??member.status}</Badge></td>
          <td>{member.documents.length===0?<span>Belum ada bukti terhubung yang dapat diakses.</span>:<ul className="disposal-group-documents">{member.documents.map(doc=><li key={doc.id}>
            {doc.version_id?<Button type="button" variant="ghost" onClick={()=>onPreview(doc.id,doc.version_id!)}><FileText size={15}/>{doc.title}{doc.version_no!==null&&' · Versi '+doc.version_no}</Button>:<span>{doc.title} · Versi perlu diverifikasi</span>}
            {doc.stage&&<small>Tahap: {statuses[doc.stage]??doc.stage}</small>}
          </li>)}</ul>}</td>
          <td><Button type="button" variant="outline" aria-label={'Buka pengajuan '+member.inventory_no} onClick={()=>onOpen(member)}>Buka pengajuan<ArrowRight size={15}/></Button>
            <small>{member.available_actions.length?member.available_actions.map(action=>actions[action]??action).join(' · '):'Tidak ada tindakan tersedia untuk Anda.'}</small></td>
        </tr>)}</tbody>
      </table></div>}
    </>}
  </motion.section>;
}
