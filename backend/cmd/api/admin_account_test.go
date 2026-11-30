package apiapp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAccountRevocation(t *testing.T) {
	dsn := os.Getenv("DISPOSAL_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable demo database")
	}
	db, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var user, email string
	err = db.QueryRow(context.Background(), `INSERT INTO users(email,password_hash,full_name,role) SELECT gen_random_uuid()::text||'@demo.wbl.test',password_hash,'Pengujian akun','staff' FROM users WHERE email='staff@demo.wbl.test' RETURNING id,email`).Scan(&user, &email)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(db)
	request := func(method, path, token string, payload any, status int) map[string]any {
		t.Helper()
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s %s got %d want %d: %s", method, path, res.Code, status, res.Body.String())
		}
		var result map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	login := func(email, password string, status int) string {
		t.Helper()
		data := request("POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": password}, status)
		token, _ := data["token"].(string)
		return token
	}
	admin := login("admin@demo.wbl.test", "DemoAdmin!2026", 200)
	token := login(email, "DemoStaff!2026", 200)
	target := "/api/v1/admin/users/" + user + "/account"
	request("POST", target, token, map[string]string{"action": "reset_password", "password": "Example-Local-2027!"}, 403)
	request("POST", target, admin, map[string]string{"action": "deactivate"}, 200)
	request("GET", "/api/v1/auth/me", token, nil, 401)
	login(email, "DemoStaff!2026", 401)
	request("POST", target, admin, map[string]string{"action": "activate"}, 200)
	request("GET", "/api/v1/auth/me", token, nil, 401)
	token = login(email, "DemoStaff!2026", 200)
	request("POST", target, admin, map[string]string{"action": "reset_password", "password": "Example-Local-2027!"}, 200)
	request("GET", "/api/v1/auth/me", token, nil, 401)
	login(email, "DemoStaff!2026", 401)
	token = login(email, "Example-Local-2027!", 200)
	request("POST", target, admin, map[string]string{"action": "revoke_sessions"}, 200)
	request("GET", "/api/v1/auth/me", token, nil, 401)
	var audited int
	if err = db.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity_id=$1 AND action IN ('activate','deactivate','reset_password','revoke_sessions')`, user).Scan(&audited); err != nil || audited != 4 {
		t.Fatalf("audit count %d: %v", audited, err)
	}
}
