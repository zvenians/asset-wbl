package apiapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestOperationalReporting(t *testing.T) {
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
	handler := NewHandler(db)
	for _, role := range []string{"admin", "staff", "reporter"} {
		t.Run(role, func(t *testing.T) {
			var user string
			if err = db.QueryRow(ctx, `SELECT id FROM users WHERE role=$1 AND active ORDER BY created_at LIMIT 1`, role).Scan(&user); err != nil {
				t.Fatal(err)
			}
			token := "reports-test-" + user
			hash := sha256.Sum256([]byte(token))
			hashed := hex.EncodeToString(hash[:])
			if _, err = db.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '1 hour') ON CONFLICT(token_hash) DO UPDATE SET expires_at=excluded.expires_at`, hashed, user); err != nil {
				t.Fatal(err)
			}
			request := func(path string) *httptest.ResponseRecorder {
				req := httptest.NewRequest("GET", "/api/v1/"+path, nil)
				req.Header.Set("Authorization", "Bearer "+token)
				res := httptest.NewRecorder()
				handler.ServeHTTP(res, req)
				return res
			}
			catalog := request("reports/catalog")
			overview := request("maintenance/overview")
			if role == "reporter" {
				if overview.Code != 403 {
					t.Fatal("reporter can read maintenance overview")
				}
				if catalog.Code != 403 {
					t.Fatal("reporter reporting access", catalog.Code)
				}
				if request("registers/maintenance-cost").Code != 403 {
					t.Fatal("reporter can access costs")
				}
				return
			}
			if catalog.Code != 200 {
				t.Fatal(catalog.Code, catalog.Body.String())
			}
			if overview.Code != 200 {
				t.Fatal("scoped maintenance overview", overview.Code, overview.Body.String())
			}
			for _, kind := range []string{"maintenance-preventive", "maintenance-corrective", "maintenance-approvals"} {
				res := request("registers/" + kind)
				if res.Code != 200 {
					t.Fatal(kind, res.Code, res.Body.String())
				}
				var records struct {
					Items []struct {
						Kind       string `json:"kind"`
						CanApprove bool   `json:"can_approve"`
					} `json:"items"`
				}
				if json.Unmarshal(res.Body.Bytes(), &records) != nil {
					t.Fatal(res.Body.String())
				}
				for _, record := range records.Items {
					if kind == "maintenance-preventive" && record.Kind != "preventive" || kind == "maintenance-corrective" && record.Kind != "corrective" || kind == "maintenance-approvals" && !record.CanApprove {
						t.Fatal("maintenance navigation scope", kind, record)
					}
				}
			}
			var definitions []struct {
				Kind    string           `json:"kind"`
				Columns []registerColumn `json:"columns"`
			}
			if json.Unmarshal(catalog.Body.Bytes(), &definitions) != nil || len(definitions) < 8 {
				t.Fatal(catalog.Body.String())
			}
			for _, definition := range definitions {
				t.Run(definition.Kind, func(t *testing.T) {
					path := "registers/" + definition.Kind + "?period=2026-12&page_size=10"
					res := request(path)
					if res.Code != 200 {
						t.Fatal(res.Code, res.Body.String())
					}
					var data struct {
						Items []map[string]any `json:"items"`
						Total int              `json:"total"`
					}
					if json.Unmarshal(res.Body.Bytes(), &data) != nil {
						t.Fatal(res.Body.String())
					}
					if len(data.Items) > 10 {
						t.Fatal("pagination ignored")
					}
					for _, row := range data.Items {
						if row["id"] == nil {
							t.Fatal("record identifier missing", row)
						}
						if role != "admin" && (row["purchase_cost"] != nil || row["book_value"] != nil || row["proceeds"] != nil) {
							t.Fatal("financial value leaked", row)
						}
					}
					empty := request(path + "&q=__no_such_record__")
					if empty.Code != 200 || !strings.Contains(empty.Body.String(), `"total": 0`) {
						var filtered struct{ Total int }
						if json.Unmarshal(empty.Body.Bytes(), &filtered) != nil || filtered.Total != 0 || empty.Code != 200 {
							t.Fatal("search filter ignored", empty.Body.String())
						}
					}
					for _, format := range []string{"xlsx", "pdf"} {
						file := request(path + "&format=" + format)
						if file.Code != 200 {
							t.Fatal(format, file.Code, file.Body.String())
						}
						if format == "pdf" {
							if !bytes.HasPrefix(file.Body.Bytes(), []byte("%PDF")) {
								t.Fatal("invalid PDF")
							}
							continue
						}
						book, err := excelize.OpenReader(bytes.NewReader(file.Body.Bytes()))
						if err != nil {
							t.Fatal(err)
						}
						defer book.Close()
						sheet := book.GetSheetName(0)
						rows, err := book.GetRows(sheet)
						if err != nil || len(rows) != data.Total+1 {
							t.Fatal("export truncated", len(rows), data.Total, err)
						}
						for index, column := range definition.Columns {
							if !column.Number {
								continue
							}
							for rowIndex := 2; rowIndex <= len(rows); rowIndex++ {
								cell, _ := excelize.CoordinatesToCellName(index+1, rowIndex)
								value, _ := book.GetCellValue(sheet, cell)
								if value == "" {
									continue
								}
								kind, _ := book.GetCellType(sheet, cell)
								if kind != excelize.CellTypeNumber && kind != excelize.CellTypeUnset {
									t.Fatal("numeric report cell became text", cell, value, kind)
								}
								break
							}
						}
					}
				})
			}
			if role == "staff" {
				for _, kind := range []string{"depreciation", "revaluation", "legal"} {
					if request("registers/"+kind+"?format=xlsx").Code != 403 {
						t.Fatal("financial report authorization bypass", kind)
					}
				}
			}
			if request("registers/asset-register?from=2026-12-31&to=2026-01-01").Code != 422 {
				t.Fatal("invalid date range accepted")
			}
		})
	}
}
