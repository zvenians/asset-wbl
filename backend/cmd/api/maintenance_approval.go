package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strings"
)

func (a app) maintenanceAssignees(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var granted bool
	if a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM maintenance_responsibilities WHERE user_id=$1 AND capability='approve')`, who(r).ID).Scan(&granted) != nil || !granted {
		fail(w, 403, "Kewenangan persetujuan diperlukan")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id,full_name FROM users WHERE active AND role IN ('admin','staff') ORDER BY full_name`)
	if err != nil {
		fail(w, 503, "Petugas belum tersedia")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, name string
		if rows.Scan(&id, &name) != nil {
			fail(w, 503, "Petugas belum bisa dibaca")
			return
		}
		items = append(items, map[string]string{"id": id, "name": name})
	}
	if rows.Err() != nil {
		fail(w, 503, "Petugas belum lengkap")
		return
	}
	respond(w, 200, items)
}

func (a app) maintenanceApproval(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var input struct {
		Action   string `json:"action"`
		Note     string `json:"note"`
		Assignee string `json:"assignee_id"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil || len(input.Note) > 2000 {
		fail(w, 422, "Keputusan tidak valid")
		return
	}
	if input.Action != "approve" && input.Action != "reject" && input.Action != "revision" {
		fail(w, 422, "Tindakan tidak dikenal")
		return
	}
	if input.Action != "approve" && len([]rune(strings.TrimSpace(input.Note))) < 8 {
		fail(w, 422, "Tuliskan alasan minimal 8 karakter")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Pekerjaan tidak ditemukan")
		return
	}
	var status, approval string
	var owner *string
	var granted, hasDue bool
	err = tx.QueryRow(r.Context(), `SELECT status,approval_status,requested_by,wbl_maintenance_granted($2,asset_id,'approve'),due_on IS NOT NULL FROM work_orders WHERE id=$1 FOR UPDATE`, id, who(r).ID).Scan(&status, &approval, &owner, &granted, &hasDue)
	if err != nil {
		fail(w, 404, "Pekerjaan tidak ditemukan")
		return
	}
	if !granted || (owner != nil && *owner == who(r).ID) {
		fail(w, 403, "Persetujuan memerlukan Pengelola Aset berwenang yang bukan pemohon")
		return
	}
	if approval != "pending" || (status != "menunggu_persetujuan" && status != "terjadwal") {
		fail(w, 409, "Pengajuan tidak sedang menunggu persetujuan")
		return
	}
	next := map[string]string{"approve": "terjadwal", "reject": "ditolak", "revision": "perlu_revisi"}[input.Action]
	nextApproval := map[string]string{"approve": "approved", "reject": "rejected", "revision": "revision"}[input.Action]
	if input.Action == "approve" {
		if !hasDue {
			fail(w, 422, "Pemohon harus melengkapi target selesai sebelum pekerjaan disetujui")
			return
		}
		if !disposalUUID.MatchString(input.Assignee) {
			fail(w, 422, "Pilih teknisi yang bertugas")
			return
		}
		var valid bool
		if tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND active AND role IN ('admin','staff'))`, input.Assignee).Scan(&valid) != nil || !valid {
			fail(w, 422, "Teknisi tidak tersedia")
			return
		}
	}
	_, err = tx.Exec(r.Context(), `UPDATE work_orders SET approval_status=$2,status=$3,approved_by=CASE WHEN $2='approved' THEN $4::uuid ELSE NULL END,approved_at=CASE WHEN $2='approved' THEN now() ELSE NULL END,assignee_id=coalesce(nullif($5,'')::uuid,assignee_id) WHERE id=$1`, id, nextApproval, next, who(r).ID, input.Assignee)
	if err != nil {
		fail(w, 503, "Keputusan belum tersimpan")
		return
	}
	if input.Action == "approve" {
		// Start at the next date on the approved cadence without queuing missed cycles.
		if _, err = tx.Exec(r.Context(), `UPDATE maintenance_plans p SET active=true,title=w.title,
 next_due=coalesce(w.due_on+p.interval_days*(1+greatest(0,(now() AT TIME ZONE 'Asia/Makassar')::date-w.due_on)/p.interval_days),w.due_on),
 request_template=jsonb_build_object('scope',w.scope,'description',w.description,'priority',w.priority,'vendor',w.vendor)
 FROM work_orders w JOIN assets a ON a.id=w.asset_id
 WHERE w.id=$1 AND w.initial_plan_request AND p.id=w.plan_id AND (p.interval_days>0 OR p.interval_km>0) AND a.archived_at IS NULL`, id); err != nil {
			fail(w, 503, "Jadwal rutin belum tersimpan")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `UPDATE damage_reports r SET status=CASE $2::text WHEN 'approve' THEN 'terjadwal' WHEN 'reject' THEN 'ditolak' ELSE 'diterima' END FROM work_orders w WHERE w.id=$1 AND r.id=w.report_id`, id, input.Action); err != nil {
		fail(w, 503, "Perkembangan laporan belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO maintenance_events(work_order_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,$4,$5,$6)`, id, who(r).ID, input.Action, status, next, input.Note); err != nil {
		fail(w, 503, "Riwayat belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,$2,'work_order',$3,jsonb_build_object('from',$4::text,'to',$5::text,'note',$6::text))`, who(r).ID, input.Action, id, status, next, input.Note); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit keputusan belum tersimpan")
		return
	}
	respond(w, 200, map[string]string{"status": next})
}
