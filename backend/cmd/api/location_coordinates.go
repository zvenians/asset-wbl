package apiapp

import (
 "encoding/json"
 "math"
 "net/http"
 "strings"
 "github.com/go-chi/chi/v5"
)

func (a app) locationMap(w http.ResponseWriter,r *http.Request){
 if !adminOnly(w,r){return}
 rows,err:=a.db.Query(r.Context(),`WITH RECURSIVE tree(root,id) AS (SELECT id,id FROM locations UNION SELECT t.root,l.id FROM tree t JOIN locations l ON l.parent_id=t.id)
 SELECT l.id,l.name,l.parent_id,b.name,l.latitude::text,l.longitude::text,l.coordinate_source,l.coordinate_accuracy::text,count(a.id)
 FROM locations l JOIN business_units b ON b.id=l.unit_id AND b.archived_at IS NULL JOIN tree t ON t.root=l.id LEFT JOIN assets a ON a.location_id=t.id AND a.archived_at IS NULL
 GROUP BY l.id,b.name ORDER BY b.name,l.name`)
 if err!=nil{fail(w,503,"Peta lokasi belum tersedia");return};defer rows.Close();items:=[]any{}
 for rows.Next(){var id,name,unit,source string;var parent,latitude,longitude,accuracy *string;var count int;if rows.Scan(&id,&name,&parent,&unit,&latitude,&longitude,&source,&accuracy,&count)!=nil{fail(w,503,"Lokasi belum bisa dibaca");return};items=append(items,map[string]any{"id":id,"name":name,"parent_id":parent,"unit":unit,"latitude":latitude,"longitude":longitude,"coordinate_source":source,"accuracy":accuracy,"asset_count":count})}
 if rows.Err()!=nil{fail(w,503,"Lokasi belum lengkap");return};respond(w,200,items)
}

func (a app) updateLocationCoordinates(w http.ResponseWriter,r *http.Request){
 if !adminOnly(w,r){return}
 var input struct{Latitude *float64 `json:"latitude"`;Longitude *float64 `json:"longitude"`;Source string `json:"source"`;Reason string `json:"reason"`;Accuracy *float64 `json:"accuracy"`}
 if json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&input)!=nil{fail(w,422,"Koordinat tidak valid");return}
 if (input.Latitude==nil)!=(input.Longitude==nil)||len([]rune(strings.TrimSpace(input.Reason)))<8||len(input.Reason)>2000||len(input.Source)>120{fail(w,422,"Isi kedua koordinat dan alasan perubahan");return}
 if input.Latitude!=nil&&(math.IsNaN(*input.Latitude)||math.IsInf(*input.Latitude,0)||*input.Latitude < -90||*input.Latitude>90||math.IsNaN(*input.Longitude)||math.IsInf(*input.Longitude,0)||*input.Longitude < -180||*input.Longitude>180){fail(w,422,"Latitude harus -90 sampai 90 dan longitude -180 sampai 180");return}
 if input.Accuracy!=nil&&(math.IsNaN(*input.Accuracy)||math.IsInf(*input.Accuracy,0)||*input.Accuracy<0){fail(w,422,"Akurasi tidak valid");return}
 id:=chi.URLParam(r,"id");if !disposalUUID.MatchString(id){fail(w,404,"Lokasi tidak ditemukan");return}
 tx,err:=a.db.Begin(r.Context());if err!=nil{fail(w,503,"Transaksi belum tersedia");return};defer tx.Rollback(r.Context())
 var previousLat,previousLng *string;if tx.QueryRow(r.Context(),`SELECT latitude::text,longitude::text FROM locations WHERE id=$1 FOR UPDATE`,id).Scan(&previousLat,&previousLng)!=nil{fail(w,404,"Lokasi tidak ditemukan");return}
 if _,err=tx.Exec(r.Context(),`INSERT INTO location_coordinate_history(location_id,actor_id,previous_latitude,previous_longitude,latitude,longitude,reason) VALUES($1,$2,$3::numeric,$4::numeric,$5,$6,$7)`,id,who(r).ID,previousLat,previousLng,input.Latitude,input.Longitude,input.Reason);err!=nil{fail(w,503,"Riwayat koordinat belum tersimpan");return}
 if _,err=tx.Exec(r.Context(),`UPDATE locations SET latitude=$2,longitude=$3,coordinate_source=$4,coordinate_accuracy=$5,coordinate_recorded_at=now() WHERE id=$1`,id,input.Latitude,input.Longitude,input.Source,input.Accuracy);err!=nil{fail(w,503,"Koordinat belum tersimpan");return}
 if _,err=tx.Exec(r.Context(),`INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'coordinate_update','location',$2,jsonb_build_object('before',jsonb_build_object('latitude',$3::text,'longitude',$4::text),'after',jsonb_build_object('latitude',$5::numeric,'longitude',$6::numeric),'reason',$7::text))`,who(r).ID,id,previousLat,previousLng,input.Latitude,input.Longitude,input.Reason);err!=nil||tx.Commit(r.Context())!=nil{fail(w,503,"Audit koordinat belum tersimpan");return};respond(w,200,map[string]string{"status":"updated"})
}
