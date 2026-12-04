package apiapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func readOpenAPISpec(t *testing.T) map[string]any {
	t.Helper()
	b := openAPISpec
	var spec map[string]any
	decoder := json.NewDecoder(bytes.NewReader(b))
	if err := decoder.Decode(&spec); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(b) {
		t.Fatal("invalid JSON document")
	}
	return spec
}

func TestOpenAPIDocument(t *testing.T) {
	spec := readOpenAPISpec(t)
	if spec["openapi"] != "3.0.3" {
		t.Fatal("expected OpenAPI 3.0.3")
	}
	var visit func(any)
	visit = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			if reference, ok := v["$ref"].(string); ok {
				if !strings.HasPrefix(reference, "#/") {
					t.Errorf("nonlocal ref %q", reference)
					return
				}
				var target any = spec
				for _, part := range strings.Split(reference[2:], "/") {
					part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
					object, ok := target.(map[string]any)
					if !ok {
						t.Errorf("invalid ref %q", reference)
						return
					}
					target, ok = object[part]
					if !ok {
						t.Errorf("unresolved ref %q", reference)
						return
					}
				}
			}
			if required, ok := v["required"].([]any); ok {
				properties, ok := v["properties"].(map[string]any)
				if !ok {
					t.Errorf("required without properties: %v", required)
				}
				seen := map[string]bool{}
				for _, key := range required {
					name, ok := key.(string)
					if !ok {
						t.Errorf("non-string required property: %v", key)
						continue
					}
					if _, ok := properties[name]; !ok {
						t.Errorf("required field %q has no property", name)
					}
					if seen[name] {
						t.Errorf("duplicate required field %q", name)
					}
					seen[name] = true
				}
			}
			if v["type"] == "array" && v["items"] == nil {
				t.Error("array schema without items")
			}
			for _, item := range v {
				visit(item)
			}
		case []any:
			for _, item := range v {
				visit(item)
			}
		}
	}
	visit(spec)
	paths := spec["paths"].(map[string]any)
	ids := map[string]bool{}
	for path, value := range paths {
		for method, operation := range value.(map[string]any) {
			op := operation.(map[string]any)
			id, _ := op["operationId"].(string)
			if id == "" || ids[id] {
				t.Errorf("missing or duplicate operation ID at %s %s: %q", method, path, id)
			}
			ids[id] = true
			responses, ok := op["responses"].(map[string]any)
			if !ok || len(responses) == 0 {
				t.Errorf("no responses: %s %s", method, path)
			}
			for status := range responses {
				if code, err := strconv.Atoi(status); err != nil || code < 100 || code > 599 {
					t.Errorf("invalid status %s at %s", status, path)
				}
			}
			for _, segment := range strings.Split(path, "/") {
				if !strings.HasPrefix(segment, "{") {
					continue
				}
				name := strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "}")
				found := false
				if params, ok := op["parameters"].([]any); ok {
					for _, value := range params {
						p := value.(map[string]any)
						if p["in"] == "path" && p["name"] == name && p["required"] == true {
							found = true
						}
					}
				}
				if !found {
					t.Errorf("missing required path parameter %q at %s %s", name, method, path)
				}
			}
		}
	}
}

func TestOpenAPIRouteCoverage(t *testing.T) {
	t.Setenv("WEB_DIST_DIR", "")
	t.Setenv("PORTAL_DIST_DIR", "")
	spec := readOpenAPISpec(t)
	paths := spec["paths"].(map[string]any)
	routes, ok := NewHandler(nil).(chi.Routes)
	if !ok {
		t.Fatal("NewHandler must expose chi routes")
	}
	seen := map[string]bool{}
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		// Internal worker has CRON_SECRET authority, outside the REST session scope.
		if !strings.HasPrefix(route, "/api/v1/") || route == "/api/v1/openapi.json" {
			return nil
		}
		key := method + " " + route
		seen[key] = true
		item, ok := paths[route].(map[string]any)
		if !ok {
			t.Errorf("undocumented route: %s", key)
			return nil
		}
		if _, ok := item[strings.ToLower(method)]; !ok {
			t.Errorf("undocumented method: %s", key)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) == 0 {
		t.Fatal("no versioned REST routes walked")
	}
	for path, value := range paths {
		if path == "/api/v1/openapi.json" {
			continue
		}
		for method := range value.(map[string]any) {
			if !seen[strings.ToUpper(method)+" "+path] {
				t.Errorf("spec operation has no registered route: %s %s", method, path)
			}
		}
	}
}

