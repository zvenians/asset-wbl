package apiapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLegalAmendmentValidation(t *testing.T) {
	valid := legalAmendmentInput{Revision: 1, Kind: "amendment", Reason: "Koreksi referensi", Responsible: "00000000-0000-4000-8000-000000000001", Issued: "2026-01-01", Expires: "2027-01-01"}
	for _, tc := range []struct {
		name   string
		change func(*legalAmendmentInput)
		want   bool
	}{
		{"valid amendment", func(q *legalAmendmentInput) {}, true},
		{"valid renewal", func(q *legalAmendmentInput) { q.Kind = "renewal" }, true},
		{"missing reason", func(q *legalAmendmentInput) { q.Reason = " \n " }, false},
		{"missing revision", func(q *legalAmendmentInput) { q.Revision = 0 }, false},
		{"invalid PIC", func(q *legalAmendmentInput) { q.Responsible = "not-a-user" }, false},
		{"unknown kind", func(q *legalAmendmentInput) { q.Kind = "delete" }, false},
		{"expiry before issue", func(q *legalAmendmentInput) { q.Expires = "2025-12-31" }, false},
		{"same day expiry", func(q *legalAmendmentInput) { q.Expires = q.Issued }, true},
		{"impossible date", func(q *legalAmendmentInput) { q.Deadline = "2026-02-30" }, false},
		{"renewal requires issue", func(q *legalAmendmentInput) { q.Kind = "renewal"; q.Issued = "" }, false},
		{"renewal requires expiry", func(q *legalAmendmentInput) { q.Kind = "renewal"; q.Expires = "" }, false},
		{"clear optional dates", func(q *legalAmendmentInput) { q.Issued = ""; q.Expires = "" }, true},
		{"oversize reference", func(q *legalAmendmentInput) { q.Reference = strings.Repeat("a", 241) }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := valid
			tc.change(&q)
			if q.validate() != tc.want {
				t.Fatalf("validation=%v want %v", !tc.want, tc.want)
			}
		})
	}
}

func TestLegalAmendmentAuthorization(t *testing.T) {
	// Guards must reject non-admins before touching the database.
	for _, role := range []string{"staff", "reporter"} {
		for _, method := range []string{"GET", "POST"} {
			router := chi.NewRouter()
			router.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey, identity{Role: role})))
				})
			})
			registerLegalAmendments(router, app{})
			res := httptest.NewRecorder()
			router.ServeHTTP(res, httptest.NewRequest(method, "/api/v1/legal/00000000-0000-4000-8000-000000000001/amendments", nil))
			if res.Code != 403 {
				t.Fatalf("%s %s: %d", role, method, res.Code)
			}
		}
	}
}

func TestLegalAmendmentRequestValidation(t *testing.T) {
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey, identity{Role: "admin"})))
		})
	})
	registerLegalAmendments(router, app{})
	valid := `{"revision":1,"kind":"amendment","reason":"Correction","responsible":"00000000-0000-4000-8000-000000000001"}`
	for _, body := range []string{`{`, `{}`, valid + `{}`, strings.Replace(valid, `"revision":1`, `"revision":1,"document_id":"replacement"`, 1), strings.Replace(valid, `"revision":1`, `"revision":1,"issued":"0000-01-01"`, 1), strings.Replace(valid, `"reason":"Correction"`, `"reason":"`+strings.Repeat("a", 33*1024)+`"`, 1)} {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest("POST", "/api/v1/legal/00000000-0000-4000-8000-000000000001/amendments", strings.NewReader(body)))
		if res.Code != 422 {
			t.Fatalf("invalid request reached database: status %d", res.Code)
		}
	}
}

