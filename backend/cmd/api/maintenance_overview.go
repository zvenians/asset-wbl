package apiapp

import (
	"encoding/json"
	"net/http"
)

func (a app) maintenanceOverview(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var result json.RawMessage
	err := a.db.QueryRow(r.Context(), `WITH scope AS MATERIALIZED(SELECT w.* FROM work_orders w WHERE w.requested_by=$1 OR w.assignee_id=$1 OR wbl_maintenance_granted($1,w.asset_id,'approve') OR wbl_maintenance_granted($1,w.asset_id,'verify'))
 SELECT jsonb_build_object('open',count(*) FILTER(WHERE status NOT IN ('selesai','ditolak','dibatalkan')),'pending',count(*) FILTER(WHERE approval_status='pending' AND status NOT IN ('dibatalkan','ditolak')),'verification',count(*) FILTER(WHERE status='verifikasi'),'completed',count(*) FILTER(WHERE status='selesai'),
 'overdue',count(*) FILTER(WHERE due_on<(now() AT TIME ZONE 'Asia/Makassar')::date AND status NOT IN ('selesai','ditolak','dibatalkan')),
 'verified_cost_year',(SELECT coalesce(sum(c.subtotal),0)::text FROM work_order_costs c JOIN scope s ON s.id=c.work_order_id WHERE c.stage='actual' AND c.verified_at IS NOT NULL AND extract(year FROM c.verified_at AT TIME ZONE 'Asia/Makassar')=extract(year FROM now() AT TIME ZONE 'Asia/Makassar')),
 'attention',coalesce((SELECT jsonb_agg(to_jsonb(x)) FROM(SELECT s.id,s.title,a.name AS asset,a.inventory_no,s.due_on,s.status,s.priority FROM scope s JOIN assets a ON a.id=s.asset_id WHERE s.status NOT IN ('selesai','ditolak','dibatalkan') ORDER BY CASE s.priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 ELSE 2 END,s.due_on NULLS LAST,s.id LIMIT 8)x),'[]')) FROM scope`, who(r).ID).Scan(&result)
	if err != nil {
		fail(w, 503, "Ringkasan maintenance belum tersedia")
		return
	}
	respond(w, 200, result)
}
