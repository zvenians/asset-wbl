package apiapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http/httptest"
	"os"
	"testing"
)

func TestVerificationTeamAndObservationHistory(t *testing.T) {
	dsn := os.Getenv("DISPOSAL_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := NewHandler(db)
	var admin, staff, reporter, extra, unit, asset, inventory string
	for role, target := range map[string]*string{"admin": &admin, "staff": &staff, "reporter": &reporter} {
		if err = db.QueryRow(ctx, `SELECT id FROM users WHERE role=$1 AND active ORDER BY created_at LIMIT 1`, role).Scan(target); err != nil {
			t.Fatal(err)
		}
	}
	if err = db.QueryRow(ctx, `INSERT INTO users(email,full_name,password_hash,role) SELECT gen_random_uuid()::text||'@demo.wbl.test','Petugas tim simulasi',password_hash,'staff' FROM users WHERE id=$1 RETURNING id`, staff).Scan(&extra); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO business_units(name) VALUES('Unit pemeriksaan '||gen_random_uuid()::text) RETURNING id`).Scan(&unit); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO assets(inventory_no,name,category_id,unit_id,condition) SELECT '0000-'||gen_random_uuid()::text,'Meja pemeriksaan tim',id,$1,'baik' FROM categories LIMIT 1 RETURNING id,inventory_no`, unit).Scan(&asset, &inventory); err != nil {
		t.Fatal(err)
	}
	tokens := map[string]string{}
	for _, user := range []string{admin, staff, reporter, extra} {
		token := "verification-team-" + user
		sum := sha256.Sum256([]byte(token))
		if _, err = db.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '1 hour')`, hex.EncodeToString(sum[:]), user); err != nil {
			t.Fatal(err)
		}
		tokens[user] = token
	}
	call := func(user, method, path string, body any) *httptest.ResponseRecorder {
		payload, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/api/v1/"+path, bytes.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+tokens[user])
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	require := func(res *httptest.ResponseRecorder, want int) {
		t.Helper()
		if res.Code != want {
			t.Fatal(res.Code, want, res.Body.String())
		}
	}
	created := call(admin, "POST", "verification/sessions", map[string]any{"name": "Tim pemeriksaan simulasi", "unit": unit, "assignee": staff, "start": "2026-12-01", "due": "2026-12-31"})
	require(created, 201)
	var session struct{ ID string }
	json.Unmarshal(created.Body.Bytes(), &session)
	route := "verification/sessions/" + session.ID
	require(call(extra, "GET", route, nil), 404)
	team := map[string]any{"action": "add", "user_id": extra, "reason": "Tambahan petugas pemeriksaan area"}
	require(call(staff, "POST", route+"/assignments", team), 403)
	require(call(admin, "POST", route+"/assignments", team), 200)
	require(call(admin, "POST", route+"/assignments", team), 409)
	detail := call(extra, "GET", route, nil)
	require(detail, 200)
	var record struct {
		Items []struct {
			ID       string
			Revision int
		}
	}
	if json.Unmarshal(detail.Body.Bytes(), &record) != nil || len(record.Items) != 1 {
		t.Fatal(detail.Body.String())
	}
	item := record.Items[0].ID
	require(call(extra, "GET", "verification/items/"+item+"/photos", nil), 200)
	first := map[string]any{"inventory": inventory, "result": "location", "location": "Ruang pemeriksaan", "notes": "Meja ditemukan pada ruang pemeriksaan", "expected_revision": 0}
	require(call(staff, "PUT", route+"/observation", first), 200)
	stale := map[string]any{"inventory": inventory, "result": "location", "location": "Area baru", "notes": "Mencoba menimpa versi yang sudah berubah", "expected_revision": 0}
	require(call(extra, "PUT", route+"/observation", stale), 409)
	codes := make(chan int, 2)
	for _, user := range []string{staff, extra} {
		go func(user string) {
			res := call(user, "PUT", route+"/observation", map[string]any{"inventory": inventory, "result": "condition", "condition": "rusak", "notes": "Hasil pemeriksaan bersama untuk rekonsiliasi", "expected_revision": 1})
			codes <- res.Code
		}(user)
	}
	firstCode, secondCode := <-codes, <-codes
	if !(firstCode == 200 && secondCode == 409 || firstCode == 409 && secondCode == 200) {
		t.Fatal("concurrent observations overwrote each other", firstCode, secondCode)
	}
	history := call(extra, "GET", "verification/items/"+item+"/history", nil)
	require(history, 200)
	var events struct {
		Total int
		Items []struct {
			Revision int
			Actor    string
		}
	}
	if json.Unmarshal(history.Body.Bytes(), &events) != nil || events.Total != 2 || events.Items[0].Revision != 2 || events.Items[0].Actor == "" {
		t.Fatal(history.Body.String())
	}
	if _, err = db.Exec(ctx, `UPDATE verification_observation_events SET after_values='{}' WHERE item_id=$1`, item); err == nil {
		t.Fatal("observation history was mutable")
	}
	require(call(reporter, "GET", "verification/items/"+item+"/history", nil), 403)
	require(call(admin, "POST", route+"/assignments", map[string]any{"action": "revoke", "user_id": extra, "reason": "Penugasan area telah berakhir"}), 200)
	require(call(extra, "GET", route, nil), 404)
	require(call(extra, "GET", "verification/items/"+item+"/photos", nil), 404)
	require(call(extra, "PUT", route+"/observation", first), 403)
	require(call(staff, "POST", route+"/transition", map[string]string{"action": "submit"}), 200)
	require(call(admin, "POST", route+"/transition", map[string]string{"action": "close", "note": "Hasil diperiksa, master menunggu rekonsiliasi terpisah"}), 200)
	var condition string
	if err = db.QueryRow(ctx, `SELECT condition FROM assets WHERE id=$1`, asset).Scan(&condition); err != nil || condition != "baik" {
		t.Fatal("closing stocktake must not silently change master", condition, err)
	}
}
