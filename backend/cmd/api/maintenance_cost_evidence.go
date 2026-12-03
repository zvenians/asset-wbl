package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strings"
)

func (a app) maintenanceCostEvidence(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id, cost := chi.URLParam(r, "id"), chi.URLParam(r, "cost")
	var input struct {
		Evidence string `json:"evidence_id"`
		Reason   string `json:"reason"`
	}
	if !disposalUUID.MatchString(id) || !disposalUUID.MatchString(cost) || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil || !disposalUUID.MatchString(input.Evidence) || len([]rune(strings.TrimSpace(input.Reason))) < 8 || len(input.Reason) > 2000 {
		fail(w, 422, "Pilih bukti dan isi alasan pelengkapan minimal 8 karakter")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var allowed bool
	if tx.QueryRow(r.Context(), `SELECT assignee_id=$2 AND approval_status='approved' AND status IN ('dikerjakan','verifikasi') FROM work_orders WHERE id=$1 FOR UPDATE`, id, who(r).ID).Scan(&allowed) != nil || !allowed {
		fail(w, 403, "Bukti biaya hanya dilengkapi teknisi pada pekerjaan yang masih aktif")
		return
	}
	var valid bool
	if tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM maintenance_evidence WHERE id=$1 AND work_order_id=$2 AND kind IN ('invoice','handover','other'))`, input.Evidence, id).Scan(&valid) != nil || !valid {
		fail(w, 422, "Bukti tidak sesuai pekerjaan")
		return
	}
	var previous *string
	if tx.QueryRow(r.Context(), `SELECT evidence_id FROM work_order_costs WHERE id=$1 AND work_order_id=$2 AND stage='actual' AND verified_at IS NULL FOR UPDATE`, cost, id).Scan(&previous) != nil {
		fail(w, 409, "Biaya tidak ditemukan atau telah diverifikasi")
		return
	}
	if _, err = tx.Exec(r.Context(), `UPDATE work_order_costs SET evidence_id=$2 WHERE id=$1`, cost, input.Evidence); err != nil {
		fail(w, 503, "Bukti biaya belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'cost_evidence','work_order',$2,jsonb_build_object('cost_id',$3::text,'before',$4::text,'after',$5::text,'reason',$6::text))`, who(r).ID, id, cost, previous, input.Evidence, input.Reason); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit bukti biaya belum tersimpan")
		return
	}
	respond(w, 200, map[string]string{"status": "linked"})
}
