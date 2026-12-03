import {useEffect,useId,useState} from 'react';
import {Controller,useForm} from 'react-hook-form';
import {zodResolver} from '@hookform/resolvers/zod';
import {z} from 'zod';
import {Button} from './coss/button';
import {Input} from './coss/input';
import {Textarea} from './coss/textarea';
import {Field,FieldLabel} from './coss/field';
import {Combobox,ComboboxInput,ComboboxPopup,ComboboxList,ComboboxItem,ComboboxEmpty} from './coss/combobox';
import {useNavigationGuard,useUnsavedForm} from './NavigationGuard';
import {localDate} from '../format';
import './legal-amendments.css';

type Api=(path:string,options?:RequestInit)=>Promise<any>;
type Person={id:string;name:string};
type Snapshot={responsible:string;owner?:string;agency:string|null;deadline:string|null;reference:string|null;notes:string|null;issued_on:string|null;expires_on:string|null;document_id:string};
type Amendment={id:string;revision:number;kind:'amendment'|'renewal';reason:string;actor:string;at:string;before:Snapshot;after:Snapshot};
type Lifecycle={revision:number;current:Snapshot;original:Snapshot;history:Amendment[]};
const fields=[['responsible','Penanggung jawab'],['agency','Instansi terkait'],['deadline','Batas pengurusan'],['reference','Nomor dokumen'],['notes','Catatan'],['issued_on','Tanggal terbit'],['expires_on','Masa berlaku']] as const;
const date=z.string().refine(value=>value===''||(/^\d{4}-\d{2}-\d{2}$/.test(value)&&value.slice(0,4)!=='0000'&&!Number.isNaN(Date.parse(value))&&new Date(value).toISOString().slice(0,10)===value),'Isi tanggal yang valid.');
const schema=z.object({responsible:z.string().uuid('Pilih PIC internal aktif.'),agency:z.string().trim().max(240),deadline:date,reference:z.string().trim().max(240),notes:z.string().trim().max(8000),issued:date,expires:date,reason:z.string().trim().min(1,'Isi alasan perubahan.').max(4000)}).superRefine((value,ctx)=>{
 if(value.issued&&value.expires&&value.expires<value.issued)ctx.addIssue({code:'custom',path:['expires'],message:'Masa berlaku tidak boleh mendahului tanggal terbit.'});
});
type Values=z.infer<typeof schema>;

