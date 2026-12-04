import {useEffect,useRef,useState} from 'react';
import * as maplibregl from 'maplibre-gl';
import mapWorker from 'maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url';
import 'maplibre-gl/dist/maplibre-gl.css';
import {Button} from './coss/button';
import {Input} from './coss/input';
import './asset-map.css';
import {addBsbMap,bsbBounds,bsbHitLayers} from './bsbMap';
maplibregl.setWorkerUrl(mapWorker);
type Location={id:string;name:string;unit:string;parent_id:string|null;latitude:string|null;longitude:string|null;coordinate_source:string;asset_count:number;accuracy:string|null};
const emptyStyle:maplibregl.StyleSpecification={version:8,sources:{},layers:[{id:'background',type:'background',paint:{'background-color':'#eceff3'}}]};
function fitLocations(map:maplibregl.Map, locations:Location[]){
 const bounds=new maplibregl.LngLatBounds();
 for(const location of locations){
  if(location.latitude!==null&&location.longitude!==null){
   bounds.extend([Number(location.longitude),Number(location.latitude)]);
  }
 }
 if(!bounds.isEmpty())map.fitBounds(bounds,{padding:50,maxZoom:19,duration:0});
}
export default function AssetMap({api,mode}:{api:(path:string,options?:RequestInit)=>Promise<any>;mode:'map'|'list'}){
 const[locations,setLocations]=useState<Location[]>([]),[selected,setSelected]=useState(''),[query,setQuery]=useState(''),[unit,setUnit]=useState(''),[error,setError]=useState(''),[mapError,setMapError]=useState(''),[busy,setBusy]=useState(false),[loading,setLoading]=useState(true),[revision,setRevision]=useState(0);
 const[mapReady,setMapReady]=useState(false);
 const [layer,setLayer]=useState<'street'|'satellite'>('street');
 const satelliteStyle=import.meta.env.VITE_WBL_SATELLITE_STYLE_URL;
 const styleUrl=layer==='satellite'?satelliteStyle:import.meta.env.VITE_WBL_MAP_STYLE_URL;
 const canvasReady=useRef(false);
 const[latitude,setLatitude]=useState(''),[longitude,setLongitude]=useState(''),[source,setSource]=useState('manual'),[reason,setReason]=useState(''),[accuracy,setAccuracy]=useState(''),[message,setMessage]=useState('');
 const container=useRef<HTMLDivElement>(null),map=useRef<maplibregl.Map|null>(null),marker=useRef<maplibregl.Marker|null>(null),popup=useRef<maplibregl.Popup|null>(null);
 const visible=locations.filter(location=>(!unit||location.unit===unit)&&(!query||(location.name+' '+location.unit).toLowerCase().includes(query.toLowerCase())));
 const current=locations.find(location=>location.id===selected);
 useEffect(()=>{const controller=new AbortController();setLoading(true);api('/locations/map',{signal:controller.signal}).then(value=>{setLocations(value);setSelected(previous=>previous||value[0]?.id||'')}).catch(cause=>{if(!controller.signal.aborted)setError(cause.message)}).finally(()=>{if(!controller.signal.aborted)setLoading(false)});return()=>controller.abort()},[revision]);
 useEffect(()=>{setLatitude(current?.latitude??'');setLongitude(current?.longitude??'');setSource(current?.coordinate_source||'manual');setAccuracy(current?.accuracy||'');setReason('')},[current]);
 useEffect(()=>setMessage(''),[selected]);
 useEffect(()=>{
  setMapReady(false);setMapError('');
  if(mode!=='map'||!container.current)return;
  let instance:maplibregl.Map;
  try{instance=new maplibregl.Map({container:container.current,style:styleUrl||emptyStyle,bounds:bsbBounds,fitBoundsOptions:{padding:32},cooperativeGestures:true,attributionControl:{compact:true}});map.current=instance;
   instance.addControl(new maplibregl.NavigationControl(),'top-right');instance.addControl(new maplibregl.FullscreenControl(),'top-right');
   let loaded=false,fallbackUsed=false;
   instance.once('load',()=>{loaded=true});
   instance.on('error',()=>{
    setMapError('Peta dasar belum bisa dimuat. Data koordinat tetap tersedia di daftar.');
    if(!loaded&&!fallbackUsed&&styleUrl){
     fallbackUsed=true;
     instance.setStyle(emptyStyle,{diff:false});
    }
   });
   instance.on('click',event=>{
    if(!canvasReady.current)return;
    const layers=[...bsbHitLayers,'wbl-location-points','wbl-location-clusters'].filter(layer=>instance.getLayer(layer));
    if(layers.length&&instance.queryRenderedFeatures(event.point,{layers}).length)return;
    setLatitude(event.lngLat.lat.toFixed(7));setLongitude(event.lngLat.lng.toFixed(7));
    setSource('map_picker');setMessage('Titik formulir berubah. Simpan untuk memperbarui lokasi.');
   });
  }catch{setMapError('WebGL tidak tersedia. Gunakan input koordinat dan daftar lokasi.');return}
  return()=>{canvasReady.current=false;popup.current?.remove();popup.current=null;marker.current?.remove();marker.current=null;instance.remove();map.current=null};
 },[mode,styleUrl]);
 useEffect(()=>{
  const instance=map.current;if(!instance)return;
  let active=true;
  canvasReady.current=false;
  setMapReady(false);
  const ready=()=>{if(active){canvasReady.current=true;setMapReady(true)}};
  const waitForPaint=()=>{
   if(!active)return;
   if(query||unit)fitLocations(instance,visible);else instance.fitBounds(bsbBounds,{padding:32,duration:0});
   instance.once('idle',ready);
   instance.triggerRepaint();
  };
  const update=()=>{
   const points={type:'FeatureCollection' as const,features:visible.filter(location=>location.latitude!==null&&location.longitude!==null).map(location=>({type:'Feature' as const,properties:{id:location.id,name:location.name,count:location.asset_count},geometry:{type:'Point' as const,coordinates:[Number(location.longitude),Number(location.latitude)]}}))};
   const existing=instance.getSource('wbl-locations') as maplibregl.GeoJSONSource|undefined;
   if(existing){
    popup.current?.remove();
    void existing.setData(points).then(waitForPaint).catch(()=>{
     if(active)setMapError('Titik peta belum dapat dimuat. Koordinat tetap tersedia di daftar.');
    });
    return;
   }
   if(!instance.getSource('bsb'))addBsbMap(instance);
   instance.addSource('wbl-locations',{type:'geojson',data:points,cluster:true,clusterMaxZoom:14,clusterRadius:45});
   instance.addLayer({id:'wbl-location-clusters',type:'circle',source:'wbl-locations',filter:['has','point_count'],paint:{'circle-color':'#3659d9','circle-radius':20,'circle-opacity':0.75}});
   instance.addLayer({id:'wbl-location-points',type:'circle',source:'wbl-locations',filter:['!',['has','point_count']],paint:{'circle-color':'#3659d9','circle-radius':7,'circle-stroke-color':'#ffffff','circle-stroke-width':2}});
   instance.on('click','wbl-location-points',event=>{
    const feature=event.features?.[0];
    if(!feature?.properties?.id)return;
    setSelected(String(feature.properties.id));
    popup.current?.remove();
    const content=document.createElement('div');
    const name=document.createElement('strong');
    const count=document.createElement('p');
    name.textContent=String(feature.properties.name);
    count.textContent=String(feature.properties.count)+' aset termasuk turunan';
    content.append(name,count);
    popup.current=new maplibregl.Popup({offset:14}).setLngLat(event.lngLat).setDOMContent(content).addTo(instance);
   });
   instance.on('click','wbl-location-clusters',async event=>{const feature=event.features?.[0];if(!feature||feature.geometry.type!=='Point')return;const zoom=await (instance.getSource('wbl-locations') as maplibregl.GeoJSONSource).getClusterExpansionZoom(Number(feature.properties?.cluster_id));instance.easeTo({center:feature.geometry.coordinates as [number,number],zoom})});
   waitForPaint();
  };
  if(instance.getSource('wbl-locations')||instance.isStyleLoaded())update();else instance.once('load',update);
  return()=>{active=false;instance.off('load',update);instance.off('idle',ready)};
 },[mode,locations,query,unit,styleUrl]);
 useEffect(()=>{const instance=map.current;if(!instance)return;marker.current?.remove();marker.current=null;if(latitude===''||longitude==='')return;const lat=Number(latitude),lng=Number(longitude);if(!Number.isFinite(lat)||!Number.isFinite(lng)||Math.abs(lat)>90||Math.abs(lng)>180)return;
  if(current?.latitude!=null&&current.longitude!=null&&lat===Number(current.latitude)&&lng===Number(current.longitude))return;
  marker.current=new maplibregl.Marker({draggable:true,color:'#20212a'}).setLngLat([lng,lat]).addTo(instance);
  marker.current.on('dragend',()=>{const position=marker.current?.getLngLat();if(position){setLatitude(position.lat.toFixed(7));setLongitude(position.lng.toFixed(7));setSource('map_picker')}});
 },[latitude,longitude,mode,current?.latitude,current?.longitude,styleUrl]);
 function device(){setError('');if(!navigator.geolocation){setError('Perangkat tidak mendukung lokasi GPS.');return}navigator.geolocation.getCurrentPosition(position=>{setLatitude(position.coords.latitude.toFixed(7));setLongitude(position.coords.longitude.toFixed(7));setAccuracy(position.coords.accuracy.toFixed(2));setSource('device');map.current?.flyTo({center:[position.coords.longitude,position.coords.latitude],zoom:16});},()=>setError('Lokasi perangkat tidak diperoleh. Periksa izin GPS atau isi koordinat manual.'),{enableHighAccuracy:true,timeout:15000})}
 async function save(event:React.FormEvent){event.preventDefault();if(!current||busy)return;setBusy(true);setError('');try{await api('/locations/'+current.id+'/coordinates',{method:'PATCH',body:JSON.stringify({latitude:latitude===''?null:Number(latitude),longitude:longitude===''?null:Number(longitude),source,accuracy:accuracy===''?null:Number(accuracy),reason})});setRevision(value=>value+1);setMessage('Koordinat tersimpan beserta riwayat perubahan.')}catch(cause){setError((cause as Error).message)}finally{setBusy(false)}}
 return <section className="asset-map-workspace" aria-label="Pemetaan koordinat lokasi"><header><h2>Lokasi kawasan BSB</h2><p>Jejak bangunan dan jalan berasal dari OpenStreetMap. Titik inventaris mengikuti data lokasi WBL.</p><details><summary>Cakupan pemetaan kawasan</summary><p>114 geometri bangunan dan area mal, 35 ruas jalan, serta 11 titik fasilitas publik. Garis putus-putus menunjukkan area ritel yang dipetakan OpenStreetMap. Batas kepemilikan, lantai, dan ruang memerlukan data survei WBL.</p><p>Masterplan juga memuat PAM Tower, SOHO, Blok H, dan Waterworld. Posisi masing-masing masih memerlukan konfirmasi.</p><a href="https://e-ipo.co.id/id/pipeline/get-propectus-file?id=148&amp;type=#page=142" target="_blank" rel="noreferrer">Masterplan dalam prospektus WBL</a></details></header>{error&&<p role="alert" className="error">{error}</p>}{loading&&<p role="status">Memuat lokasi…</p>}<div className="map-filter">{mode==='map'&&<Button variant="outline" onClick={()=>map.current?.fitBounds(bsbBounds,{padding:32,duration:0})}>Tampilkan kawasan BSB</Button>}{mode==='map'&&satelliteStyle&&<label>Lapisan peta<select value={layer} onChange={event=>setLayer(event.target.value==='satellite'?'satellite':'street')}><option value="street">Peta jalan</option><option value="satellite">Citra satelit</option></select></label>}<label>Cari lokasi<Input nativeInput type="search" value={query} onChange={event=>setQuery(event.target.value)}/></label><label>Unit bisnis<select value={unit} onChange={event=>setUnit(event.target.value)}><option value="">Semua unit</option>{[...new Set(locations.map(location=>location.unit))].map(name=><option key={name}>{name}</option>)}</select></label></div><div className="map-split"><aside aria-label="Daftar lokasi peta">{visible.map(location=><button key={location.id} aria-pressed={selected===location.id} onClick={()=>{setSelected(location.id);if(location.latitude&&location.longitude)map.current?.flyTo({center:[Number(location.longitude),Number(location.latitude)],zoom:16})}}><strong>{location.name}</strong><span>{location.unit} · {location.asset_count} aset termasuk turunan</span><small>{location.latitude===null?'Koordinat belum tercatat':location.latitude+', '+location.longitude}</small></button>)}{!visible.length&&!loading&&<p>Tidak ada lokasi pada filter ini.</p>}</aside><div>{mode==='map'&&<><div ref={container} className="map-canvas"/><Button type="button" variant="outline" disabled={!visible.some(location=>location.latitude!==null&&location.longitude!==null)||!mapReady} onClick={()=>{if(map.current)fitLocations(map.current,visible)}}>Tampilkan semua titik hasil filter</Button>{!styleUrl&&<p className="map-provider-note">Peta dasar belum dikonfigurasi. Titik lokasi tetap terlihat.</p>}{mapError&&<p role="status">{mapError}</p>}</>}{current&&<form onSubmit={save} className="coordinate-form"><h3>{current.name}</h3><div className="asset-form-grid"><label>Latitude<Input nativeInput type="number" step="0.0000001" min="-90" max="90" value={latitude} onChange={event=>setLatitude(event.target.value)}/></label><label>Longitude<Input nativeInput type="number" step="0.0000001" min="-180" max="180" value={longitude} onChange={event=>setLongitude(event.target.value)}/></label><label>Sumber koordinat<Input nativeInput value={source} onChange={event=>setSource(event.target.value)} maxLength={120}/></label><label>Akurasi (meter)<Input nativeInput type="number" min="0" step="0.01" value={accuracy} onChange={event=>setAccuracy(event.target.value)}/></label></div><label>Alasan perubahan<textarea required minLength={8} maxLength={2000} value={reason} onChange={event=>setReason(event.target.value)}/></label><div className="row-actions"><Button variant="outline" onClick={device}>Gunakan lokasi perangkat</Button>{latitude!==''&&longitude!==''&&<><a href={'https://www.google.com/maps/search/?api=1&query='+encodeURIComponent(latitude+','+longitude)} target="_blank" rel="noopener noreferrer">Buka Google Maps</a><Button variant="ghost" onClick={()=>navigator.clipboard.writeText(latitude+', '+longitude).then(()=>setMessage('Koordinat disalin.')).catch(()=>setError('Tidak dapat menyalin koordinat.'))}>Salin koordinat</Button></>}<Button type="submit" loading={busy}>Simpan koordinat</Button></div>{message&&<p role="status">{message}</p>}</form>}</div></div></section>
}