func TestOpenAPIRequiredContracts(t *testing.T) {
	spec := readOpenAPISpec(t)
	schemas := spec["components"].(map[string]any)["schemas"].(map[string]any)
	contracts := map[string][]string{
		"LoginRequest":               {"Email", "Password"},
		"LoginResponse":              {"token", "role"},
		"Identity":                   {"ID", "Role"},
		"Error":                      {"error"},
		"CreateAssetRequest":         {"inventory_no", "name", "category_id", "unit_id"},
		"UpdateAssetRequest":         {"name", "condition", "usage_status", "expected_updated_at"},
		"AccessScopesRequest":        {"action", "reason", "expected_revision"},
		"CreateMaintenanceRequest":   {"kind", "asset_id", "title", "starts_on", "due_on"},
		"MaintenanceCostRequest":     {"kind", "stage", "description", "quantity", "unit_price", "request_key"},
		"MaintenanceApprovalRequest": {"action"},
		"CreateDocumentRequest":      {"title", "category"},
		"CreateDisposalGroupRequest": {"Assets"},
		"DisposalGroupDetail":        {"id", "number", "items", "progress"},
	}
	for name, fields := range contracts {
		t.Run(name, func(t *testing.T) {
			schema, ok := schemas[name].(map[string]any)
			if !ok {
				t.Fatalf("missing schema %s", name)
			}
			required := map[string]bool{}
			for _, key := range schema["required"].([]any) {
				required[key.(string)] = true
			}
			for _, field := range fields {
				if !required[field] {
					t.Errorf("%s must require %s", name, field)
				}
			}
		})
	}
	for name, fields := range map[string][]string{
		"FinancialCorrectionRequest": {"expected_revision", "purchase_cost", "acquired_on", "life_months", "residual", "effective_period", "reason"},
		"AssetRecord":                {"updated_at", "can_write", "purchase_cost", "book_value", "department_id"},
		"DisposalDetail":             {"financial_snapshot", "financial_projection"},
		"LocationMetadata":           {"metadata_version", "coordinate_observed_at", "latitude", "longitude"},
	} {
		schema := schemas[name].(map[string]any)
		properties := schema["properties"].(map[string]any)
		for _, field := range fields {
			if _, ok := properties[field]; !ok {
				t.Errorf("%s lacks %s", name, field)
			}
		}
	}
	if schemas["UpdateAssetRequest"].(map[string]any)["additionalProperties"] != false {
		t.Error("asset update must document strict fields")
	}
	paths := spec["paths"].(map[string]any)
	for _, path := range []string{"/api/v1/auth/login", "/api/v1/openapi.json"} {
		method := "get"
		if strings.HasSuffix(path, "login") {
			method = "post"
		}
		security, ok := paths[path].(map[string]any)[method].(map[string]any)["security"].([]any)
		if !ok || len(security) != 0 {
			t.Errorf("%s must explicitly allow anonymous access", path)
		}
	}
	for _, path := range []string{"/api/v1/assets/export.xlsx", "/api/v1/documents/{id}/file", "/api/v1/maintenance/work-orders/{id}/evidence/{evidence}"} {
		operation := paths[path].(map[string]any)["get"].(map[string]any)
		content := operation["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)
		if _, ok := content["application/json"]; ok {
			t.Errorf("file download incorrectly uses JSON: %s", path)
		}
	}
}

func TestOpenAPIServesPublicEmbeddedDocument(t *testing.T) {
	router := NewHandler(nil)
	body := openAPISpec
	for _, authorization := range []string{"", "Bearer generic-placeholder"} {
		t.Run(fmt.Sprintf("authorization=%q", authorization), func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/openapi.json", nil)
			req.Header.Set("Authorization", authorization)
			result := httptest.NewRecorder()
			router.ServeHTTP(result, req)
			if result.Code != http.StatusOK {
				t.Fatalf("status %d", result.Code)
			}
			if result.Header().Get("Content-Type") != "application/json; charset=utf-8" {
				t.Error("incorrect content type")
			}
			if result.Header().Get("Cache-Control") != "public, max-age=300" {
				t.Error("public spec must have explicit public cache policy")
			}
			if result.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Error("missing nosniff")
			}
			if !bytes.Equal(result.Body.Bytes(), body) {
				t.Error("served body differs from embedded spec")
			}
		})
	}
	result := httptest.NewRecorder()
	router.ServeHTTP(result, httptest.NewRequest(http.MethodPost, "/api/v1/openapi.json", nil))
	if result.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST status %d", result.Code)
	}
}

