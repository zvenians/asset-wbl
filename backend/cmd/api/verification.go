package apiapp

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

func registerVerification(r chi.Router, a app) {
	r.Get("/api/v1/verification/items/{item}/photos", a.verificationPhotos)
	r.Post("/api/v1/verification/items/{item}/photos", a.verificationPhotos)
	r.Get("/api/v1/verification/items/{item}/photos/{photo}", a.verificationPhotos)
	r.Get("/api/v1/verification/sessions", a.verificationSessions)
	r.Post("/api/v1/verification/sessions", a.startVerification)
	r.Get("/api/v1/verification/sessions/{id}", a.verificationDetail)
	r.Get("/api/v1/verification/sessions/{id}/assignments", a.verificationTeam)
	r.Post("/api/v1/verification/sessions/{id}/assignments", a.verificationTeam)
	r.Get("/api/v1/verification/items/{item}/history", a.verificationObservationHistory)
	r.Get("/api/v1/verification/sessions/{id}/reconciliations", a.verificationReconciliations)
	r.Post("/api/v1/verification/sessions/{id}/reconciliations", a.verificationReconciliations)
	r.Post("/api/v1/verification/reconciliations/{request}/decision", a.decideVerificationReconciliation)
	r.Put("/api/v1/verification/sessions/{id}/observation", a.recordObservation)
	r.Post("/api/v1/verification/sessions/{id}/transition", a.reviewVerification)
}

const verificationTotals = `count(i.id) FILTER(WHERE i.asset_id IS NOT NULL) AS expected,
 count(i.result) FILTER(WHERE i.asset_id IS NOT NULL) AS verified,count(i.id) FILTER(WHERE i.result='missing') AS missing,
 count(i.id) FILTER(WHERE i.result='location') AS location_discrepancies,count(i.id) FILTER(WHERE i.result='condition') AS condition_discrepancies`

