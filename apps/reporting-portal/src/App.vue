<script setup lang="ts">
import wblLogo from '../../../packages/design-tokens/images/wbl-logo.png';
import {nextTick,onMounted,onUnmounted,ref,watch} from 'vue';
import {ScanLine,LogOut,Image as ImageIcon} from '@lucide/vue';
import PortalNotifications from './components/PortalNotifications.vue';
import NumberTicker from './components/inspira/NumberTicker.vue';
import BoxReveal from './components/inspira/BoxReveal.vue';
import BlurReveal from './components/inspira/BlurReveal.vue';
const token=ref(sessionStorage.getItem('wbl_report_token')||'');
const email=ref(''),password=ref(''),error=ref(''),busy=ref(false),success=ref('');
const incidentType=ref('damage');
const showPassword=ref(false);
const historyError=ref('');
const reports=ref<{id:string;has_photo:boolean;status:string;urgency:string;location:string;description:string;created_at:string}[]>([]),matches=ref<any[]>([]),assetQuery=ref(''),assetId=ref('');
const location=ref(''),description=ref(''),urgency=ref('sedang');
const photo=ref<File|null>(null),photoUrl=ref(''),photoInput=ref<HTMLInputElement|null>(null),pendingPhoto=ref(sessionStorage.getItem('wbl_pending_report_photo')||'');
watch(pendingPhoto,value=>{if(value)sessionStorage.setItem('wbl_pending_report_photo',value);else sessionStorage.removeItem('wbl_pending_report_photo')},{flush:'sync'});
const apiBase=(import.meta.env.VITE_WBL_API_ORIGIN??'').replace(/\/$/, '')+'/api/v1';
const video=ref<HTMLVideoElement|null>(null),scanning=ref(false);
let camera:MediaStream|null=null,frame=0;
async function request(path:string,options:RequestInit={}){
 const currentToken=token.value;
 const headers=new Headers(options.headers);
 if(currentToken)headers.set('Authorization','Bearer '+currentToken);
 if(typeof options.body==='string')headers.set('Content-Type','application/json');
 const response=await fetch(apiBase+path,{...options,headers});
 if(response.status===401&&path!=='/auth/login'&&token.value===currentToken){
  clearSession();
  throw Error('Sesi Anda habis. Silakan masuk lagi.');
 }
 const value=await response.json().catch(()=>null);
 if(!response.ok||value===null)throw Error(value?.error||'Layanan pelaporan belum tersedia. Coba lagi.');
 return value;
}
async function load(){if(!token.value)return;historyError.value='';try{reports.value=await request('/reports')}catch(e){const message=(e as Error).message;if(token.value)historyError.value=message;else error.value=message}}
onMounted(load);
watch(assetQuery,async (q,_,onCleanup)=>{
 let active=true;
 onCleanup(()=>{active=false});
 if(q.length<2||assetId.value){matches.value=[];return}
 try{const results=await request('/reporting/assets?q='+encodeURIComponent(q));if(active)matches.value=results}
 catch{if(active)matches.value=[]}
});
function stopScan(){scanning.value=false;if(frame)cancelAnimationFrame(frame);camera?.getTracks().forEach(track=>track.stop());camera=null}
async function startScan(){error.value='';const Detector=(window as unknown as {BarcodeDetector?:new(options:{formats:string[]})=>{detect(source:HTMLVideoElement):Promise<{rawValue:string}[]>}}).BarcodeDetector;if(!Detector){error.value='Pemindaian kamera belum didukung browser ini. Masukkan nomor inventaris secara manual.';return}try{camera=await navigator.mediaDevices.getUserMedia({video:{facingMode:'environment'},audio:false});scanning.value=true;await nextTick();if(!video.value)throw Error('Kamera tidak tersedia');video.value.srcObject=camera;await video.value.play();const detector=new Detector({formats:['qr_code']});const scan=async()=>{if(!scanning.value||!video.value)return;try{const codes=await detector.detect(video.value);const number=codes[0]?.rawValue?.startsWith('WBL-ASSET:')?codes[0].rawValue.slice(10):'';if(number){stopScan();const found=await request('/reporting/assets?q='+encodeURIComponent(number));const asset=found.find((a:{inventory_no:string})=>a.inventory_no===number);if(asset){assetId.value=asset.id;assetQuery.value=asset.inventory_no+' · '+asset.name;matches.value=[]}else error.value='Aset pada QR tidak ditemukan';return}}catch{}frame=requestAnimationFrame(scan)};frame=requestAnimationFrame(scan)}catch(e){stopScan();error.value=(e as Error).message}}
onUnmounted(stopScan);
const signingIn=ref(false);
async function login(){
 if(signingIn.value)return;
 signingIn.value=true;error.value='';
 try{
  const session=await request('/auth/login',{method:'POST',body:JSON.stringify({email:email.value,password:password.value,portal:'reporting'})});
  token.value=session.token;sessionStorage.setItem('wbl_report_token',session.token);password.value='';await load();
 }catch(e){error.value=(e as Error).message}finally{signingIn.value=false}
}
async function submit(){
 if(busy.value)return;
 busy.value=true;error.value='';
 try{
  if(photo.value){
   const limit=(await request('/storage/limits')).photo;
   if(!['image/jpeg','image/png'].includes(photo.value.type)||photo.value.size>limit)throw Error('Pilih foto JPEG atau PNG maksimal '+limit/1048576+' MiB.');
  }
  if(!pendingPhoto.value){
   success.value='';
   const ticket=await request('/reports',{method:'POST',body:JSON.stringify({incident_type:incidentType.value,asset_id:assetId.value||null,location:location.value,description:description.value,urgency:urgency.value})});
   if(photo.value)pendingPhoto.value=ticket.id;
   else success.value=ticket.id;
   description.value='';location.value='';assetQuery.value='';assetId.value='';urgency.value='sedang';
   await load();
  }
  if(pendingPhoto.value&&photo.value){
   const ticket=pendingPhoto.value;
   const body=new FormData();
   body.append('file',photo.value);
   await request('/reports/'+pendingPhoto.value+'/photos',{method:'POST',body});
   clearPendingPhoto();
   success.value=ticket;
   await load();
  }
 }catch(e){error.value=(e as Error).message}
 finally{busy.value=false}
}
function clearPendingPhoto(){
 pendingPhoto.value='';photo.value=null;
 if(photoInput.value)photoInput.value.value='';
}
function skipPendingPhoto(){if(busy.value)return;success.value=pendingPhoto.value;clearPendingPhoto();error.value=''}
async function showPhoto(id:string){historyError.value='';try{const items=await request('/reports/'+id+'/photos');if(!items.length){historyError.value='Laporan ini belum memiliki foto';return}const response=await fetch(apiBase+'/reports/'+id+'/photos/'+items[0].id,{headers:{Authorization:'Bearer '+token.value}});if(!response.ok)throw Error('Foto gagal dimuat');if(photoUrl.value)URL.revokeObjectURL(photoUrl.value);photoUrl.value=URL.createObjectURL(await response.blob())}catch(e){historyError.value=(e as Error).message}}
function closePhoto(){if(photoUrl.value)URL.revokeObjectURL(photoUrl.value);photoUrl.value=''}
function clearSession(){
 stopScan();closePhoto();clearPendingPhoto();sessionStorage.removeItem('wbl_report_token');
 token.value='';reports.value=[];historyError.value='';success.value='';description.value='';location.value='';
 assetQuery.value='';assetId.value='';password.value='';
}
async function logout(){try{await request('/auth/logout',{method:'POST'})}catch{}finally{clearSession();error.value=''}}
const statusLabel=(value:string)=>value.replaceAll('_',' ').replace(/^./,first=>first.toUpperCase());
</script>
<template>
 <main><header><div class="portal-brand"><img :src="wblLogo" alt="PT Wulandari Bangun Laksana"><span>Portal Pelaporan</span></div><button v-if="token" @click="logout"><LogOut :size="17" :stroke-width="1.8"/> Keluar</button></header>
  <div class="wrap" :class="{'portal-entry': !token}"><div class="intro"><BoxReveal v-if="!token" class="intro-copy"><h1>Lapor insiden aset</h1></BoxReveal><BlurReveal v-else class="intro-copy"><h1>Lapor insiden aset</h1></BlurReveal><span class="intro-credit">Foto WBL</span></div>
   <section v-if="!token" class="panel"><h2>Masuk</h2><form @submit.prevent="login"><label>Email<input type="email" v-model="email" required autocomplete="username"></label><label for="portal-password">Kata sandi</label><div class="portal-password"><input id="portal-password" :type="showPassword ? 'text' : 'password'" v-model="password" required autocomplete="current-password"><button type="button" @click="showPassword=!showPassword">{{showPassword ? 'Sembunyikan' : 'Tampilkan'}}</button></div><p v-if="error" role="alert" class="error">{{error}}</p><button class="primary" :disabled="signingIn">{{signingIn?'Sedang masuk…':'Masuk ke portal'}}</button></form></section>
   <template v-else><PortalNotifications :request="request"/><section class="panel"><h2>Laporan baru</h2><p>Nomor aset boleh dikosongkan. Lokasi dan uraian wajib diisi.</p><form @submit.prevent="submit"><div v-if="!pendingPhoto"><label>Cari aset<input v-model="assetQuery" @input="assetId=''" placeholder="Nomor inventaris atau nama" autocomplete="off"></label><div class="scan-controls"><button type="button" @click="scanning?stopScan():startScan()"><ScanLine :size="18" :stroke-width="1.8"/> {{scanning?"Tutup kamera":"Pindai QR aset"}}</button><video v-if="scanning" ref="video" playsinline muted aria-label="Pratinjau kamera untuk QR aset"></video></div><div v-if="matches.length" class="matches"><button type="button" v-for="asset in matches" :key="asset.id" @click="assetId=asset.id;assetQuery=asset.inventory_no+' · '+asset.name;matches=[]">{{asset.inventory_no}} · {{asset.name}}</button></div><p v-if="assetId" class="success">Aset dipilih: {{assetQuery}} <button type="button" @click="assetId='';assetQuery=''">Hapus</button></p><label>Lokasi kejadian<input v-model="location" required placeholder="Contoh: Pentacity, lantai 2"></label><label>Jenis insiden<select v-model="incidentType"><option value="damage">Kerusakan</option><option value="loss">Kehilangan</option><option value="other">Insiden lain</option></select></label><label>Uraian kejadian<textarea v-model="description" required minlength="10" rows="5" placeholder="Jelaskan kejadian yang dilaporkan"></textarea></label><label>Tingkat urgensi<select v-model="urgency"><option value="rendah">Rendah</option><option value="sedang">Sedang</option><option value="tinggi">Tinggi</option></select></label></div><label>Foto pendukung (JPEG/PNG)<input ref="photoInput" type="file" accept="image/jpeg,image/png" @change="photo=($event.target as HTMLInputElement).files?.[0]||null"></label><p v-if="error" role="alert" class="error">{{error}}</p><p v-if="pendingPhoto" role="status">Laporan sudah tercatat. Unggahan foto belum selesai; pilih kembali foto untuk melanjutkan setelah memuat ulang.</p><p v-if="success&&!pendingPhoto&&!busy" role="status" class="success">Laporan tersimpan. Nomor tiket {{success}}</p><button class="primary" :disabled="busy||(!!pendingPhoto&&!photo)">{{busy?'Menyimpan…':pendingPhoto?'Coba unggah foto lagi':'Kirim laporan'}}</button><button v-if="pendingPhoto" type="button" :disabled="busy" @click="skipPendingPhoto">Lewati foto</button></form></section><section class="history"><h2>Laporan saya <NumberTicker v-if="reports.length" :value="reports.length"/></h2><p v-if="historyError" role="alert" class="error">{{historyError}}</p><p v-else-if="reports.length===0">Belum ada laporan.</p><article v-for="report in reports" :key="report.id"><span>{{statusLabel(report.status)}} · Urgensi {{report.urgency}}</span><h3>{{report.location}}</h3><p>{{report.description}}</p><small>{{new Date(report.created_at).toLocaleDateString('id-ID',{timeZone:'Asia/Makassar'})}}</small><button v-if="report.has_photo" type="button" @click="showPhoto(report.id)"><ImageIcon :size="16" :stroke-width="1.8"/> Lihat foto</button></article><div v-if="photoUrl" class="photo-preview"><button @click="closePhoto">Tutup foto</button><img :src="photoUrl" alt="Foto kerusakan yang dilampirkan"></div></section></template>
  </div>
 </main>
</template>
