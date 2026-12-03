import type {ReactNode} from 'react';
export function RecordHeader({reference,title,status,children}:{reference:string;title:string;status?:ReactNode;children?:ReactNode}){
 return <header className="record-heading"><div><span className="mono">{reference}</span><h2>{title}</h2>{children}</div>{status}</header>;
}
export function Facts({items}:{items:[string,ReactNode][]}){
 return <dl className="record-facts">{items.map(([name,value])=><div key={name}><dt>{name}</dt><dd>{value??'Belum tercatat'}</dd></div>)}</dl>;
}