func (a app) verificationSessions(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var list json.RawMessage
	err := a.db.QueryRow(r.Context(), `SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY x.created_at DESC),'[]') FROM
 (SELECT s.id,s.name,s.status,s.starts_on,s.due_on,s.created_at,s.assignee,wbl_verification_assigned($2,s.id) AS can_record,($1='admin' AND NOT wbl_verification_participant($2,s.id)) AS can_review,(SELECT string_agg(team.full_name,', ' ORDER BY team.full_name) FROM users team WHERE team.id=s.assignee OR EXISTS(SELECT 1 FROM verification_assignments x WHERE x.session_id=s.id AND x.user_id=team.id AND x.revoked_at IS NULL)) AS assigned_name,b.name AS unit,`+verificationTotals+`
 FROM verification_sessions s JOIN users u ON u.id=s.assignee JOIN business_units b ON b.id=s.unit_id
 LEFT JOIN verification_items i ON i.session_id=s.id WHERE $1='admin' OR wbl_verification_assigned($2,s.id) GROUP BY s.id,u.full_name,b.name) x`, who(r).Role, who(r).ID).Scan(&list)
	if err != nil {
		fail(w, 503, "Daftar sesi belum tersedia.")
		return
	}
	respond(w, 200, list)
}
func (a app) startVerification(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var q struct{ Name, Unit, Location, Assignee, Start, Due string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&q) != nil || !disposalUUID.MatchString(q.Unit) || !disposalUUID.MatchString(q.Assignee) || (q.Location != "" && !disposalUUID.MatchString(q.Location)) {
		fail(w, 422, "Periksa unit, lokasi dan petugas.")
		return
	}
	if _, err := time.Parse(time.DateOnly, q.Start); err != nil {
		fail(w, 422, "Tanggal mulai tidak valid.")
		return
	}
	if _, err := time.Parse(time.DateOnly, q.Due); err != nil || q.Due < q.Start {
		fail(w, 422, "Batas waktu tidak valid.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia.")
		return
	}
	defer tx.Rollback(r.Context())
	var id string
	err = tx.QueryRow(r.Context(), `INSERT INTO verification_sessions(name,unit_id,location_id,assignee,created_by,starts_on,due_on)
 SELECT $1,$2,nullif($3,'')::uuid,u.id,$5,$6,$7 FROM users u WHERE u.id=$4 AND u.active AND u.role IN ('admin','staff')
 AND ($3='' OR EXISTS(SELECT 1 FROM locations WHERE id=nullif($3,'')::uuid AND unit_id=$2)) RETURNING id`, strings.TrimSpace(q.Name), q.Unit, q.Location, q.Assignee, who(r).ID, q.Start, q.Due).Scan(&id)
	if err != nil {
		fail(w, 422, "Nama, lingkup atau petugas tidak sesuai.")
		return
	}
	tag, err := tx.Exec(r.Context(), `WITH RECURSIVE tree AS (SELECT id FROM locations WHERE id=nullif($3,'')::uuid UNION SELECT l.id FROM locations l JOIN tree t ON t.id=l.parent_id)
 INSERT INTO verification_items(session_id,asset_id,inventory_no,name,expected_location,expected_condition)
 SELECT $1,a.id,a.inventory_no,a.name,l.name,a.condition FROM assets a LEFT JOIN locations l ON l.id=a.location_id
 WHERE a.archived_at IS NULL AND a.unit_id=$2 AND ($3='' OR a.location_id IN(SELECT id FROM tree))`, id, q.Unit, q.Location)
	if err != nil {
		fail(w, 503, "Daftar aset belum dapat dibekukan.")
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 422, "Tidak ada aset aktif pada lingkup ini.")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO verification_assignments(session_id,user_id,assigned_by) VALUES($1,$2,$3)`, id, q.Assignee, who(r).ID); err != nil {
		fail(w, 503, "Penugasan utama belum tersimpan")
		return
	}
	_, err = tx.Exec(r.Context(), `WITH n AS (INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id)
 VALUES($1,'verification:'||$2::text,'Penugasan stock opname',$3,'verification',$2::uuid) RETURNING id)
 INSERT INTO email_deliveries(notification_id) SELECT id FROM n`, q.Assignee, id, q.Name)
	if err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Sesi belum tersimpan.")
		return
	}
	respond(w, 201, map[string]any{"id": id, "expected": tag.RowsAffected()})
}
func (a app) verificationDetail(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var data json.RawMessage
	err := a.db.QueryRow(r.Context(), `SELECT to_jsonb(s)||jsonb_build_object('can_record',wbl_verification_assigned($3,s.id),'progress_by_location',coalesce((SELECT jsonb_agg(to_jsonb(p)) FROM(SELECT coalesce(expected_location,'Belum tercatat') AS location,count(*) AS total,count(result) AS verified FROM verification_items WHERE session_id=s.id GROUP BY expected_location ORDER BY expected_location)p),'[]'),'items',coalesce((SELECT jsonb_agg(to_jsonb(i)||jsonb_build_object('photo_count',(SELECT count(*) FROM verification_photos p WHERE p.item_id=i.id)) ORDER BY i.inventory_no) FROM verification_items i WHERE i.session_id=s.id),'[]'))
 FROM verification_sessions s WHERE s.id=$1 AND ($2='admin' OR wbl_verification_assigned($3,s.id))`, chi.URLParam(r, "id"), who(r).Role, who(r).ID).Scan(&data)
	if err != nil {
		fail(w, 404, "Sesi tidak ditemukan.")
		return
	}
	respond(w, 200, data)
}
func (a app) recordObservation(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var q struct {
		Inventory, Name, Location, Condition, Custodian, Notes, Result string
		ExpectedRevision                                               *int `json:"expected_revision"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&q) != nil {
		fail(w, 422, "Hasil pemeriksaan tidak valid.")
		return
	}
	q.Inventory = strings.TrimSpace(strings.TrimPrefix(q.Inventory, "WBL-ASSET:"))
	if q.Inventory == "" || len(q.Inventory) > 120 || len(q.Notes) > 2000 || (q.Result != "match" && strings.TrimSpace(q.Notes) == "") || (q.Result == "location" && strings.TrimSpace(q.Location) == "") || (q.Result == "condition" && strings.TrimSpace(q.Condition) == "") {
		fail(w, 422, "Isi nomor dan rincian selisih yang ditemukan.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia.")
		return
	}
	defer tx.Rollback(r.Context())
	var status string
	id := chi.URLParam(r, "id")
	if tx.QueryRow(r.Context(), `SELECT status FROM verification_sessions WHERE id=$1 AND wbl_verification_assigned($2,id) FOR UPDATE`, id, who(r).ID).Scan(&status) != nil {
		fail(w, 403, "Pemeriksaan memerlukan petugas yang ditugaskan.")
		return
	}
	if status != "open" {
		fail(w, 409, "Sesi tidak terbuka untuk pemeriksaan.")
		return
	}
	if q.Result == "unregistered" {
		if strings.TrimSpace(q.Name) == "" {
			fail(w, 422, "Isi nama aset temuan.")
			return
		}
		_, err = tx.Exec(r.Context(), `INSERT INTO verification_items(session_id,inventory_no,name) SELECT $1,$2,$3 WHERE NOT EXISTS(SELECT 1 FROM assets WHERE inventory_no=$2) ON CONFLICT(session_id,inventory_no) DO NOTHING`, id, q.Inventory, q.Name)
		if err != nil {
			fail(w, 422, "Temuan belum dapat dicatat.")
			return
		}
	}
	var revision int
	var observed bool
	if tx.QueryRow(r.Context(), `SELECT revision,verified_at IS NOT NULL FROM verification_items WHERE session_id=$1 AND inventory_no=$2 FOR UPDATE`, id, q.Inventory).Scan(&revision, &observed) != nil {
		fail(w, 422, "Nomor inventaris tidak termasuk sesi ini")
		return
	}
	if (q.ExpectedRevision == nil && observed) || (q.ExpectedRevision != nil && *q.ExpectedRevision != revision) {
		fail(w, 409, "Hasil pemeriksaan telah berubah. Muat ulang sebelum menyimpan ulang")
		return
	}
	tag, err := tx.Exec(r.Context(), `UPDATE verification_items SET result=$3,actual_location=nullif($4,''),actual_condition=nullif($5,''),custodian=nullif($6,''),notes=$7,verified_by=$8,verified_at=now()
 WHERE session_id=$1 AND inventory_no=$2 AND (asset_id IS NULL)=($3='unregistered')`, id, q.Inventory, q.Result, q.Location, q.Condition, q.Custodian, q.Notes, who(r).ID)
	if err != nil || tag.RowsAffected() != 1 {
		fail(w, 422, "Periksa nomor inventaris dan jenis hasil.")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 503, "Hasil belum tersimpan.")
		return
	}
	respond(w, 200, map[string]string{"status": "saved"})
}
func (a app) reviewVerification(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var q struct{ Action, Note string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil {
		fail(w, 422, "Keputusan tidak valid.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia.")
		return
	}
	defer tx.Rollback(r.Context())
	id := chi.URLParam(r, "id")
	var status string
	var assigned, participant bool
	if tx.QueryRow(r.Context(), `SELECT status,wbl_verification_assigned($3,id),wbl_verification_participant($3,id) FROM verification_sessions WHERE id=$1 AND ($2='admin' OR wbl_verification_assigned($3,id)) FOR UPDATE`, id, who(r).Role, who(r).ID).Scan(&status, &assigned, &participant) != nil {
		fail(w, 404, "Sesi tidak ditemukan.")
		return
	}
	next := ""
	switch {
	case q.Action == "submit" && status == "open" && assigned:
		next = "review"
	case (q.Action == "close" || q.Action == "return") && status == "review" && who(r).Role == "admin" && !participant && strings.TrimSpace(q.Note) != "":
		next = "closed"
		if q.Action == "return" {
			next = "open"
		}
	default:
		fail(w, 409, "Tahap, petugas atau catatan tidak sesuai.")
		return
	}
	tag, err := tx.Exec(r.Context(), `UPDATE verification_sessions SET status=$2,review_note=$3,reviewed_by=CASE WHEN $2='review' THEN NULL ELSE $4::uuid END,
 closed_at=CASE WHEN $2='closed' THEN now() END WHERE id=$1 AND ($2<>'review' OR NOT EXISTS(SELECT 1 FROM verification_items WHERE session_id=$1 AND result IS NULL))`, id, next, q.Note, who(r).ID)
	if err != nil || tag.RowsAffected() != 1 {
		fail(w, 409, "Selesaikan pemeriksaan semua aset terlebih dahulu.")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,$2,'verification',$3,jsonb_build_object('from',$4::text,'to',$5::text,'note',$6::text))`, who(r).ID, q.Action, id, status, next, q.Note)
	if err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Keputusan belum tersimpan.")
		return
	}
	respond(w, 200, map[string]string{"status": next})
}
