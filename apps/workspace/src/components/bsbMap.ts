import * as maplibre from 'maplibre-gl';

export const bsbBounds: maplibre.LngLatBoundsLike = [[116.8557395,-1.2753629],[116.8598865,-1.2715865]];
export const bsbHitLayers = ['bsb-poi','bsb-buildings'];

export function addBsbMap(map:maplibre.Map) {
  map.addSource('bsb',{type:'geojson',data:'/maps/bsb.geojson',attribution:'© <a href="https://www.openstreetmap.org/copyright">OpenStreetMap contributors</a>'});
  map.addLayer({id:'bsb-area',source:'bsb',type:'line',filter:['==',['get','kind'],'area'],paint:{'line-color':'#706046','line-dasharray':[3,2],'line-width':2}});
  map.addLayer({id:'bsb-buildings',source:'bsb',type:'fill',filter:['==',['get','kind'],'building'],paint:{'fill-color':'#a77b45','fill-opacity':0.28,'fill-outline-color':'#705638'}});
  map.addLayer({id:'bsb-roads',source:'bsb',type:'line',filter:['==',['get','kind'],'road'],paint:{'line-color':'#736e64','line-width':1.4}});
  map.addLayer({id:'bsb-poi',source:'bsb',type:'circle',filter:['==',['get','kind'],'poi'],paint:{'circle-radius':4,'circle-color':'#354a56','circle-stroke-color':'#fff','circle-stroke-width':1}});
  if(map.getStyle().glyphs) {
    map.addLayer({id:'bsb-names',source:'bsb',type:'symbol',minzoom:15,
      filter:['all',['in',['get','kind'],['literal',['building','poi']]],['!=',['get','name'],'']],
      layout:{'text-field':['get','name'],'text-size':12,'text-max-width':10,'text-padding':2},
      paint:{'text-color':'#222725','text-halo-color':'#fff','text-halo-width':1.6}});
  }
  map.on('click',event=>{
    const operational=['wbl-location-points','wbl-location-clusters'].filter(id=>map.getLayer(id));
    if(operational.length&&map.queryRenderedFeatures(event.point,{layers:operational}).length)return;
    const feature=map.queryRenderedFeatures(event.point,{layers:bsbHitLayers})[0];
    if(!feature)return;
    const text=document.createElement('strong');
    text.textContent=feature.properties.name||'Bangunan tanpa nama tercatat';
    const link=document.createElement('a');
    link.href=feature.properties.source;link.target='_blank';link.rel='noreferrer';link.textContent='Lihat objek di OpenStreetMap';
    const content=document.createElement('div');content.append(text,document.createElement('br'),link);
    new maplibre.Popup().setLngLat(event.lngLat).setDOMContent(content).addTo(map);
  });
}