function AmendmentForm({snapshot,revision,kind,people,api,id,onSaved,onReload,onCancel}:{snapshot:Snapshot;revision:number;kind:'amendment'|'renewal';people:Person[];api:Api;id:string;onSaved:()=>void;onReload:()=>void;onCancel:()=>void}){
 const prefix=useId(),guard=useNavigationGuard();
 const [error,setError]=useState('');
 const {register,control,handleSubmit,setError:fieldError,reset,formState:{errors,isDirty,isSubmitting}}=useForm<Values>({resolver:zodResolver(schema),defaultValues:{responsible:snapshot.responsible,agency:snapshot.agency||'',deadline:snapshot.deadline||'',reference:snapshot.reference||'',notes:snapshot.notes||'',issued:snapshot.issued_on||'',expires:snapshot.expires_on||'',reason:''}});
 useUnsavedForm(isDirty,isSubmitting,'perubahan legalitas',()=>{reset();onCancel()});
 async function save(values:Values){
  if(!people.some(person=>person.id===values.responsible)){fieldError('responsible',{message:'Pilih PIC internal yang masih aktif.'});return}
  if(kind==='renewal'&&(!values.issued||!values.expires)){fieldError(!values.issued?'issued':'expires',{message:'Isi tanggal terbit dan masa berlaku perpanjangan.'});return}
  setError('');
  try{await api('/legal/'+id+'/amendments',{method:'POST',body:JSON.stringify({...values,revision,kind})});reset(values);onSaved()}
  catch(cause){setError((cause as Error).message)}
 }
 const attributes=(name:keyof Values)=>({id:prefix+name,'aria-invalid':!!errors[name],'aria-describedby':errors[name]?prefix+name+'-error':undefined});
 const message=(name:keyof Values)=>errors[name]&&<p className="error" id={prefix+name+'-error'} role="alert">{errors[name]?.message}</p>;
 return <form className="legal-amendment-form" noValidate onSubmit={handleSubmit(save)} aria-busy={isSubmitting}>
  <header><h3>{kind==='renewal'?'Perpanjang legalitas':'Ubah data legalitas'}</h3><p>Revisi {revision}. Setiap perubahan menyimpan nilai sebelumnya beserta alasan dan pelakunya.</p></header>
  <fieldset disabled={isSubmitting}><legend>Penanggung jawab dan pengurusan</legend><div className="legal-amendment-grid">
   <Field invalid={!!errors.responsible}><FieldLabel htmlFor={prefix+'responsible'}>PIC internal aktif</FieldLabel><Controller control={control} name="responsible" render={({field})=><Combobox items={people} value={people.find(person=>person.id===field.value)||null} itemToStringLabel={person=>person.name} itemToStringValue={person=>person.id} onValueChange={person=>field.onChange(person?.id||'')} disabled={isSubmitting}><ComboboxInput {...attributes('responsible')} onBlur={field.onBlur} ref={field.ref} placeholder="Cari penanggung jawab"/><ComboboxPopup><ComboboxEmpty>Tidak ada PIC aktif yang cocok.</ComboboxEmpty><ComboboxList>{(person:Person)=><ComboboxItem key={person.id} value={person}>{person.name}</ComboboxItem>}</ComboboxList></ComboboxPopup></Combobox>}/>{message('responsible')}</Field>
   {([['agency','Instansi terkait','text'],['reference','Nomor dokumen','text'],['deadline','Batas pengurusan','date']] as const).map(([name,label,type])=><Field key={name} invalid={!!errors[name]}><FieldLabel htmlFor={prefix+name}>{label}</FieldLabel><Input nativeInput type={type} maxLength={type==='text'?240:undefined} {...register(name)} {...attributes(name)}/>{message(name)}</Field>)}
  </div></fieldset>
  <fieldset disabled={isSubmitting}><legend>Tanggal legalitas</legend><p>{kind==='renewal'?'Isi tanggal terbit dan masa berlaku untuk perpanjangan ini.':'Periksa tanggal sesuai dokumen. Untuk perpanjangan, gunakan tindakan Perpanjang legalitas.'}</p><div className="legal-amendment-grid">
   {([['issued','Tanggal terbit'],['expires','Masa berlaku']] as const).map(([name,label])=><Field key={name} invalid={!!errors[name]}><FieldLabel htmlFor={prefix+name}>{label}</FieldLabel><Input nativeInput type="date" {...register(name)} {...attributes(name)}/>{message(name)}</Field>)}
  </div></fieldset>
  <fieldset disabled={isSubmitting}><legend>Catatan dan alasan</legend>
   <Field invalid={!!errors.notes}><FieldLabel htmlFor={prefix+'notes'}>Catatan berkas</FieldLabel><Textarea rows={3} maxLength={8000} {...register('notes')} {...attributes('notes')}/>{message('notes')}</Field>
   <Field invalid={!!errors.reason}><FieldLabel htmlFor={prefix+'reason'}>Alasan {kind==='renewal'?'perpanjangan':'perubahan'} (wajib)</FieldLabel><Textarea rows={3} maxLength={4000} {...register('reason')} {...attributes('reason')}/>{message('reason')}</Field>
  </fieldset>
  <p>Dokumen asli dan versi sebelumnya tetap tersedia. Unggah bukti terbaru melalui bagian dokumen pendukung setelah menyimpan.</p>
  {error&&<div role="alert"><p className="error">{error}</p><Button type="button" variant="outline" disabled={isSubmitting} onClick={()=>guard.run(onReload)}>Muat ulang data berkas</Button><p>Salin perubahan yang diperlukan sebelum memuat ulang.</p></div>}
  <footer className="row-actions"><Button type="button" variant="outline" disabled={isSubmitting} onClick={()=>guard.run(onCancel)}>Batal</Button><Button type="submit" disabled={!isDirty||isSubmitting} loading={isSubmitting}>Simpan {kind==='renewal'?'perpanjangan':'perubahan'}</Button></footer>
 </form>
}

