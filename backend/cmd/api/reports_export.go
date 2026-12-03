package apiapp

import (
	"bytes"
	_ "embed"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-pdf/fpdf"
	"github.com/xuri/excelize/v2"
)

//go:embed reportfonts/instrument-sans.ttf
var reportFont []byte

type reportSheet struct {
	title, period  string
	columns        []string
	rows           [][]string
	numericColumns map[int]bool
}

var resultNames = map[string]string{"match": "Sesuai", "missing": "Tidak ditemukan", "location": "Lokasi berbeda", "condition": "Kondisi berbeda", "correction": "Data perlu diperbaiki", "unregistered": "Belum terdaftar", "draft": "Draf", "submitted": "Menunggu pemeriksaan", "accounting": "Review Accounting", "pending_approval": "Menunggu persetujuan", "revision": "Perlu revisi", "approved": "Disetujui", "completed": "Selesai", "rejected": "Ditolak", "cancelled": "Dibatalkan"}

func rupiahText(s string) string {
	if s == "" {
		return "Belum tercatat"
	}
	negative := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	integer, fraction, _ := strings.Cut(s, ".")
	for i := len(integer) - 3; i > 0; i -= 3 {
		integer = integer[:i] + "." + integer[i:]
	}
	value := "Rp" + integer
	if fraction = strings.TrimRight(fraction, "0"); fraction != "" {
		value += "," + fraction
	}
	if negative {
		return "−" + value
	}
	return value
}

