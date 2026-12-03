package worker

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"testing"
)

func TestRecurringWorkPreservesRequestTemplate(t *testing.T) {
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
	var asset, plan string
	err = db.QueryRow(ctx, `INSERT INTO assets(inventory_no,name,category_id,unit_id) SELECT 'TMPL-'||gen_random_uuid()::text,'Pompa template simulasi',c.id,u.id FROM categories c CROSS JOIN business_units u LIMIT 1 RETURNING id`).Scan(&asset)
	if err != nil {
		t.Fatal(err)
	}
	err = db.QueryRow(ctx, `INSERT INTO maintenance_plans(asset_id,title,interval_days,next_due,checklist,active,requested_by,request_template) SELECT $1,'Inspeksi rutin',30,(now() AT TIME ZONE 'Asia/Makassar')::date,'[]',true,id,'{"scope":{"work_type":"Inspeksi","estimated_duration_minutes":90,"material_requirements":"Filter"},"description":"Periksa tekanan pompa","priority":"high","vendor":"Vendor simulasi"}'::jsonb FROM users WHERE email='staff@demo.wbl.test' RETURNING id`, asset).Scan(&plan)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = Run(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	var retained bool
	err = db.QueryRow(ctx, `SELECT count(*),coalesce(bool_and(scope->>'estimated_duration_minutes'='90' AND scope->>'material_requirements'='Filter' AND description='Periksa tekanan pompa' AND priority='high' AND vendor='Vendor simulasi' AND approval_status='pending'),false) FROM work_orders WHERE plan_id=$1`, plan).Scan(&count, &retained)
	if err != nil || count != 1 || !retained {
		t.Fatal("recurring scope/idempotency", count, retained, err)
	}
}
