package apiapp

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

// Register on the authenticated API router, alongside registerLegal.
func registerLegalAmendments(r chi.Router, a app) {
	r.Get("/api/v1/legal/{id}/amendments", a.readLegalAmendments)
	r.Post("/api/v1/legal/{id}/amendments", a.amendLegal)
}

type legalAmendmentInput struct {
	Revision    int64  `json:"revision"`
	Kind        string `json:"kind"`
	Reason      string `json:"reason"`
	Responsible string `json:"responsible"`
	Agency      string `json:"agency"`
	Deadline    string `json:"deadline"`
	Reference   string `json:"reference"`
	Notes       string `json:"notes"`
	Issued      string `json:"issued"`
	Expires     string `json:"expires"`
}

func (q *legalAmendmentInput) validate() bool {
	q.Reason = strings.TrimSpace(q.Reason)
	q.Agency = strings.TrimSpace(q.Agency)
	q.Reference = strings.TrimSpace(q.Reference)
	q.Notes = strings.TrimSpace(q.Notes)
	if q.Revision < 1 || (q.Kind != "amendment" && q.Kind != "renewal") || q.Reason == "" ||
		!disposalUUID.MatchString(q.Responsible) || utf8.RuneCountInString(q.Reason) > 4000 ||
		utf8.RuneCountInString(q.Notes) > 8000 || utf8.RuneCountInString(q.Agency) > 240 || utf8.RuneCountInString(q.Reference) > 240 {
		return false
	}
	for _, value := range []string{q.Issued, q.Expires, q.Deadline} {
		if value != "" {
			if date, err := time.Parse("2006-01-02", value); err != nil || date.Year() < 1 {
				return false
			}
		}
	}
	if q.Issued != "" && q.Expires != "" && q.Expires < q.Issued {
		return false
	}
	return q.Kind != "renewal" || (q.Issued != "" && q.Expires != "")
}

func (a app) readLegalAmendments(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 422, "Berkas tidak valid.")
		return
	}
	var data json.RawMessage
	err := a.db.QueryRow(r.Context(), `SELECT jsonb_build_object(
 'revision',lr.revision,
 'current',to_jsonb(lr)-'original_record'||jsonb_build_object('owner',u.full_name),
 'original',lr.original_record,
 'history',(SELECT coalesce(jsonb_agg(jsonb_build_object('id',h.id,'revision',h.revision,'kind',h.kind,
 'reason',h.reason,'actor',actor.full_name,'at',h.created_at,'before',h.before_record,'after',h.after_record)
 ORDER BY h.revision DESC),'[]'::jsonb) FROM property_legal_amendments h JOIN users actor ON actor.id=h.actor_id WHERE h.record_id=lr.id))
 FROM property_legal_records lr JOIN users u ON u.id=lr.responsible WHERE lr.id=$1`, id).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Berkas tidak ditemukan.")
		return
	}
	if err != nil {
		fail(w, 503, "Riwayat perubahan belum tersedia.")
		return
	}
	respond(w, 200, data)
}

func (a app) amendLegal(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	var q legalAmendmentInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024))
	decoder.DisallowUnknownFields()
	if !disposalUUID.MatchString(id) || decoder.Decode(&q) != nil || decoder.Decode(&struct{}{}) != io.EOF || !q.validate() {
		fail(w, 422, "Isi alasan, PIC internal aktif, dan tanggal yang valid. Masa berlaku tidak boleh mendahului tanggal terbit.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia.")
		return
	}
	defer tx.Rollback(r.Context())
	var previous json.RawMessage
	var revision int64
	err = tx.QueryRow(r.Context(), `SELECT lr.revision,to_jsonb(lr)-'original_record'||jsonb_build_object('owner',u.full_name)
 FROM property_legal_records lr JOIN users u ON u.id=lr.responsible WHERE lr.id=$1 FOR UPDATE OF lr`, id).Scan(&revision, &previous)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Berkas tidak ditemukan.")
		return
	}
	if err != nil {
		fail(w, 503, "Berkas belum dapat diperiksa.")
		return
	}
	if revision != q.Revision {
		fail(w, 409, "Berkas telah berubah. Muat ulang data sebelum menyimpan kembali.")
		return
	}
	// Keep PIC eligibility stable until the legal record and document commit together.
	var person string
	err = tx.QueryRow(r.Context(), `SELECT full_name FROM users WHERE id=$1 AND active AND role IN ('admin','staff') FOR SHARE`, q.Responsible).Scan(&person)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 422, "Pilih PIC internal yang masih aktif.")
		return
	}
	if err != nil {
		fail(w, 503, "PIC belum dapat diperiksa.")
		return
	}
	var unchanged bool
	err = tx.QueryRow(r.Context(), `SELECT (responsible,coalesce(agency,''),deadline,coalesce(reference,''),coalesce(notes,''),issued_on,expires_on)
 IS NOT DISTINCT FROM ($2::uuid,$3::text,nullif($4,'')::date,$5::text,$6::text,nullif($7,'')::date,nullif($8,'')::date)
 FROM property_legal_records WHERE id=$1`, id, q.Responsible, q.Agency, q.Deadline, q.Reference, q.Notes, q.Issued, q.Expires).Scan(&unchanged)
	if err != nil {
		fail(w, 503, "Perubahan belum dapat diperiksa.")
		return
	}
	if unchanged {
		fail(w, 422, "Ubah setidaknya satu nilai sebelum menyimpan.")
		return
	}
	var after json.RawMessage
	var document string
	err = tx.QueryRow(r.Context(), `UPDATE property_legal_records SET responsible=$3,agency=$4,deadline=nullif($5,'')::date,
 reference=$6,notes=$7,issued_on=nullif($8,'')::date,expires_on=nullif($9,'')::date WHERE id=$1 AND revision=$2
 RETURNING revision,document_id,to_jsonb(property_legal_records)-'original_record'||jsonb_build_object('owner',$10::text)`,
		id, q.Revision, q.Responsible, q.Agency, q.Deadline, q.Reference, q.Notes, q.Issued, q.Expires, person).Scan(&revision, &document, &after)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 409, "Berkas telah berubah. Muat ulang data.")
		return
	}
	if err != nil {
		fail(w, 503, "Perubahan belum tersimpan.")
		return
	}
	_, err = tx.Exec(r.Context(), `UPDATE documents SET pic_id=$2,number=nullif($3,''),expires_on=nullif($4,'')::date WHERE id=$1`, document, q.Responsible, q.Reference, q.Expires)
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO property_legal_amendments(record_id,revision,kind,reason,actor_id,before_record,after_record)
 VALUES($1,$2,$3,$4,$5,$6,$7)`, id, revision, q.Kind, q.Reason, who(r).ID, previous, after)
	}
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,$2,'legal',$3,jsonb_build_object('reason',$4::text,'before',$5::jsonb,'after',$6::jsonb))`, who(r).ID, q.Kind, id, q.Reason, previous, after)
	}
	if err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Perubahan dan riwayat belum tersimpan.")
		return
	}
	respond(w, 200, map[string]any{"id": id, "revision": revision})
}
