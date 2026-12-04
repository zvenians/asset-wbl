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

func TestDistanceScheduleOnlyQueuesCrossedThresholdOnce(t *testing.T) {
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
	err = db.QueryRow(ctx, `INSERT INTO assets(inventory_no,name,category_id,unit_id) SELECT 'KM-'||gen_random_uuid(),'Kendaraan uji meter',category_id,unit_id FROM assets LIMIT 1 RETURNING id`).Scan(&asset)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO vehicles(asset_id,plate_no,odometer_km) VALUES($1::uuid,gen_random_uuid()::text,999)`, asset)
	if err != nil {
		t.Fatal(err)
	}
	err = db.QueryRow(ctx, `INSERT INTO maintenance_plans(asset_id,title,next_due,interval_km,next_due_km) VALUES($1,'Inspeksi rem',current_date,1000,1000) RETURNING id`, asset).Scan(&plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ km, count, next int }{{999, 0, 1000}, {1000, 1, 2000}, {1000, 1, 2000}, {3100, 2, 4000}} {
		_, err = db.Exec(ctx, `UPDATE vehicles SET odometer_km=$2 WHERE asset_id=$1`, asset, tc.km)
		if err != nil {
			t.Fatal(err)
		}
		if err = Run(ctx, db); err != nil {
			t.Fatal(err)
		}
		var count, next int
		err = db.QueryRow(ctx, `SELECT (SELECT count(*) FROM work_orders WHERE plan_id=p.id),next_due_km FROM maintenance_plans p WHERE id=$1`, plan).Scan(&count, &next)
		if err != nil || count != tc.count || next != tc.next {
			t.Fatalf("km %d: count=%d next=%d err=%v", tc.km, count, next, err)
		}
	}
}
