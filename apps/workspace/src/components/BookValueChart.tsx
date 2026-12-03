import {useId,useState} from 'react';
import {rupiah} from '../format';
import './book-value-chart.css';

export type ValuePoint={period:string;expense:string;accumulated:string;book_value:string;revaluation_delta:string;state:string};
export const calculationStates:Record<string,string>={projection:'Proyeksi',current:'Periode berjalan',calculated:'Kalkulasi belum diproses',simulation_processed:'Simulasi diproses',locked:'Periode terkunci'};
export function BookValueChart({points}:{points:ValuePoint[]}){
 const title=useId();
 const[selected,setSelected]=useState<string|null>(null);
 const active=points.find(point=>point.period===selected)||points.at(-1);
 if(!active)return null;
 // Number conversion is only for SVG coordinates. All displayed amounts retain database decimals.
 const values=points.map(point=>Number(point.book_value));
 const max=Math.max(...values,1),min=Math.min(...values,0),range=max-min||1;
 const x=(index:number)=>36+(points.length===1?332:index/(points.length-1)*664);
 const y=(index:number)=>20+(max-values[index])/range*146;
 const path=points.map((_,index)=>(index?'L':'M')+x(index)+','+y(index)).join(' ');
 const index=points.indexOf(active);
 return <figure className="book-value-chart"><figcaption><div><h3>Perkembangan nilai buku</h3><p>12 bulan sampai periode terpilih. Nilai dihitung dari profil dan revaluasi yang berlaku.</p></div><label>Periode pada grafik<select aria-label="Periode pada grafik" value={active.period} onChange={event=>setSelected(event.target.value)}>{points.map(point=><option key={point.period}>{point.period}</option>)}</select></label></figcaption><div className="book-value-readout" aria-live="polite"><span>{active.period} · {calculationStates[active.state]||active.state}</span><strong>{rupiah(active.book_value)}</strong><span>Beban {rupiah(active.expense)}</span></div><svg viewBox="0 0 736 200" role="img" aria-labelledby={title}><title id={title}>Pergerakan nilai buku dari {points[0].period} sampai {points.at(-1)?.period}. Rincian angka tersedia pada tabel jadwal.</title>{[20,93,166].map(top=><line key={top} x1="36" x2="700" y1={top} y2={top} className="book-value-grid"/>)}<path d={path} className="book-value-line"/><line x1={x(index)} x2={x(index)} y1="20" y2="166" className="book-value-cursor"/>{points.map((point,i)=><g key={point.period} onMouseEnter={()=>setSelected(point.period)} onClick={()=>setSelected(point.period)}><circle cx={x(i)} cy={y(i)} r="14" fill="transparent"/><circle cx={x(i)} cy={y(i)} r={point===active?5:3} className="book-value-point"/></g>)}<text x="36" y="192">{points[0].period}</text><text x="700" y="192" textAnchor="end">{points.at(-1)?.period}</text></svg></figure>
}
