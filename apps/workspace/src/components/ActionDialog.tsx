import {useEffect,useState} from 'react';
import type {FormEvent} from 'react';
import {Dialog} from '@animate-ui/react/primitives/base-ui/dialog';
import {Button} from './coss/button';
import {Input} from './coss/input';

export type ActionField={name:string;label:string;value?:string;required?:boolean;kind?:'text'|'textarea'|'select';options?:{value:string;label:string}[]};
export type ActionConfig={title:string;description?:string;confirm:string;fields?:ActionField[];onSubmit:(values:Record<string,string>)=>Promise<void>};

export function ActionDialog({config,onClose}:{config:ActionConfig|null;onClose:()=>void}){
 const[values,setValues]=useState<Record<string,string>>({});
 const[busy,setBusy]=useState(false),[error,setError]=useState('');
 useEffect(()=>{setValues(Object.fromEntries(config?.fields?.map(field=>[field.name,field.value??''])??[]));setError('')},[config]);
 async function submit(event:FormEvent){event.preventDefault();if(!config||busy)return;setBusy(true);setError('');try{await config.onSubmit(values);onClose()}catch(cause){setError((cause as Error).message)}finally{setBusy(false)}}
 return <Dialog.Root open={!!config} onOpenChange={open=>{if(!open&&!busy)onClose()}}><Dialog.Portal><Dialog.Backdrop className="command-backdrop"/><div className="action-dialog-viewport"><Dialog.Popup className="action-dialog" aria-label={config?.title||'Tindakan'}><form onSubmit={submit}><div className="action-dialog-heading"><div><h2>{config?.title}</h2>{config?.description&&<p>{config.description}</p>}</div></div><div className="action-dialog-fields">{config?.fields?.map(field=><label key={field.name}>{field.label}{field.kind==='textarea'?<textarea required={field.required} value={values[field.name]??''} onChange={e=>setValues({...values,[field.name]:e.target.value})}/>:field.kind==='select'?<select required={field.required} value={values[field.name]??''} onChange={e=>setValues({...values,[field.name]:e.target.value})}>{field.options?.map(option=><option key={option.value} value={option.value}>{option.label}</option>)}</select>:<Input nativeInput required={field.required} value={values[field.name]??''} onChange={e=>setValues({...values,[field.name]:e.target.value})}/>}</label>)}{error&&<p role="alert" className="error">{error}</p>}</div><div className="action-dialog-actions"><Button variant="outline" onClick={onClose} disabled={busy}>Batal</Button><Button type="submit" loading={busy}>{config?.confirm||'Simpan'}</Button></div></form></Dialog.Popup></div></Dialog.Portal></Dialog.Root>
}
