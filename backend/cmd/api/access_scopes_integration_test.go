package apiapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAccessScopesAuthorization(t *testing.T) {
	for _, role := range []string{"staff", "reporter"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			t.Run(role+"/"+method, func(t *testing.T) {
				router := chi.NewRouter()
				router.Use(func(next http.Handler) http.Handler {
					return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey, identity{Role: role})))
					})
				})
				registerAccessScopes(router, app{})
				res := httptest.NewRecorder()
				router.ServeHTTP(res, httptest.NewRequest(method, "/api/v1/admin/users/00000000-0000-4000-8000-000000000001/access-scopes", nil))
				if res.Code != http.StatusForbidden {
					t.Fatalf("status=%d want=403: %s", res.Code, res.Body.String())
				}
			})
		}
	}
}

func TestAccessScopesLifecycle(t *testing.T) {
	dsn := os.Getenv("DISPOSAL_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set DISPOSAL_TEST_DATABASE_URL to run PostgreSQL integration test")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	insertID := func(query string, args ...any) string {
		t.Helper()
		var id string
		if err := db.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("fixture: %v", err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	checkSQL := func(label, query string, want bool, args ...any) {
		t.Helper()
		var got bool
		if err := db.QueryRow(ctx, query, args...).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: got=%v want=%v err=%v", label, got, want, err)
		}
	}
	users := map[string]string{}
	for _, role := range []string{"admin", "staff", "reporter"} {
		users[role] = insertID(`INSERT INTO users(email,password_hash,full_name,role,active) VALUES('scope-test-'||gen_random_uuid()::text||'@example.invalid','test-only','Access scope integration test',$1,true) RETURNING id`, role)
	}
	admin, staffID, reporter := users["admin"], users["staff"], users["reporter"]
	unitA := insertID(`INSERT INTO business_units(name) VALUES('Scope unit A '||gen_random_uuid()::text) RETURNING id`)
	unitB := insertID(`INSERT INTO business_units(name) VALUES('Scope unit B '||gen_random_uuid()::text) RETURNING id`)
	deptA := insertID(`INSERT INTO departments(unit_id,name) VALUES($1,'Scope department A '||gen_random_uuid()::text) RETURNING id`, unitA)
	deptOther := insertID(`INSERT INTO departments(unit_id,name) VALUES($1,'Scope other department '||gen_random_uuid()::text) RETURNING id`, unitA)
	deptB := insertID(`INSERT INTO departments(unit_id,name) VALUES($1,'Scope department B '||gen_random_uuid()::text) RETURNING id`, unitB)
	sharedDept := insertID(`INSERT INTO departments(name) VALUES('Scope shared department '||gen_random_uuid()::text) RETURNING id`)
	category := insertID(`INSERT INTO categories(name,kind) VALUES('Scope category '||gen_random_uuid()::text,'equipment') RETURNING id`)
	assets := map[string]string{}
	for _, entry := range []struct{ name, unit, department string }{
		{"inside", unitA, deptA}, {"inside second", unitA, deptA},
		{"other department", unitA, deptOther}, {"other unit", unitB, deptB},
		{"shared A", unitA, sharedDept}, {"shared B", unitB, sharedDept},
		{"no department", unitA, ""},
	} {
		assets[entry.name] = insertID(`INSERT INTO assets(inventory_no,name,category_id,unit_id,department_id,purchase_cost) VALUES('SCOPE-'||gen_random_uuid()::text,$1,$2,$3,nullif($4,'')::uuid,1200000) RETURNING id`, entry.name, category, entry.unit, entry.department)
	}
	locations := map[string]string{}
	for _, entry := range []struct{ name, unit, department string }{
		{"inside", unitA, deptA}, {"other department", unitA, deptOther},
		{"other unit", unitB, deptB}, {"shared A", unitA, sharedDept}, {"shared B", unitB, sharedDept},
	} {
		locations[entry.name] = insertID(`INSERT INTO locations(name,unit_id,department_id) VALUES($1,$2,$3) RETURNING id`, "Scope "+entry.name, entry.unit, entry.department)
	}
	docs := map[string]string{}
	for _, entry := range []struct {
		name, sensitivity, department string
		links                         []string
	}{
		{"inside", "internal", deptA, []string{"inside", "inside second"}},
		{"mixed department", "internal", deptA, []string{"inside", "other department"}},
		{"mixed unit", "internal", deptA, []string{"inside", "other unit"}},
		{"shared units", "internal", sharedDept, []string{"shared A", "shared B"}},
		{"sensitive", "sensitive", deptA, []string{"inside"}},
		{"department archive", "internal", deptA, nil},
		{"other archive", "internal", deptOther, nil},
		{"unit archive", "internal", unitA, nil},
		{"other unit archive", "internal", unitB, nil},
		{"shared archive", "internal", sharedDept, nil},
		{"unowned archive", "internal", "", nil},
	} {
		docs[entry.name] = insertID(`INSERT INTO documents(title,category,sensitivity,department) VALUES($1,'integration-test',$2,coalesce((SELECT name FROM departments WHERE id=nullif($3,'')::uuid),(SELECT name FROM business_units WHERE id=nullif($3,'')::uuid),'')) RETURNING id`, "Scope "+entry.name, entry.sensitivity, entry.department)
		for _, link := range entry.links {
			exec(`INSERT INTO asset_documents(asset_id,document_id) VALUES($1,$2)`, assets[link], docs[entry.name])
		}
	}

	a := app{db: db}
	register := func(r chi.Router) {
		r.Get("/api/v1/assets/{id}", a.asset)
		registerOperations(r, a)
	}
	routers := map[string]http.Handler{}
	for role, id := range users {
		router := chi.NewRouter()
		router.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey, identity{ID: id, Role: role})))
			})
		})
		register(router)
		routers[role] = router
	}
	// This token predates every grant; keep using it to prove revocation affects live sessions.
	token := "access-scope-test-" + staffID
	sum := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(sum[:])
	exec(`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '1 hour')`, tokenHash, staffID)
	liveRouter := chi.NewRouter()
	liveRouter.Use(a.auth)
	register(liveRouter)
	routers["live staff"] = liveRouter
	call := func(actor, method, path string, body any, want int) *httptest.ResponseRecorder {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if actor == "live staff" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		routers[actor].ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s %s: status=%d want=%d: %s", actor, method, path, res.Code, want, res.Body.String())
		}
		return res
	}
	scopePath := func(user string) string { return "/api/v1/admin/users/" + user + "/access-scopes" }
	grant := func(unit, department string, revision int, caps ...string) map[string]any {
		return map[string]any{"action": "grant", "unit_id": unit, "department_id": department, "expected_revision": revision, "capabilities": caps, "reason": "  Approved integration test scope  "}
	}
	mutate := func(user string, input map[string]any, wantRevision int) {
		t.Helper()
		res := call("admin", "POST", scopePath(user), input, 200)
		var saved struct{ Revision int }
		if err := json.Unmarshal(res.Body.Bytes(), &saved); err != nil || saved.Revision != wantRevision {
			t.Fatalf("saved revision=%d want=%d err=%v", saved.Revision, wantRevision, err)
		}
	}
	activeScope := func(user string) string {
		t.Helper()
		var id string
		if err := db.QueryRow(ctx, `SELECT id FROM user_access_scopes WHERE user_id=$1 AND revoked_at IS NULL`, user).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	snapshot := func(id string) string {
		t.Helper()
		var value string
		if err := db.QueryRow(ctx, `SELECT (to_jsonb(s)-'revoked_at'-'revoked_by')::text FROM user_access_scopes s WHERE id=$1`, id).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	checkState := func(user string, revision, scopes, audits int) {
		t.Helper()
		checkSQL("scope revision/history/audit counts", `SELECT scope_revision=$2 AND (SELECT count(*) FROM user_access_scopes WHERE user_id=$1)=$3 AND (SELECT count(*) FROM audit_log WHERE entity_type='user' AND entity_id=$1 AND action='access_scope')=$4 FROM users WHERE id=$1`, true, user, revision, scopes, audits)
	}
	assetPath := "/api/v1/assets/" + assets["inside"]
	call("live staff", "GET", assetPath, nil, 404)
	checkSQL("new staff has no inherited global scope", `SELECT wbl_asset_allowed($1,$2,'asset_read')`, false, staffID, assets["inside"])

	for _, entry := range []struct {
		user  string
		input map[string]any
	}{
		{staffID, grant(unitA, deptB, 0, "asset_read")},
		{staffID, grant(unitA, deptA, 0, "asset_report")},
		{staffID, grant(unitA, deptA, 0, "unknown")},
		{staffID, grant(unitA, deptA, 0)},
		{reporter, grant(unitA, deptA, 0, "asset_read")},
		{reporter, grant(unitA, deptA, 0, "asset_write")},
		{admin, grant(unitA, deptA, 0, "asset_read")},
	} {
		call("admin", "POST", scopePath(entry.user), entry.input, 422)
		checkState(entry.user, 0, 0, 0)
	}
	mutate(staffID, grant(unitA, deptA, 0, "asset_read"), 1)
	readScope := activeScope(staffID)
	readSnapshot := snapshot(readScope)
	checkState(staffID, 1, 1, 1)
	for name, asset := range assets {
		inside := name == "inside" || name == "inside second"
		for _, cap := range []string{"asset_read", "asset_write", "asset_report"} {
			checkSQL("staff "+name+"/"+cap, `SELECT wbl_asset_allowed($1,$2,$3)`, inside && cap != "asset_write", staffID, asset, cap)
			checkSQL("admin "+name+"/"+cap, `SELECT wbl_asset_allowed($1,$2,$3)`, true, admin, asset, cap)
			checkSQL("unscoped reporter "+name+"/"+cap, `SELECT wbl_asset_allowed($1,$2,$3)`, false, reporter, asset, cap)
		}
	}
	for name, doc := range docs {
		for _, cap := range []string{"asset_read", "asset_write"} {
			checkSQL("staff document "+name+"/"+cap, `SELECT wbl_document_allowed($1,$2,$3)`, cap == "asset_read" && (name == "inside" || name == "department archive"), staffID, doc, cap)
			checkSQL("admin document "+name+"/"+cap, `SELECT wbl_document_allowed($1,$2,$3)`, true, admin, doc, cap)
			checkSQL("reporter document "+name+"/"+cap, `SELECT wbl_document_allowed($1,$2,$3)`, false, reporter, doc, cap)
		}
	}
	for name, location := range locations {
		checkSQL("staff location "+name, `SELECT wbl_location_allowed($1,$2)`, name == "inside", staffID, location)
	}
	checkSQL("scope requires matching unit AND department", `SELECT wbl_scope_granted($1,$2,$3,'asset_read')`, false, staffID, unitB, deptA)
	checkSQL("scope grants matching organization", `SELECT wbl_scope_granted($1,$2,$3,'asset_read')`, true, staffID, unitA, deptA)
	read := call("live staff", "GET", assetPath, nil, 200)
	var record struct {
		ID           string
		CanWrite     bool `json:"can_write"`
		PurchaseCost any  `json:"purchase_cost"`
	}
	if err := json.Unmarshal(read.Body.Bytes(), &record); err != nil || record.ID != assets["inside"] || record.CanWrite || record.PurchaseCost != nil {
		t.Fatalf("read-only staff record: %s err=%v", read.Body.String(), err)
	}
	call("staff", "GET", assetPath+"/photos", nil, 200)
	for name, asset := range assets {
		if name != "inside" && name != "inside second" {
			call("staff", "GET", "/api/v1/assets/"+asset, nil, 404)
			call("staff", "GET", "/api/v1/assets/"+asset+"/photos", nil, 404)
		}
	}
	// Invalid bodies must never reach parsing/storage when the write scope is absent.
	for _, suffix := range []string{"/photos", "/photos/00000000-0000-4000-8000-000000000001/archive", "/photos/00000000-0000-4000-8000-000000000001/cover"} {
		call("staff", "POST", assetPath+suffix, map[string]string{}, 404)
	}
	call("staff", "PUT", assetPath, map[string]string{}, 404)
	call("reporter", "GET", assetPath, nil, 403)
	call("reporter", "GET", assetPath+"/photos", nil, 403)
	call("admin", "POST", scopePath(staffID), grant(unitB, "", 0, "asset_write"), 409)
	call("admin", "POST", scopePath(staffID), map[string]any{"action": "revoke", "scope_id": readScope, "expected_revision": 0, "reason": "Stale revocation request"}, 409)
	checkState(staffID, 1, 1, 1)
	checkSQL("stale CAS leaves grant active", `SELECT revoked_at IS NULL FROM user_access_scopes WHERE id=$1`, true, readScope)
	if snapshot(readScope) != readSnapshot {
		t.Fatal("stale CAS changed grant history")
	}

	mutate(reporter, grant(unitA, deptA, 0, "asset_report"), 1)
	for name, asset := range assets {
		for _, cap := range []string{"asset_read", "asset_write", "asset_report"} {
			checkSQL("scoped reporter "+name+"/"+cap, `SELECT wbl_asset_allowed($1,$2,$3)`, (name == "inside" || name == "inside second") && cap == "asset_report", reporter, asset, cap)
		}
	}
	checkSQL("report scope cannot read internal document", `SELECT wbl_document_allowed($1,$2,'asset_read')`, false, reporter, docs["inside"])

	mutate(staffID, grant(unitA, deptA, 1, "asset_write", "asset_write"), 2)
	writeScope := activeScope(staffID)
	writeSnapshot := snapshot(writeScope)
	var caps []string
	if err := db.QueryRow(ctx, `SELECT capabilities FROM user_access_scopes WHERE id=$1`, writeScope).Scan(&caps); err != nil || !reflect.DeepEqual(caps, []string{"asset_read", "asset_write"}) {
		t.Fatalf("write normalization: %v err=%v", caps, err)
	}
	if writeScope == readScope || snapshot(readScope) != readSnapshot {
		t.Fatal("replacement overwrote original grant")
	}
	checkSQL("replacement revokes original with actor", `SELECT revoked_at IS NOT NULL AND revoked_by=$2 AND reason='Approved integration test scope' FROM user_access_scopes WHERE id=$1`, true, readScope, admin)
	checkState(staffID, 2, 2, 2)
	checkSQL("write also grants read", `SELECT wbl_asset_allowed($1,$2,'asset_read') AND wbl_asset_allowed($1,$2,'asset_write')`, true, staffID, assets["inside"])
	checkSQL("all linked assets writable", `SELECT wbl_document_allowed($1,$2,'asset_write')`, true, staffID, docs["inside"])
	checkSQL("one inaccessible link denies document write", `SELECT wbl_document_allowed($1,$2,'asset_write')`, false, staffID, docs["mixed department"])
	writable := call("live staff", "GET", assetPath, nil, 200)
	if err := json.Unmarshal(writable.Body.Bytes(), &record); err != nil || !record.CanWrite {
		t.Fatalf("write grant missing from live session: %s err=%v", writable.Body.String(), err)
	}
	call("staff", "PUT", assetPath, map[string]string{}, 422)
	call("staff", "PUT", "/api/v1/assets/"+assets["other department"], map[string]string{}, 404)
	for _, sql := range []string{
		`UPDATE user_access_scopes SET reason='Tampered active grant' WHERE id=$1`,
		`UPDATE user_access_scopes SET capabilities=ARRAY['asset_read'] WHERE id=$1`,
		`DELETE FROM user_access_scopes WHERE id=$1`,
	} {
		if _, err := db.Exec(ctx, sql, writeScope); err == nil {
			t.Fatalf("active evidence mutation accepted: %s", sql)
		}
	}
	mutate(staffID, map[string]any{"action": "revoke", "scope_id": writeScope, "expected_revision": 2, "reason": "Access no longer required"}, 3)
	checkState(staffID, 3, 2, 3)
	checkSQL("explicit revoke records actor", `SELECT revoked_at IS NOT NULL AND revoked_by=$2 FROM user_access_scopes WHERE id=$1`, true, writeScope, admin)
	if snapshot(writeScope) != writeSnapshot || snapshot(readScope) != readSnapshot {
		t.Fatal("revocation changed immutable grant fields")
	}
	for _, sql := range []string{
		`UPDATE user_access_scopes SET reason='Tampered revoked grant' WHERE id=$1`,
		`UPDATE user_access_scopes SET revoked_at=NULL,revoked_by=NULL WHERE id=$1`,
		`UPDATE user_access_scopes SET revoked_at=revoked_at+interval '1 second' WHERE id=$1`,
		`DELETE FROM user_access_scopes WHERE id=$1`,
	} {
		if _, err := db.Exec(ctx, sql, writeScope); err == nil {
			t.Fatalf("revoked evidence mutation accepted: %s", sql)
		}
	}
	call("admin", "POST", scopePath(staffID), map[string]any{"action": "revoke", "scope_id": writeScope, "expected_revision": 3, "reason": "Repeated revocation request"}, 409)
	checkState(staffID, 3, 2, 3)
	call("live staff", "GET", assetPath, nil, 404)
	call("live staff", "GET", assetPath+"/photos", nil, 404)
	call("live staff", "PUT", assetPath, map[string]string{}, 404)
	checkSQL("session still valid after permission revocation", `SELECT EXISTS(SELECT 1 FROM sessions WHERE token_hash=$1 AND expires_at>now())`, true, tokenHash)
	checkSQL("revoked scope immediately denies SQL read", `SELECT wbl_asset_allowed($1,$2,'asset_read')`, false, staffID, assets["inside"])
	checkSQL("revoked scope immediately denies document read", `SELECT wbl_document_allowed($1,$2,'asset_read')`, false, staffID, docs["inside"])
	checkSQL("revoked scope immediately denies location read", `SELECT wbl_location_allowed($1,$2)`, false, staffID, locations["inside"])
	res := call("admin", "GET", scopePath(staffID), nil, 200)
	var history struct {
		Revision int
		Items    []struct {
			ID        string
			RevokedAt *string `json:"revoked_at"`
		}
	}
	if err := json.Unmarshal(res.Body.Bytes(), &history); err != nil || history.Revision != 3 || len(history.Items) != 2 {
		t.Fatalf("scope history: %s err=%v", res.Body.String(), err)
	}
	for _, item := range history.Items {
		if (item.ID != readScope && item.ID != writeScope) || item.RevokedAt == nil {
			t.Fatalf("missing revoked history: %+v", item)
		}
	}

	// A shared department does not erase an explicit unit bound.
	mutate(staffID, grant(unitA, sharedDept, 3, "asset_read"), 4)
	sharedScope := activeScope(staffID)
	checkSQL("shared department in allowed unit", `SELECT wbl_asset_allowed($1,$2,'asset_read')`, true, staffID, assets["shared A"])
	checkSQL("shared department in other unit", `SELECT wbl_asset_allowed($1,$2,'asset_read')`, false, staffID, assets["shared B"])
	checkSQL("shared document needs both unit links", `SELECT wbl_document_allowed($1,$2,'asset_read')`, false, staffID, docs["shared units"])
	checkSQL("shared location keeps unit bound", `SELECT wbl_location_allowed($1,$2)`, false, staffID, locations["shared B"])
	mutate(staffID, map[string]any{"action": "revoke", "scope_id": sharedScope, "expected_revision": 4, "reason": "Switch to unit-wide access"}, 5)
	mutate(staffID, grant(unitA, "", 5, "asset_read"), 6)
	for name, asset := range assets {
		checkSQL("unit-wide scope "+name, `SELECT wbl_asset_allowed($1,$2,'asset_read')`, name != "other unit" && name != "shared B", staffID, asset)
	}
	checkSQL("unit-wide document archive", `SELECT wbl_document_allowed($1,$2,'asset_read')`, true, staffID, docs["unit archive"])
	checkSQL("other unit archive denied", `SELECT wbl_document_allowed($1,$2,'asset_read')`, false, staffID, docs["other unit archive"])
	checkSQL("unit-wide scope covers every same-unit link", `SELECT wbl_document_allowed($1,$2,'asset_read')`, true, staffID, docs["mixed department"])
	checkSQL("unit-wide scope still denies cross-unit document", `SELECT wbl_document_allowed($1,$2,'asset_read')`, false, staffID, docs["mixed unit"])
	unitScope := activeScope(staffID)
	mutate(staffID, map[string]any{"action": "revoke", "scope_id": unitScope, "expected_revision": 6, "reason": "Switch to shared department"}, 7)
	mutate(staffID, grant("", sharedDept, 7, "asset_read"), 8)
	for name, asset := range assets {
		checkSQL("department-only scope "+name, `SELECT wbl_asset_allowed($1,$2,'asset_read')`, name == "shared A" || name == "shared B", staffID, asset)
	}
	checkSQL("shared department across all units covers both links", `SELECT wbl_document_allowed($1,$2,'asset_read')`, true, staffID, docs["shared units"])
	checkSQL("shared department archive", `SELECT wbl_document_allowed($1,$2,'asset_read')`, true, staffID, docs["shared archive"])
	checkSQL("shared department cannot read sensitive document", `SELECT wbl_document_allowed($1,$2,'asset_read')`, false, staffID, docs["sensitive"])
	exec(`UPDATE users SET active=false WHERE id=$1`, staffID)
	checkSQL("inactive user loses SQL scope", `SELECT wbl_scope_granted($1,$2,$3,'asset_read')`, false, staffID, unitA, sharedDept)
	checkSQL("inactive user loses asset access", `SELECT wbl_asset_allowed($1,$2,'asset_read')`, false, staffID, assets["shared A"])
	checkSQL("inactive user loses document access", `SELECT wbl_document_allowed($1,$2,'asset_read')`, false, staffID, docs["shared units"])
	call("live staff", "GET", "/api/v1/assets/"+assets["shared A"], nil, 401)
	checkState(staffID, 8, 5, 8)
}
