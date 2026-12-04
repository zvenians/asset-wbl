package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
	"strings"
)

func (a app) verificationTeam(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Sesi tidak ditemukan")
		return
	}
	if r.Method == http.MethodGet {
		var result json.RawMessage
		err := a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('lead',s.assignee,'items',coalesce((SELECT jsonb_agg(jsonb_build_object('id',x.id,'user_id',x.user_id,'name',u.full_name,'assigned_at',x.assigned_at,'revoked_at',x.revoked_at) ORDER BY x.assigned_at) FROM verification_assignments x JOIN users u ON u.id=x.user_id WHERE x.session_id=s.id),'[]')) FROM verification_sessions s WHERE s.id=$1 AND ($2='admin' OR wbl_verification_assigned($3,s.id))`, id, who(r).Role, who(r).ID).Scan(&result)
		if err != nil {
			fail(w, 404, "Sesi tidak ditemukan dalam lingkup Anda")
			return
		}
		respond(w, 200, result)
		return
	}
	if !adminOnly(w, r) {
		return
	}
	var input struct {
		Action string `json:"action"`
		User   string `json:"user_id"`
		Reason string `json:"reason"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || !disposalUUID.MatchString(input.User) || (input.Action != "add" && input.Action != "revoke") || len(strings.TrimSpace(input.Reason)) < 8 || len(input.Reason) > 2000 {
		fail(w, 422, "Pilih petugas, tindakan dan alasan minimal 8 karakter")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var status, lead, name string
	if tx.QueryRow(r.Context(), `SELECT status,assignee,name FROM verification_sessions WHERE id=$1 FOR UPDATE`, id).Scan(&status, &lead, &name) != nil {
		fail(w, 404, "Sesi tidak ditemukan")
		return
	}
	if status != "open" {
		fail(w, 409, "Tim hanya dapat diubah pada sesi terbuka")
		return
	}
	if input.User == lead {
		fail(w, 409, "Petugas utama dipertahankan untuk integritas penugasan awal")
		return
	}
	var assignment string
	if input.Action == "add" {
		err = tx.QueryRow(r.Context(), `INSERT INTO verification_assignments(session_id,user_id,assigned_by) SELECT $1,id,$3 FROM users WHERE id=$2 AND active AND role IN ('admin','staff') ON CONFLICT(session_id,user_id) WHERE revoked_at IS NULL DO NOTHING RETURNING id`, id, input.User, who(r).ID).Scan(&assignment)
	} else {
		err = tx.QueryRow(r.Context(), `UPDATE verification_assignments SET revoked_at=now(),revoked_by=$3 WHERE session_id=$1 AND user_id=$2 AND revoked_at IS NULL RETURNING id`, id, input.User, who(r).ID).Scan(&assignment)
	}
	if err != nil {
		fail(w, 409, "Penugasan tidak sesuai, sudah ada, atau petugas tidak aktif")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'assignment','verification',$2,jsonb_build_object('action',$3::text,'user_id',$4::text,'reason',$5::text))`, who(r).ID, id, input.Action, input.User, input.Reason); err != nil {
		fail(w, 503, "Riwayat penugasan belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `WITH n AS(INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id) VALUES($1,'verification-team:'||$2::text||':'||$3::text,'Perubahan tim stock opname',$4,'verification',$5) ON CONFLICT DO NOTHING RETURNING id) INSERT INTO email_deliveries(notification_id) SELECT id FROM n`, input.User, assignment, input.Action, name+" · "+map[string]string{"add": "Anda ditugaskan sebagai petugas pemeriksaan", "revoke": "Penugasan Anda telah dicabut"}[input.Action], id); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Penugasan belum tersimpan")
		return
	}
	respond(w, 200, map[string]string{"status": "saved"})
}
func (a app) verificationObservationHistory(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "item")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Observasi tidak ditemukan")
		return
	}
	var allowed bool
	if a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM verification_items i WHERE i.id=$1 AND ($2='admin' OR wbl_verification_assigned($3,i.session_id)))`, id, who(r).Role, who(r).ID).Scan(&allowed) != nil || !allowed {
		fail(w, 404, "Observasi tidak ditemukan dalam lingkup Anda")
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
	var result json.RawMessage
	err := a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('total',(SELECT count(*) FROM verification_observation_events WHERE item_id=$1),'page',$3::int,'items',coalesce((SELECT jsonb_agg(to_jsonb(x)) FROM(SELECT e.id,e.revision,u.full_name AS actor,e.before_values,e.after_values,e.created_at FROM verification_observation_events e JOIN users u ON u.id=e.actor_id WHERE e.item_id=$1 ORDER BY e.revision DESC LIMIT 25 OFFSET $2)x),'[]'))`, id, (page-1)*25, page).Scan(&result)
	if err != nil {
		fail(w, 503, "Histori observasi belum tersedia")
		return
	}
	respond(w, 200, result)
}
