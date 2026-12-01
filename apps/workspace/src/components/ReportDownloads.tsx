import {useState} from 'react';
import {Button} from './coss/button';
export function ReportDownloads({kind,filters}:{kind:'verification'|'disposal';filters:Record<string,string>}){
 const [busy,setBusy]=useState(false),[error,setError]=useState('');
 async function download(format:'pdf'|'xlsx'){
  if(busy)return;setBusy(true);setError('');
  try{
   const base=(import.meta.env.VITE_WBL_API_ORIGIN??'').replace(/\/$/,'');
   const response=await fetch(base+'/api/v1/reports/export/'+kind+'/'+format+'?'+new URLSearchParams(filters),{headers:{Authorization:'Bearer '+sessionStorage.getItem('wbl_token')}});
   if(!response.ok)throw Error((await response.json()).error||'Laporan belum tersedia.');
   const url=URL.createObjectURL(await response.blob()),link=document.createElement('a');link.href=url;link.download='wbl-'+kind+'.'+format;
   link.click();setTimeout(()=>URL.revokeObjectURL(url),1000);
  }catch(e){setError((e as Error).message)}finally{setBusy(false)}
 }
 return <div className="row-actions" aria-label="Unduh laporan"><Button variant="outline" disabled={busy} onClick={()=>download('xlsx')}>Unduh Excel</Button><Button variant="outline" disabled={busy} onClick={()=>download('pdf')}>Unduh PDF</Button>{error&&<p role="alert">{error}</p>}</div>;
}
