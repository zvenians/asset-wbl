package worker

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDeadlineReminders(t *testing.T) {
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
	var document, vehicle string
	if err = db.QueryRow(ctx, `INSERT INTO documents(title,category,sensitivity,expires_on) VALUES('Legal uji','legalitas','sensitive',(now() AT TIME ZONE 'Asia/Makassar')::date+30) RETURNING id`).Scan(&document); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `WITH asset AS (INSERT INTO assets(inventory_no,name,category_id,unit_id)
 SELECT gen_random_uuid()::text,'Mobil uji',c.id,u.id FROM categories c CROSS JOIN business_units u WHERE c.kind='vehicle' LIMIT 1 RETURNING id)
 INSERT INTO vehicles(asset_id,plate_no,annual_due,five_year_due)
 SELECT id,left(gen_random_uuid()::text,16),(now() AT TIME ZONE 'Asia/Makassar')::date,(now() AT TIME ZONE 'Asia/Makassar')::date+31 FROM asset RETURNING asset_id`).Scan(&vehicle); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Run(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	var maintenanceAsset, plan, order, technician, unrelated string
	if err = db.QueryRow(ctx, `SELECT id FROM users WHERE email='staff@demo.wbl.test'`).Scan(&technician); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO users(email,password_hash,full_name,role) VALUES(gen_random_uuid()::text||'@demo.invalid','not-a-login-hash','Petugas di luar penugasan','staff') RETURNING id`).Scan(&unrelated); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO assets(inventory_no,name,category_id,unit_id) SELECT gen_random_uuid()::text,'Pompa pengujian pengingat',category_id,unit_id FROM assets LIMIT 1 RETURNING id`).Scan(&maintenanceAsset); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO maintenance_plans(asset_id,title,next_due,active) VALUES($1,'Periksa tekanan pompa',(now() AT TIME ZONE 'Asia/Makassar')::date+7,false) RETURNING id`, maintenanceAsset).Scan(&plan); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO work_orders(asset_id,plan_id,status,approval_status,requested_by,assignee_id,title,due_on) VALUES($1,$2,'terjadwal','approved',$3,$3,'Periksa tekanan pompa',(now() AT TIME ZONE 'Asia/Makassar')::date+7) RETURNING id`, maintenanceAsset, plan, technician).Scan(&order); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = Run(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	var assignedCount, otherCount int
	var reminderBody string
	if err = db.QueryRow(ctx, `SELECT count(*) FILTER(WHERE recipient_id=$2),count(*) FILTER(WHERE recipient_id<>$2),coalesce(max(body),'') FROM notifications WHERE entity_type='work_order' AND entity_id=$1`, order, technician).Scan(&assignedCount, &otherCount, &reminderBody); err != nil || assignedCount != 1 || otherCount != 0 {
		t.Fatalf("maintenance recipients assigned=%d others=%d %v", assignedCount, otherCount, err)
	}
	if !strings.Contains(reminderBody, "Pompa pengujian pengingat") || !strings.Contains(reminderBody, "Periksa tekanan pompa") {
		t.Fatal("reminder omits actual asset/job", reminderBody)
	}
	var incompleteRuns int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM worker_executions WHERE status<>'completed' OR finished_at IS NULL`).Scan(&incompleteRuns); err != nil || incompleteRuns != 0 {
		t.Fatal("worker execution evidence incomplete", incompleteRuns, err)
	}
	var recipients, admin, staff, dup, future int
	err = db.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE n.entity_id=$1 AND u.role='admin'),
 count(*) FILTER(WHERE n.entity_id=$1 AND u.role<>'admin'),count(*)-count(DISTINCT(n.recipient_id,n.event_key)),
 count(*) FILTER(WHERE n.event_key LIKE 'deadline:five_year:%')
 FROM notifications n JOIN users u ON u.id=n.recipient_id JOIN email_deliveries d ON d.notification_id=n.id
 WHERE n.entity_id IN($1,$2)`, document, vehicle).Scan(&recipients, &admin, &staff, &dup, &future)
	if err != nil || admin == 0 || recipients <= admin || staff != 0 || dup != 0 || future != 0 {
		t.Fatalf("recipients=%d admin=%d staff=%d duplicates=%d future=%d err=%v", recipients, admin, staff, dup, future, err)
	}
	t.Setenv("WBL_APP_ENV", "local")
	t.Setenv("WBL_DEPRECIATION_PROCESSING", "simulation")
	if err = ProcessDepreciation(ctx, db); err != nil {
		t.Fatal(err)
	}
	var period string
	var firstCount int
	if err = db.QueryRow(ctx, `SELECT period_start::text,asset_count FROM wbl_calculation_periods ORDER BY period_start LIMIT 1`).Scan(&period, &firstCount); err != nil {
		t.Fatal(err)
	}
	if err = ProcessDepreciation(ctx, db); err != nil {
		t.Fatal(err)
	}
	var secondCount, mismatches, currentMonth int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM wbl_asset_period_values WHERE period_start=$1::date`, period).Scan(&secondCount); err != nil {
		t.Fatal(err)
	}
	if firstCount != secondCount {
		t.Fatal("rerun changed existing monthly entries")
	}
	if err = db.QueryRow(ctx, `SELECT count(*) FROM wbl_asset_period_values v JOIN LATERAL wbl_asset_movement(v.period_start) m ON m.asset_id=v.asset_id WHERE v.expense<>m.expense OR v.closing_value<>m.closing_value`).Scan(&mismatches); err != nil || mismatches != 0 {
		t.Fatalf("monthly results differ from authoritative calculation: %d %v", mismatches, err)
	}
	if err = db.QueryRow(ctx, `SELECT count(*) FROM wbl_calculation_periods WHERE period_start>=date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')`).Scan(&currentMonth); err != nil || currentMonth != 0 {
		t.Fatal("current month must remain a calculation, not a processed closed month", err)
	}
	t.Setenv("SMTP_HOST", "127.0.0.1")
	t.Setenv("SMTP_PORT", "1")
	t.Setenv("DEMO_EMAIL_ALLOWLIST", "nobody@demo.invalid")
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- SendPending(ctx, db) }()
	}
	for range 2 {
		if err = <-results; err != nil {
			t.Fatal(err)
		}
	}
	var repeated, leaked int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM email_delivery_attempts WHERE outcome='skipped' AND attempt<>1`).Scan(&repeated); err != nil || repeated != 0 {
		t.Fatal("concurrent workers processed an excluded recipient twice", err)
	}
	if err = db.QueryRow(ctx, `SELECT count(*) FROM email_deliveries WHERE status='sending'`).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatal("worker left an active lease after processing", err)
	}
}