func (a app) exportReport(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	kind, format := chi.URLParam(r, "kind"), chi.URLParam(r, "format")
	if format != "xlsx" && format != "pdf" {
		fail(w, 404, "Format tidak tersedia.")
		return
	}
	q := r.URL.Query()
	var sheet reportSheet
	var sql string
	var args []any
	switch kind {
	case "verification":
		if !disposalUUID.MatchString(q.Get("session")) {
			fail(w, 422, "Pilih sesi pemeriksaan.")
			return
		}
		var name, period string
		err := a.db.QueryRow(r.Context(), `SELECT name,to_char(starts_on,'DD/MM/YYYY')||' – '||to_char(due_on,'DD/MM/YYYY') FROM verification_sessions WHERE id=$1 AND ($2='admin' OR wbl_verification_assigned($3,id))`, q.Get("session"), who(r).Role, who(r).ID).Scan(&name, &period)
		if err != nil {
			fail(w, 404, "Sesi tidak ditemukan.")
			return
		}
		sheet = reportSheet{title: "Stock opname · " + name, period: period, columns: []string{"Inventaris", "Aset", "Lokasi awal", "Lokasi aktual", "Hasil", "Catatan"}}
		sql = `SELECT inventory_no,name,coalesce(expected_location,'—'),coalesce(actual_location,'—'),coalesce(result,'Belum diperiksa'),coalesce(notes,'—') FROM verification_items WHERE session_id=$1 ORDER BY inventory_no`
		args = []any{q.Get("session")}
	case "disposal":
		from, to, ok := dashboardDates(r)
		if !ok {
			fail(w, 422, "Periksa periode pengajuan.")
			return
		}
		sheet = reportSheet{title: "Register disposal", period: "Semua tanggal pengajuan", columns: []string{"Pengajuan", "Inventaris", "Nama aset", "Unit bisnis", "Tahap", "Tanggal"}}
		if from != "" || to != "" {
			sheet.period = "Tanggal pengajuan " + from + " – " + to
		}
		sql = `SELECT d.request_no,a.inventory_no,a.name,u.name,d.status,to_char(d.created_at AT TIME ZONE 'Asia/Makassar','DD/MM/YYYY')`
		if who(r).Role == "admin" {
			sql += `,coalesce(f.book_value::text,''),coalesce(f.proceeds::text,''),coalesce(f.costs::text,'')`
			sheet.columns = append(sheet.columns, "Nilai buku", "Hasil aktual", "Biaya")
			sheet.numericColumns = map[int]bool{6: true, 7: true, 8: true}
		}
		sql += disposalAnalyticsFrom + ` ORDER BY d.created_at,d.id`
		args = []any{who(r).ID, from, to, q.Get("unit"), q.Get("reason"), q.Get("status")}
	default:
		fail(w, 404, "Jenis laporan tidak tersedia.")
		return
	}
	rows, err := a.db.Query(r.Context(), sql, args...)
	if err != nil {
		fail(w, 503, "Laporan belum tersedia.")
		return
	}
	defer rows.Close()
	for rows.Next() {
		row := make([]string, len(sheet.columns))
		target := make([]any, len(row))
		for i := range row {
			target[i] = &row[i]
		}
		if err = rows.Scan(target...); err != nil {
			fail(w, 503, "Baris laporan belum tersedia.")
			return
		}
		if label, ok := resultNames[row[4]]; ok {
			row[4] = label
		}
		if kind == "disposal" && format == "pdf" {
			for i := 6; i < len(row); i++ {
				row[i] = rupiahText(row[i])
			}
		}
		sheet.rows = append(sheet.rows, row)
	}
	if rows.Err() != nil {
		fail(w, 503, "Laporan belum lengkap.")
		return
	}
	var buffer bytes.Buffer
	mime := "application/pdf"
	if format == "pdf" {
		err = sheet.pdf(&buffer)
	} else {
		err = sheet.excel(&buffer)
		mime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	}
	if err != nil {
		fail(w, 500, "File laporan belum dapat dibuat.")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="wbl-%s.%s"`, kind, format))
	w.Write(buffer.Bytes())
}
func (s reportSheet) excel(buf *bytes.Buffer) error {
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	data := [][]string{{"PT Wulandari Bangun Laksana Tbk"}, {s.title}, {s.period}, s.columns}
	for i, row := range append(data, s.rows...) {
		for j, value := range row {
			cell, err := excelize.CoordinatesToCellName(j+1, i+1)
			if err != nil {
				return err
			}
			if i >= 4 && s.numericColumns[j] && value != "" {
				number, parseErr := strconv.ParseFloat(value, 64)
				if parseErr != nil {
					return fmt.Errorf("invalid numeric report value in column %d", j+1)
				}
				err = f.SetCellFloat(sheet, cell, number, -1, 64)
			} else {
				err = f.SetCellStr(sheet, cell, value)
			}
			if err != nil {
				return err
			}
		}
	}
	end, _ := excelize.ColumnNumberToName(len(s.columns))
	style, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"3659D9"}}})
	if err != nil {
		return err
	}
	if err = f.SetCellStyle(sheet, "A4", end+"4", style); err != nil {
		return err
	}
	if err = f.SetColWidth(sheet, "A", end, 26); err != nil {
		return err
	}
	return f.Write(buf)
}
func (s reportSheet) pdf(buf *bytes.Buffer) error {
	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(12, 12, 12)
	pdf.SetAutoPageBreak(false, 12)
	pdf.AddUTF8FontFromBytes("Instrument", "", reportFont)
	pdf.SetFont("Instrument", "", 10)
	widths := make([]float64, len(s.columns))
	for i := range widths {
		widths[i] = 273 / float64(len(widths))
	}
	if s.columns[0] == "Pengajuan" {
		widths = []float64{38, 46, 56, 48, 50, 35}
		if len(s.columns) == 9 {
			widths = []float64{41, 35, 34, 28, 28, 23, 29, 29, 26}
		}
	}
	alignment := func(i int) string {
		if s.columns[0] == "Pengajuan" && i >= 6 {
			return "R"
		}
		return "L"
	}
	lineHeight := 4.4
	pdf.SetHeaderFunc(func() {
		pdf.SetTextColor(54, 89, 217)
		pdf.SetFontSize(10)
		pdf.CellFormat(0, 6, "PT Wulandari Bangun Laksana Tbk", "", 1, "L", false, 0, "")
		pdf.SetTextColor(23, 27, 36)
		pdf.SetFontSize(16)
		pdf.MultiCell(0, 7, s.title, "", "L", false)
		pdf.SetFontSize(9)
		pdf.CellFormat(0, 7, fmt.Sprintf("%s   ·   %d catatan   ·   Data simulasi", s.period, len(s.rows)), "", 1, "L", false, 0, "")
		pdf.SetFillColor(237, 241, 255)
		headerLines := 1
		headerCells := make([][]string, len(s.columns))
		for i, name := range s.columns {
			headerCells[i] = pdf.SplitText(name, widths[i]-2)
			headerLines = max(headerLines, len(headerCells[i]))
		}
		for line := 0; line < headerLines; line++ {
			for i, cell := range headerCells {
				value := ""
				if line < len(cell) {
					value = cell[line]
				}
				pdf.CellFormat(widths[i], 4.8, value, "", 0, alignment(i), true, 0, "")
			}
			pdf.Ln(4.8)
		}
		pdf.Ln(2)
	})
	pdf.SetFooterFunc(func() {
		pdf.SetY(-11)
		pdf.SetFontSize(8)
		pdf.CellFormat(0, 5, fmt.Sprintf("Halaman %d", pdf.PageNo()), "", 0, "R", false, 0, "")
	})
	pdf.AddPage()
	for _, row := range s.rows {
		cells := make([][]string, len(row))
		lines := 1
		for j, value := range row {
			cells[j] = pdf.SplitText(value, widths[j]-2)
			lines = max(lines, len(cells[j]))
		}
		if lines < 28 && pdf.GetY()+float64(lines)*lineHeight+2 > 193 {
			pdf.AddPage()
		}
		for line := 0; line < lines; line++ {
			if pdf.GetY()+lineHeight > 193 {
				pdf.AddPage()
			}
			for i, cell := range cells {
				value := ""
				if line < len(cell) {
					value = cell[line]
				}
				pdf.CellFormat(widths[i], lineHeight, value, "", 0, alignment(i), false, 0, "")
			}
			pdf.Ln(lineHeight)
		}
		pdf.Ln(1)
		pdf.SetDrawColor(229, 231, 236)
		pdf.Line(12, pdf.GetY(), 285, pdf.GetY())
		pdf.Ln(1)
	}
	return pdf.Output(buf)
}
