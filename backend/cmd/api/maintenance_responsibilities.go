package apiapp

import (
 "encoding/json"
 "net/http"
)

func (a app) maintenanceResponsibilities(w http.ResponseWriter,r *http.Request){
 if !adminOnly(w,r){return}
 if r.Method=="GET"{var result json.RawMessage;err:=a.db.QueryRow(r.Context(),`SELECT jsonb_build_object('policies','[]'::jsonb,'grants',coalesce(jsonb_agg(to_jsonb(g) ORDER BY g.person,g.capability),'[]')) FROM (SELECT p.*,u.full_name AS person,b.name AS unit,d.name AS department FROM maintenance_responsibilities p JOIN users u ON u.id=p.user_id LEFT JOIN business_units b ON b.id=p.unit_id LEFT JOIN departments d ON d.id=p.department_id) g`).Scan(&result);if err!=nil{fail(w,503,"Penugasan maintenance belum tersedia");return};respond(w,200,result);return}
 var input struct{Action,User,Capability,Unit,Department,ID string}
 if json.NewDecoder(http.MaxBytesReader(w,r.Body,4096)).Decode(&input)!=nil{fail(w,422,"Penugasan tidak valid");return}
 tx,err:=a.db.Begin(r.Context());if err!=nil{fail(w,503,"Transaksi belum tersedia");return};defer tx.Rollback(r.Context());var id string
 switch input.Action{
 case "grant":if input.Capability!="approve"&&input.Capability!="verify"{fail(w,422,"Kewenangan tidak dikenal");return}
 err=tx.QueryRow(r.Context(),`INSERT INTO maintenance_responsibilities(user_id,capability,unit_id,department_id) SELECT id,$2,nullif($3,'')::uuid,nullif($4,'')::uuid FROM users WHERE id=$1 AND active AND role IN ('admin','staff') RETURNING id`,input.User,input.Capability,input.Unit,input.Department).Scan(&id)
 case "revoke":err=tx.QueryRow(r.Context(),`DELETE FROM maintenance_responsibilities WHERE id=$1 RETURNING id`,input.ID).Scan(&id)
 default:fail(w,422,"Tindakan tidak dikenal");return}
 if err!=nil{fail(w,422,"Periksa personel, lingkup dan penugasan duplikat");return}
 if _,err=tx.Exec(r.Context(),`INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,$2,'maintenance_permission',$3,jsonb_build_object('user',$4::text,'capability',$5::text,'unit',$6::text,'department',$7::text))`,who(r).ID,input.Action,id,input.User,input.Capability,input.Unit,input.Department);err!=nil||tx.Commit(r.Context())!=nil{fail(w,503,"Audit penugasan belum tersimpan");return};respond(w,200,map[string]string{"id":id})
}
