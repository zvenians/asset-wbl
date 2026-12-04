package apiapp

import (
	"net/http"
	"strings"

	"github.com/xuri/excelize/v2"
)

var assetColumns = []string{"Nomor Inventaris", "Nama Aset", "Kategori", "Unit Bisnis", "Kondisi", "Status"}

type importRow struct {
	Number    string `json:"inventory_no"`
	Name      string `json:"name"`
	Category  string `json:"category"`
	Unit      string `json:"unit"`
	Condition string `json:"condition"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
}

func (a app) exportAssets(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	filters, ok := parseAssetRegister(w, r)
	if !ok {
		return
	}
	ids := r.URL.Query()["id"]
	if len(ids) > 1000 {
		fail(w, 422, "Maksimal 1.000 aset per ekspor pilihan")
		return
	}
	for _, id := range ids {
		if !disposalUUID.MatchString(id) {
			fail(w, 422, "Identitas aset tidak valid")
			return
		}
	}
	if ids == nil {
		ids = []string{}
	}
	rows, err := a.db.Query(r.Context(), `SELECT a.inventory_no,a.name,c.name,b.name,a.condition,a.usage_status`+assetRegisterFrom+assetRegisterWhere+` AND (cardinality($12::uuid[])=0 OR a.id=ANY($12::uuid[])) ORDER BY `+filters.Order+` NULLS LAST,a.id`, append(filters.Args, ids)...)
	if err != nil {
		fail(w, 503, "Data ekspor belum tersedia")
		return
	}
	defer rows.Close()
	book := excelize.NewFile()
	defer book.Close()
	sheet := book.GetSheetName(0)
	stream, err := book.NewStreamWriter(sheet)
	if err != nil {
		fail(w, 503, "Workbook belum tersedia")
		return
	}
	header := []any{}
	for _, column := range assetColumns {
		header = append(header, column)
	}
	if stream.SetRow("A1", header) != nil {
		fail(w, 503, "Header ekspor gagal dibuat")
		return
	}
	line := 2
	for rows.Next() {
		var values [6]string
		if rows.Scan(&values[0], &values[1], &values[2], &values[3], &values[4], &values[5]) != nil {
			fail(w, 503, "Baris aset belum lengkap")
			return
		}
		if line > 1048576 {
			fail(w, 413, "Hasil melebihi kapasitas XLSX. Persempit filter")
			return
		}
		row := []any{}
		for _, value := range values {
			row = append(row, value)
		}
		cell, _ := excelize.CoordinatesToCellName(1, line)
		if stream.SetRow(cell, row) != nil {
			fail(w, 503, "Penulisan ekspor gagal")
			return
		}
		line++
	}
	if rows.Err() != nil || stream.Flush() != nil {
		fail(w, 503, "Ekspor belum lengkap")
		return
	}
	buffer, err := book.WriteToBuffer()
	if err != nil {
		fail(w, 503, "Workbook gagal dibuat")
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="wbl-aset-simulasi.xlsx"`)
	w.Write(buffer.Bytes())
}

