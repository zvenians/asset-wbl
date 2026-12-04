import {createContext,useCallback,useContext,useId,useLayoutEffect,useMemo,useRef,useState,type ReactNode} from 'react';
import {ActionDialog,type ActionConfig} from './ActionDialog';
type Blocker={label:string;busy:boolean;discard:()=>void};
type Guard={register:(id:string,blocker:Blocker)=>()=>void;pending:()=>boolean;run:(action:()=>void)=>void};
const Context=createContext<Guard|null>(null);
export function NavigationGuardProvider({children}:{children:ReactNode}){
 const blockers=useRef(new Map<string,Blocker>());
 const[confirmation,setConfirmation]=useState<ActionConfig|null>(null);
 const register=useCallback((id:string,blocker:Blocker)=>{blockers.current.set(id,blocker);return()=>{blockers.current.delete(id)}},[]);
 const pending=useCallback(()=>blockers.current.size>0,[]);
 const run=useCallback((action:()=>void)=>{
  const entries=[...blockers.current.values()];
  if(!entries.length){action();return}
  if(entries.some(entry=>entry.busy)){setConfirmation({title:'Penyimpanan masih berjalan',description:'Tunggu hasil penyimpanan sebelum berpindah halaman.',confirm:'Kembali ke formulir',onSubmit:async()=>{}});return}
  setConfirmation({title:'Tinggalkan perubahan?',description:'Perubahan yang belum disimpan pada '+entries.map(entry=>entry.label).join(' dan ')+' akan dibuang. Foto yang sudah diunggah tetap tersimpan.',confirm:'Buang perubahan dan lanjutkan',destructive:true,onSubmit:async()=>{
   if([...blockers.current.values()].some(entry=>entry.busy))throw Error('Tunggu hingga penyimpanan selesai.');
   for(const entry of blockers.current.values())entry.discard();
   blockers.current.clear();action();
  }});
 },[]);
 const guard=useMemo(()=>({register,pending,run}),[register,pending,run]);
 return <Context.Provider value={guard}>{children}<ActionDialog config={confirmation} onClose={()=>setConfirmation(null)}/></Context.Provider>
}
export function useNavigationGuard(){const value=useContext(Context);if(!value)throw Error('NavigationGuardProvider diperlukan');return value}
export function useUnsavedForm(dirty:boolean,busy:boolean,label:string,discard:()=>void){
 const id=useId(),guard=useNavigationGuard(),latest=useRef(discard);latest.current=discard;
 useLayoutEffect(()=>{if(!dirty&&!busy)return;return guard.register(id,{label,busy,discard:()=>latest.current()})},[guard,id,dirty,busy,label]);
}
