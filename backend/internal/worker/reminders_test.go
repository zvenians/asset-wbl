package worker

import (
	"context"
	"os"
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
	var recipients, admin, staff, dup, future int
	err = db.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE n.entity_id=$1 AND u.role='admin'),
 count(*) FILTER(WHERE n.entity_id=$1 AND u.role<>'admin'),count(*)-count(DISTINCT(n.recipient_id,n.event_key)),
 count(*) FILTER(WHERE n.event_key LIKE 'due:five_year:%')
 FROM notifications n JOIN users u ON u.id=n.recipient_id JOIN email_deliveries d ON d.notification_id=n.id
 WHERE n.entity_id IN($1,$2)`, document, vehicle).Scan(&recipients, &admin, &staff, &dup, &future)
	if err != nil || admin == 0 || recipients <= admin || staff != 0 || dup != 0 || future != 0 {
		t.Fatalf("recipients=%d admin=%d staff=%d duplicates=%d future=%d err=%v", recipients, admin, staff, dup, future, err)
	}
}
