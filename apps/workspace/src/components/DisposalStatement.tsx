import {Facts} from './RecordLayout';
import {localDate,rupiah} from '../format';
export function DisposalStatement({snapshot}:{snapshot:Record<string,string|null>}){
 const basis=Number(snapshot.basis),accumulated=Number(snapshot.accumulated);
 const ratio=basis>0&&snapshot.accumulated!=null?Math.min(100,Math.max(0,accumulated/basis*100)):null;
 return <section className="record-statement"><header><h3>Nilai saat realisasi</h3><span>Simulasi · {localDate(snapshot.effective_on)}</span></header>
   <div className="statement-balances"><div><span>Harga perolehan</span><strong>{rupiah(snapshot.acquisition)}</strong></div>
     <div><span>Nilai buku</span><strong>{rupiah(snapshot.book_value)}</strong></div></div>
   {ratio!==null&&<div className="statement-composition"><progress value={ratio} max={100} aria-label="Porsi dasar yang sudah disusutkan"/>
   <span>{new Intl.NumberFormat('id-ID',{style:'percent',maximumFractionDigits:1}).format(ratio/100)} dari dasar penyusutan sudah dibebankan</span></div>}
   <Facts items={Object.entries({basis:'Dasar penyusutan',accumulated:'Akumulasi penyusutan',residual:'Nilai residu',revaluation_delta:'Penyesuaian revaluasi',proceeds:'Hasil penjualan',costs:'Biaya disposal'}).map(([key,label])=>[label,rupiah(snapshot[key])])}/>
   <footer>Kebijakan nilai awal bulan · <code>{snapshot.policy_version}</code></footer>
 </section>;
}
