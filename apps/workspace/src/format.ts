const integers = new Intl.NumberFormat('id-ID');
const calendar = new Intl.DateTimeFormat('id-ID', {day:'numeric',month:'short',year:'numeric',timeZone:'Asia/Makassar'});
const clock = new Intl.DateTimeFormat('id-ID', {day:'numeric',month:'short',year:'numeric',hour:'2-digit',minute:'2-digit',timeZone:'Asia/Makassar'});

// Keep the database decimal string intact, including amounts above Number.MAX_SAFE_INTEGER.
export function rupiah(value:string|number|null|undefined, empty='Belum tercatat'){
  if(value==null || value==='')return empty;
  const match=/^(-?)(\d+)(?:\.(\d+))?$/.exec(String(value));
  if(!match)return empty;
  const fraction=match[3]?.replace(/0+$/,'')??'';
  return (match[1]?'−':'')+'Rp'+integers.format(BigInt(match[2]))+(fraction?','+fraction:'');
}
export function localDate(value:string|null|undefined,withTime=false){
  if(!value)return 'Belum tercatat';
  const date=new Date(value);
  return Number.isNaN(date.valueOf())?'Belum tercatat':(withTime?clock:calendar).format(date);
}
