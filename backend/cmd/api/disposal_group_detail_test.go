package apiapp

import (
	"context"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestDisposalGroupDetailVisibility(t *testing.T) {
	dsn := os.Getenv("DISPOSAL_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires DISPOSAL_TEST_DATABASE_URL")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	// Keep fixtures and handler reads on one connection, then roll everything back.
	config.MaxConns = 1
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(ctx, "BEGIN"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "ROLLBACK")
	insert := func(query string, args ...any) string {
		t.Helper()
		var id string
		if err := db.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	user := func(role string) string {
		return insert(`INSERT INTO users(email,password_hash,full_name,role) VALUES(gen_random_uuid()::text||'@group.test','unused','Group test',$1) RETURNING id`, role)
	}
	admin, owner, reader, outsider, reporter := user("admin"), user("staff"), user("staff"), user("staff"), user("reporter")
	unit := insert(`INSERT INTO business_units(name) VALUES(gen_random_uuid()::text) RETURNING id`)
	otherUnit := insert(`INSERT INTO business_units(name) VALUES(gen_random_uuid()::text) RETURNING id`)
	for _, actor := range []string{owner, reader} {
		exec(`INSERT INTO user_access_scopes(user_id,unit_id,capabilities,reason,granted_by) VALUES($1,$2,ARRAY['asset_read'],'Group visibility test',$3)`, actor, unit, admin)
	}
	exec(`INSERT INTO disposal_responsibilities(user_id,capability,unit_id) VALUES($1,'verify',$2)`, reader, unit)
	group := insert(`INSERT INTO disposal_groups(requested_by) VALUES($1) RETURNING id`, owner)
	private := insert(`INSERT INTO disposal_groups(requested_by) VALUES($1) RETURNING id`, owner)
	hidden := insert(`INSERT INTO disposal_groups(requested_by) VALUES($1) RETURNING id`, owner)
	var number string
	if err = db.QueryRow(ctx, `SELECT number FROM disposal_groups WHERE id=$1`, group).Scan(&number); err != nil {
		t.Fatal(err)
	}
	member := func(group, unit, status, name string) string {
		asset := insert(`INSERT INTO assets(inventory_no,name,category_id,unit_id) SELECT gen_random_uuid()::text,$1,id,$2 FROM categories LIMIT 1 RETURNING id`, name, unit)
		return insert(`INSERT INTO disposal_requests(group_id,asset_id,reason,explanation,requested_by,status,estimated_proceeds,effective_on,disposal_method,realization_note) VALUES($1,$2,'lainnya','Pengujian detail kelompok',$3,$4,123,current_date,'lainnya','Pengujian realisasi') RETURNING id`, group, asset, owner, status)
	}
	submitted := member(group, unit, "submitted", "Visible submitted")
	for _, status := range []string{"completed", "rejected", "cancelled"} {
		member(group, unit, status, "Visible "+status)
	}
	member(group, unit, "draft", "Private draft marker")
	member(group, otherUnit, "submitted", "Hidden asset marker")
	member(private, unit, "draft", "Entirely private marker")
	member(hidden, otherUnit, "submitted", "Entirely hidden marker")
	doc := func(sensitivity, title string) (string, string) {
		id := insert(`INSERT INTO documents(title,category,sensitivity) VALUES($1,'dokumen_lainnya',$2) RETURNING id`, title, sensitivity)
		version := insert(`INSERT INTO document_versions(document_id,version_no,storage_key,filename,mime_type,size_bytes,sha256,uploaded_by) VALUES($1,1,gen_random_uuid()::text,'evidence.pdf','application/pdf',123,'checksum',$2) RETURNING id`, id, owner)
		exec(`INSERT INTO asset_documents(asset_id,document_id) SELECT asset_id,$2 FROM disposal_requests WHERE id=$1`, submitted, id)
		exec(`INSERT INTO disposal_request_documents(request_id,document_id) VALUES($1,$2)`, submitted, id)
		return id, version
	}
	document, version := doc("internal", "Visible evidence")
	doc("restricted", "Restricted evidence marker")
	exec(`INSERT INTO document_versions(document_id,version_no,storage_key,filename,mime_type,size_bytes,sha256,uploaded_by) VALUES($1,2,gen_random_uuid()::text,'new.pdf','application/pdf',124,'new-checksum',$2)`, document, owner)
	call := func(actor, role, id string, want int) map[string]any {
		t.Helper()
		router := chi.NewRouter()
		router.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey, identity{ID: actor, Role: role})))
			})
		})
		registerDisposalGroupDetails(router, app{db: db})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest("GET", "/api/v1/disposals/groups/"+id, nil))
		if response.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", role, id, response.Code, want, response.Body.String())
		}
		var result map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if want == 404 && (len(result) != 1 || result["error"] != "Kelompok tidak ditemukan") {
			t.Fatalf("hidden group leaked metadata: %s", response.Body.String())
		}
		return result
	}
	t.Run("scoped progress actions and pinned evidence", func(t *testing.T) {
		result := call(reader, "staff", group, 200)
		raw, _ := json.Marshal(result)
		for _, secret := range []string{"Hidden asset marker", "Private draft marker", "Restricted evidence marker"} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("leaked %s", secret)
			}
		}
		progress := result["progress"].(map[string]any)
		if progress["total"] != float64(4) || progress["completed"] != float64(1) || progress["open"] != float64(1) {
			t.Fatalf("wrong visible progress: %v", progress)
		}
		statuses := progress["statuses"].(map[string]any)
		if len(statuses) != 4 || statuses["draft"] != nil {
			t.Fatal("hidden status count", statuses)
		}
		for _, entry := range result["items"].([]any) {
			item := entry.(map[string]any)
			if item["id"] != submitted {
				continue
			}
			if item["estimated_proceeds"] != nil || item["unit"] == nil || item["inventory_no"] == nil {
				t.Fatal("bad member fields", item)
			}
			actions := item["available_actions"].([]any)
			if len(actions) != 3 || actions[0] != "verify" {
				t.Fatal("wrong actor actions", actions)
			}
			docs := item["documents"].([]any)
			if len(docs) != 1 || item["document_count"] != float64(1) {
				t.Fatal("document permissions ignored", item)
			}
			evidence := docs[0].(map[string]any)
			if evidence["version_id"] != version || evidence["version_no"] != float64(1) || evidence["sha256"] != "checksum" {
				t.Fatal("evidence pin lost", evidence)
			}
			return
		}
		t.Fatal("submitted member missing")
	})
	t.Run("number resolves same group", func(t *testing.T) {
		if call(reader, "staff", number, 200)["id"] != group {
			t.Fatal("number did not resolve")
		}
	})
	t.Run("scoped accounting reads proceeds in group", func(t *testing.T) {
		exec(`INSERT INTO disposal_responsibilities(user_id,capability,unit_id) VALUES($1,'account',$2)`, reader, unit)
		found := false
		for _, entry := range call(reader, "staff", group, 200)["items"].([]any) {
			item := entry.(map[string]any)
			if item["id"] == submitted {
				found = true
				if item["estimated_proceeds"] != "123.00" {
					t.Fatal("Accounting group proceeds hidden", item)
				}
			}
		}
		if !found {
			t.Fatal("Accounting member missing")
		}
		exec(`DELETE FROM disposal_responsibilities WHERE user_id=$1 AND capability='account'`, reader)
	})
	t.Run("owner sees own scoped drafts", func(t *testing.T) {
		r := call(owner, "staff", group, 200)
		if r["progress"].(map[string]any)["total"] != float64(5) {
			t.Fatal(r)
		}
		call(owner, "staff", private, 200)
	})
	t.Run("admin cannot see another owners drafts", func(t *testing.T) {
		r := call(admin, "admin", group, 200)
		if r["progress"].(map[string]any)["total"] != float64(5) {
			t.Fatal(r)
		}
		call(admin, "admin", private, 404)
	})
	t.Run("hidden and absent groups return same 404", func(t *testing.T) {
		call(reader, "staff", hidden, 404)
		call(outsider, "staff", group, 404)
		call(owner, "staff", hidden, 404)
		call(reader, "staff", private, 404)
		call(reader, "staff", "00000000-0000-0000-0000-000000000000", 404)
		call(reader, "staff", "invalid-id", 404)
	})
	t.Run("reporter denied", func(t *testing.T) { call(reporter, "reporter", group, 403) })
	t.Run("revoked scope hides group", func(t *testing.T) {
		exec(`UPDATE user_access_scopes SET revoked_at=now(),revoked_by=$2 WHERE user_id=$1`, reader, admin)
		call(reader, "staff", group, 404)
	})
}
