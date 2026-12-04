import {useEffect,useState} from 'react';
import {ActionDialog,type ActionConfig} from './ActionDialog';
import {OperationRegister} from './OperationRegister';
import {Button} from './coss/button';
type Option={id:string;name:string};
type Grant={id:string;person:string;capability:string;unit:string|null;department:string|null};
type Policy={id:string;unit:string;accounting:boolean};
const disposalNames:Record<string,string>={verify:'Verifikasi aset',account:'Review Accounting',approve:'Persetujuan',complete:'Realisasi'};
export default function Responsibilities({api,units,kind='disposal'}:{api:(path:string,opts?:RequestInit)=>Promise<any>;units:Option[];kind?:'disposal'|'maintenance'}){
 const names:Record<string,string>=kind==='maintenance'?{approve:'Persetujuan pekerjaan',verify:'Verifikasi hasil'}:disposalNames;
 const endpoint=kind==='maintenance'?'/admin/maintenance-responsibilities':'/admin/responsibilities';
 const [users,setUsers]=useState<Option[]>([]),[departments,setDepartments]=useState<Option[]>([]),[data,setData]=useState<{grants:Grant[];policies:Policy[]}>({grants:[],policies:[]});
 const [action,setAction]=useState<ActionConfig|null>(null),[error,setError]=useState(''),[revision,setRevision]=useState(0);
 useEffect(()=>{const req=new AbortController();Promise.all(['/admin/users','/master/departments',endpoint].map(path=>api(path,{signal:req.signal}))).then(([users,depts,result])=>{
  if(!req.signal.aborted){setUsers(users.filter((u:{active:boolean;role:string})=>u.active&&u.role!=='reporter'));setDepartments(depts);setData(result)}
 }).catch(e=>{if(!req.signal.aborted)setError(e.message)});return()=>req.abort()},[revision,api,endpoint]);
 async function change(body:Record<string,unknown>){await api(endpoint,{method:'POST',body:JSON.stringify(body)});setRevision(r=>r+1)}
 const options=(items:Option[])=>items.map(o=>({value:o.id,label:o.name}));
 return <><ActionDialog config={action} onClose={()=>setAction(null)}/>{error&&<p role="alert">{error}</p>}
 <Button onClick={()=>setAction({title:'Tugaskan tanggung jawab',confirm:'Simpan penugasan',fields:[
 {name:'user',label:'Personel',kind:'select',required:true,options:options(users)},
 {name:'capability',label:'Tanggung jawab',kind:'select',required:true,options:Object.entries(names).map(([value,label])=>({value,label}))},
 {name:'unit',label:'Unit bisnis',kind:'select',options:[{value:'',label:'Semua unit'},...options(units)]},
 {name:'department',label:'Departemen',kind:'select',options:[{value:'',label:'Semua departemen'},...options(departments)]}],onSubmit:values=>change({...values,action:'grant'})})}>Tambah penugasan</Button>
 <OperationRegister title={kind==='maintenance'?'Tanggung jawab maintenance':'Tanggung jawab disposal'} items={data.grants} loading={false} searchText={g=>[g.person,g.unit,names[g.capability]].join(' ')} columns={[
 {name:'Personel',render:g=>g.person},{name:'Tanggung jawab',render:g=>names[g.capability]},{name:'Unit',render:g=>g.unit??'Semua unit'},{name:'Departemen',render:g=>g.department??'Semua departemen'},
 {name:'Tindakan',render:g=><button onClick={()=>setAction({title:'Cabut penugasan',description:g.person+' · '+names[g.capability],confirm:'Cabut',destructive:true,onSubmit:()=>change({action:'revoke',id:g.id})})}>Cabut</button>}]}/>
 {kind==='disposal'&&<OperationRegister title="Kebijakan pengajuan baru · simulasi" items={data.policies} loading={false} searchText={p=>p.unit} columns={[
 {name:'Unit',render:p=>p.unit},{name:'Review Accounting',render:p=>p.accounting?'Wajib':'Dilewati'},{name:'Tindakan',render:p=><button onClick={()=>setAction({title:'Ubah review Accounting',description:p.unit+' · Berlaku pada pengajuan baru.',confirm:p.accounting?'Lewati review':'Wajibkan review',onSubmit:()=>change({action:'policy',unit:p.id,accounting:!p.accounting})})}>Ubah kebijakan</button>}]}/>}</>;
}
