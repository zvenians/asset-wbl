// Vertical history subset adapted from Dice UI's Base UI timeline. See LICENSE.
import {createContext,useContext,type ComponentProps} from 'react';
import {cn} from '../coss/utils';
import './timeline.css';
type Status='completed'|'active'|'pending';
const Context=createContext<{activeIndex?:number}>({});
export function Timeline({activeIndex,className,children,...props}:ComponentProps<'ol'>&{activeIndex?:number}){
 return <Context.Provider value={{activeIndex}}><ol role="list" data-slot="timeline" data-orientation="vertical" className={cn('wbl-timeline',className)} {...props}>{children}</ol></Context.Provider>
}
export function TimelineItem({index=0,status,className,...props}:ComponentProps<'li'>&{index?:number;status?:Status}){
 const{activeIndex}=useContext(Context);
 const resolved=status||(activeIndex===undefined||index<activeIndex?'completed':index===activeIndex?'active':'pending');
 return <li data-slot="timeline-item" data-status={resolved} className={cn('wbl-timeline-item',className)} {...props}/>
}
export function TimelineDot({className,...props}:ComponentProps<'div'>){return <div data-slot="timeline-dot" className={cn('wbl-timeline-dot',className)} {...props}/>}
export function TimelineConnector({className,...props}:ComponentProps<'span'>){return <span data-slot="timeline-connector" aria-hidden="true" className={cn('wbl-timeline-connector',className)} {...props}/>}
export function TimelineContent({className,...props}:ComponentProps<'div'>){return <div data-slot="timeline-content" className={cn('wbl-timeline-content',className)} {...props}/>}
export function TimelineHeader({className,...props}:ComponentProps<'header'>){return <header data-slot="timeline-header" className={cn('wbl-timeline-header',className)} {...props}/>}
export function TimelineTitle({className,...props}:ComponentProps<'strong'>){return <strong data-slot="timeline-title" className={cn('wbl-timeline-title',className)} {...props}/>}
export function TimelineDescription({className,...props}:ComponentProps<'p'>){return <p data-slot="timeline-description" className={cn('wbl-timeline-description',className)} {...props}/>}
export function TimelineTime({className,...props}:ComponentProps<'time'>){return <time data-slot="timeline-time" className={cn('wbl-timeline-time',className)} {...props}/>}
