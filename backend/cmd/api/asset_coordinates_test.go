package apiapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAssetCoordinatesPostgres(t *testing.T) {
	dsn := os.Getenv("DISPOSAL_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set DISPOSAL_TEST_DATABASE_URL for PostgreSQL integration")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	queryID := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := db.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	admin := queryID(`SELECT id FROM users WHERE email='admin@demo.wbl.test'`)
	inScope := queryID(`SELECT id FROM users WHERE email='staff@demo.wbl.test'`)
	outside := queryID(`INSERT INTO users(email,password_hash,full_name,role)
 VALUES(gen_random_uuid()||'@example.invalid','test-only','Outside scope','staff') RETURNING id`)
	unit := queryID(`INSERT INTO business_units(name) VALUES('Coordinate test '||gen_random_uuid()) RETURNING id`)
	category := queryID(`SELECT id FROM categories ORDER BY id LIMIT 1`)
	parent := queryID(`INSERT INTO locations(unit_id,name,latitude,longitude,coordinate_source) VALUES($1,'Gedung uji',-1,116,'manual') RETURNING id`, unit)
	room := queryID(`INSERT INTO locations(unit_id,parent_id,name) VALUES($1,$2,'Ruang uji') RETURNING id`, unit, parent)
	asset := queryID(`INSERT INTO assets(inventory_no,name,unit_id,category_id,location_id,purchase_cost)
 VALUES('COORD-'||gen_random_uuid(),'Aset uji koordinat',$1,$2,$3,1200000) RETURNING id`, unit, category, room)
	router := chi.NewRouter()
	registerOperations(router, app{db})
	call := func(actor, role, method, body string, status int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/assets/"+asset+"/coordinates", strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), identityKey, identity{ID: actor, Role: role}))
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		var result map[string]any
		if res.Code != status || json.Unmarshal(res.Body.Bytes(), &result) != nil {
			t.Fatalf("%s %s: wanted %d, got %d %s", role, method, status, res.Code, res.Body.String())
		}
		return result
	}
	initial := call(inScope, "staff", http.MethodGet, "", 200)
	point := initial["inherited"].(map[string]any)
	if initial["actual"] != nil || initial["revision"] != float64(0) || point["location"] != "Gedung uji" || point["longitude"] != float64(116) {
		t.Fatal(initial)
	}
	call(outside, "staff", http.MethodGet, "", 404)
	call(outside, "reporter", http.MethodGet, "", 403)
	valid := `{"expected_revision":0,"latitude":0,"longitude":117,"source":"manual","observed_at":"2026-01-01T00:00:00Z","reason":"Pengukuran lapangan uji"}`
	call(inScope, "staff", http.MethodPatch, valid, 403)
	call(admin, "admin", http.MethodPatch, strings.Replace(valid, `"latitude":0`, `"latitude":91`, 1), 422)
	call(admin, "admin", http.MethodPatch, valid, 200)
	call(admin, "admin", http.MethodPatch, valid, 409)
	direct := call(inScope, "staff", http.MethodGet, "", 200)
	if direct["actual"].(map[string]any)["longitude"] != float64(117) || direct["revision"] != float64(1) {
		t.Fatal(direct)
	}
	call(admin, "admin", http.MethodPatch, `{"expected_revision":1,"latitude":null,"longitude":null,"reason":"Gunakan kembali titik gedung"}`, 200)
	reverted := call(admin, "admin", http.MethodGet, "", 200)
	if reverted["actual"] != nil || reverted["inherited"] == nil || reverted["revision"] != float64(2) {
		t.Fatal(reverted)
	}
	if purchase := queryID(`SELECT purchase_cost::text FROM assets WHERE id=$1`, asset); purchase != "1200000.00" {
		t.Fatal("coordinate changed purchase cost", purchase)
	}
	if count := queryID(`SELECT count(*)::text FROM audit_log WHERE entity_id=$1 AND action='coordinate_update'`, asset); count != "2" {
		t.Fatal("coordinate audit rows", count)
	}
	if _, err := db.Exec(ctx, `DELETE FROM asset_coordinate_history WHERE asset_id=$1`, asset); err == nil {
		t.Fatal("coordinate history could be deleted")
	}
}
