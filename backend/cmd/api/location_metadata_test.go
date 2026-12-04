package apiapp

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLocationMetadataValidation(t *testing.T) {
	valid := func() locationMetadataInput {
		return locationMetadataInput{Name: "  Ruang   arsip  ", Unit: "11111111-1111-4111-8111-111111111111", Reason: "Penataan lokasi"}
	}
	for _, test := range []struct {
		name   string
		change func(*locationMetadataInput)
		edit   bool
		want   bool
	}{
		{"normalize", func(v *locationMetadataInput) {}, false, true},
		{"unicode name", func(v *locationMetadataInput) { v.Name = strings.Repeat("界", 160) }, false, true},
		{"long name", func(v *locationMetadataInput) { v.Name = strings.Repeat("界", 161) }, false, false},
		{"missing name", func(v *locationMetadataInput) { v.Name = " " }, false, false},
		{"invalid parent", func(v *locationMetadataInput) { v.Parent = "bad" }, false, false},
		{"invalid department", func(v *locationMetadataInput) { v.Department = "bad" }, false, false},
		{"missing unit", func(v *locationMetadataInput) { v.Unit = "" }, false, false},
		{"missing reason", func(v *locationMetadataInput) { v.Reason = "short" }, false, false},
		{"missing CAS", func(v *locationMetadataInput) {}, true, false},
		{"valid CAS", func(v *locationMetadataInput) { v.ExpectedVersion = 1 }, true, true},
		{"long code", func(v *locationMetadataInput) { v.Code = strings.Repeat("a", 81) }, false, false},
		{"long notes", func(v *locationMetadataInput) { v.Notes = strings.Repeat("a", 4001) }, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := valid()
			test.change(&v)
			if got := v.validate(test.edit); got != test.want {
				t.Fatalf("validate=%v want %v", got, test.want)
			}
		})
	}
	v := valid()
	v.validate(false)
	if v.Name != "Ruang arsip" {
		t.Fatal("name was not normalized")
	}
}

func locationMetadataTestRouter(a app, actor, role string) http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey, identity{ID: actor, Role: role})))
		})
	})
	registerLocationMetadata(r, a)
	r.Post("/api/v1/locations", a.createLocation)
	r.Patch("/api/v1/locations/{id}/coordinates", a.updateLocationCoordinates)
	return r
}

func TestLocationMetadataPermissionsAndCoordinateValidation(t *testing.T) {
	for _, role := range []string{"staff", "reporter"} {
		handler := locationMetadataTestRouter(app{}, "", role)
		for _, test := range []struct{ method, path string }{
			{"POST", "/api/v1/locations/metadata"}, {"PUT", "/api/v1/locations/11111111-1111-4111-8111-111111111111/metadata"},
			{"GET", "/api/v1/locations/metadata/options"}, {"GET", "/api/v1/locations/11111111-1111-4111-8111-111111111111/metadata"},
			{"GET", "/api/v1/locations/11111111-1111-4111-8111-111111111111/metadata/history"},
		} {
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, httptest.NewRequest(test.method, test.path, strings.NewReader(`{}`)))
			if res.Code != 403 {
				t.Fatalf("%s %s %s: %d", role, test.method, test.path, res.Code)
			}
		}
	}
	handler := locationMetadataTestRouter(app{}, "", "admin")
	for _, body := range []string{
		`{"latitude":91,"longitude":0,"reason":"Pengujian WGS84"}`,
		`{"latitude":0,"longitude":181,"reason":"Pengujian WGS84"}`,
		`{"latitude":0,"reason":"Pengujian WGS84"}`,
		`{"latitude":0,"longitude":0,"accuracy":-1,"reason":"Pengujian WGS84"}`,
		`{"latitude":1e999,"longitude":0,"reason":"Pengujian WGS84"}`,
	} {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest("PATCH", "/api/v1/locations/11111111-1111-4111-8111-111111111111/coordinates", strings.NewReader(body)))
		if res.Code != 422 {
			t.Fatalf("coordinates %s: %d", body, res.Code)
		}
	}
	for _, body := range []string{
		`{"latitude":90,"longitude":180,"reason":"Pengujian WGS84"}`,
		`{"latitude":-90,"longitude":-180,"reason":"Pengujian WGS84"}`,
		`{"latitude":0,"longitude":0,"reason":"Pengujian WGS84"}`,
	} {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest("PATCH", "/api/v1/locations/invalid-id/coordinates", strings.NewReader(body)))
		if res.Code != 404 {
			t.Fatalf("valid WGS84 coordinates rejected: %s: %d", body, res.Code)
		}
	}
}

