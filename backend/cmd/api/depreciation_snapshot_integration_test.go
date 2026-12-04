package apiapp

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoredDepreciationMovement(t *testing.T) {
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
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	run := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ acquired, start string }{
		{"2024-02-14", "2024-02-01"}, {"2024-02-15", "2024-02-01"},
		{"2024-02-16", "2024-03-01"}, {"2024-02-29", "2024-03-01"},
		{"2024-12-15", "2024-12-01"}, {"2024-12-16", "2025-01-01"},
	} {
		var start string
		if err := tx.QueryRow(ctx, `SELECT wbl_depreciation_start($1::date)::text`, tc.acquired).Scan(&start); err != nil || start != tc.start {
			t.Fatalf("acquired %s: start=%s, want %s: %v", tc.acquired, start, tc.start, err)
		}
	}
	var asset string
	if err := tx.QueryRow(ctx, `INSERT INTO assets(inventory_no,name,category_id,unit_id,acquired_on,purchase_cost,wbl_life_months,wbl_residual)
	SELECT 'PERIOD-'||gen_random_uuid(),'Aset periode simulasi',c.id,u.id,'2097-12-16',1200,12,0
	FROM categories c CROSS JOIN business_units u LIMIT 1 RETURNING id`).Scan(&asset); err != nil {
		t.Fatal(err)
	}
	run(`INSERT INTO wbl_calculation_periods(period_start,asset_count) VALUES('2098-01-01',1)`)
	run(`INSERT INTO wbl_asset_period_values(asset_id,period_start,basis,expense,accumulated,closing_value,revaluation_delta)
	SELECT asset_id,'2098-01-01',basis,expense,accumulated,closing_value,revaluation_delta
	FROM wbl_asset_movement('2098-01-01') WHERE asset_id=$1`, asset)
	run(`INSERT INTO depreciation_periods(book,period_start,locked_at) VALUES('commercial','2098-01-01',now())`)
	// Simulate a later register change, independently of the already recorded period.
	run(`UPDATE assets SET purchase_cost=2400 WHERE id=$1`, asset)
	assertAmounts := func(month, wantExpense, wantClosing string) {
		t.Helper()
		var expense, closing string
		if err := tx.QueryRow(ctx, `SELECT expense::text,closing_value::text FROM wbl_asset_movement($1::date) WHERE asset_id=$2`, month, asset).Scan(&expense, &closing); err != nil || expense != wantExpense || closing != wantClosing {
			t.Fatalf("%s: expense=%s closing=%s; want %s/%s: %v", month, expense, closing, wantExpense, wantClosing, err)
		}
	}
	assertAmounts("2098-01-01", "100.00", "1100.00")
	assertAmounts("2098-02-01", "200.00", "2000.00")
	run(`UPDATE assets SET archived_at='2098-01-15 12:00:00+08' WHERE id=$1`, asset)
	assertAmounts("2098-01-01", "100.00", "1100.00")
}