export function LegalAmendments({id,context,api,people,refresh,onSaved}:{id:string;context:string;api:Api;people:Person[];refresh:number;onSaved:()=>void}){
 const [data,setData]=useState<Lifecycle|null>(null),[error,setError]=useState(''),[loading,setLoading]=useState(true),[retry,setRetry]=useState(0);
 const [editing,setEditing]=useState<{snapshot:Snapshot;revision:number;kind:'amendment'|'renewal'}|null>(null);
 const [saved,setSaved]=useState(false);
 useEffect(()=>{const request=new AbortController();setLoading(true);setError('');api('/legal/'+id+'/amendments',{signal:request.signal}).then(result=>{if(!request.signal.aborted)setData(result)}).catch(cause=>{if(!request.signal.aborted)setError(cause.message)}).finally(()=>{if(!request.signal.aborted)setLoading(false)});return()=>request.abort()},[api,id,refresh,retry]);
 function value(snapshot:Snapshot,key:typeof fields[number][0]){if(key==='responsible')return snapshot.owner||people.find(person=>person.id===snapshot.responsible)?.name||snapshot.responsible;const raw=snapshot[key];return key.endsWith('_on')||key==='deadline'?localDate(raw):raw||'Belum tercatat'}
 return <section className="legal-amendments" aria-label="Perubahan legalitas">
  <header><h3>Perubahan dan perpanjangan</h3><p>{context}</p></header>
  {loading&&<p role="status">Memuat revisi dan riwayat legalitas…</p>}
  {error&&<div role="alert"><p className="error">{error}</p><Button variant="outline" onClick={()=>setRetry(n=>n+1)}>Coba muat riwayat lagi</Button></div>}
  {saved&&<p role="status">Perubahan legalitas tersimpan.</p>}
  {data&&!editing&&<div className="row-actions"><Button disabled={loading||!!error} onClick={()=>{setSaved(false);setEditing({snapshot:data.current,revision:data.revision,kind:'amendment'})}}>Ubah data legalitas</Button><Button variant="outline" disabled={loading||!!error} onClick={()=>{setSaved(false);setEditing({snapshot:data.current,revision:data.revision,kind:'renewal'})}}>Perpanjang legalitas</Button></div>}
  {editing&&<AmendmentForm id={id} api={api} people={people} {...editing} onCancel={()=>setEditing(null)} onReload={()=>{setEditing(null);setRetry(n=>n+1);onSaved()}} onSaved={()=>{setEditing(null);setSaved(true);setRetry(n=>n+1);onSaved()}}/>}
  {data&&<><details><summary>Data awal yang dipertahankan</summary><p>Data awal adalah kondisi saat pencatatan atau saat fitur riwayat perubahan mulai tersedia.</p><dl className="legal-amendment-values">{fields.map(([key,label])=><div key={key}><dt>{label}</dt><dd>{value(data.original,key)}</dd></div>)}</dl></details>
  <h3>Riwayat perubahan data</h3>{!data.history.length?<p>Belum ada perubahan data atau perpanjangan yang dicatat.</p>:<ol className="legal-amendment-history">{data.history.map(entry=><li key={entry.id}><h4>{entry.kind==='renewal'?'Perpanjangan':'Perubahan'} · Revisi {entry.revision}</h4><p>{entry.reason}</p><p>{entry.actor} · {localDate(entry.at,true)}</p><dl className="legal-amendment-values">{fields.filter(([key])=>entry.before[key]!==entry.after[key]).map(([key,label])=><div key={key}><dt>{label}</dt><dd><span>Sebelumnya: {value(entry.before,key)}</span><span>Sesudah: {value(entry.after,key)}</span></dd></div>)}</dl></li>)}</ol>}</>}
 </section>
}
