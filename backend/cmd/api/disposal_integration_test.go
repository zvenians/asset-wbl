package apiapp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"
	"github.com/zvenians/asset-wbl/backend/internal/worker"
)

func TestDisposalLifecycle(t *testing.T) {
	dsn := os.Getenv("DISPOSAL_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set DISPOSAL_TEST_DATABASE_URL to run PostgreSQL integration test")
	}
	db, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var admin, staff, reporter, asset string
	for _, u := range []struct {
		role string
		id   *string
	}{
		{"admin", &admin}, {"staff", &staff}, {"reporter", &reporter},
	} {
		if err = db.QueryRow(context.Background(), "SELECT id FROM users WHERE role=$1 ORDER BY created_at LIMIT 1", u.role).Scan(u.id); err != nil {
			t.Fatal(err)
		}
	}
	newAsset := func() string {
		t.Helper()
		var id string
		if err := db.QueryRow(context.Background(), `INSERT INTO assets(inventory_no,name,category_id,unit_id,acquired_on,purchase_cost,wbl_life_months)
   SELECT 'TEST-'||gen_random_uuid()::text,'Aset pengujian disposal',category_id,unit_id,acquired_on,purchase_cost,wbl_life_months FROM assets WHERE inventory_no='SIM-PRL-0001' RETURNING id`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	asset = newAsset()
	t.Setenv("WBL_APP_ENV", "local")
	t.Setenv("WBL_DISPOSAL_POLICY", "demo-opening-v1")
	t.Setenv("FILE_STORAGE_DIR", t.TempDir())
	tokens := make(map[string]string)
	for _, entry := range []struct{ role, id string }{{"admin", admin}, {"staff", staff}, {"reporter", reporter}} {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			t.Fatal(err)
		}
		token := base64.RawURLEncoding.EncodeToString(raw)
		tokens[entry.role] = token
		sum := sha256.Sum256([]byte(token))
		_, err = db.Exec(context.Background(), `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '1 hour')
   ON CONFLICT(token_hash) DO UPDATE SET expires_at=excluded.expires_at`, hex.EncodeToString(sum[:]), entry.id)
		if err != nil {
			t.Fatal(err)
		}
	}
	var document, report string
	if err = db.QueryRow(context.Background(), `INSERT INTO documents(title,category,sensitivity) VALUES('Berita acara kerusakan uji','berita_acara_kerusakan','internal') RETURNING id`).Scan(&document); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(context.Background(), `INSERT INTO document_versions(document_id,version_no,storage_key,filename,mime_type,size_bytes,sha256,uploaded_by)
 VALUES($1,1,$2,'bukti.pdf','application/pdf',123,'test',$3)`, document, "disposal-test-"+document, staff); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(context.Background(), "INSERT INTO asset_documents(asset_id,document_id) VALUES($1,$2)", asset, document); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(context.Background(), `INSERT INTO damage_reports(reporter_id,asset_id,location_text,description,urgency,incident_type)
 VALUES($1,$2,'Area uji','Kerusakan untuk uji disposal','tinggi','damage') RETURNING id`, reporter, asset).Scan(&report); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(context.Background(), `INSERT INTO report_photos(report_id,storage_key,filename,mime_type,size_bytes,uploaded_by)
 VALUES($1,$2,'bukti.png','image/png',12,$3)`, report, "disposal-photo-test-"+report, reporter); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(db)
	call := func(token, method, path string, body any) (int, map[string]any) {
		t.Helper()
		payload, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		data := map[string]any{}
		if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, res.Body.String())
		}
		return res.Code, data
	}
	check := func(got, want int, msg string) {
		t.Helper()
		if got != want {
			t.Fatalf("%s: got %d want %d", msg, got, want)
		}
	}
	financialStatus, _ := call(tokens["staff"], "PUT", "/api/v1/assets/"+asset, map[string]any{"name": "Uji", "condition": "baik", "usage_status": "aktif", "purchase_cost": "1.00"})
	check(financialStatus, http.StatusUnprocessableEntity, "asset edit rejects direct financial modification")
	assetStatus, assetProfile := call(tokens["staff"], "GET", "/api/v1/assets/"+asset, nil)
	check(assetStatus, http.StatusOK, "operational edit loads current record version")
	subcategoryStatus, _ := call(tokens["staff"], "POST", "/api/v1/master/asset-subcategories", map[string]any{"category_id": assetProfile["category_id"], "name": "Subkategori pengujian"})
	check(subcategoryStatus, http.StatusForbidden, "staff cannot create classification master")
	subcategoryStatus, subcategory := call(tokens["admin"], "POST", "/api/v1/master/asset-subcategories", map[string]any{"category_id": assetProfile["category_id"], "name": "Subkategori pengujian " + asset})
	check(subcategoryStatus, http.StatusCreated, "admin creates subcategory under actual parent")
	operationalInput := map[string]any{"name": assetProfile["name"], "condition": assetProfile["condition"], "usage_status": assetProfile["usage_status"], "category_id": assetProfile["category_id"], "subcategory_id": subcategory["id"], "assigned_user_id": staff, "brand": "Simulasi", "model": "MODEL-01", "expected_updated_at": assetProfile["updated_at"]}
	assetStatus, updatedAsset := call(tokens["staff"], "PUT", "/api/v1/assets/"+asset, operationalInput)
	check(assetStatus, http.StatusOK, "staff updates descriptive fields with version protection")
	assetStatus, _ = call(tokens["staff"], "PUT", "/api/v1/assets/"+asset, operationalInput)
	check(assetStatus, http.StatusConflict, "stale operational update cannot overwrite a newer record")
	var incompatibleCategory string
	if err = db.QueryRow(context.Background(), `SELECT id FROM categories WHERE kind<>(SELECT kind FROM categories WHERE id=$1) LIMIT 1`, assetProfile["category_id"]).Scan(&incompatibleCategory); err != nil {
		t.Fatal(err)
	}
	operationalInput["expected_updated_at"] = updatedAsset["updated_at"]
	operationalInput["category_id"] = incompatibleCategory
	assetStatus, _ = call(tokens["staff"], "PUT", "/api/v1/assets/"+asset, operationalInput)
	check(assetStatus, http.StatusUnprocessableEntity, "category cannot orphan vehicle/property subtype data")
	var foreignUnit, foreignLocation, wrongDepartment string
	if err = db.QueryRow(context.Background(), `SELECT id FROM business_units WHERE id<>$1 LIMIT 1`, assetProfile["unit_id"]).Scan(&foreignUnit); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(context.Background(), `INSERT INTO locations(name,unit_id) VALUES('Simulasi tujuan lintas unit',$1) RETURNING id`, foreignUnit).Scan(&foreignLocation); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(context.Background(), `INSERT INTO departments(name,unit_id) VALUES('Simulasi departemen sumber',$1) RETURNING id`, assetProfile["unit_id"]).Scan(&wrongDepartment); err != nil {
		t.Fatal(err)
	}
	transferRoute := "/api/v1/assets/" + asset + "/transfer"
	transferStatus, _ := call(tokens["staff"], "POST", transferRoute, map[string]any{"location_id": foreignLocation, "reason": "Simulasi mutasi lintas unit"})
	check(transferStatus, http.StatusUnprocessableEntity, "cross-unit move requires explicit unit confirmation")
	transferStatus, _ = call(tokens["staff"], "POST", transferRoute, map[string]any{"location_id": foreignLocation, "unit_id": foreignUnit, "department_id": wrongDepartment, "reason": "Simulasi mutasi lintas unit"})
	check(transferStatus, http.StatusUnprocessableEntity, "move cannot attach a department from another unit")
	transferStatus, _ = call(tokens["staff"], "POST", transferRoute, map[string]any{"location_id": foreignLocation, "unit_id": foreignUnit, "department_id": "", "reason": "Simulasi mutasi lintas unit"})
	check(transferStatus, http.StatusOK, "move records business unit and location atomically")
	assetFilterQuery := "q=" + assetProfile["inventory_no"].(string) + "&category_id=" + assetProfile["category_id"].(string) + "&location_id=" + foreignLocation + "&condition=" + assetProfile["condition"].(string) + "&page_size=10"
	filteredStatus, filteredAssets := call(tokens["admin"], "GET", "/api/v1/assets?"+assetFilterQuery, nil)
	check(filteredStatus, http.StatusOK, "combined asset filters query server")
	if filteredAssets["total"] != float64(1) || filteredAssets["page_size"] != float64(10) {
		t.Fatal("asset filters/page size ignored", filteredAssets)
	}
	assetExportRequest := httptest.NewRequest("GET", "/api/v1/assets/export.xlsx?"+assetFilterQuery, nil)
	assetExportRequest.Header.Set("Authorization", "Bearer "+tokens["admin"])
	assetExportResponse := httptest.NewRecorder()
	handler.ServeHTTP(assetExportResponse, assetExportRequest)
	check(assetExportResponse.Code, http.StatusOK, "asset export shares active register filters")
	assetWorkbook, err := excelize.OpenReader(bytes.NewReader(assetExportResponse.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	assetRows, err := assetWorkbook.GetRows(assetWorkbook.GetSheetName(0))
	assetWorkbook.Close()
	if err != nil || len(assetRows) != 2 || assetRows[1][0] != assetProfile["inventory_no"] {
		t.Fatal("asset export differs from active filters", assetRows, err)
	}
	filteredStatus, filteredAssets = call(tokens["staff"], "GET", "/api/v1/assets?"+assetFilterQuery, nil)
	check(filteredStatus, http.StatusOK, "staff register preserves operational filters")
	if filteredAssets["items"].([]any)[0].(map[string]any)["book_value"] != nil {
		t.Fatal("staff register exposed book value")
	}
	var preservedMove bool
	if err = db.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM transfers WHERE asset_id=$1 AND from_unit_id=$2 AND to_unit_id=$3 AND to_location_id=$4)`, asset, assetProfile["unit_id"], foreignUnit, foreignLocation).Scan(&preservedMove); err != nil || !preservedMove {
		t.Fatal("unit movement history missing", err)
	}
	t.Setenv("WBL_FINANCIAL_CORRECTIONS", "simulation")
	correctionAsset := newAsset()
	correctionRoute := "/api/v1/assets/" + correctionAsset + "/financial-corrections"
	periodNow := time.Now().In(time.FixedZone("WITA", 8*3600)).Format("2006-01")
	var oldBook string
	if err = db.QueryRow(context.Background(), `SELECT closing_value::text FROM wbl_asset_movement('2025-01-01') WHERE asset_id=$1`, correctionAsset).Scan(&oldBook); err != nil {
		t.Fatal(err)
	}
	correctionInput := map[string]any{"purchase_cost": "2000000.00", "acquired_on": "2020-01-15", "life_months": 96, "residual": "100000.00", "effective_period": periodNow, "reason": "Koreksi simulasi berdasarkan bukti pengujian", "expected_revision": 0}
	correctionStatus, _ := call(tokens["staff"], "POST", correctionRoute, correctionInput)
	check(correctionStatus, http.StatusForbidden, "staff cannot correct financial values through API")
	if _, err = db.Exec(context.Background(), `INSERT INTO depreciation_periods(book,period_start,locked_at) VALUES('correction-test',$1::date,now())`, periodNow+"-01"); err != nil {
		t.Fatal(err)
	}
	correctionStatus, _ = call(tokens["admin"], "POST", correctionRoute, correctionInput)
	check(correctionStatus, http.StatusConflict, "financial correction protects locked periods")
	if _, err = db.Exec(context.Background(), `DELETE FROM depreciation_periods WHERE book='correction-test'`); err != nil {
		t.Fatal(err)
	}
	correctionStatus, _ = call(tokens["admin"], "POST", correctionRoute, correctionInput)
	check(correctionStatus, http.StatusOK, "admin creates versioned financial correction")
	correctionStatus, _ = call(tokens["admin"], "POST", correctionRoute, correctionInput)
	check(correctionStatus, http.StatusConflict, "stale financial revision rejected")
	var retainedBook string
	if err = db.QueryRow(context.Background(), `SELECT closing_value::text FROM wbl_asset_movement('2025-01-01') WHERE asset_id=$1`, correctionAsset).Scan(&retainedBook); err != nil || retainedBook != oldBook {
		t.Fatal("correction changed a prior period", oldBook, retainedBook, err)
	}
	correctionStatus, correctedSummary := call(tokens["admin"], "GET", "/api/v1/assets/"+correctionAsset+"/financial-summary?period="+periodNow, nil)
	check(correctionStatus, http.StatusOK, "corrected authoritative financial summary")
	if correctedSummary["purchase_cost"] != "2000000.00" {
		t.Fatal("corrected purchase cost missing", correctedSummary)
	}
	if _, err = db.Exec(context.Background(), `UPDATE asset_financial_corrections SET reason='rewritten history' WHERE asset_id=$1`, correctionAsset); err == nil {
		t.Fatal("financial correction history must be immutable")
	}
	summaryStatus, summaryData := call(tokens["admin"], "GET", "/api/v1/assets/"+asset+"/financial-summary?period=2026-12", nil)
	check(summaryStatus, http.StatusOK, "financial summary")
	var expectedBook, expectedExpense string
	if err = db.QueryRow(context.Background(), `SELECT closing_value::text,expense::text FROM wbl_asset_movement('2026-12-01') WHERE asset_id=$1`, asset).Scan(&expectedBook, &expectedExpense); err != nil {
		t.Fatal(err)
	}
	if summaryData["book_value"] != expectedBook || summaryData["monthly_expense"] != expectedExpense {
		t.Fatal("asset summary must match authoritative register", summaryData)
	}
	stateStatus, stateData := call(tokens["admin"], "GET", "/api/v1/assets/"+asset+"/financial-summary?period=2198-12", nil)
	check(stateStatus, http.StatusOK, "future projection")
	if stateData["calculation_state"] != "projection" {
		t.Fatal("future values must be labelled projections", stateData)
	}
	if _, err = db.Exec(context.Background(), `INSERT INTO wbl_calculation_periods(period_start) VALUES('2198-12-01') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	_, stateData = call(tokens["admin"], "GET", "/api/v1/assets/"+asset+"/financial-summary?period=2198-12", nil)
	if stateData["calculation_state"] != "projection" {
		t.Fatal("a global processing checkpoint does not prove this asset was processed", stateData)
	}
	if _, err = db.Exec(context.Background(), `INSERT INTO wbl_asset_period_values(asset_id,period_start,basis,expense,accumulated,closing_value,revaluation_delta) SELECT asset_id,'2198-12-01',basis,expense,accumulated,closing_value,revaluation_delta FROM wbl_asset_movement('2198-12-01') WHERE asset_id=$1`, asset); err != nil {
		t.Fatal(err)
	}
	_, stateData = call(tokens["admin"], "GET", "/api/v1/assets/"+asset+"/financial-summary?period=2198-12", nil)
	if stateData["calculation_state"] != "simulation_processed" || stateData["last_processed_period"] != "2198-12" {
		t.Fatal("asset snapshot must identify its processing period", stateData)
	}
	if _, err = db.Exec(context.Background(), `INSERT INTO depreciation_periods(book,period_start,locked_at) VALUES('commercial','2198-12-01',now()) ON CONFLICT(book,period_start) DO UPDATE SET locked_at=now()`); err != nil {
		t.Fatal(err)
	}
	_, stateData = call(tokens["admin"], "GET", "/api/v1/assets/"+asset+"/financial-summary?period=2198-12", nil)
	if stateData["calculation_state"] != "locked" || stateData["period_locked"] != true {
		t.Fatal("locked state must take precedence", stateData)
	}
	schedule := stateData["schedule"].([]any)
	if len(schedule) != 12 || schedule[len(schedule)-1].(map[string]any)["state"] != "locked" {
		t.Fatal("schedule must expose individual period states", schedule)
	}
	for _, query := range []string{`DELETE FROM wbl_asset_period_values WHERE asset_id=$1 AND period_start='2198-12-01'`, `DELETE FROM depreciation_periods WHERE book='commercial' AND period_start='2198-12-01' AND $1::uuid IS NOT NULL`, `DELETE FROM wbl_calculation_periods WHERE period_start='2198-12-01' AND $1::uuid IS NOT NULL AND NOT EXISTS(SELECT 1 FROM wbl_asset_period_values WHERE period_start='2198-12-01')`} {
		if _, err = db.Exec(context.Background(), query, asset); err != nil {
			t.Fatal(err)
		}
	}
	summaryStatus, _ = call(tokens["staff"], "GET", "/api/v1/assets/"+asset+"/financial-summary", nil)
	check(summaryStatus, http.StatusForbidden, "staff cannot read financial summary")
	summaryStatus, _ = call(tokens["admin"], "GET", "/api/v1/assets/"+asset+"/financial-summary?period=2026-13", nil)
	check(summaryStatus, http.StatusUnprocessableEntity, "invalid financial period")
	feedStatus, feedData := call(tokens["admin"], "GET", "/api/v1/admin/audit-feed?page_size=10", nil)
	check(feedStatus, http.StatusOK, "admin audit feed")
	if len(feedData["items"].([]any)) > 10 {
		t.Fatal("audit pagination must be server-side")
	}
	feedStatus, _ = call(tokens["staff"], "GET", "/api/v1/admin/audit-feed", nil)
	check(feedStatus, http.StatusForbidden, "staff cannot read audit feed")
	var coordinateLocation string
	if err = db.QueryRow(context.Background(), `INSERT INTO locations(name,unit_id) SELECT 'Simulasi titik uji',unit_id FROM assets WHERE id=$1 RETURNING id`, asset).Scan(&coordinateLocation); err != nil {
		t.Fatal(err)
	}
	coordinateRoute := "/api/v1/locations/" + coordinateLocation + "/coordinates"
	coordinateStatus, _ := call(tokens["staff"], "PATCH", coordinateRoute, map[string]any{"latitude": -1.2, "longitude": 116.8, "reason": "Lokasi simulasi uji"})
	check(coordinateStatus, http.StatusForbidden, "staff cannot change restricted coordinates")
	coordinateStatus, _ = call(tokens["admin"], "PATCH", coordinateRoute, map[string]any{"latitude": 91, "longitude": 116.8, "reason": "Lokasi simulasi uji"})
	check(coordinateStatus, http.StatusUnprocessableEntity, "latitude validation")
	coordinateStatus, _ = call(tokens["admin"], "PATCH", coordinateRoute, map[string]any{"latitude": -1.2, "reason": "Lokasi simulasi uji"})
	check(coordinateStatus, http.StatusUnprocessableEntity, "coordinate pair validation")
	coordinateStatus, _ = call(tokens["admin"], "PATCH", coordinateRoute, map[string]any{"latitude": -1.2, "longitude": 116.8, "source": "manual-test", "reason": "Lokasi simulasi uji"})
	check(coordinateStatus, http.StatusOK, "coordinate save")
	var storedLatitude, storedLongitude string
	if err = db.QueryRow(context.Background(), `SELECT latitude::text,longitude::text FROM locations WHERE id=$1`, coordinateLocation).Scan(&storedLatitude, &storedLongitude); err != nil || storedLatitude != "-1.2000000" || storedLongitude != "116.8000000" {
		t.Fatal("coordinates were swapped or lost", storedLatitude, storedLongitude, err)
	}
	var maintenancePlan, maintenanceOrder string
	if err = db.QueryRow(context.Background(), `INSERT INTO maintenance_plans(asset_id,title,next_due) VALUES($1,'Pemeriksaan integrasi',current_date) RETURNING id`, asset).Scan(&maintenancePlan); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(context.Background(), `INSERT INTO work_orders(asset_id,plan_id,status,requested_by,due_on) VALUES($1,$2,'terjadwal',$3,current_date) RETURNING id`, asset, maintenancePlan, staff).Scan(&maintenanceOrder); err != nil {
		t.Fatal(err)
	}
	workRoute := "/api/v1/maintenance/work-orders/" + maintenanceOrder
	if _, err = db.Exec(context.Background(), `INSERT INTO work_orders(asset_id,plan_id,title,status,requested_by) SELECT $1,$2,'Pagination simulasi '||$4::text||' '||n,'menunggu_persetujuan',$3 FROM generate_series(1,230)n`, asset, maintenancePlan, staff, asset); err != nil {
		t.Fatal(err)
	}
	registerStatus, registerPage := call(tokens["admin"], "GET", "/api/v1/registers/maintenance?q=Pagination%20simulasi%20"+asset+"&page_size=100&page=3", nil)
	check(registerStatus, http.StatusOK, "server register beyond legacy 200-record cap")
	if registerPage["total"] != float64(230) || len(registerPage["items"].([]any)) != 30 {
		t.Fatal("server pagination truncated or miscounted", registerPage)
	}
	exportRequest := httptest.NewRequest("GET", "/api/v1/registers/maintenance?q=Pagination%20simulasi%20"+asset+"&format=xlsx", nil)
	exportRequest.Header.Set("Authorization", "Bearer "+tokens["admin"])
	exportResponse := httptest.NewRecorder()
	handler.ServeHTTP(exportResponse, exportRequest)
	check(exportResponse.Code, http.StatusOK, "filtered export includes all pages")
	workbook, err := excelize.OpenReader(bytes.NewReader(exportResponse.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	exportRows, err := workbook.GetRows(workbook.GetSheetName(0))
	workbook.Close()
	if err != nil || len(exportRows) != 231 {
		t.Fatal("filtered export silently truncated pages", len(exportRows), err)
	}
	for _, kind := range []string{"plans", "incidents", "notifications", "users", "legal"} {
		registerStatus, _ = call(tokens["admin"], "GET", "/api/v1/registers/"+kind+"?page_size=10", nil)
		check(registerStatus, http.StatusOK, "server register "+kind)
	}
	registerStatus, _ = call(tokens["reporter"], "GET", "/api/v1/registers/maintenance", nil)
	check(registerStatus, http.StatusForbidden, "reporter cannot read maintenance register")
	for _, kind := range []string{"users", "legal"} {
		registerStatus, _ = call(tokens["staff"], "GET", "/api/v1/registers/"+kind, nil)
		check(registerStatus, http.StatusForbidden, "staff cannot bypass restricted "+kind+" register")
	}
	registerStatus, _ = call(tokens["staff"], "GET", "/api/v1/registers/maintenance?sort=drop-table", nil)
	check(registerStatus, http.StatusUnprocessableEntity, "register sorting whitelist")
	requestStatus, requestData := call(tokens["staff"], "POST", "/api/v1/maintenance/requests", map[string]any{"kind": "preventive", "asset_id": asset, "scope": maintenanceScope{WorkType: "Inspeksi pompa", EstimatedDuration: 90, MaterialRequirements: "Filter dan seal"}, "title": "Inspeksi bulanan terpisah", "description": "Pemeriksaan dan pengujian berkala", "priority": "normal", "starts_on": "2031-01-01", "due_on": "2031-01-03", "interval_days": 30, "checklist": []string{"Periksa filter", "Uji aliran"}})
	check(requestStatus, http.StatusCreated, "create recurring plan and actual work order")
	requestRoute := "/api/v1/maintenance/work-orders/" + requestData["id"].(string)
	var recurringPlan string
	if err = db.QueryRow(context.Background(), `SELECT plan_id FROM work_orders WHERE id=$1 AND initial_plan_request`, requestData["id"]).Scan(&recurringPlan); err != nil {
		t.Fatal(err)
	}
	assertPlan := func(wantActive bool, wantDue string, wantOrders int) {
		t.Helper()
		var active bool
		var due string
		var orders int
		if err := db.QueryRow(context.Background(), `SELECT p.active,p.next_due::text,(SELECT count(*) FROM work_orders w WHERE w.plan_id=p.id) FROM maintenance_plans p WHERE p.id=$1`, recurringPlan).Scan(&active, &due, &orders); err != nil || active != wantActive || (wantDue != "" && due != wantDue) || orders != wantOrders {
			t.Fatalf("plan active=%v due=%s orders=%d: %v", active, due, orders, err)
		}
	}
	if _, err = db.Exec(context.Background(), `UPDATE maintenance_plans SET next_due=(now() AT TIME ZONE 'Asia/Makassar')::date WHERE id=$1`, recurringPlan); err != nil {
		t.Fatal(err)
	}
	if err = worker.Run(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	assertPlan(false, "", 1)
	requestStatus, requestDetails := call(tokens["staff"], "GET", requestRoute+"/detail", nil)
	check(requestStatus, http.StatusOK, "read structured maintenance scope")
	if requestDetails["scope"].(map[string]any)["estimated_duration_minutes"] != float64(90) {
		t.Fatal(requestDetails)
	}
	requestStatus, _ = call(tokens["admin"], "POST", requestRoute+"/approval", map[string]any{"action": "revision", "note": "Lengkapi lingkup pemeriksaan"})
	check(requestStatus, http.StatusOK, "approver requests revision")
	assertPlan(false, "", 1)
	requestStatus, _ = call(tokens["admin"], "POST", requestRoute+"/revision", map[string]any{"action": "resubmit", "note": "Mencoba menggantikan pemohon"})
	check(requestStatus, http.StatusForbidden, "non-owner cannot resubmit")
	requestStatus, _ = call(tokens["staff"], "POST", requestRoute+"/revision", map[string]any{"action": "resubmit", "note": "Lingkup pemeriksaan dilengkapi", "scope": maintenanceScope{WorkType: "Inspeksi aliran", EstimatedDuration: 120, MaterialRequirements: "Filter baru"}, "title": "Inspeksi filter dan aliran", "description": "Periksa filter kemudian uji aliran", "due_on": "2031-01-04"})
	check(requestStatus, http.StatusOK, "requester resubmits revision")
	assertPlan(false, "", 1)
	_, requestDetails = call(tokens["staff"], "GET", requestRoute+"/detail", nil)
	if requestDetails["scope"].(map[string]any)["estimated_duration_minutes"] != float64(120) {
		t.Fatal("revised scope not retained", requestDetails)
	}
	var scopeAudit bool
	if err = db.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM audit_log WHERE entity_id=$1 AND action='resubmit' AND changes->'before'->'scope'->>'estimated_duration_minutes'='90' AND changes->'after'->'scope'->>'estimated_duration_minutes'='120')`, requestData["id"]).Scan(&scopeAudit); err != nil || !scopeAudit {
		t.Fatal("scope diff missing", scopeAudit, err)
	}
	requestStatus, _ = call(tokens["admin"], "POST", requestRoute+"/approval", map[string]any{"action": "approve", "assignee_id": staff})
	check(requestStatus, http.StatusOK, "approve revised preventive schedule")
	assertPlan(true, "2031-02-03", 1)
	requestStatus, _ = call(tokens["staff"], "POST", requestRoute+"/revision", map[string]any{"action": "cancel", "note": "Pembatalan pengujian terisolasi"})
	check(requestStatus, http.StatusOK, "requester cancels before execution")
	assertPlan(false, "2031-02-03", 1)
	requestStatus, _ = call(tokens["admin"], "POST", requestRoute+"/approval", map[string]any{"action": "approve", "assignee_id": staff})
	check(requestStatus, http.StatusConflict, "cancelled request cannot be approved")
	var correctiveReport string
	if err = db.QueryRow(context.Background(), `INSERT INTO damage_reports(reporter_id,asset_id,location_text,description,urgency,incident_type) VALUES($1,$2,'Area simulasi','SIMULASI CM review integration','tinggi','damage') RETURNING id`, reporter, asset).Scan(&correctiveReport); err != nil {
		t.Fatal(err)
	}
	cmOptionsStatus, cmOptions := call(tokens["staff"], "GET", "/api/v1/maintenance/report-options?asset_id="+asset+"&q=CM%20review%20integration", nil)
	check(cmOptionsStatus, http.StatusOK, "corrective report options query actual unassigned reports")
	if cmOptions["total"] != float64(1) {
		t.Fatal("corrective report missing from options", cmOptions)
	}
	cmInput := map[string]any{"kind": "corrective", "asset_id": asset, "report_id": correctiveReport, "title": "Corrective integrasi laporan", "description": "SIMULASI review gejala dan rencana pemeriksaan", "priority": "high", "starts_on": "2031-01-01", "due_on": "2031-01-03", "interval_days": 0, "checklist": []string{}}
	cmStatus, cmData := call(tokens["staff"], "POST", "/api/v1/maintenance/requests", cmInput)
	check(cmStatus, http.StatusCreated, "corrective request records report review transactionally")
	var reviewedStatus string
	if err = db.QueryRow(context.Background(), `SELECT status FROM damage_reports WHERE id=$1`, correctiveReport).Scan(&reviewedStatus); err != nil || reviewedStatus != "diterima" {
		t.Fatal("corrective submission left report unreviewed", reviewedStatus, err)
	}
	cmStatus, _ = call(tokens["staff"], "POST", "/api/v1/maintenance/requests", cmInput)
	check(cmStatus, http.StatusConflict, "corrective request cannot duplicate an existing work order")
	cmOptionsStatus, cmOptions = call(tokens["staff"], "GET", "/api/v1/maintenance/report-options?asset_id="+asset+"&q=CM%20review%20integration", nil)
	check(cmOptionsStatus, http.StatusOK, "corrective options refresh")
	if cmOptions["total"] != float64(0) {
		t.Fatal("assigned corrective report remains selectable", cmOptions)
	}
	cmRoute := "/api/v1/maintenance/work-orders/" + cmData["id"].(string)
	cmStatus, _ = call(tokens["admin"], "POST", cmRoute+"/approval", map[string]any{"action": "approve", "assignee_id": staff})
	check(cmStatus, http.StatusOK, "corrective independent approval")
	var reporterUpdates, wrongReporterUpdates int
	if err = db.QueryRow(context.Background(), `SELECT count(*) FILTER(WHERE n.recipient_id=$2),count(*) FILTER(WHERE n.recipient_id<>$2) FROM notifications n JOIN email_deliveries e ON e.notification_id=n.id WHERE n.entity_type='report' AND n.entity_id=$1 AND n.event_key LIKE 'maintenance-event:%'`, correctiveReport, reporter).Scan(&reporterUpdates, &wrongReporterUpdates); err != nil || reporterUpdates == 0 || wrongReporterUpdates != 0 {
		t.Fatal("corrective notifications do not follow report ownership", reporterUpdates, wrongReporterUpdates, err)
	}
	cmStatus, _ = call(tokens["staff"], "PATCH", cmRoute, map[string]any{"status": "dikerjakan"})
	check(cmStatus, http.StatusOK, "corrective execution begins after approval")
	cmStatus, _ = call(tokens["staff"], "PATCH", cmRoute, map[string]any{"status": "verifikasi", "diagnosis": "Kerusakan konektor simulasi", "action_taken": "Pemasangan ulang konektor", "test_results": "Unit berfungsi setelah pengujian"})
	check(cmStatus, http.StatusOK, "corrective submits complete repair result")
	cmStatus, _ = call(tokens["admin"], "PATCH", cmRoute, map[string]any{"status": "selesai"})
	check(cmStatus, http.StatusOK, "corrective repair independently verified")
	cmStatus, _ = call(tokens["admin"], "POST", cmRoute+"/revision", map[string]any{"action": "reopen", "note": "Pengujian ulang hasil perbaikan"})
	check(cmStatus, http.StatusOK, "corrective can be reopened by independent verifier")
	if err = db.QueryRow(context.Background(), `SELECT status FROM damage_reports WHERE id=$1`, correctiveReport).Scan(&reviewedStatus); err != nil || reviewedStatus != "dikerjakan" {
		t.Fatal("employee report did not follow reopened corrective work", reviewedStatus, err)
	}
	cmStatus, cmDetail := call(tokens["admin"], "GET", cmRoute+"/detail", nil)
	check(cmStatus, http.StatusOK, "reopened work detail loads")
	if _, ok := cmDetail["checklist"].([]any); !ok {
		t.Fatal("empty checklist became null and would break reopened form", cmDetail["checklist"])
	}
	for _, kind := range []string{"documents", "verification", "revaluation"} {
		historyStatus, historyResult := call(tokens["admin"], "GET", "/api/v1/assets/"+asset+"/history?kind="+kind, nil)
		check(historyStatus, http.StatusOK, "asset history "+kind)
		if historyResult["page_size"] != float64(25) {
			t.Fatal("asset history pagination contract")
		}
	}
	privateHistory, _ := call(tokens["staff"], "GET", "/api/v1/assets/"+asset+"/history?kind=revaluation", nil)
	check(privateHistory, http.StatusForbidden, "staff cannot access revaluation values through asset history")
	privateHistory, _ = call(tokens["reporter"], "GET", "/api/v1/assets/"+asset+"/history?kind=documents", nil)
	check(privateHistory, http.StatusForbidden, "reporter cannot list internal asset documents")
	var originalCost, originalBook string
	if err = db.QueryRow(context.Background(), `SELECT a.purchase_cost::text,coalesce(m.closing_value,0)::text FROM assets a LEFT JOIN wbl_asset_movement(date_trunc('month',now())::date) m ON m.asset_id=a.id WHERE a.id=$1`, asset).Scan(&originalCost, &originalBook); err != nil {
		t.Fatal(err)
	}
	maintenanceStatus, _ := call(tokens["staff"], "PATCH", workRoute, map[string]any{"status": "dikerjakan"})
	check(maintenanceStatus, http.StatusForbidden, "cannot start before approval")
	maintenanceStatus, _ = call(tokens["staff"], "POST", workRoute+"/approval", map[string]any{"action": "approve", "assignee_id": staff})
	check(maintenanceStatus, http.StatusForbidden, "staff lacks approval capability")
	maintenanceStatus, _ = call(tokens["admin"], "POST", workRoute+"/approval", map[string]any{"action": "approve", "assignee_id": staff})
	check(maintenanceStatus, http.StatusOK, "independent scoped approval")
	maintenanceStatus, _ = call(tokens["admin"], "PATCH", workRoute, map[string]any{"status": "dikerjakan"})
	check(maintenanceStatus, http.StatusForbidden, "approver cannot impersonate technician")
	maintenanceStatus, _ = call(tokens["staff"], "PATCH", workRoute, map[string]any{"status": "dikerjakan"})
	check(maintenanceStatus, http.StatusOK, "assigned technician starts approved work")
	maintenanceStatus, _ = call(tokens["staff"], "POST", workRoute+"/revision", map[string]any{"action": "pause", "note": "Menunggu ketersediaan suku cadang"})
	check(maintenanceStatus, http.StatusOK, "technician pauses assigned work")
	maintenanceStatus, _ = call(tokens["staff"], "POST", workRoute+"/revision", map[string]any{"action": "resume", "note": "Suku cadang telah tersedia"})
	check(maintenanceStatus, http.StatusOK, "technician resumes assigned work")
	if _, err = db.Exec(context.Background(), `UPDATE work_orders SET checklist='[{"label":"Periksa filter","checked":false}]' WHERE id=$1`, maintenanceOrder); err != nil {
		t.Fatal(err)
	}
	maintenanceStatus, _ = call(tokens["staff"], "PATCH", workRoute, map[string]any{"status": "verifikasi", "diagnosis": "Sudah diperiksa", "action_taken": "Pembersihan filter", "test_results": "Aliran lancar"})
	check(maintenanceStatus, http.StatusUnprocessableEntity, "unchecked inspection cannot be submitted")
	costInput := map[string]any{"kind": "material", "stage": "actual", "description": "Material pemeriksaan integrasi", "unit": "liter", "quantity": "1.125", "unit_price": "12000.50", "request_key": asset}
	maintenanceStatus, _ = call(tokens["admin"], "POST", workRoute+"/costs", costInput)
	check(maintenanceStatus, http.StatusForbidden, "approver cannot record technician actual costs")
	maintenanceStatus, costResult := call(tokens["staff"], "POST", workRoute+"/costs", costInput)
	check(maintenanceStatus, http.StatusCreated, "technician records exact decimal cost")
	maintenanceStatus, retriedCost := call(tokens["staff"], "POST", workRoute+"/costs", costInput)
	check(maintenanceStatus, http.StatusOK, "cost retry is idempotent")
	if costResult["id"] != retriedCost["id"] {
		t.Fatal("cost retry duplicated expense")
	}
	var exactSubtotal string
	if err = db.QueryRow(context.Background(), `SELECT subtotal::text FROM work_order_costs WHERE id=$1`, costResult["id"]).Scan(&exactSubtotal); err != nil || exactSubtotal != "13500.56" {
		t.Fatal("incorrect exact cost rounding", exactSubtotal, err)
	}
	maintenanceStatus, beforeHistory := call(tokens["admin"], "GET", "/api/v1/assets/"+asset+"/maintenance", nil)
	check(maintenanceStatus, http.StatusOK, "maintenance history before verification")
	maintenanceStatus, _ = call(tokens["staff"], "PATCH", workRoute, map[string]any{"status": "verifikasi", "diagnosis": "Pemeriksaan unit selesai", "action_taken": "Membersihkan filter dan pengujian", "test_results": "Aliran normal setelah diuji", "downtime_minutes": 30, "checklist": []map[string]any{{"label": "Periksa filter", "checked": true}}})
	check(maintenanceStatus, http.StatusOK, "technician submits verification")
	maintenanceStatus, _ = call(tokens["staff"], "PATCH", workRoute, map[string]any{"status": "selesai"})
	check(maintenanceStatus, http.StatusForbidden, "technician cannot verify own work")
	maintenanceStatus, _ = call(tokens["admin"], "PATCH", workRoute, map[string]any{"status": "selesai"})
	check(maintenanceStatus, http.StatusUnprocessableEntity, "verification rejects actual costs without private evidence")
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddPage()
	pdf.SetFont("Arial", "", 12)
	pdf.Cell(100, 10, "SIMULASI - bukti biaya pemeliharaan")
	var invoice bytes.Buffer
	if err = pdf.Output(&invoice); err != nil {
		t.Fatal(err)
	}
	uploadInvoice := func() (int, map[string]any) {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		writer.WriteField("kind", "invoice")
		writer.WriteField("caption", "SIMULASI bukti pemeriksaan biaya")
		part, createErr := writer.CreateFormFile("file", "invoice-simulasi.pdf")
		if createErr != nil {
			t.Fatal(createErr)
		}
		part.Write(invoice.Bytes())
		writer.Close()
		req := httptest.NewRequest("POST", workRoute+"/evidence", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tokens["staff"])
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		data := map[string]any{}
		if json.Unmarshal(res.Body.Bytes(), &data) != nil {
			t.Fatal("evidence upload returned invalid JSON")
		}
		return res.Code, data
	}
	invoiceStatus, invoiceEvidence := uploadInvoice()
	check(invoiceStatus, http.StatusCreated, "technician uploads private invoice")
	invoiceStatus, retriedEvidence := uploadInvoice()
	check(invoiceStatus, http.StatusOK, "invoice retry is deduplicated")
	if invoiceEvidence["id"] != retriedEvidence["id"] {
		t.Fatal("invoice retry duplicated evidence")
	}
	invoiceStatus, _ = call(tokens["reporter"], "GET", workRoute+"/evidence", nil)
	check(invoiceStatus, http.StatusForbidden, "reporter cannot list maintenance evidence")
	evidenceLink := workRoute + "/costs/" + costResult["id"].(string) + "/evidence"
	linkInput := map[string]any{"evidence_id": invoiceEvidence["id"], "reason": "Pelengkapan invoice pengujian"}
	invoiceStatus, _ = call(tokens["admin"], "PATCH", evidenceLink, linkInput)
	check(invoiceStatus, http.StatusForbidden, "verifier cannot impersonate technician evidence correction")
	invoiceStatus, _ = call(tokens["staff"], "PATCH", evidenceLink, linkInput)
	check(invoiceStatus, http.StatusOK, "technician links evidence to exact cost line")
	privateInvoice := httptest.NewRequest("GET", workRoute+"/evidence/"+invoiceEvidence["id"].(string), nil)
	privateInvoice.Header.Set("Authorization", "Bearer "+tokens["admin"])
	privateInvoiceResponse := httptest.NewRecorder()
	handler.ServeHTTP(privateInvoiceResponse, privateInvoice)
	check(privateInvoiceResponse.Code, http.StatusOK, "authorized verifier reads private invoice")
	if !bytes.Equal(privateInvoiceResponse.Body.Bytes(), invoice.Bytes()) {
		t.Fatal("persisted invoice bytes changed")
	}
	privateInvoice = httptest.NewRequest("GET", requestRoute+"/evidence/"+invoiceEvidence["id"].(string), nil)
	privateInvoice.Header.Set("Authorization", "Bearer "+tokens["staff"])
	privateInvoiceResponse = httptest.NewRecorder()
	handler.ServeHTTP(privateInvoiceResponse, privateInvoice)
	check(privateInvoiceResponse.Code, http.StatusNotFound, "evidence cannot be read through another work order")
	maintenanceStatus, _ = call(tokens["admin"], "PATCH", workRoute, map[string]any{"status": "selesai"})
	check(maintenanceStatus, http.StatusOK, "independent verifier completes work")
	invoiceStatus, _ = uploadInvoice()
	check(invoiceStatus, http.StatusForbidden, "completed evidence cannot be appended")
	maintenanceStatus, afterHistory := call(tokens["admin"], "GET", "/api/v1/assets/"+asset+"/maintenance", nil)
	check(maintenanceStatus, http.StatusOK, "verified maintenance history")
	if beforeHistory["all_time"] == afterHistory["all_time"] {
		t.Fatal("verified cost missing from history")
	}
	var finalCost, finalBook string
	if err = db.QueryRow(context.Background(), `SELECT a.purchase_cost::text,coalesce(m.closing_value,0)::text FROM assets a LEFT JOIN wbl_asset_movement(date_trunc('month',now())::date) m ON m.asset_id=a.id WHERE a.id=$1`, asset).Scan(&finalCost, &finalBook); err != nil || finalCost != originalCost || finalBook != originalBook {
		t.Fatal("maintenance altered acquisition cost or book value", err)
	}
	maintenanceStatus, _ = call(tokens["staff"], "POST", workRoute+"/costs", costInput)
	check(maintenanceStatus, http.StatusConflict, "finalized costs cannot be appended")
	galleryStatus, _ := call(tokens["reporter"], "GET", "/api/v1/assets/"+asset+"/photos", nil)
	check(galleryStatus, http.StatusForbidden, "reporter cannot access asset gallery")
	archiveStatus, archiveData := call(tokens["staff"], "GET", "/api/v1/document-archive?q=Berita%20acara%20kerusakan%20uji&page_size=10", nil)
	check(archiveStatus, http.StatusOK, "archive search")
	for _, year := range []string{"2001", "2002"} {
		var archiveDocument string
		if err = db.QueryRow(context.Background(), `INSERT INTO documents(title,category,sensitivity,department,pic_id) VALUES($1,'kontrak_simulasi','internal','Estate',$2) RETURNING id`, "Arsip lintas tahun pengujian "+year, staff).Scan(&archiveDocument); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(context.Background(), `INSERT INTO document_versions(document_id,version_no,storage_key,filename,mime_type,size_bytes,sha256,uploaded_by,created_at) VALUES($1::uuid,1,$1::text,'simulasi.pdf','application/pdf',10,'test',$2,$3::timestamptz)`, archiveDocument, staff, year+"-01-10T00:00:00Z"); err != nil {
			t.Fatal(err)
		}
	}
	archiveStatus, globalArchive := call(tokens["staff"], "GET", "/api/v1/document-archive?q=Arsip%20lintas%20tahun%20pengujian&month=2099-12&global=1&sort=title", nil)
	check(archiveStatus, http.StatusOK, "document search crosses selected folder")
	if globalArchive["total"] != float64(2) {
		t.Fatal("global search remained limited to a folder", globalArchive)
	}
	archiveStatus, yearArchive := call(tokens["staff"], "GET", "/api/v1/document-archive?q=Arsip%20lintas%20tahun%20pengujian&year=2001&from=2001-01-01&to=2001-12-31&category=kontrak_simulasi", nil)
	check(archiveStatus, http.StatusOK, "archive filters use first actual upload date")
	if yearArchive["total"] != float64(1) || !strings.HasPrefix(yearArchive["items"].([]any)[0].(map[string]any)["created_at"].(string), "2001-01-10") {
		t.Fatal("archive assigned the metadata creation date instead of upload date", yearArchive)
	}
	archiveStatus, _ = call(tokens["staff"], "GET", "/api/v1/document-archive?from=2002-01-01&to=2001-01-01", nil)
	check(archiveStatus, http.StatusUnprocessableEntity, "archive rejects inverted date range")
	if archiveData["total"].(float64) < 1 {
		t.Fatal("archive search must return seeded evidence")
	}
	archiveStatus, _ = call(tokens["reporter"], "GET", "/api/v1/document-archive", nil)
	check(archiveStatus, http.StatusForbidden, "reporter cannot search archive")
	archiveStatus, _ = call(tokens["staff"], "GET", "/api/v1/document-archive?month=2026-13", nil)
	check(archiveStatus, http.StatusUnprocessableEntity, "archive rejects invalid month")
	versionsStatus, _ := call(tokens["reporter"], "GET", "/api/v1/documents/"+document+"/versions", nil)
	check(versionsStatus, http.StatusForbidden, "reporter cannot read internal document versions")
	metadataStatus, _ := call(tokens["staff"], "PATCH", "/api/v1/documents/"+document+"/metadata", map[string]any{"title": "Perubahan tidak sah", "department": "Estate"})
	check(metadataStatus, http.StatusForbidden, "non-owner cannot edit document metadata")
	body := map[string]any{"asset_id": asset, "reason": "rusak", "explanation": "Aset rusak dan tidak dapat dipakai lagi", "report_id": report, "document_ids": []string{document}}
	missing := map[string]any{"asset_id": asset, "reason": "rusak", "explanation": "Aset rusak dan tidak dapat dipakai lagi", "document_ids": []string{document}}
	status, _ := call(tokens["staff"], "POST", "/api/v1/disposals", missing)
	check(status, http.StatusUnprocessableEntity, "missing report")
	wrongCategory := map[string]any{"asset_id": asset, "reason": "hilang", "explanation": "Aset tidak ditemukan setelah pemeriksaan", "report_id": report, "document_ids": []string{document}}
	status, _ = call(tokens["staff"], "POST", "/api/v1/disposals", wrongCategory)
	check(status, http.StatusUnprocessableEntity, "wrong document category")
	status, data := call(tokens["staff"], "POST", "/api/v1/disposals", body)
	check(status, http.StatusCreated, "create")
	id, ok := data["id"].(string)
	if !ok {
		t.Fatal(data)
	}
	status, _ = call(tokens["reporter"], "GET", "/api/v1/disposals/"+id+"/photos", nil)
	check(status, http.StatusForbidden, "reporter cannot list disposal photos")
	status, _ = call(tokens["reporter"], "POST", "/api/v1/disposals/"+id+"/photos", nil)
	check(status, http.StatusForbidden, "reporter cannot upload disposal photos")
	status, _ = call(tokens["staff"], "POST", "/api/v1/disposals", body)
	check(status, http.StatusConflict, "duplicate")
	route := fmt.Sprintf("/api/v1/disposals/%s/transition", id)
	status, _ = call(tokens["staff"], "POST", route, map[string]any{"action": "approve"})
	check(status, http.StatusConflict, "staff approval")
	status, _ = call(tokens["admin"], "POST", route, map[string]any{"action": "request_revision", "note": "Lengkapi uraian"})
	check(status, http.StatusOK, "request revision")
	status, _ = call(tokens["staff"], "PATCH", "/api/v1/disposals/"+id, body)
	check(status, http.StatusOK, "revise evidence")
	status, _ = call(tokens["staff"], "POST", route, map[string]any{"action": "resubmit", "note": "Rincian bukti sudah dicek ulang"})
	check(status, http.StatusOK, "resubmit")
	for _, step := range []string{"verify", "account"} {
		stage, _ := call(tokens["admin"], "POST", route, map[string]any{"action": step, "note": "Bukti dan angka telah diperiksa"})
		check(stage, 200, "required "+step)
	}
	status, _ = call(tokens["admin"], "POST", route, map[string]any{"action": "approve"})
	check(status, http.StatusOK, "approval")
	var active bool
	if err = db.QueryRow(context.Background(), "SELECT archived_at IS NULL FROM assets WHERE id=$1", asset).Scan(&active); err != nil || !active {
		t.Fatal("approval must not archive asset", err)
	}
	today := time.Now().In(time.FixedZone("WITA", 8*3600)).Format("2006-01-02")
	status, _ = call(tokens["admin"], "POST", route, map[string]any{"action": "complete", "note": "Dokumen realisasi telah diverifikasi", "effective_on": today})
	check(status, http.StatusUnprocessableEntity, "method required")
	status, _ = call(tokens["admin"], "POST", route, map[string]any{"action": "complete", "note": "Dokumen realisasi telah diverifikasi", "effective_on": today, "method": "dihapuskan"})
	check(status, http.StatusUnprocessableEntity, "realization evidence required")
	var activeAfterFailure bool
	if err = db.QueryRow(context.Background(), "SELECT archived_at IS NULL FROM assets WHERE id=$1", asset).Scan(&activeAfterFailure); err != nil || !activeAfterFailure {
		t.Fatal("failed realization archived the asset", err)
	}
	uploadDoc := func(path string, metadata any, content []byte) map[string]any {
		t.Helper()
		var buffer bytes.Buffer
		form := multipart.NewWriter(&buffer)
		if metadata != nil {
			data, _ := json.Marshal(metadata)
			if err := form.WriteField("metadata", string(data)); err != nil {
				t.Fatal(err)
			}
		}
		part, err := form.CreateFormFile("file", "berita-acara.pdf")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(content); err != nil {
			t.Fatal(err)
		}
		if err = form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", path, &buffer)
		req.Header.Set("Authorization", "Bearer "+tokens["admin"])
		req.Header.Set("Content-Type", form.FormDataContentType())
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != 201 {
			t.Fatalf("upload: %d %s", response.Code, response.Body.String())
		}
		var result map[string]any
		if err = json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	content := []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\n%%EOF\n")
	uploaded := uploadDoc("/api/v1/documents", map[string]any{"asset_id": asset, "title": "Berita acara realisasi", "category": "berita_acara_penghapusan"}, content)
	realDoc := uploaded["id"].(string)
	var realVersion string
	if err = db.QueryRow(context.Background(), "SELECT id FROM document_versions WHERE document_id=$1", realDoc).Scan(&realVersion); err != nil {
		t.Fatal(err)
	}
	var firstReviewed string
	if err = db.QueryRow(context.Background(), `SELECT version_id FROM disposal_approval_documents x JOIN disposal_events e ON e.id=x.event_id WHERE e.request_id=$1 AND x.document_id=$2 LIMIT 1`, id, document).Scan(&firstReviewed); err != nil {
		t.Fatal(err)
	}
	uploadDoc("/api/v1/documents/"+document+"/versions", nil, content)
	finish := map[string]any{"action": "complete", "note": "Bukti realisasi terlampir", "effective_on": today, "method": "dihapuskan", "realization_versions": []string{realVersion}}
	status, _ = call(tokens["admin"], "POST", route, finish)
	check(status, 409, "replaced application evidence requires review")
	status, _ = call(tokens["admin"], "POST", route, map[string]any{"action": "request_revision", "note": "Versi baru perlu diverifikasi"})
	check(status, 200, "return approved request")
	status, _ = call(tokens["staff"], "PATCH", "/api/v1/disposals/"+id, body)
	check(status, 200, "pin revised document")
	status, _ = call(tokens["staff"], "POST", route, map[string]any{"action": "resubmit", "note": "Versi baru telah dilampirkan"})
	check(status, 200, "resubmit revised document")
	for _, step := range []string{"verify", "account"} {
		stage, _ := call(tokens["admin"], "POST", route, map[string]any{"action": step, "note": "Bukti dan angka telah diperiksa"})
		check(stage, 200, "required "+step)
	}
	status, _ = call(tokens["admin"], "POST", route, map[string]any{"action": "approve"})
	check(status, 200, "approve revised document")
	var versions int
	if err = db.QueryRow(context.Background(), `SELECT count(DISTINCT version_id) FROM disposal_approval_documents x JOIN disposal_events e ON e.id=x.event_id WHERE e.request_id=$1 AND x.document_id=$2`, id, document).Scan(&versions); err != nil || versions != 2 {
		t.Fatal("reviewed versions lost", versions, err)
	}
	if _, err = db.Exec(context.Background(), `UPDATE document_versions SET sha256='changed' WHERE id=$1`, firstReviewed); err == nil {
		t.Fatal("modified an approved file version")
	}
	if _, err = db.Exec(context.Background(), `DELETE FROM disposal_approval_documents WHERE version_id=$1`, firstReviewed); err == nil {
		t.Fatal("deleted an approval attachment")
	}
	var period string
	if err = db.QueryRow(context.Background(), `INSERT INTO depreciation_periods(book,period_start,locked_at) VALUES('commercial','2987-01-01',now()) RETURNING id`).Scan(&period); err != nil {
		t.Fatal(err)
	}
	func() {
		defer db.Exec(context.Background(), `DELETE FROM depreciation_periods WHERE id=$1`, period)
		status, _ = call(tokens["admin"], "POST", route, finish)
		check(status, 409, "locked period prevents backdated disposal")
	}()
	status, _ = call(tokens["admin"], "POST", route, map[string]any{"action": "complete", "note": "Bukti realisasi terlampir", "effective_on": today, "method": "dihapuskan", "realization_versions": []string{realVersion}})
	check(status, http.StatusOK, "realization")
	var deliveries int
	if err = db.QueryRow(context.Background(), `SELECT count(*) FROM notifications n
 JOIN email_deliveries m ON m.notification_id=n.id JOIN disposal_events e ON n.event_key='disposal:'||e.id::text
 WHERE e.request_id=$1 AND e.to_status='completed' AND n.recipient_id=$2 AND m.status='pending'`, id, staff).Scan(&deliveries); err != nil || deliveries != 1 {
		t.Fatal("realization notice and queued email", deliveries, err)
	}
	var routed int
	if err = db.QueryRow(context.Background(), `SELECT count(DISTINCT e.to_status) FROM notifications n JOIN disposal_events e ON n.event_key='disposal:'||e.id::text JOIN email_deliveries m ON m.notification_id=n.id WHERE e.request_id=$1 AND n.recipient_id=$2 AND e.to_status IN ('accounting','pending_approval','approved')`, id, admin).Scan(&routed); err != nil || routed != 3 {
		t.Fatal("scoped workflow notifications", routed, err)
	}
	var balanced bool
	if err = db.QueryRow(context.Background(), `SELECT book_value=basis-accumulated AND policy_version='demo-opening-v1' FROM disposal_financial_snapshots WHERE request_id=$1`, id).Scan(&balanced); err != nil || !balanced {
		t.Fatal("unbalanced snapshot", err)
	}
	if _, err = db.Exec(context.Background(), `UPDATE disposal_financial_snapshots SET residual=0 WHERE request_id=$1`, id); err == nil {
		t.Fatal("snapshot allowed modification")
	}
	uploadDoc("/api/v1/documents/"+realDoc+"/versions", nil, append([]byte("%PDF-1.4\n% versi baru\n"), content...))
	for _, role := range []string{"admin", "reporter"} {
		req := httptest.NewRequest("GET", "/api/v1/documents/"+realDoc+"/file?version="+realVersion, nil)
		req.Header.Set("Authorization", "Bearer "+tokens[role])
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if role == "reporter" {
			check(response.Code, 403, "private download")
			continue
		}
		check(response.Code, 200, "version download")
		if !bytes.Equal(response.Body.Bytes(), content) {
			t.Fatal("historical version bytes changed")
		}
	}

	if err = db.QueryRow(context.Background(), "SELECT archived_at IS NULL FROM assets WHERE id=$1", asset).Scan(&active); err != nil || active {
		t.Fatal("realization must archive asset", err)
	}
	var missingAsset, lossReport string
	missingAsset = newAsset()
	var lossDocument string
	if err = db.QueryRow(context.Background(), `INSERT INTO documents(title,category,sensitivity) VALUES('Berita acara kehilangan uji','berita_acara_kehilangan','internal') RETURNING id`).Scan(&lossDocument); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(context.Background(), `INSERT INTO document_versions(document_id,version_no,storage_key,filename,mime_type,size_bytes,sha256,uploaded_by)
 VALUES($1,1,$2,'kehilangan.pdf','application/pdf',123,'test',$3)`, lossDocument, "disposal-test-"+lossDocument, staff); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(context.Background(), "INSERT INTO asset_documents(asset_id,document_id) VALUES($1,$2)", missingAsset, lossDocument); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(context.Background(), `INSERT INTO damage_reports(reporter_id,asset_id,location_text,description,urgency,incident_type,status)
 VALUES($1,$2,'Area uji','Laporan kehilangan aset uji','tinggi','loss','diterima') RETURNING id`, reporter, missingAsset).Scan(&lossReport); err != nil {
		t.Fatal(err)
	}
	status, data = call(tokens["staff"], "POST", "/api/v1/disposals", map[string]any{"asset_id": missingAsset, "reason": "hilang", "explanation": "Aset tidak ditemukan setelah pemeriksaan", "report_id": lossReport, "document_ids": []string{lossDocument}})
	check(status, http.StatusCreated, "missing asset without photo")
	lossID := data["id"].(string)
	status, _ = call(tokens["staff"], "POST", "/api/v1/disposals/"+lossID+"/transition", map[string]any{"action": "cancel", "note": "Aset ditemukan kembali dalam inventaris"})
	check(status, http.StatusOK, "cancel request")
}
