package apiapp

import (
	"encoding/json"
	"net/http"
	"time"
)

func (a app) maintenanceCalendar(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	q := r.URL.Query()
	start, end := q.Get("start"), q.Get("end")
	if len(start) < 10 || len(end) < 10 {
		fail(w, 422, "Pilih rentang kalender")
		return
	}
	from, err := time.Parse("2006-01-02", start[:10])
	to, endErr := time.Parse("2006-01-02", end[:10])
	if err != nil || endErr != nil || !to.After(from) || to.Sub(from) > 370*24*time.Hour {
		fail(w, 422, "Rentang kalender maksimal satu tahun")
		return
	}
	var result json.RawMessage
	err = a.db.QueryRow(r.Context(), `WITH events AS (
 SELECT w.id::text,a.name||' · '||a.inventory_no AS title,w.due_on AS day,
 CASE WHEN w.plan_id IS NULL THEN 'corrective' ELSE 'preventive' END AS kind,w.status,b.name AS unit,coalesce(u.full_name,'Belum ditugaskan') AS technician
 FROM work_orders w JOIN assets a ON a.id=w.asset_id JOIN business_units b ON b.id=a.unit_id LEFT JOIN users u ON u.id=w.assignee_id
 WHERE strpos(lower(concat_ws(' ',a.name,a.inventory_no)),lower($8))>0 AND strpos(lower(coalesce(w.vendor,'')),lower($9))>0 AND strpos(lower(coalesce(u.full_name,'')),lower($10))>0 AND w.due_on>=$2::date AND w.due_on<$3::date AND ($4='' OR a.unit_id::text=$4) AND ($5='' OR w.status=$5)
 AND ($6='' OR w.assignee_id::text=$6) AND (w.requested_by=$1 OR w.assignee_id=$1 OR wbl_maintenance_granted($1,a.id,'approve') OR wbl_maintenance_granted($1,a.id,'verify'))
 UNION ALL
 SELECT 'plan:'||p.id,p.title||' · '||a.inventory_no,p.next_due,'preventive','rencana',b.name,'Belum ditugaskan'
 FROM maintenance_plans p JOIN assets a ON a.id=p.asset_id JOIN business_units b ON b.id=a.unit_id
 WHERE strpos(lower(concat_ws(' ',a.name,a.inventory_no)),lower($8))>0 AND strpos(lower(coalesce(p.request_template->>'vendor','')),lower($9))>0 AND $10='' AND p.active AND p.interval_km IS NULL AND a.archived_at IS NULL AND p.next_due>=$2::date AND p.next_due<$3::date AND ($4='' OR a.unit_id::text=$4)
 AND ($5='' OR $5='rencana') AND $6='' AND (wbl_maintenance_granted($1,a.id,'approve') OR wbl_maintenance_granted($1,a.id,'verify'))
 ) SELECT coalesce(json_agg(json_build_object('id',id,'title',title,'start',day,'allDay',true,'extendedProps',json_build_object('kind',kind,'status',status,'unit',unit,'technician',technician)) ORDER BY day,id),'[]'::json) FROM events WHERE $7='' OR kind=$7`, who(r).ID, from, to, q.Get("unit"), q.Get("status"), q.Get("technician"), q.Get("kind"), q.Get("asset_query"), q.Get("vendor"), q.Get("technician_name")).Scan(&result)
	if err != nil {
		fail(w, 503, "Kalender pemeliharaan belum tersedia")
		return
	}
	respond(w, 200, result)
}
