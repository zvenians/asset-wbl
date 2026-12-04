package apiapp

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

func (a app) maintenanceReportOptions(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	query := r.URL.Query()
	asset := query.Get("asset_id")
	search := strings.TrimSpace(query.Get("q"))
	page, _ := strconv.Atoi(query.Get("page"))
	if page < 1 {
		page = 1
	}
	if !disposalUUID.MatchString(asset) || len(search) > 200 || page > 100000 {
		fail(w, 422, "Pilih aset dan pencarian laporan yang valid")
		return
	}
	var result json.RawMessage
	err := a.db.QueryRow(r.Context(), `WITH reports AS (SELECT r.id,r.asset_id,r.description,r.incident_type,r.status,r.created_at FROM damage_reports r WHERE r.asset_id=$1 AND r.incident_type='damage' AND r.status IN ('baru','diterima') AND NOT EXISTS(SELECT 1 FROM work_orders w WHERE w.report_id=r.id) AND ($2='' OR r.description ILIKE '%'||$2||'%')),selected AS (SELECT * FROM reports ORDER BY created_at DESC,id LIMIT 25 OFFSET $3) SELECT jsonb_build_object('items',coalesce((SELECT jsonb_agg(to_jsonb(s) ORDER BY s.created_at DESC,s.id) FROM selected s),'[]'),'total',(SELECT count(*) FROM reports),'page',$4::integer,'page_size',25)`, asset, search, (page-1)*25, page).Scan(&result)
	if err != nil {
		fail(w, 503, "Pilihan laporan belum tersedia")
		return
	}
	respond(w, 200, result)
}
