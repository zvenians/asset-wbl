package apiapp

import (
	"net/http"
	"time"
)

type activityMonth struct {
	Month     string `json:"month"`
	Additions int    `json:"additions"`
	Disposals int    `json:"disposals"`
}

// Dates apply to acquisition and effective disposal separately. Classification
// filters describe the current asset register, including archived assets.
func (a app) assetActivity(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	start, end, valid := dashboardDates(r)
	if !valid {
		fail(w, 422, "Periksa rentang tanggal.")
		return
	}
	args := append(dashboardDimensions(r), start, end)
	rows, err := a.db.Query(r.Context(), dashboardScope+`, events AS (
 SELECT acquired_on AS day,false AS disposal FROM scope
 UNION ALL SELECT d.effective_on,true FROM disposal_requests d JOIN scope s ON s.id=d.asset_id WHERE d.status='completed'
 ), monthly AS (SELECT date_trunc('month',day)::date AS month,count(*) FILTER(WHERE NOT disposal) AS additions,count(*) FILTER(WHERE disposal) AS disposals FROM events
 WHERE day IS NOT NULL AND (nullif($8,'') IS NULL OR day>=nullif($8,'')::date) AND (nullif($9,'') IS NULL OR day<=nullif($9,'')::date) GROUP BY 1),
 bounds AS (SELECT coalesce(date_trunc('month',nullif($8,'')::date),min(month)) AS first_month,coalesce(date_trunc('month',nullif($9,'')::date),max(month)) AS last_month FROM monthly)
 SELECT to_char(series.month,'YYYY-MM'),coalesce(m.additions,0),coalesce(m.disposals,0)
 FROM bounds CROSS JOIN LATERAL generate_series(first_month,last_month,interval '1 month') series(month)
 LEFT JOIN monthly m ON m.month=series.month ORDER BY series.month`, args...)

	if err != nil {
		fail(w, 503, "Riwayat aset belum bisa dimuat.")
		return
	}
	defer rows.Close()
	result := []activityMonth{}
	for rows.Next() {
		var item activityMonth
		if err := rows.Scan(&item.Month, &item.Additions, &item.Disposals); err != nil {
			fail(w, 503, "Riwayat aset belum bisa dibaca.")
			return
		}
		result = append(result, item)
	}
	if rows.Err() != nil {
		fail(w, 503, "Riwayat aset belum bisa dibaca.")
		return
	}
	respond(w, 200, result)
}

const dashboardScope = `WITH scope AS MATERIALIZED (
 SELECT a.*,c.kind,c.name AS category_name,b.name AS unit_name
 FROM assets a JOIN categories c ON c.id=a.category_id JOIN business_units b ON b.id=a.unit_id
 WHERE ($1='' OR a.unit_id::text=$1) AND ($2='' OR a.category_id::text=$2)
 AND ($3='' OR a.condition=$3) AND ($4='' OR a.usage_status=$4)
 AND ($5='' OR a.department_id::text=$5) AND ($6='' OR a.location_id IN(WITH RECURSIVE tree AS(SELECT id FROM locations WHERE id::text=$6 UNION SELECT l.id FROM locations l JOIN tree t ON l.parent_id=t.id) SELECT id FROM tree)) AND wbl_asset_allowed($7,a.id,'asset_read')
 )`

func dashboardDimensions(r *http.Request) []any {
	q := r.URL.Query()
	return []any{q.Get("unit"), q.Get("category"), q.Get("condition"), q.Get("status"), q.Get("department"), q.Get("location"), who(r).ID}
}

func dashboardDates(r *http.Request) (string, string, bool) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	for _, value := range []string{from, to} {
		if value != "" {
			if _, err := time.Parse(time.DateOnly, value); err != nil {
				return "", "", false
			}
		}
	}
	return from, to, to == "" || from == "" || from <= to
}