func TestLegalAmendmentLifecycle(t *testing.T) {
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
	var admin, staff, reporter, inactive string
	for _, entry := range []struct {
		role   string
		active bool
		id     *string
	}{{"admin", true, &admin}, {"staff", true, &staff}, {"reporter", true, &reporter}, {"staff", false, &inactive}} {
		if err = db.QueryRow(ctx, `INSERT INTO users(email,password_hash,full_name,role,active) VALUES('legal-test-'||gen_random_uuid()::text||'@example.invalid','test-only','Legal lifecycle test',$1,$2) RETURNING id`, entry.role, entry.active).Scan(entry.id); err != nil {
			t.Fatal(err)
		}
	}
	var asset, typ, stage, nextStage string
	if err = db.QueryRow(ctx, `INSERT INTO assets(inventory_no,name,category_id,unit_id) SELECT 'LEGAL-TEST-'||gen_random_uuid()::text,'Legal lifecycle test',c.id,b.id FROM categories c CROSS JOIN business_units b WHERE c.kind='land' LIMIT 1 RETURNING id`).Scan(&asset); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `SELECT id FROM property_legal_types ORDER BY name LIMIT 1`).Scan(&typ); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `SELECT id FROM property_legal_stages ORDER BY name LIMIT 1`).Scan(&stage); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `SELECT id FROM property_legal_stages WHERE id<>$1 ORDER BY name LIMIT 1`, stage).Scan(&nextStage); err != nil {
		t.Fatal(err)
	}
	a := app{db: db}
	router := chi.NewRouter()
	// Only identity injection is test-specific; use the actual router and adminOnly checks.
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey, identity{ID: admin, Role: "admin"})))
		})
	})
	registerLegal(router, a)
	registerLegalAmendments(router, a)
	call := func(method, path string, body any) (int, map[string]any) {
		payload, _ := json.Marshal(body)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(method, path, bytes.NewReader(payload)))
		data := map[string]any{}
		if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil {
			t.Errorf("invalid response: %s", res.Body.String())
		}
		return res.Code, data
	}
	check := func(got, want int, data any) {
		t.Helper()
		if got != want {
			t.Fatalf("status=%d want=%d: %v", got, want, data)
		}
	}
	status, created := call("POST", "/api/v1/legal", map[string]string{"asset": asset, "type": typ, "stage": stage, "responsible": admin, "processing": "2026-01-01", "reference": "ORIGINAL", "notes": "Original note"})
	check(status, 201, created)
	id := created["id"].(string)
	document := created["document"].(string)
	path := "/api/v1/legal/" + id + "/amendments"
	for number := 1; number <= 2; number++ {
		if _, err = db.Exec(ctx, `INSERT INTO document_versions(document_id,version_no,storage_key,filename,mime_type,size_bytes,sha256,uploaded_by) VALUES($1,$2,$3,'legal.pdf','application/pdf',123,'test',$4)`, document, number, fmt.Sprintf("legal-test-%s-%d", document, number), admin); err != nil {
			t.Fatal(err)
		}
	}
	status, initial := call("GET", path, nil)
	check(status, 200, initial)
	if initial["revision"] != float64(1) || len(initial["history"].([]any)) != 0 {
		t.Fatal(initial)
	}
	q := legalAmendmentInput{Revision: 1, Kind: "amendment", Reason: "Reassign processing", Responsible: staff, Reference: "AMENDED", Agency: "Agency", Deadline: "2026-12-31", Notes: "Updated note"}
	for _, pic := range []string{reporter, inactive} {
		bad := q
		bad.Responsible = pic
		status, data := call("POST", path, bad)
		check(status, 422, data)
	}
	status, data := call("POST", path, q)
	check(status, 200, data)
	status, data = call("POST", path, q)
	check(status, 409, data)
	q.Revision = 2
	status, data = call("POST", path, q)
	check(status, 422, data)
	q.Kind = "renewal"
	q.Issued = "2027-01-01"
	q.Expires = "2028-01-01"
	q.Reason = "Renewal supported by retained evidence"
	status, data = call("POST", path, q)
	check(status, 200, data)
	status, data = call("GET", path, nil)
	check(status, 200, data)
	history := data["history"].([]any)
	current := data["current"].(map[string]any)
	original := data["original"].(map[string]any)
	if data["revision"] != float64(3) || len(history) != 2 || original["reference"] != "ORIGINAL" || original["responsible"] != admin || current["responsible"] != staff || current["document_id"] != document {
		t.Fatal("snapshot/history mismatch", data)
	}
	latest := history[0].(map[string]any)
	if latest["kind"] != "renewal" || latest["before"].(map[string]any)["issued_on"] != nil || latest["after"].(map[string]any)["expires_on"] != "2028-01-01" {
		t.Fatal("renewal snapshot mismatch", latest)
	}
	var synced bool
	if err = db.QueryRow(ctx, `SELECT pic_id=$2 AND number='AMENDED' AND expires_on='2028-01-01' AND sensitivity='sensitive' FROM documents WHERE id=$1`, document, staff).Scan(&synced); err != nil || !synced {
		t.Fatal("document metadata not synchronized privately", err)
	}
	status, data = call("POST", "/api/v1/legal/"+id+"/stage", map[string]string{"previous": stage, "stage": nextStage, "note": "Processing progressed"})
	check(status, 200, data)
	q.Revision = 3
	q.Notes = "Stale after stage change"
	status, data = call("POST", path, q)
	check(status, 409, data)
	q.Revision = 4
	statuses := make(chan int, 2)
	var wait sync.WaitGroup
	for _, note := range []string{"First concurrent edit", "Second concurrent edit"} {
		wait.Add(1)
		go func(note string) {
			defer wait.Done()
			input := q
			input.Notes = note
			code, _ := call("POST", path, input)
			statuses <- code
		}(note)
	}
	wait.Wait()
	close(statuses)
	counts := map[int]int{}
	for code := range statuses {
		counts[code]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatal("concurrent CAS", counts)
	}
	for _, sql := range []string{
		`UPDATE property_legal_amendments SET reason='tamper' WHERE record_id=$1`,
		`DELETE FROM property_legal_amendments WHERE record_id=$1`,
		`UPDATE property_legal_records SET original_record='{}' WHERE id=$1`,
		`DELETE FROM property_legal_records WHERE id=$1`,
	} {
		if _, err = db.Exec(ctx, sql, id); err == nil {
			t.Fatalf("evidence mutation accepted: %s", sql)
		}
	}
	if _, err = db.Exec(ctx, `DELETE FROM document_versions WHERE document_id=$1`, document); err == nil {
		t.Fatal("document evidence deletion accepted")
	}
	var versionCount, eventCount, amendmentCount int
	if err = db.QueryRow(ctx, `SELECT (SELECT count(*) FROM document_versions WHERE document_id=$1),(SELECT count(*) FROM property_legal_events WHERE record_id=$2),(SELECT count(*) FROM property_legal_amendments WHERE record_id=$2)`, document, id).Scan(&versionCount, &eventCount, &amendmentCount); err != nil || versionCount != 2 || eventCount != 2 || amendmentCount != 3 {
		t.Fatal("evidence missing", versionCount, eventCount, amendmentCount, err)
	}
	status, data = call("GET", "/api/v1/legal/00000000-0000-4000-8000-000000000099/amendments", nil)
	check(status, 404, data)
}
