package apiapp

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestNotificationFeedPagination(t *testing.T) {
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
	id := func(query string, args ...any) string {
		t.Helper()
		var value string
		if err := db.QueryRow(ctx, query, args...).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	const userSQL = `INSERT INTO users(email,password_hash,full_name,role) VALUES(gen_random_uuid()||'@example.invalid','test-only','Test reporter','reporter') RETURNING id`
	const reportSQL = `INSERT INTO damage_reports(reporter_id,location_text,description,urgency) VALUES($1,'Test location','Test report','sedang') RETURNING id`
	user, other := id(userSQL), id(userSQL)
	owned, foreign := id(reportSQL, user), id(reportSQL, other)
	if _, err := db.Exec(ctx, `INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id)
 SELECT $1,'feed-test-'||n,'Review title','Test body','report',$2 FROM generate_series(1,25) n`, user, owned); err != nil {
		t.Fatal(err)
	}
	forbidden := id(`INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id) VALUES($1,'test-other','Forbidden','Test body','report',$2) RETURNING id`, user, foreign)
	router := chi.NewRouter()
	registerOperations(router, app{db})
	request := func(method, path string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/notifications"+path, nil)
		req = req.WithContext(context.WithValue(req.Context(), identityKey, identity{ID: user, Role: "reporter"}))
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		if resp.Code != status {
			t.Fatal(method, path, resp.Code, resp.Body.String())
		}
		return resp.Body.Bytes()
	}
	page := func(path string, count, unread int) []struct{ ID string } {
		t.Helper()
		var envelope struct {
			Items         []struct{ ID string }
			Unread, Total int
		}
		if err := json.Unmarshal(request("GET", path, 200), &envelope); err != nil || envelope.Unread != unread ||
			envelope.Total != 25 || len(envelope.Items) != count {
			t.Fatal("incorrect page/total/unread", envelope, err)
		}
		return envelope.Items
	}
	first := page("?page=1", 20, 25)
	second := page("?page=2", 5, 25)
	seen := map[string]bool{forbidden: true}
	for _, item := range append(first, second...) {
		if seen[item.ID] {
			t.Fatal("repeated or forbidden notice", item.ID)
		}
		seen[item.ID] = true
	}
	request("PATCH", "/"+forbidden+"/read", 404)
	request("PATCH", "/"+second[0].ID+"/read", 200)
	page("?page=1", 20, 24)
	request("GET", "?page=0", 422)
	var legacy []json.RawMessage
	if err := json.Unmarshal(request("GET", "", 200), &legacy); err != nil || len(legacy) != 25 {
		t.Fatal("legacy list contract", len(legacy), err)
	}
}
