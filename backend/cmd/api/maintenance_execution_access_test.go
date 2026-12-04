package apiapp

import (
	"context"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestMaintenanceExecutionAuthorizationBeforeState(t *testing.T) {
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
	id := func(sql string, args ...any) string {
		t.Helper()
		var value string
		if err := db.QueryRow(ctx, sql, args...).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	owner := id(`INSERT INTO users(email,password_hash,full_name,role) VALUES(gen_random_uuid()||'@example.invalid','test-only','Technician execution test','staff') RETURNING id`)
	outsider := id(`INSERT INTO users(email,password_hash,full_name,role) VALUES(gen_random_uuid()||'@example.invalid','test-only','Unassigned execution test','staff') RETURNING id`)
	asset := id(`INSERT INTO assets(inventory_no,name,category_id,unit_id) SELECT 'EXEC-'||gen_random_uuid(),'Execution access test',c.id,u.id FROM categories c CROSS JOIN business_units u LIMIT 1 RETURNING id`)
	plan := id(`INSERT INTO maintenance_plans(asset_id,title,next_due,active) VALUES($1,'Execution access test',current_date,false) RETURNING id`, asset)
	work := id(`INSERT INTO work_orders(asset_id,plan_id,requested_by,status,approval_status,title) VALUES($1,$2,$3,'menunggu_persetujuan','pending','Execution access test') RETURNING id`, asset, plan, owner)
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey, identity{ID: r.Header.Get("Test-Actor"), Role: "staff"})))
		})
	})
	router.Patch("/work/{id}", app{db: db}.updateWorkOrder)
	call := func(actor, status string, want int) {
		t.Helper()
		req := httptest.NewRequest("PATCH", "/work/"+work, strings.NewReader(`{"status":"`+status+`"}`))
		req.Header.Set("Test-Actor", actor)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != want {
			t.Fatalf("actor=%s status=%s got=%d want=%d: %s", actor, status, response.Code, want, response.Body.String())
		}
	}
	for _, status := range []string{"dikerjakan", "selesai"} {
		call(outsider, status, 404)
		call(owner, status, 403)
	}
	var status, approval string
	if err = db.QueryRow(ctx, `SELECT status,approval_status FROM work_orders WHERE id=$1`, work).Scan(&status, &approval); err != nil || status != "menunggu_persetujuan" || approval != "pending" {
		t.Fatal("unauthorized request changed work state", status, approval, err)
	}
	if _, err = db.Exec(ctx, `UPDATE work_orders SET approval_status='approved',status='terjadwal',assignee_id=$2 WHERE id=$1`, work, owner); err != nil {
		t.Fatal(err)
	}
	call(outsider, "dikerjakan", 404)
	call(owner, "selesai", 409)
	call(owner, "dikerjakan", 200)
}
