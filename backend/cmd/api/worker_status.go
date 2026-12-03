package apiapp

import (
	"encoding/json"
	"net/http"
	"strconv"
)

func (a app) workerStatus(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	if page > 100000 {
		fail(w, 422, "Halaman di luar batas")
		return
	}
	var data json.RawMessage
	err := a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('page',$1::integer,'total',(SELECT count(*) FROM worker_executions),'pending',(SELECT count(*) FROM email_deliveries WHERE status='pending'),'failed',(SELECT count(*) FROM email_deliveries WHERE status='failed'),'leased',(SELECT count(*) FROM email_deliveries WHERE status='sending'),'items',coalesce((SELECT jsonb_agg(to_jsonb(e) ORDER BY e.started_at DESC,e.id DESC) FROM (SELECT id,job,started_at,finished_at,status,error_code FROM worker_executions ORDER BY started_at DESC,id DESC LIMIT 25 OFFSET $2) e),'[]'))`, page, (page-1)*25).Scan(&data)
	if err != nil {
		fail(w, 503, "Monitoring worker belum tersedia")
		return
	}
	respond(w, 200, data)
}