func TestOpenAPIWireContracts(t *testing.T) {
	spec := readOpenAPISpec(t)
	paths := spec["paths"].(map[string]any)
	schemas := spec["components"].(map[string]any)["schemas"].(map[string]any)
	for _, path := range []string{
		"/api/v1/assets", "/api/v1/documents", "/api/v1/assets/import.xlsx",
		"/api/v1/maintenance/work-orders/{id}/evidence", "/api/v1/vehicles/{id}/documents/{category}",
	} {
		op := paths[path].(map[string]any)["post"].(map[string]any)
		content := op["requestBody"].(map[string]any)["content"].(map[string]any)
		multipart, ok := content["multipart/form-data"].(map[string]any)
		if !ok {
			t.Errorf("missing multipart upload contract: %s", path)
			continue
		}
		properties := multipart["schema"].(map[string]any)["properties"].(map[string]any)
		if _, ok := properties["file"]; !ok {
			t.Errorf("missing file upload field: %s", path)
		}
		if path == "/api/v1/assets" || path == "/api/v1/documents" {
			if _, ok := content["application/json"]; !ok {
				t.Errorf("metadata-only JSON must remain supported: %s", path)
			}
			if _, ok := properties["metadata"]; !ok {
				t.Errorf("multipart must contain JSON metadata: %s", path)
			}
		}
	}
	for name, fields := range map[string][]string{
		"CreateAssetRequest":         {"purchase_cost", "residual"},
		"FinancialCorrectionRequest": {"purchase_cost", "residual"},
		"MaintenanceCostRequest":     {"quantity", "unit_price"},
	} {
		properties := schemas[name].(map[string]any)["properties"].(map[string]any)
		for _, field := range fields {
			if properties[field].(map[string]any)["type"] != "string" {
				t.Errorf("%s.%s must be a decimal string", name, field)
			}
		}
	}
	properties := schemas["UpdateAssetRequest"].(map[string]any)["properties"].(map[string]any)
	for _, field := range []string{"purchase_cost", "unit_id", "location_id"} {
		if _, ok := properties[field]; ok {
			t.Errorf("asset operational update must not invent field %s", field)
		}
	}
	parameters := paths["/api/v1/registers/{kind}"].(map[string]any)["get"].(map[string]any)["parameters"].([]any)
	found := map[string]bool{}
	for _, value := range parameters {
		parameter := value.(map[string]any)
		if parameter["name"] == "kind" && parameter["in"] == "path" {
			for _, kind := range parameter["schema"].(map[string]any)["enum"].([]any) {
				found[kind.(string)] = true
			}
		}
	}
	if !found["disposal"] || !found["disposal-register"] {
		t.Error("register kind must include both disposal aliases")
	}
}