func (a app) dashboard(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	from, to, ok := dashboardDates(r)
	if !ok {
		fail(w, 422, "Periksa rentang tanggal.")
		return
	}
	dimensions := dashboardDimensions(r)
	hasFilter := false
	for _, value := range dimensions[:6] {
		if value != "" {
			hasFilter = true
		}
	}
	args := append(dimensions, who(r).Role, hasFilter, from, to, who(r).ID)
	const query = dashboardScope + `, active AS MATERIALIZED(SELECT * FROM scope WHERE archived_at IS NULL),
 groups AS (SELECT kind,unit_name,condition,category_name,count(*) AS count FROM active GROUP BY GROUPING SETS((kind),(unit_name),(condition),(category_name))),
 recent AS (SELECT action,entity_type AS entity,created_at AS at FROM audit_log log
 WHERE (($8='admin' AND NOT $9) OR (entity_type='asset' AND EXISTS(SELECT 1 FROM scope s WHERE s.id=log.entity_id)) OR (entity_type='work_order' AND EXISTS(SELECT 1 FROM work_orders w JOIN scope s ON s.id=w.asset_id WHERE w.id=log.entity_id)) OR (entity_type='document' AND NOT $9 AND wbl_document_allowed($12,log.entity_id,'asset_read')))
 AND (nullif($10,'') IS NULL OR created_at>=(nullif($10,'')::date::timestamp AT TIME ZONE 'Asia/Makassar'))
 AND (nullif($11,'') IS NULL OR created_at<((nullif($11,'')::date+1)::timestamp AT TIME ZONE 'Asia/Makassar'))
 ORDER BY created_at DESC LIMIT 6)
 SELECT jsonb_build_object(
 'simulation',true,'total_assets',(SELECT count(*) FROM active),'vehicles',(SELECT count(*) FROM active WHERE kind='vehicle'),
 'verification_expected',(SELECT count(*) FROM verification_items i JOIN verification_sessions vs ON vs.id=i.session_id JOIN scope s ON s.id=i.asset_id WHERE vs.status<>'closed' AND ($8='admin' OR wbl_verification_assigned($12,vs.id))),
 'verification_done',(SELECT count(i.result) FROM verification_items i JOIN verification_sessions vs ON vs.id=i.session_id JOIN scope s ON s.id=i.asset_id WHERE vs.status<>'closed' AND ($8='admin' OR wbl_verification_assigned($12,vs.id))),
 'open_work_orders',(SELECT count(*) FROM work_orders w JOIN active s ON s.id=w.asset_id WHERE w.status NOT IN ('selesai','ditolak','dibatalkan') AND ($8='admin' OR w.requested_by=$12 OR w.assignee_id=$12 OR wbl_maintenance_granted($12,w.asset_id,'approve') OR wbl_maintenance_granted($12,w.asset_id,'verify'))),
 'open_reports',(SELECT count(*) FROM damage_reports d WHERE status='baru' AND (($8='admin' AND NOT $9) OR EXISTS(SELECT 1 FROM scope s WHERE s.id=d.asset_id) OR d.reporter_id=$12)),
 'due_plans',(SELECT count(*) FROM maintenance_plans p JOIN active s ON s.id=p.asset_id WHERE p.active AND p.interval_km IS NULL AND p.next_due<=(now() AT TIME ZONE 'Asia/Makassar')::date+30),
 'due_vehicles',(SELECT count(*) FROM vehicles v JOIN active s ON s.id=v.asset_id WHERE least(v.annual_due,v.five_year_due)<=(now() AT TIME ZONE 'Asia/Makassar')::date+30),
 'due_documents',(SELECT count(*) FROM documents d WHERE (d.sensitivity='internal' OR $8='admin') AND wbl_document_allowed($12,d.id,'asset_read') AND expires_on<=(now() AT TIME ZONE 'Asia/Makassar')::date+30
 AND (NOT $9 OR EXISTS(SELECT 1 FROM asset_documents ad JOIN scope s ON s.id=ad.asset_id WHERE ad.document_id=d.id))),
 'pending_disposals',(SELECT count(*) FROM disposal_requests d JOIN scope s ON s.id=d.asset_id WHERE d.status IN ('submitted','revision','accounting','pending_approval')),
 'approved_disposals',(SELECT count(*) FROM disposal_requests d JOIN scope s ON s.id=d.asset_id WHERE d.status='approved'),
 'completed_disposals',(SELECT count(*) FROM disposal_requests d JOIN scope s ON s.id=d.asset_id WHERE d.status='completed'),
 'activity',coalesce((SELECT jsonb_agg(to_jsonb(recent) ORDER BY at DESC) FROM recent),'[]'),
 'kinds',coalesce((SELECT jsonb_agg(jsonb_build_object('name',kind,'count',count) ORDER BY count DESC,kind) FROM groups WHERE kind IS NOT NULL),'[]'),
 'conditions',coalesce((SELECT jsonb_agg(jsonb_build_object('name',condition,'count',count) ORDER BY count DESC,condition) FROM groups WHERE condition IS NOT NULL),'[]'),
 'units',coalesce((SELECT jsonb_agg(jsonb_build_object('name',unit_name,'count',count) ORDER BY count DESC,unit_name) FROM groups WHERE unit_name IS NOT NULL),'[]'),
 'categories',coalesce((SELECT jsonb_agg(jsonb_build_object('name',category_name,'count',count) ORDER BY count DESC,category_name) FROM groups WHERE category_name IS NOT NULL),'[]'))
 `
	var result map[string]any
	if err := a.db.QueryRow(r.Context(), query, args...).Scan(&result); err != nil {
		fail(w, 503, "Ringkasan belum dapat dimuat.")
		return
	}
	if who(r).Role == "admin" {
		period := time.Now().In(time.FixedZone("WITA", 8*3600)).Format("2006-01")
		if to != "" {
			period = to[:7]
		}
		var cost, book, accumulated *string
		var coverage int
		err := a.db.QueryRow(r.Context(), dashboardScope+` SELECT (SELECT sum(f.purchase_cost)::text FROM scope s CROSS JOIN LATERAL wbl_financial_profile(s.id,$8::date) f WHERE s.archived_at IS NULL),
  sum(m.closing_value)::text,sum(m.accumulated)::text,count(m.closing_value)
  FROM wbl_asset_movement($8::date) m JOIN scope s ON s.id=m.asset_id`, append(dimensions, period+"-01")...).Scan(&cost, &book, &accumulated, &coverage)
		if err != nil {
			fail(w, 503, "Saldo penyusutan belum tersedia.")
			return
		}
		result["purchase_cost"] = cost
		result["book_value"] = book
		result["accumulated_depreciation"] = accumulated
		result["financial_coverage"] = coverage
		result["financial_period"] = period
	}
	respond(w, 200, result)
}
