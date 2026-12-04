package worker

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDeadlineRecipientScope(t *testing.T) {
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
	t.Setenv("WBL_DEADLINE_REMINDER_DAYS", "30,14,7,3,1,0")
	id := func(sql string, args ...any) string {
		t.Helper()
		var value string
		if err := db.QueryRow(ctx, sql, args...).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	admin := id(`INSERT INTO users(email,password_hash,full_name,role) VALUES(gen_random_uuid()||'@example.invalid','not-a-login','Admin reminder scope','admin') RETURNING id`)
	owner := id(`INSERT INTO users(email,password_hash,full_name,role) VALUES(gen_random_uuid()||'@example.invalid','not-a-login','PIC simulasi pengingat','staff') RETURNING id`)
	other := id(`INSERT INTO users(email,password_hash,full_name,role) VALUES(gen_random_uuid()||'@example.invalid','not-a-login','Staf bukan PIC','staff') RETURNING id`)
	outside := id(`INSERT INTO users(email,password_hash,full_name,role) VALUES(gen_random_uuid()||'@example.invalid','not-a-login','PIC luar cakupan','staff') RETURNING id`)
	unit := id(`INSERT INTO business_units(name) VALUES('Unit reminder '||gen_random_uuid()) RETURNING id`)
	otherUnit := id(`INSERT INTO business_units(name) VALUES('Unit luar reminder '||gen_random_uuid()) RETURNING id`)
	for _, user := range []string{owner, other} {
		exec(`INSERT INTO user_access_scopes(user_id,unit_id,capabilities,reason,granted_by) VALUES($1,$2,ARRAY['asset_read'],'SIMULASI penerima pengingat',$3)`, user, unit, admin)
	}
	exec(`INSERT INTO user_access_scopes(user_id,unit_id,capabilities,reason,granted_by) VALUES($1,$2,ARRAY['asset_read'],'SIMULASI penerima pengingat',$3)`, outside, otherUnit, admin)
	asset := id(`INSERT INTO assets(inventory_no,name,category_id,unit_id,assigned_user_id) SELECT 'REM-'||gen_random_uuid(),'Kendaraan inspeksi simulasi',id,$1,$2 FROM categories WHERE kind='vehicle' LIMIT 1 RETURNING id`, unit, owner)
	exec(`INSERT INTO vehicles(asset_id,plate_no,annual_due,five_year_due) VALUES($1,'REM-'||left(gen_random_uuid()::text,10),(now() AT TIME ZONE 'Asia/Makassar')::date+7,(now() AT TIME ZONE 'Asia/Makassar')::date+8)`, asset)
	document := func(title, pic, sensitivity string, days int) string {
		t.Helper()
		doc := id(`INSERT INTO documents(title,category,pic_id,sensitivity,expires_on) VALUES($1,'dokumen_lainnya',$2,$3,(now() AT TIME ZONE 'Asia/Makassar')::date+$4::int) RETURNING id`, title, pic, sensitivity, days)
		exec(`INSERT INTO asset_documents(asset_id,document_id) VALUES($1,$2)`, asset, doc)
		return doc
	}
	doc := document("Dokumen operasional simulasi", owner, "internal", 14)
	late := document("Dokumen terlambat simulasi", owner, "internal", -1)
	archived := document("Dokumen arsip simulasi", owner, "internal", 7)
	exec(`UPDATE documents SET archived_at=now() WHERE id=$1`, archived)
	legalDoc := document("Legalitas simulasi", owner, "sensitive", 14)
	legal := id(`INSERT INTO property_legal_records(asset_id,document_id,type_id,stage_id,responsible,processing_on,deadline,expires_on) SELECT $1,$2,t.id,s.id,$3,(now() AT TIME ZONE 'Asia/Makassar')::date,(now() AT TIME ZONE 'Asia/Makassar')::date+7,(now() AT TIME ZONE 'Asia/Makassar')::date+14 FROM property_legal_types t CROSS JOIN property_legal_stages s LIMIT 1 RETURNING id`, asset, legalDoc, owner)
	outsideDoc := document("Legalitas PIC luar cakupan", outside, "sensitive", 14)
	outsideLegal := id(`INSERT INTO property_legal_records(asset_id,document_id,type_id,stage_id,responsible,processing_on,deadline) SELECT $1,$2,t.id,s.id,$3,current_date,(now() AT TIME ZONE 'Asia/Makassar')::date+7 FROM property_legal_types t CROSS JOIN property_legal_stages s LIMIT 1 RETURNING id`, asset, outsideDoc, outside)
	run := func() {
		t.Helper()
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if err = remindDeadlines(ctx, tx); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	run()
	run()
	count := func(record, user string, want int) {
		t.Helper()
		var n int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM notifications n JOIN email_deliveries e ON e.notification_id=n.id WHERE n.entity_id=$1 AND n.recipient_id=$2`, record, user).Scan(&n); err != nil || n != want {
			t.Fatalf("record %s user %s count=%d want=%d err=%v", record, user, n, want, err)
		}
	}
	for _, record := range []string{doc, late, asset} {
		count(record, owner, 1)
		count(record, other, 0)
		count(record, outside, 0)
		count(record, admin, 1)
	}
	count(legal, owner, 2)
	count(legal, admin, 2)
	count(legal, other, 0)
	count(archived, owner, 0)
	count(archived, admin, 0)
	count(outsideLegal, outside, 0)
	count(outsideLegal, admin, 1)
	var body string
	if err = db.QueryRow(ctx, `SELECT body FROM notifications WHERE entity_id=$1 AND recipient_id=$2 ORDER BY created_at LIMIT 1`, legal, owner).Scan(&body); err != nil || !strings.Contains(body, "Kendaraan inspeksi simulasi (REM-") || !strings.Contains(body, "PIC PIC simulasi pengingat") {
		t.Fatal("reminder missing actual asset/PIC", body, err)
	}
	var notification string
	if err = db.QueryRow(ctx, `SELECT id FROM notifications WHERE entity_id=$1 AND recipient_id=$2`, doc, owner).Scan(&notification); err != nil {
		t.Fatal(err)
	}
	allowed := func(want bool) {
		t.Helper()
		var got bool
		if err := db.QueryRow(ctx, `SELECT wbl_notification_allowed($1,$2)`, owner, notification).Scan(&got); err != nil || got != want {
			t.Fatalf("live notification authorization=%v want=%v: %v", got, want, err)
		}
	}
	allowed(true)
	exec(`UPDATE user_access_scopes SET revoked_by=$2,revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, owner, admin)
	allowed(false)
	newDoc := document("Dokumen setelah pencabutan", owner, "internal", 7)
	run()
	count(newDoc, owner, 0)
	count(newDoc, admin, 1)
	var email string
	if err = db.QueryRow(ctx, `SELECT email FROM users WHERE id=$1`, owner).Scan(&email); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMTP_HOST", "127.0.0.1")
	t.Setenv("SMTP_PORT", "1")
	t.Setenv("DEMO_EMAIL_ALLOWLIST", email)
	// Isolate this delivery so the finite worker batch cannot hide an untested record.
	exec(`UPDATE email_deliveries SET next_attempt_at=now()-interval '1 day' WHERE notification_id=$1`, notification)
	if err = SendPending(ctx, db); err != nil {
		t.Fatal(err)
	}
	var outcome string
	if err = db.QueryRow(ctx, `SELECT status FROM email_deliveries WHERE notification_id=$1`, notification).Scan(&outcome); err != nil || outcome != "skipped" {
		t.Fatal("revoked recipient reached SMTP", outcome, err)
	}
}