func (a app) importAssets(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	limit := attachmentLimit(6)
	r.Body = http.MaxBytesReader(w, r.Body, limit+(128<<10))
	file, header, err := r.FormFile("file")
	if err != nil {
		fail(w, 422, "File XLSX tidak tersedia atau terlalu besar")
		return
	}
	defer file.Close()
	defer r.MultipartForm.RemoveAll()
	if header.Size > limit {
		fail(w, 422, "File XLSX melebihi batas ukuran")
		return
	}
	f, err := excelize.OpenReader(file)
	if err != nil {
		fail(w, 422, "File XLSX tidak valid")
		return
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		fail(w, 422, "Sheet tidak ditemukan")
		return
	}
	lines, err := f.GetRows(sheets[0])
	if err != nil {
		fail(w, 422, "Sheet gagal dibaca")
		return
	}
	if len(lines) < 2 || len(lines) > 2001 {
		fail(w, 422, "File harus berisi 1–2000 aset")
		return
	}
	if len(lines[0]) < 6 {
		fail(w, 422, "Enam kolom wajib tersedia")
		return
	}
	for i, v := range assetColumns {
		if strings.TrimSpace(lines[0][i]) != v {
			fail(w, 422, "Header Excel tidak sesuai template ekspor")
			return
		}
	}
	cats := map[string]string{}
	units := map[string]string{}
	existing := map[string]bool{}
	cr, err := a.db.Query(r.Context(), `SELECT name,id FROM categories`)
	if err != nil {
		fail(w, 500, "Kategori gagal dimuat")
		return
	}
	for cr.Next() {
		var name, id string
		if cr.Scan(&name, &id) == nil {
			cats[strings.ToLower(name)] = id
		}
	}
	cr.Close()
	ur, err := a.db.Query(r.Context(), `SELECT name,id FROM business_units WHERE archived_at IS NULL AND wbl_scope_granted($1,id,NULL,'asset_write')`, who(r).ID)
	if err != nil {
		fail(w, 500, "Unit gagal dimuat")
		return
	}
	for ur.Next() {
		var name, id string
		if ur.Scan(&name, &id) == nil {
			units[strings.ToLower(name)] = id
		}
	}
	ur.Close()
	er, err := a.db.Query(r.Context(), `SELECT inventory_no FROM assets`)
	if err != nil {
		fail(w, 500, "Nomor aset gagal dimuat")
		return
	}
	for er.Next() {
		var no string
		if er.Scan(&no) == nil {
			existing[no] = true
		}
	}
	er.Close()
	reviewed := make([]importRow, 0, len(lines)-1)
	seen := map[string]bool{}
	invalid := 0
	for _, line := range lines[1:] {
		v := make([]string, 6)
		for j := 0; j < 6 && j < len(line); j++ {
			v[j] = strings.TrimSpace(line[j])
		}
		row := importRow{Number: v[0], Name: v[1], Category: v[2], Unit: v[3], Condition: v[4], Status: v[5]}
		issues := []string{}
		if row.Number == "" || row.Name == "" {
			issues = append(issues, "Nomor dan nama wajib")
		}
		if existing[row.Number] || seen[row.Number] {
			issues = append(issues, "Nomor inventaris ganda")
		}
		if cats[strings.ToLower(row.Category)] == "" {
			issues = append(issues, "Kategori tidak dikenal")
		}
		if units[strings.ToLower(row.Unit)] == "" {
			issues = append(issues, "Unit tidak dikenal")
		}
		if row.Condition == "" || row.Status == "" {
			issues = append(issues, "Kondisi dan status wajib")
		}
		row.Error = strings.Join(issues, "; ")
		if row.Error != "" {
			invalid++
		}
		seen[row.Number] = true
		reviewed = append(reviewed, row)
	}
	if r.URL.Query().Get("commit") != "1" {
		respond(w, 200, map[string]any{"rows": reviewed, "invalid": invalid, "valid": len(reviewed) - invalid})
		return
	}
	if invalid > 0 {
		respond(w, 422, map[string]any{"error": "Perbaiki baris bermasalah sebelum import", "rows": reviewed, "invalid": invalid})
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	defer tx.Rollback(r.Context())
	for _, v := range reviewed {
		var id string
		err = tx.QueryRow(r.Context(), `INSERT INTO assets(inventory_no,name,category_id,unit_id,condition,usage_status) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, v.Number, v.Name, cats[strings.ToLower(v.Category)], units[strings.ToLower(v.Unit)], v.Condition, v.Status).Scan(&id)
		if err != nil {
			fail(w, 409, "Nomor inventaris ganda atau data tidak valid; import dibatalkan")
			return
		}
		_, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id) VALUES($1,'import','asset',$2)`, who(r).ID, id)
		if err != nil {
			fail(w, 500, "Audit gagal; import dibatalkan")
			return
		}
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "Import gagal")
		return
	}
	respond(w, 201, map[string]any{"imported": len(reviewed)})
}
