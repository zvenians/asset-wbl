import {useId} from 'react';
import {Field,FieldLabel} from './coss/field';
import {Combobox,ComboboxInput,ComboboxItem,ComboboxList,ComboboxPopup,ComboboxEmpty} from './coss/combobox';
type Location={id:string;name:string;unit_id:string;parent_id:string|null};
export function LocationPicker({locations,unitId,value,onChange,disabled=false,label='Lokasi aset'}:{locations:Location[];unitId:string;value:string;onChange:(id:string)=>void;disabled?:boolean;label?:string}){
 const id=useId();
 const options=locations.filter(location=>location.unit_id===unitId).map(location=>{const names=[location.name],seen=new Set([location.id]);let parent=location.parent_id;while(parent&&!seen.has(parent)){seen.add(parent);const node=locations.find(item=>item.id===parent);if(!node)break;names.unshift(node.name);parent=node.parent_id}return{id:location.id,name:names.join(' / ')}});
 return <Field><FieldLabel htmlFor={id}>{label}</FieldLabel><Combobox disabled={disabled||!unitId} items={options} value={options.find(option=>option.id===value)||null} itemToStringLabel={option=>option.name} itemToStringValue={option=>option.id} onValueChange={option=>onChange(option?.id||'')}><ComboboxInput id={id} placeholder={unitId?'Cari kawasan, gedung, lantai, ruangan atau titik':'Pilih unit bisnis terlebih dahulu'}/><ComboboxPopup><ComboboxEmpty>Tidak ada lokasi yang sesuai pada unit ini.</ComboboxEmpty><ComboboxList>{(option:{id:string;name:string})=><ComboboxItem key={option.id} value={option}>{option.name}</ComboboxItem>}</ComboboxList></ComboboxPopup></Combobox></Field>
}