func TestLocationMetadataPersistence(t *testing.T) {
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
	var actor, unit, otherUnit, department string
	if err = db.QueryRow(ctx, `SELECT id FROM users WHERE role='admin' ORDER BY created_at LIMIT 1`).Scan(&actor); err != nil {
		t.Fatal(err)
	}
	for _, target := range []*string{&unit, &otherUnit} {
		if err = db.QueryRow(ctx, `INSERT INTO business_units(name) VALUES('Location metadata test '||gen_random_uuid()) RETURNING id`).Scan(target); err != nil {
			t.Fatal(err)
		}
	}
	if err = db.QueryRow(ctx, `INSERT INTO departments(name,unit_id) VALUES('Location metadata test',$1) RETURNING id`, unit).Scan(&department); err != nil {
		t.Fatal(err)
	}
	handler := locationMetadataTestRouter(app{db: db}, actor, "admin")
	request := func(method, path string, payload any, status int) map[string]any {
		t.Helper()
		body, _ := json.Marshal(payload)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(string(body))))
		if res.Code != status {
			t.Fatalf("%s %s got %d want %d: %s", method, path, res.Code, status, res.Body.String())
		}
		var data map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	values := func(name, parent string) map[string]any {
		return map[string]any{"name": name, "unit_id": unit, "parent_id": parent, "department_id": department, "code": "", "location_type": "area", "reason": "Pengujian metadata lokasi", "notes": "Catatan asli"}
	}
	rootInput := values("Root", "")
	legacy := request("POST", "/locations", map[string]any{"name": "Legacy metadata test", "unit_id": unit}, 201)
	legacyHistory := request("GET", "/locations/"+legacy["id"].(string)+"/metadata/history", nil, 200)["items"].([]any)
	if len(legacyHistory) != 1 || legacyHistory[0].(map[string]any)["actor_id"] != actor {
		t.Fatal("legacy creation did not retain actor in metadata history")
	}
	rootInput["code"] = "ROOT"
	root := request("POST", "/locations/metadata", rootInput, 201)
	rootID := root["id"].(string)
	child := request("POST", "/locations/metadata", values("Child", rootID), 201)
	childID := child["id"].(string)
	duplicate := values("Other", "")
	duplicate["code"] = "root"
	request("POST", "/locations/metadata", duplicate, 409)
	path := "/locations/" + rootID + "/metadata"
	edit := values("Root", childID)
	edit["expected_version"] = 1
	request("PUT", path, edit, 422)
	edit["parent_id"] = rootID
	request("PUT", path, edit, 422)
	edit["parent_id"] = ""
	edit["unit_id"] = otherUnit
	edit["department_id"] = ""
	request("PUT", path, edit, 409)
	cross := values("Wrong department", "")
	cross["unit_id"] = otherUnit
	request("POST", "/locations/metadata", cross, 422)
	cross["department_id"] = ""
	cross["parent_id"] = rootID
	request("POST", "/locations/metadata", cross, 422)
	request("PATCH", "/locations/"+rootID+"/coordinates", map[string]any{"latitude": -6.2, "longitude": 106.8, "source": "survey", "accuracy": 2.5, "reason": "Pengukuran survei nyata"}, 200)
	edit = values("Root revised", "")
	edit["expected_version"] = 1
	edit["code"] = "ROOT"
	edit["coordinate_observed_at"] = "2026-01-02T03:04:05Z"
	updated := request("PUT", path, edit, 200)
	if updated["id"] != rootID || updated["metadata_version"] != float64(2) || updated["latitude"] == nil || updated["coordinate_source"] != "survey" {
		t.Fatalf("metadata/coordinate preservation: %#v", updated)
	}
	if lat, err := strconv.ParseFloat(updated["latitude"].(string), 64); err != nil || math.Abs(lat+6.2) > 1e-7 {
		t.Fatal("latitude changed")
	}
	request("PUT", path, edit, 409)
	history := request("GET", path+"/history", nil, 200)["items"].([]any)
	if len(history) != 2 {
		t.Fatalf("history rows=%d", len(history))
	}
	newest := history[0].(map[string]any)
	if newest["actor_id"] != actor || newest["before_values"].(map[string]any)["name"] != "Root" || newest["after_values"].(map[string]any)["name"] != "Root revised" {
		t.Fatalf("history snapshots: %#v", newest)
	}
	if _, err = db.Exec(ctx, `UPDATE location_metadata_history SET reason='tamper' WHERE location_id=$1`, rootID); err == nil {
		t.Fatal("history update accepted")
	}
	if _, err = db.Exec(ctx, `DELETE FROM location_metadata_history WHERE location_id=$1`, rootID); err == nil {
		t.Fatal("history delete accepted")
	}
	var observed time.Time
	var coordinateRows int
	if err = db.QueryRow(ctx, `SELECT coordinate_observed_at FROM locations WHERE id=$1`, rootID).Scan(&observed); err != nil || observed.UTC().Format(time.RFC3339) != "2026-01-02T03:04:05Z" {
		t.Fatalf("supplied observation date: %v %v", observed, err)
	}
	if err = db.QueryRow(ctx, `SELECT count(*) FROM location_coordinate_history WHERE location_id=$1`, rootID).Scan(&coordinateRows); err != nil || coordinateRows != 1 {
		t.Fatalf("existing coordinate history: %d %v", coordinateRows, err)
	}
}
