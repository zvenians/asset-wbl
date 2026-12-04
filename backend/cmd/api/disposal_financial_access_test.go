package apiapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDisposalFinancialAccess(t *testing.T) {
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
	insertID := func(query string, args ...any) string {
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
	unit := insertID(`INSERT INTO business_units(name) VALUES('Disposal finance '||gen_random_uuid()::text) RETURNING id`)
	otherUnit := insertID(`INSERT INTO business_units(name) VALUES('Other finance '||gen_random_uuid()::text) RETURNING id`)
	department := insertID(`INSERT INTO departments(unit_id,name) VALUES($1,'Accounting scope') RETURNING id`, unit)
	otherDepartment := insertID(`INSERT INTO departments(unit_id,name) VALUES($1,'Other scope') RETURNING id`, unit)
	category := insertID(`INSERT INTO categories(name,kind) VALUES('Disposal finance '||gen_random_uuid()::text,'equipment') RETURNING id`)
	users, tokens := map[string]string{}, map[string]string{}
	for _, actor := range []string{"admin", "owner", "account", "unrelated", "wrongunit", "wrongdepartment", "noaccess"} {
		role := "staff"
		if actor == "admin" {
			role = "admin"
		}
		users[actor] = insertID(`INSERT INTO users(email,password_hash,full_name,role,active)
 VALUES(gen_random_uuid()::text||'@example.invalid','test-only',$1,$2,true) RETURNING id`, actor, role)
		token := "disposal-financial-" + users[actor]
		sum := sha256.Sum256([]byte(token))
		exec(`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '1 hour')`, hex.EncodeToString(sum[:]), users[actor])
		tokens[actor] = token
	}
	for _, actor := range []string{"owner", "account", "unrelated", "wrongunit", "wrongdepartment"} {
		exec(`INSERT INTO user_access_scopes(user_id,unit_id,capabilities,reason,granted_by)
 VALUES($1,$2,ARRAY['asset_read'],'Disposal finance test',$3)`, users[actor], unit, users["admin"])
	}
	for _, grant := range []struct{ actor, unit, department, capability string }{
		{"account", unit, department, "account"},
		{"wrongunit", otherUnit, "", "account"},
		{"wrongdepartment", unit, otherDepartment, "account"},
		{"noaccess", unit, department, "account"},
		{"unrelated", unit, department, "verify"},
	} {
		exec(`INSERT INTO disposal_responsibilities(user_id,unit_id,department_id,capability)
 VALUES($1,$2,nullif($3,'')::uuid,$4)`, users[grant.actor], grant.unit, grant.department, grant.capability)
	}
	newRequest := func(status string) (string, string, string) {
		t.Helper()
		var asset, inventory string
		if err := db.QueryRow(ctx, `INSERT INTO assets(inventory_no,name,category_id,unit_id,department_id,
 acquired_on,purchase_cost,wbl_life_months,wbl_residual)
 VALUES('FIN-'||gen_random_uuid()::text,'Disposal finance fixture',$1,$2,$3,
 (now() AT TIME ZONE 'Asia/Makassar')::date-interval '3 months',1200000,120,12000)
 RETURNING id,inventory_no`, category, unit, department).Scan(&asset, &inventory); err != nil {
			t.Fatal(err)
		}
		request := insertID(`INSERT INTO disposal_requests(asset_id,reason,explanation,requested_by,status,estimated_proceeds,actual_proceeds,
 effective_on,disposal_method,realization_note)
 VALUES($1,'lainnya','Disposal finance access test',$2,$3,250000,200000,
 CASE WHEN $3='completed' THEN '2026-06-01'::date END,
 CASE WHEN $3='completed' THEN 'dijual' END,
 CASE WHEN $3='completed' THEN 'Completed finance fixture' END) RETURNING id`, asset, users["owner"], status)
		return request, asset, inventory
	}
	review, asset, reviewInventory := newRequest("accounting")
	completed, completedAsset, completedInventory := newRequest("completed")
	draft, _, draftInventory := newRequest("draft")
	exec(`INSERT INTO disposal_financial_snapshots(request_id,asset_id,effective_on,policy_version,
 acquisition,basis,accumulated,book_value,residual,proceeds,costs)
 VALUES($1,$2,'2026-06-01','historical-test',900000,900000,300000,600000,10000,200000,5000)`, completed, completedAsset)

	handler := NewHandler(db)
	call := func(actor, method, path string, body any, want int) map[string]any {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/api/v1/"+path, bytes.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+tokens[actor])
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s %s: got %d want %d: %s", actor, method, path, res.Code, want, res.Body.String())
		}
		var data map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, actor := range []string{"admin", "owner", "account", "unrelated", "wrongunit", "wrongdepartment"} {
		t.Run(actor, func(t *testing.T) {
			canRead := actor == "admin" || actor == "account"
			canReadProceeds := canRead || actor == "owner"
			for _, inventory := range []string{reviewInventory, completedInventory} {
				list := call(actor, "GET", "disposals?q="+inventory, nil, 200)
				items := list["items"].([]any)
				if len(items) != 1 {
					t.Fatalf("expected fixture in list: %v", list)
				}
				item := items[0].(map[string]any)
				for field, value := range map[string]string{"estimated_proceeds": "250000.00", "actual_proceeds": "200000.00"} {
					if canReadProceeds && item[field] != value || !canReadProceeds && item[field] != nil {
						t.Fatalf("list %s visibility: %v", field, item)
					}
				}
			}
			for _, request := range []string{review, completed} {
				detail := call(actor, "GET", "disposals/"+request, nil, 200)
				for field, value := range map[string]string{"estimated_proceeds": "250000.00", "actual_proceeds": "200000.00"} {
					if canReadProceeds && detail[field] != value || !canReadProceeds && detail[field] != nil {
						t.Fatalf("detail %s visibility: %v", field, detail)
					}
				}
				if !canRead {
					for _, field := range []string{"financial_snapshot", "financial_projection"} {
						if _, present := detail[field]; present {
							t.Fatalf("unauthorized financial field %s: %v", field, detail)
						}
					}
					continue
				}
				if request == completed {
					snapshot, ok := detail["financial_snapshot"].(map[string]any)
					if !ok || snapshot["book_value"] != "600000.00" || snapshot["acquisition"] != "900000.00" || snapshot["policy_version"] != "historical-test" || snapshot["costs"] != "5000.00" {
						t.Fatalf("historical snapshot changed: %v", detail)
					}
					if _, present := detail["financial_projection"]; present {
						t.Fatalf("completed snapshot mixed with projection: %v", detail)
					}
				} else {
					projection, ok := detail["financial_projection"].(map[string]any)
					if !ok || projection["kind"] != "projection" || projection["acquisition"] != "1200000.00" || projection["effective_on"] == nil || detail["financial_snapshot"] != nil {
						t.Fatalf("review projection missing or confused with snapshot: %v", detail)
					}
					var book string
					if err := db.QueryRow(ctx, `SELECT (closing_value+expense)::text FROM wbl_asset_movement(date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')::date) WHERE asset_id=$1`, asset).Scan(&book); err != nil || projection["book_value"] != book {
						t.Fatalf("projection does not match realization value: %v %v", projection, err)
					}
				}
			}
			if actor != "owner" {
				call(actor, "GET", "disposals/"+draft, nil, 404)
				list := call(actor, "GET", "disposals?q="+draftInventory, nil, 200)
				if len(list["items"].([]any)) != 0 {
					t.Fatalf("private draft leaked: %v", list)
				}
			} else {
				call(actor, "GET", "disposals/"+draft, nil, 200)
			}
			if actor != "admin" {
				call(actor, "POST", "assets/"+asset+"/financial-corrections", map[string]any{"purchase_cost": "1.00"}, 403)
				profile := call(actor, "GET", "assets/"+asset, nil, 200)
				if profile["purchase_cost"] != nil {
					t.Fatalf("general asset API exposed financial values: %v", profile)
				}
			}
		})
	}
	for _, request := range []string{review, completed, draft} {
		call("noaccess", "GET", "disposals/"+request, nil, 404)
	}
	list := call("noaccess", "GET", "disposals?q="+reviewInventory, nil, 200)
	if len(list["items"].([]any)) != 0 {
		t.Fatal("account capability bypassed asset visibility", list)
	}
	for _, status := range []string{"submitted", "pending_approval", "approved", "revision", "cancelled", "rejected"} {
		exec(`UPDATE disposal_requests SET status=$2 WHERE id=$1`, review, status)
		detail := call("account", "GET", "disposals/"+review, nil, 200)
		_, projected := detail["financial_projection"]
		wantProjection := status == "submitted" || status == "pending_approval" || status == "approved"
		if projected != wantProjection {
			t.Fatalf("projection visibility for %s: %v", status, detail)
		}
	}
	exec(`UPDATE disposal_requests SET status='accounting' WHERE id=$1`, review)
	legacy, _, _ := newRequest("completed")
	legacyDetail := call("account", "GET", "disposals/"+legacy, nil, 200)
	if _, projected := legacyDetail["financial_projection"]; projected || legacyDetail["financial_snapshot"] != nil {
		t.Fatal("legacy completion reconstructed historical financials", legacyDetail)
	}
	call("account", "PUT", "assets/"+asset, map[string]any{"purchase_cost": "1.00"}, 404)
	// Revocation must take effect for the same authenticated session.
	exec(`DELETE FROM disposal_responsibilities WHERE user_id=$1`, users["account"])
	detail := call("account", "GET", "disposals/"+completed, nil, 200)
	if _, present := detail["financial_snapshot"]; present || detail["actual_proceeds"] != nil {
		t.Fatal("revoked accounting grant still exposes financials", detail)
	}
	detail = call("account", "GET", "disposals/"+review, nil, 200)
	if _, present := detail["financial_projection"]; present {
		t.Fatal("revoked accounting grant still exposes projection", detail)
	}
	list = call("account", "GET", "disposals?q="+reviewInventory, nil, 200)
	item := list["items"].([]any)[0].(map[string]any)
	if item["actual_proceeds"] != nil || item["estimated_proceeds"] != nil {
		t.Fatal("revoked accounting grant still exposes list financials", item)
	}
	var snapshots int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM disposal_financial_snapshots WHERE request_id=$1`, review).Scan(&snapshots); err != nil || snapshots != 0 {
		t.Fatal("projection persisted a snapshot", snapshots, err)
	}
	if _, err := db.Exec(ctx, `UPDATE disposal_financial_snapshots SET book_value=book_value WHERE request_id=$1`, completed); err == nil {
		t.Fatal("historical snapshot became mutable")
	}
}
