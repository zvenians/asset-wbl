package apiapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/xuri/excelize/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type registerColumn struct {
	Key, Label string
	Number     bool
}

func operationSource(kind string) (string, []registerColumn) {
	common := []registerColumn{{"inventory_no", "Inventaris", false}, {"asset", "Aset", false}, {"title", "Pekerjaan", false}, {"priority", "Prioritas", false}, {"status", "Tahap", false}, {"due_on", "Target selesai", false}, {"created_at", "Dibuat", false}}
	scope := `(w.requested_by=$2 OR w.assignee_id=$2 OR wbl_maintenance_granted($2,w.asset_id,'approve') OR wbl_maintenance_granted($2,w.asset_id,'verify'))`
	switch kind {
	case "disposal":
		financial := `($1='admin' OR 'account'=ANY(wbl_disposal_grants($2,a.id)))`
		proceeds := `(d.requested_by=$2::uuid OR ` + financial + `)`
		status := `CASE d.status WHEN 'draft' THEN 'Draf' WHEN 'submitted' THEN 'Menunggu pemeriksaan' WHEN 'accounting' THEN 'Peninjauan akuntansi' WHEN 'pending_approval' THEN 'Menunggu persetujuan' WHEN 'revision' THEN 'Perlu revisi' WHEN 'rejected' THEN 'Ditolak' WHEN 'approved' THEN 'Disetujui, belum direalisasi' WHEN 'completed' THEN 'Selesai' WHEN 'cancelled' THEN 'Dibatalkan' ELSE d.status END`
		return `SELECT d.id,a.name AS title,` + status + ` AS status,
 b.name AS unit,c.name AS category,coalesce(dept.name,'') AS department,a.location_id,d.created_at AS record_date,
 concat_ws(' ',d.request_no,a.inventory_no,a.name,d.reason,g.number) AS search_text,
 jsonb_build_object('id',d.id,'asset_id',a.id,'request_no',d.request_no,'inventory_no',a.inventory_no,'asset',a.name,'unit',b.name,'department',dept.name,'category',c.name,'status',d.status,'status_label',` + status + `,'reason',d.reason,'created_at',d.created_at,'group_no',g.number,
 'estimated_proceeds',CASE WHEN ` + proceeds + ` THEN d.estimated_proceeds::text END,
 'actual_proceeds',CASE WHEN ` + proceeds + ` THEN d.actual_proceeds::text END,
 'book_value',CASE WHEN ` + financial + ` THEN f.book_value::text END,
 'proceeds',CASE WHEN ` + financial + ` THEN f.proceeds::text END,
 'disposal_cost',CASE WHEN ` + financial + ` THEN f.costs::text END) AS data
 FROM disposal_requests d JOIN assets a ON a.id=d.asset_id JOIN business_units b ON b.id=a.unit_id JOIN categories c ON c.id=a.category_id
 LEFT JOIN departments dept ON dept.id=a.department_id LEFT JOIN disposal_groups g ON g.id=d.group_id
 LEFT JOIN disposal_financial_snapshots f ON f.request_id=d.id AND f.asset_id=a.id
 WHERE $1 IN ('admin','staff') AND wbl_asset_allowed($2,a.id,'asset_read') AND (d.status<>'draft' OR d.requested_by=$2::uuid)`, []registerColumn{{"request_no", "Nomor pengajuan", false}, {"id", "ID pengajuan", false}, {"inventory_no", "Inventaris", false}, {"asset", "Aset", false}, {"unit", "Unit bisnis", false}, {"department", "Departemen", false}, {"category", "Kategori", false}, {"status_label", "Tahap", false}, {"reason", "Alasan", false}, {"created_at", "Tanggal pengajuan", false}, {"estimated_proceeds", "Estimasi hasil", true}, {"actual_proceeds", "Hasil aktual", true}, {"book_value", "Nilai buku", true}, {"proceeds", "Hasil snapshot", true}, {"disposal_cost", "Biaya disposal", true}}
	case "maintenance-preventive", "maintenance-corrective", "maintenance-approvals":
		source, columns := operationSource("maintenance")
		condition := ` AND w.plan_id IS NOT NULL`
		if kind == "maintenance-corrective" {
			condition = ` AND w.report_id IS NOT NULL`
		}
		if kind == "maintenance-approvals" {
			condition = ` AND w.approval_status='pending' AND w.status='menunggu_persetujuan' AND w.requested_by IS DISTINCT FROM $2::uuid AND wbl_maintenance_granted($2,w.asset_id,'approve')`
		}
		return source + condition, columns
	case "users":
		return `SELECT u.id,u.full_name AS title,u.role AS category,CASE WHEN u.active THEN 'aktif' ELSE 'nonaktif' END AS status,''::text AS unit,''::text AS department,NULL::uuid AS location_id,u.created_at AS record_date,concat_ws(' ',u.full_name,u.email,u.role) AS search_text,jsonb_build_object('id',u.id,'name',u.full_name,'email',u.email,'role',u.role,'active',u.active,'created_at',u.created_at) AS data FROM users u WHERE $1='admin' AND $2::uuid IS NOT NULL`, []registerColumn{{"name", "Nama", false}, {"email", "Email", false}, {"role", "Peran", false}, {"active", "Aktif", false}, {"created_at", "Dibuat", false}}
	case "legal":
		return `SELECT r.id,a.name AS title,s.name AS status,bu.name AS unit,t.name AS category,coalesce(dept.name,'') AS department,a.location_id,r.created_at AS record_date,concat_ws(' ',a.name,a.inventory_no,r.reference,t.name,s.name,r.agency) AS search_text,
 to_jsonb(r)||jsonb_build_object('asset',a.name,'inventory_no',a.inventory_no,'unit',bu.name,'location',l.name,'owner',u.full_name,'type',t.name,'stage',s.name,
 'history',coalesce((SELECT jsonb_agg(jsonb_build_object('stage',st.name,'actor',usr.full_name,'note',e.note,'at',e.created_at) ORDER BY e.created_at,e.id) FROM property_legal_events e JOIN property_legal_stages st ON st.id=e.stage_id JOIN users usr ON usr.id=e.actor_id WHERE e.record_id=r.id),'[]'),
 'versions',coalesce((SELECT jsonb_agg(jsonb_build_object('id',v.id,'number',v.version_no,'name',v.filename) ORDER BY v.version_no DESC) FROM document_versions v WHERE v.document_id=r.document_id),'[]')) AS data
 FROM property_legal_records r JOIN assets a ON a.id=r.asset_id JOIN business_units bu ON bu.id=a.unit_id JOIN property_legal_types t ON t.id=r.type_id JOIN property_legal_stages s ON s.id=r.stage_id JOIN users u ON u.id=r.responsible LEFT JOIN departments dept ON dept.id=a.department_id LEFT JOIN locations l ON l.id=a.location_id WHERE $1='admin' AND $2::uuid IS NOT NULL`, []registerColumn{{"asset", "Properti", false}, {"inventory_no", "Inventaris", false}, {"type", "Jenis", false}, {"stage", "Tahap", false}, {"owner", "PIC", false}, {"deadline", "Tenggat", false}, {"expires_on", "Masa berlaku", false}}
	case "maintenance":
		return `SELECT w.id,a.name AS title,w.status,bu.name AS unit,c.name AS category,coalesce(d.name,'') AS department,a.location_id,w.created_at AS record_date,
 concat_ws(' ',a.name,a.inventory_no,w.title,w.diagnosis,w.vendor) AS search_text,
 jsonb_build_object('id',w.id,'asset_id',w.asset_id,'kind',CASE WHEN w.plan_id IS NOT NULL THEN 'preventive' ELSE 'corrective' END,'asset',a.name,'inventory_no',a.inventory_no,'title',w.title,'status',w.status,'unit',bu.name,'category',c.name,'priority',w.priority,'due_on',w.due_on,'created_at',w.created_at,'diagnosis',w.diagnosis,'action_taken',w.action_taken,'approval_status',w.approval_status,
 'can_approve',wbl_maintenance_granted($2,w.asset_id,'approve') AND w.requested_by IS DISTINCT FROM $2::uuid AND w.approval_status='pending' AND w.status IN ('menunggu_persetujuan','terjadwal'),
 'can_execute',w.assignee_id=$2::uuid AND w.approval_status='approved',
 'can_verify',wbl_maintenance_granted($2,w.asset_id,'verify') AND w.assignee_id IS DISTINCT FROM $2::uuid AND w.requested_by IS DISTINCT FROM $2::uuid AND w.approval_status='approved',
 'estimated_cost',w.estimated_cost::text,'actual_cost',w.actual_cost::text) AS data
 FROM work_orders w JOIN assets a ON a.id=w.asset_id JOIN business_units bu ON bu.id=a.unit_id JOIN categories c ON c.id=a.category_id LEFT JOIN departments d ON d.id=a.department_id WHERE ` + scope + ` AND $1::text<>''`, append(common, registerColumn{"estimated_cost", "Estimasi biaya", true}, registerColumn{"actual_cost", "Realisasi biaya", true})
	case "plans":
		return `SELECT p.id,p.title,CASE WHEN p.active THEN 'aktif' ELSE 'nonaktif' END AS status,bu.name AS unit,c.name AS category,coalesce(d.name,'') AS department,a.location_id,CASE WHEN p.interval_km IS NULL THEN p.next_due::timestamptz END AS record_date,
 concat_ws(' ',p.title,a.name,a.inventory_no) AS search_text,jsonb_build_object('id',p.id,'asset',a.name,'inventory_no',a.inventory_no,'title',p.title,'next_due',CASE WHEN p.interval_km IS NULL THEN p.next_due::text ELSE p.next_due_km::text||' km' END,'active',p.active,'status',CASE WHEN p.active THEN 'aktif' ELSE 'nonaktif' END,'unit',bu.name,'category',c.name) AS data
 FROM maintenance_plans p JOIN assets a ON a.id=p.asset_id JOIN business_units bu ON bu.id=a.unit_id JOIN categories c ON c.id=a.category_id LEFT JOIN departments d ON d.id=a.department_id WHERE (p.requested_by=$2 OR wbl_maintenance_granted($2,a.id,'approve') OR wbl_maintenance_granted($2,a.id,'verify')) AND $1::text<>''`, []registerColumn{{"title", "Pekerjaan", false}, {"asset", "Aset", false}, {"next_due", "Jadwal berikutnya", false}, {"status", "Status", false}}
	case "incidents":
		return `SELECT r.id,r.description AS title,r.status,coalesce(bu.name,'') AS unit,coalesce(c.name,'') AS category,coalesce(d.name,'') AS department,a.location_id,r.created_at AS record_date,
 concat_ws(' ',r.description,r.location_text,a.name,a.inventory_no) AS search_text,
 jsonb_build_object('id',r.id,'asset_id',r.asset_id,'asset',a.name,'reporter',u.full_name,'location',r.location_text,'description',r.description,'urgency',r.urgency,'status',r.status,'created_at',r.created_at,'incident_type',r.incident_type,'has_photo',EXISTS(SELECT 1 FROM report_photos p WHERE p.report_id=r.id)) AS data
 FROM damage_reports r JOIN users u ON u.id=r.reporter_id LEFT JOIN assets a ON a.id=r.asset_id LEFT JOIN business_units bu ON bu.id=a.unit_id LEFT JOIN categories c ON c.id=a.category_id LEFT JOIN departments d ON d.id=a.department_id WHERE $1 IN ('admin','staff') AND ($1='admin' OR (a.id IS NOT NULL AND wbl_asset_allowed($2,a.id,'asset_read')) OR r.reporter_id=$2)`, []registerColumn{{"reporter", "Pelapor", false}, {"asset", "Aset", false}, {"description", "Kejadian", false}, {"urgency", "Urgensi", false}, {"status", "Tahap", false}, {"created_at", "Dilaporkan", false}}
	case "notifications":
		return `SELECT n.id,n.title,CASE WHEN n.read_at IS NULL THEN 'unread' ELSE 'read' END AS status,''::text AS unit,''::text AS category,''::text AS department,NULL::uuid AS location_id,n.created_at AS record_date,concat_ws(' ',n.title,n.body) AS search_text,
 jsonb_build_object('id',n.id,'title',n.title,'body',n.body,'read_at',n.read_at,'created_at',n.created_at,'status',CASE WHEN n.read_at IS NULL THEN 'unread' ELSE 'read' END) AS data FROM notifications n WHERE recipient_id=$2 AND wbl_notification_allowed($2,n.id) AND $1::text<>''`, []registerColumn{{"title", "Pemberitahuan", false}, {"body", "Isi", false}, {"status", "Status", false}, {"created_at", "Diterima", false}}
	}
	return operationalReportSource(kind)
}
func (a app) operationRegister(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	kind := chi.URLParam(r, "kind")
	if financialRegister(kind) && !adminOnly(w, r) {
		return
	}
	source, columns := operationSource(kind)
	if source == "" {
		fail(w, 404, "Register tidak tersedia")
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	if page > 100000 {
		fail(w, 422, "Halaman di luar batas")
		return
	}
	size, _ := strconv.Atoi(q.Get("page_size"))
	if size != 10 && size != 25 && size != 50 && size != 100 {
		size = 25
	}
	if len(q.Get("q")) > 200 {
		fail(w, 422, "Pencarian terlalu panjang")
		return
	}
	for _, key := range []string{"from", "to"} {
		if q.Get(key) != "" {
			if _, err := time.Parse(time.DateOnly, q.Get(key)); err != nil {
				fail(w, 422, "Tanggal filter tidak valid")
				return
			}
		}
	}
	if q.Get("from") != "" && q.Get("to") != "" && q.Get("from") > q.Get("to") {
		fail(w, 422, "Rentang tanggal tidak valid")
		return
	}
	period := q.Get("period")
	if period == "" {
		period = time.Now().In(time.FixedZone("Asia/Makassar", 8*3600)).Format("2006-01")
	}
	month, err := time.Parse("2006-01", period)
	if err != nil || month.Year() < 1900 || month.Year() > 2200 {
		fail(w, 422, "Periode kalkulasi tidak valid")
		return
	}
	if q.Get("location_id") != "" && !disposalUUID.MatchString(q.Get("location_id")) {
		fail(w, 422, "Lokasi tidak valid")
		return
	}
	sort := q.Get("sort")
	direction := "ASC"
	if strings.HasPrefix(sort, "-") {
		direction = "DESC"
		sort = strings.TrimPrefix(sort, "-")
	}
	if sort == "" {
		sort = "record_date"
		direction = "DESC"
	}
	if !map[string]bool{"title": true, "status": true, "unit": true, "category": true, "record_date": true}[sort] {
		fail(w, 422, "Kolom pengurutan tidak tersedia")
		return
	}
	ids := q["id"]
	if ids == nil {
		ids = []string{}
	}
	if len(ids) > 1000 {
		fail(w, 422, "Maksimal 1.000 record terpilih")
		return
	}
	for _, id := range ids {
		if !disposalUUID.MatchString(id) {
			fail(w, 422, "ID pilihan tidak valid")
			return
		}
	}
	filter := ` FROM records WHERE ($3='' OR search_text ILIKE '%'||$3||'%') AND ($4='' OR unit=$4) AND ($5='' OR status=$5) AND ($6='' OR category=$6) AND ($7='' OR department=$7) AND ($8='' OR (record_date AT TIME ZONE 'Asia/Makassar')::date>=nullif($8,'')::date) AND ($9='' OR (record_date AT TIME ZONE 'Asia/Makassar')::date<=nullif($9,'')::date) AND ($10='' OR location_id IN (WITH RECURSIVE tree(id) AS(SELECT nullif($10,'')::uuid UNION SELECT l.id FROM locations l JOIN tree ON l.parent_id=tree.id) SELECT id FROM tree)) AND (cardinality($11::uuid[])=0 OR id=ANY($11::uuid[])) AND $12::date IS NOT NULL`
	args := []any{who(r).Role, who(r).ID, q.Get("q"), q.Get("unit"), q.Get("status"), q.Get("category"), q.Get("department"), q.Get("from"), q.Get("to"), q.Get("location_id"), ids, month}
	if who(r).Role != "admin" && kind != "disposal" {
		visible := []registerColumn{}
		for _, column := range columns {
			if column.Key != "purchase_cost" && column.Key != "book_value" && column.Key != "proceeds" && column.Key != "disposal_cost" {
				visible = append(visible, column)
			}
		}
		columns = visible
	}
	order := ` ORDER BY ` + sort + ` ` + direction + ` NULLS LAST,id`
	if q.Get("format") == "pdf" {
		rows, err := a.db.Query(r.Context(), `WITH records AS (`+source+`) SELECT data`+filter+order, args...)
		if err != nil {
			fail(w, 503, "Laporan belum tersedia")
			return
		}
		defer rows.Close()
		sheet := reportSheet{title: "Laporan operasional", period: "Periode kalkulasi " + period + " · Tanggal " + q.Get("from") + " / " + q.Get("to")}
		for _, definition := range operationalReports {
			if definition.Kind == kind {
				sheet.title = definition.Name
			}
		}
		for _, column := range columns {
			sheet.columns = append(sheet.columns, column.Label)
		}
		for rows.Next() {
			var raw []byte
			if rows.Scan(&raw) != nil {
				fail(w, 503, "Baris laporan belum tersedia")
				return
			}
			var record map[string]any
			if json.Unmarshal(raw, &record) != nil {
				fail(w, 503, "Isi laporan tidak valid")
				return
			}
			line := []string{}
			for _, column := range columns {
				value := ""
				if record[column.Key] != nil {
					value = fmt.Sprint(record[column.Key])
				}
				line = append(line, value)
			}
			sheet.rows = append(sheet.rows, line)
			if len(sheet.rows) > 10000 {
				fail(w, 413, "PDF melebihi 10.000 record. Persempit filter atau gunakan XLSX")
				return
			}
		}
		if rows.Err() != nil {
			fail(w, 503, "Laporan belum lengkap")
			return
		}
		var buffer bytes.Buffer
		if sheet.pdf(&buffer) != nil {
			fail(w, 503, "PDF belum dapat dibuat")
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="wbl-`+kind+`.pdf"`)
		w.Write(buffer.Bytes())
		return
	}
	if q.Get("format") == "xlsx" {
		rows, err := a.db.Query(r.Context(), `WITH records AS (`+source+`) SELECT data`+filter+order, args...)
		if err != nil {
			fail(w, 503, "Ekspor belum tersedia")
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
		headers := []any{}
		for _, column := range columns {
			headers = append(headers, column.Label)
		}
		if stream.SetRow("A1", headers) != nil {
			fail(w, 503, "Header ekspor gagal")
			return
		}
		index := 2
		for rows.Next() {
			var raw []byte
			if rows.Scan(&raw) != nil {
				fail(w, 503, "Baris ekspor gagal")
				return
			}
			var record map[string]any
			if json.Unmarshal(raw, &record) != nil {
				fail(w, 503, "Data ekspor gagal")
				return
			}
			values := []any{}
			for _, column := range columns {
				value := record[column.Key]
				if column.Number && value != nil {
					number, err := strconv.ParseFloat(value.(string), 64)
					if err != nil {
						fail(w, 503, "Nilai ekspor tidak valid")
						return
					}
					value = number
				}
				values = append(values, value)
			}
			if index > 1048576 {
				fail(w, 413, "Hasil melebihi kapasitas XLSX. Persempit filter")
				return
			}
			cell, _ := excelize.CoordinatesToCellName(1, index)
			if stream.SetRow(cell, values) != nil {
				fail(w, 503, "Penulisan ekspor gagal")
				return
			}
			index++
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
		w.Header().Set("Content-Disposition", `attachment; filename="wbl-`+kind+`.xlsx"`)
		w.Write(buffer.Bytes())
		return
	}
	var data json.RawMessage
	err = a.db.QueryRow(r.Context(), `WITH records AS (`+source+`),filtered AS (SELECT *`+filter+`),selected AS (SELECT * FROM filtered`+order+` LIMIT $13 OFFSET $14) SELECT jsonb_build_object('total',(SELECT count(*) FROM filtered),'page',$15::integer,'page_size',$13::integer,'facets',jsonb_build_object('unit',(SELECT coalesce(jsonb_agg(DISTINCT unit) FILTER(WHERE unit<>''),'[]') FROM records),'category',(SELECT coalesce(jsonb_agg(DISTINCT category) FILTER(WHERE category<>''),'[]') FROM records),'department',(SELECT coalesce(jsonb_agg(DISTINCT department) FILTER(WHERE department<>''),'[]') FROM records),'status',(SELECT coalesce(jsonb_agg(DISTINCT status),'[]') FROM records)),'items',coalesce((SELECT jsonb_agg(data||jsonb_build_object('id',id)`+order+`) FROM selected),'[]'))`, append(args, size, (page-1)*size, page)...).Scan(&data)
	if err != nil {
		fail(w, 503, "Register belum tersedia")
		return
	}
	respond(w, 200, data)
}
