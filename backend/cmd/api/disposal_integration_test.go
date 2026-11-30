package apiapp

import (
 "bytes"
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "net/http"
 "net/http/httptest"
 "os"
 "testing"
 "time"

 "github.com/jackc/pgx/v5/pgxpool"
)

func TestDisposalLifecycle(t *testing.T) {
 dsn:=os.Getenv("DISPOSAL_TEST_DATABASE_URL")
 if dsn=="" { t.Skip("set DISPOSAL_TEST_DATABASE_URL to run PostgreSQL integration test") }
 db,err:=pgxpool.New(context.Background(),dsn);if err!=nil { t.Fatal(err) };defer db.Close()
 var admin,staff,reporter,asset string
 for _,u:=range []struct{role string;id *string}{
  {"admin",&admin},{"staff",&staff},{"reporter",&reporter},
 } {
  if err=db.QueryRow(context.Background(),"SELECT id FROM users WHERE role=$1 ORDER BY created_at LIMIT 1",u.role).Scan(u.id);err!=nil { t.Fatal(err) }
 }
 if err=db.QueryRow(context.Background(),"SELECT id FROM assets WHERE inventory_no='SIM-PRL-0001'").Scan(&asset);err!=nil { t.Fatal(err) }
 tokens:=make(map[string]string)
 for _,entry:=range []struct{role,id string}{{"admin",admin},{"staff",staff},{"reporter",reporter}} {
  raw:=make([]byte,32)
  if _,err:=rand.Read(raw);err!=nil { t.Fatal(err) }
  token:=base64.RawURLEncoding.EncodeToString(raw)
  tokens[entry.role]=token
  sum:=sha256.Sum256([]byte(token))
  _,err=db.Exec(context.Background(),`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '1 hour')
   ON CONFLICT(token_hash) DO UPDATE SET expires_at=excluded.expires_at`,hex.EncodeToString(sum[:]),entry.id)
  if err!=nil { t.Fatal(err) }
 }
 var document,report string
 if err=db.QueryRow(context.Background(),`INSERT INTO documents(title,category,sensitivity) VALUES('Berita acara kerusakan uji','berita_acara_kerusakan','internal') RETURNING id`).Scan(&document);err!=nil { t.Fatal(err) }
 if _,err=db.Exec(context.Background(),`INSERT INTO document_versions(document_id,version_no,storage_key,filename,mime_type,size_bytes,sha256,uploaded_by)
 VALUES($1,1,$2,'bukti.pdf','application/pdf',123,'test',$3)`,document,"disposal-test-"+document,staff);err!=nil { t.Fatal(err) }
 if _,err=db.Exec(context.Background(),"INSERT INTO asset_documents(asset_id,document_id) VALUES($1,$2)",asset,document);err!=nil { t.Fatal(err) }
 if err=db.QueryRow(context.Background(),`INSERT INTO damage_reports(reporter_id,asset_id,location_text,description,urgency)
 VALUES($1,$2,'Area uji','Kerusakan untuk uji disposal','tinggi') RETURNING id`,reporter,asset).Scan(&report);err!=nil { t.Fatal(err) }
 if _,err=db.Exec(context.Background(),`INSERT INTO report_photos(report_id,storage_key,filename,mime_type,size_bytes,uploaded_by)
 VALUES($1,$2,'bukti.png','image/png',12,$3)`,report,"disposal-photo-test-"+report,reporter);err!=nil { t.Fatal(err) }
 handler:=NewHandler(db)
 call:=func(token,method,path string,body any)(int,map[string]any){
  t.Helper()
  payload,_:=json.Marshal(body)
  req:=httptest.NewRequest(method,path,bytes.NewReader(payload))
  req.Header.Set("Authorization","Bearer "+token);req.Header.Set("Content-Type","application/json")
  res:=httptest.NewRecorder();handler.ServeHTTP(res,req)
  data:=map[string]any{};if err:=json.Unmarshal(res.Body.Bytes(),&data);err!=nil { t.Fatalf("%s %s: %v: %s",method,path,err,res.Body.String()) }
  return res.Code,data
 }
 check:=func(got,want int,msg string){t.Helper();if got!=want { t.Fatalf("%s: got %d want %d",msg,got,want) }}
 body:=map[string]any{"asset_id":asset,"reason":"rusak","explanation":"Aset rusak dan tidak dapat dipakai lagi","report_id":report,"document_ids":[]string{document}}
 missing:=map[string]any{"asset_id":asset,"reason":"rusak","explanation":"Aset rusak dan tidak dapat dipakai lagi","document_ids":[]string{document}}
 status,_:=call(tokens["staff"],"POST","/api/v1/disposals",missing)
 check(status,http.StatusUnprocessableEntity,"missing report")
 wrongCategory:=map[string]any{"asset_id":asset,"reason":"hilang","explanation":"Aset tidak ditemukan setelah pemeriksaan","report_id":report,"document_ids":[]string{document}}
 status,_=call(tokens["staff"],"POST","/api/v1/disposals",wrongCategory)
 check(status,http.StatusUnprocessableEntity,"wrong document category")
 status,data:=call(tokens["staff"],"POST","/api/v1/disposals",body)
 check(status,http.StatusCreated,"create")
 id,ok:=data["id"].(string);if !ok { t.Fatal(data) }
 status,_=call(tokens["reporter"],"GET","/api/v1/disposals/"+id+"/photos",nil)
 check(status,http.StatusForbidden,"reporter cannot list disposal photos")
 status,_=call(tokens["reporter"],"POST","/api/v1/disposals/"+id+"/photos",nil)
 check(status,http.StatusForbidden,"reporter cannot upload disposal photos")
 status,_=call(tokens["staff"],"POST","/api/v1/disposals",body)
 check(status,http.StatusConflict,"duplicate")
 route:=fmt.Sprintf("/api/v1/disposals/%s/transition",id)
 status,_=call(tokens["staff"],"POST",route,map[string]any{"action":"approve"})
 check(status,http.StatusConflict,"staff approval")
 status,_=call(tokens["admin"],"POST",route,map[string]any{"action":"request_revision","note":"Lengkapi uraian"})
 check(status,http.StatusOK,"request revision")
 status,_=call(tokens["staff"],"PATCH","/api/v1/disposals/"+id,body)
 check(status,http.StatusOK,"revise evidence")
 status,_=call(tokens["staff"],"POST",route,map[string]any{"action":"resubmit","note":"Rincian bukti sudah dicek ulang"})
 check(status,http.StatusOK,"resubmit")
 status,_=call(tokens["admin"],"POST",route,map[string]any{"action":"approve"})
 check(status,http.StatusOK,"approval")
 var active bool
 if err=db.QueryRow(context.Background(),"SELECT archived_at IS NULL FROM assets WHERE id=$1",asset).Scan(&active);err!=nil||!active { t.Fatal("approval must not archive asset",err) }
 today:=time.Now().In(time.FixedZone("WITA",8*3600)).Format("2006-01-02")
 status,_=call(tokens["admin"],"POST",route,map[string]any{"action":"complete","note":"Dokumen realisasi telah diverifikasi","effective_on":today})
 check(status,http.StatusUnprocessableEntity,"method required")
 status,_=call(tokens["admin"],"POST",route,map[string]any{"action":"complete","note":"Dokumen realisasi telah diverifikasi","effective_on":today,"method":"dihapuskan"})
 check(status,http.StatusOK,"realization")
 if err=db.QueryRow(context.Background(),"SELECT archived_at IS NULL FROM assets WHERE id=$1",asset).Scan(&active);err!=nil||active { t.Fatal("realization must archive asset",err) }
 var missingAsset,lossReport string
 if err=db.QueryRow(context.Background(),"SELECT id FROM assets WHERE inventory_no='SIM-PRL-0002'").Scan(&missingAsset);err!=nil { t.Fatal(err) }
 var lossDocument string
 if err=db.QueryRow(context.Background(),`INSERT INTO documents(title,category,sensitivity) VALUES('Berita acara kehilangan uji','berita_acara_kehilangan','internal') RETURNING id`).Scan(&lossDocument);err!=nil { t.Fatal(err) }
 if _,err=db.Exec(context.Background(),`INSERT INTO document_versions(document_id,version_no,storage_key,filename,mime_type,size_bytes,sha256,uploaded_by)
 VALUES($1,1,$2,'kehilangan.pdf','application/pdf',123,'test',$3)`,lossDocument,"disposal-test-"+lossDocument,staff);err!=nil { t.Fatal(err) }
 if _,err=db.Exec(context.Background(),"INSERT INTO asset_documents(asset_id,document_id) VALUES($1,$2)",missingAsset,lossDocument);err!=nil { t.Fatal(err) }
 if err=db.QueryRow(context.Background(),`INSERT INTO damage_reports(reporter_id,asset_id,location_text,description,urgency)
 VALUES($1,$2,'Area uji','Laporan kehilangan aset uji','tinggi') RETURNING id`,reporter,missingAsset).Scan(&lossReport);err!=nil { t.Fatal(err) }
 status,data=call(tokens["staff"],"POST","/api/v1/disposals",map[string]any{"asset_id":missingAsset,"reason":"hilang","explanation":"Aset tidak ditemukan setelah pemeriksaan","report_id":lossReport,"document_ids":[]string{lossDocument}})
 check(status,http.StatusCreated,"missing asset without photo")
 lossID:=data["id"].(string)
 status,_=call(tokens["staff"],"POST","/api/v1/disposals/"+lossID+"/transition",map[string]any{"action":"cancel","note":"Aset ditemukan kembali dalam inventaris"})
 check(status,http.StatusOK,"cancel request")
}
