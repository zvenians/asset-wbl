package apiapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"
)

func TestDisposalRegister(t *testing.T) {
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
	id := func(query string, args ...any) string {
		t.Helper()
		var value string
		if err := db.QueryRow(ctx, query, args...).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	unit := id(`INSERT INTO business_units(name) VALUES('Register '||gen_random_uuid()::text) RETURNING id`)
	otherUnit := id(`INSERT INTO business_units(name) VALUES('Outside '||gen_random_uuid()::text) RETURNING id`)
	department := id(`INSERT INTO departments(unit_id,name) VALUES($1,'Register department') RETURNING id`, unit)
	otherDepartment := id(`INSERT INTO departments(unit_id,name) VALUES($1,'Outside department') RETURNING id`, unit)
	category := id(`INSERT INTO categories(name,kind) VALUES('Register '||gen_random_uuid()::text,'equipment') RETURNING id`)
	users, tokens := map[string]string{}, map[string]string{}
	for _, actor := range []string{"admin", "owner", "account", "reader", "wrongunit", "wrongdepartment", "noaccess", "reporter"} {
		role := "staff"
		if actor == "admin" || actor == "reporter" {
			role = actor
		}
		users[actor] = id(`INSERT INTO users(email,password_hash,full_name,role,active) VALUES(gen_random_uuid()::text||'@example.invalid','test-only',$1,$2,true) RETURNING id`, actor, role)
		tokens[actor] = "register-" + users[actor]
		sum := sha256.Sum256([]byte(tokens[actor]))
		exec(`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '1 hour')`, hex.EncodeToString(sum[:]), users[actor])
		if actor != "admin" && actor != "reporter" && actor != "noaccess" {
			exec(`INSERT INTO user_access_scopes(user_id,unit_id,department_id,capabilities,reason,granted_by) VALUES($1,$2,$3,ARRAY['asset_read'],'Disposal register test',$4)`, users[actor], unit, department, users["admin"])
		}
	}
	for _, grant := range []struct{ actor, unit, department string }{
		{"account", unit, department}, {"wrongunit", otherUnit, department}, {"wrongdepartment", unit, otherDepartment}, {"noaccess", unit, department},
	} {
		exec(`INSERT INTO disposal_responsibilities(user_id,unit_id,department_id,capability) VALUES($1,$2,$3,'account')`, users[grant.actor], grant.unit, grant.department)
	}
	prefix := "DR-" + unit
	newRequest := func(name, status, owner, businessUnit, dept, date string) (string, string) {
		t.Helper()
		asset := id(`INSERT INTO assets(inventory_no,name,category_id,unit_id,department_id,purchase_cost) VALUES($1||'-'||gen_random_uuid()::text,$2,$3,$4,$5,1200000) RETURNING id`, prefix, name, category, businessUnit, dept)
		request := id(`INSERT INTO disposal_requests(asset_id,reason,explanation,requested_by,status,estimated_proceeds,actual_proceeds,created_at,effective_on,disposal_method,realization_note)
 VALUES($1,'lainnya','Disposal register fixture',$2,$3,250000,200000,$4::timestamptz,
 CASE WHEN $3='completed' THEN '2026-11-01'::date END,CASE WHEN $3='completed' THEN 'dijual' END,CASE WHEN $3='completed' THEN 'Register completed fixture' END) RETURNING id`, asset, users[owner], status, date)
		return request, asset
	}
	for i := 0; i < 12; i++ {
		newRequest(fmt.Sprintf("Register %02d", i), "submitted", "owner", unit, department, "2026-11-15T10:00:00+08:00")
	}
	completed, asset := newRequest("Z completed", "completed", "owner", unit, department, "2026-11-16T10:00:00+08:00")
	draft, _ := newRequest("Private draft", "draft", "owner", unit, department, "2026-11-17T10:00:00+08:00")
	foreign, _ := newRequest("Outside unit", "submitted", "noaccess", otherUnit, department, "2026-11-15T10:00:00+08:00")
	foreignDepartment, _ := newRequest("Outside department", "submitted", "noaccess", unit, otherDepartment, "2026-11-15T10:00:00+08:00")
	exec(`INSERT INTO disposal_financial_snapshots(request_id,asset_id,effective_on,policy_version,acquisition,basis,accumulated,book_value,residual,proceeds,costs) VALUES($1,$2,'2026-11-01','register-test',900000,900000,300000,600000,10000,200000,5000)`, completed, asset)
	handler := NewHandler(db)
	call := func(actor, path string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/v1/"+path, nil)
		req.Header.Set("Authorization", "Bearer "+tokens[actor])
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", actor, path, res.Code, want, res.Body.String())
		}
		return res
	}
	read := func(actor, path string) map[string]any {
		t.Helper()
		var data map[string]any
		if err := json.Unmarshal(call(actor, path, 200).Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	base := "registers/disposal?q=" + url.QueryEscape(prefix)
	for _, actor := range []string{"admin", "owner", "account", "reader", "wrongunit", "wrongdepartment", "noaccess"} {
		t.Run(actor, func(t *testing.T) {
			data := read(actor, base+"&id="+completed)
			items := data["items"].([]any)
			if actor == "noaccess" {
				if data["total"] != float64(0) || len(items) != 0 || len(data["facets"].(map[string]any)["unit"].([]any)) != 0 {
					t.Fatal("account capability bypassed asset scope", data)
				}
				return
			}
			if len(items) != 1 {
				t.Fatal(data)
			}
			row := items[0].(map[string]any)
			canRead := actor == "admin" || actor == "account"
			for field, value := range map[string]string{"estimated_proceeds": "250000.00", "actual_proceeds": "200000.00", "book_value": "600000.00", "proceeds": "200000.00", "disposal_cost": "5000.00"} {
				allowed := canRead || actor == "owner" && (field == "estimated_proceeds" || field == "actual_proceeds")
				if (allowed && row[field] != value) || (!allowed && row[field] != nil) {
					t.Fatalf("%s exposed incorrect %s: %v", actor, field, row[field])
				}
			}
			for _, field := range []string{"request_no", "id", "inventory_no", "asset", "unit", "status", "reason", "created_at"} {
				if row[field] == nil || row[field] == "" {
					t.Fatalf("missing %s", field)
				}
			}
			if _, ok := row["available_actions"]; ok {
				t.Fatal("register duplicated workflow policy")
			}
			want := 13
			if actor == "owner" {
				want = 14
			}
			if actor == "admin" {
				want = 15
			}
			if all := read(actor, base); all["total"] != float64(want) {
				t.Fatal("incorrect scoped total", all)
			}
			drafts := read(actor, base+"&id="+draft)
			if (actor == "owner") != (drafts["total"] == float64(1)) {
				t.Fatal("draft ownership privacy", drafts)
			}
			book, err := excelize.OpenReader(bytes.NewReader(call(actor, base+"&id="+completed+"&id="+draft+"&format=xlsx", 200).Body.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			defer book.Close()
			rows, err := book.GetRows(book.GetSheetName(0))
			if err != nil {
				t.Fatal(err)
			}
			if (actor == "owner" && len(rows) != 3) || (actor != "owner" && len(rows) != 2) {
				t.Fatal("export leaked a private draft", rows)
			}
			for index, header := range rows[0] {
				if header != "Nilai buku" {
					continue
				}
				for _, line := range rows[1:] {
					if line[0] != row["request_no"] {
						continue
					}
					value := ""
					if index < len(line) {
						value = line[index]
					}
					if (canRead && value != "600000") || (!canRead && value != "") {
						t.Fatal("financial export privacy", rows)
					}
				}
			}
		})
	}
	t.Run("filters paging sorting and export", func(t *testing.T) {
		first := read("reader", base+"&page_size=10&sort=title")
		second := read("reader", base+"&page_size=10&page=2&sort=title")
		rows1, rows2 := first["items"].([]any), second["items"].([]any)
		if len(rows1) != 10 || len(rows2) != 3 || rows1[0].(map[string]any)["asset"] != "Register 00" || rows2[2].(map[string]any)["id"] != completed {
			t.Fatal("server paging/sorting", first, second)
		}
		if desc := read("reader", base+"&sort=-title")["items"].([]any)[0].(map[string]any); desc["id"] != completed {
			t.Fatal("descending sort", desc)
		}
		facets := first["facets"].(map[string]any)
		if len(facets["unit"].([]any)) != 1 || len(facets["department"].([]any)) != 1 {
			t.Fatal("facets leaked outside scope", facets)
		}
		filters := url.Values{"unit": {facets["unit"].([]any)[0].(string)}, "department": {"Register department"}, "category": {facets["category"].([]any)[0].(string)}, "status": {"Selesai"}, "from": {"2026-11-16"}, "to": {"2026-11-16"}}
		filtered := read("reader", base+"&"+filters.Encode())
		if filtered["total"] != float64(1) || filtered["items"].([]any)[0].(map[string]any)["id"] != completed {
			t.Fatal("combined filters", filtered)
		}
		for _, field := range []string{"unit", "department", "category", "status"} {
			mismatch := url.Values{field: {"not a real filter value"}}
			if data := read("reader", base+"&"+mismatch.Encode()); data["total"] != float64(0) {
				t.Fatal("filter ignored", field, data)
			}
		}
		book, err := excelize.OpenReader(bytes.NewReader(call("reader", base+"&page_size=10&page=2&format=xlsx", 200).Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		defer book.Close()
		exported, err := book.GetRows(book.GetSheetName(0))
		if err != nil || len(exported) != 14 {
			t.Fatal("export must include all filtered pages", len(exported), err)
		}
		pdf := call("reader", base+"&"+filters.Encode()+"&format=pdf", 200)
		if !strings.HasPrefix(pdf.Body.String(), "%PDF-") || pdf.Header().Get("Content-Type") != "application/pdf" {
			t.Fatal("PDF export", pdf.Header())
		}
		if data := read("reader", base+"&id="+foreign+"&id="+foreignDepartment); data["total"] != float64(0) {
			t.Fatal("selected IDs bypassed scope", data)
		}
		legacy := read("reader", "disposals?q="+url.QueryEscape(prefix))
		if legacy["total"] != float64(13) {
			t.Fatal("legacy list compatibility", legacy)
		}
		requestNo := filtered["items"].([]any)[0].(map[string]any)["request_no"].(string)
		live := read("reader", "disposals?q="+url.QueryEscape(requestNo))["items"].([]any)
		if len(live) != 1 || live[0].(map[string]any)["id"] != completed || live[0].(map[string]any)["available_actions"] == nil {
			t.Fatal("live request contract", live)
		}
		alias := read("reader", strings.Replace(base, "registers/disposal?", "registers/disposal-register?", 1))
		if alias["total"] != float64(13) {
			t.Fatal("report source alias", alias)
		}
	})
	t.Run("revocation and validation", func(t *testing.T) {
		exec(`DELETE FROM disposal_responsibilities WHERE user_id=$1`, users["account"])
		row := read("account", base+"&id="+completed)["items"].([]any)[0].(map[string]any)
		if row["book_value"] != nil || row["actual_proceeds"] != nil {
			t.Fatal("revoked accounting grant leaked", row)
		}
		exec(`UPDATE user_access_scopes SET revoked_at=now(),revoked_by=$2 WHERE user_id=$1`, users["owner"], users["admin"])
		if data := read("owner", base+"&id="+draft); data["total"] != float64(0) {
			t.Fatal("ownership bypassed revoked asset access", data)
		}
		for _, query := range []string{"&sort=request_no", "&from=invalid", "&from=2026-11-17&to=2026-11-16", "&id=bad-id", "&page=100001"} {
			call("reader", base+query, 422)
		}
		call("reporter", base, 403)
	})
}
