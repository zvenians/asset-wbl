import {EnterpriseDataTable} from './EnterpriseDataTable';
import {localDate} from '../format';
type User={id:string;name:string;email:string;role:string;active:boolean;created_at:string};
export function UserRegister({api,download,refresh,onRole,onAction,onScopes}:{api:(path:string,options?:RequestInit)=>Promise<any>;download:(path:string,signal:AbortSignal)=>Promise<Blob>;refresh:unknown;onScopes:(user:User)=>void;onRole:(user:User,role:string)=>void;onAction:(user:User,action:'activate'|'deactivate'|'revoke_sessions'|'reset_password')=>void}){
 return <EnterpriseDataTable<User> title="Pengguna dan akses" remote={{api,path:'/registers/users',download,refresh}} columns={[
 {name:'Nama',sort:'title',render:user=><strong>{user.name}</strong>},
 {name:'Email',render:user=>user.email},
 {name:'Peran',sort:'category',render:user=><select aria-label={'Peran '+user.name} value={user.role} onChange={event=>onRole(user,event.target.value)}><option value="admin">Administrator</option><option value="staff">Staf aset</option><option value="reporter">Pelapor</option></select>},
 {name:'Dibuat',render:user=>localDate(user.created_at)},
 {name:'Status',render:user=>user.active?'Aktif':'Nonaktif'},
 {name:'Tindakan',render:user=><details><summary>Kelola akun</summary>{user.role!=='admin'&&<button onClick={()=>onScopes(user)}>Cakupan unit dan departemen</button>}<button onClick={()=>onAction(user,user.active?'deactivate':'activate')}>{user.active?'Nonaktifkan':'Aktifkan'}</button><button onClick={()=>onAction(user,'reset_password')}>Atur ulang kata sandi</button><button onClick={()=>onAction(user,'revoke_sessions')}>Akhiri semua sesi</button></details>}
 ]}/>;
}
