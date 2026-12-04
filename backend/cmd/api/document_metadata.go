package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strings"
	"time"
)

func (a app) documentMetadata(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Dokumen tidak ditemukan")
		return
	}
	if !a.documentAllowed(w, r, id, "asset_write") {
		return
	}
	var input struct {
		Title      string `json:"title"`
		Department string `json:"department"`
		Archive    bool   `json:"archive"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil {
		fail(w, 422, "Metadata tidak valid")
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	if !input.Archive && (len([]rune(input.Title)) < 2 || len(input.Title) > 400 || !strings.Contains("|Developer|Estate|CNC|Ewalk|Pentacity|", "|"+input.Department+"|")) {
		fail(w, 422, "Nama dan departemen dokumen wajib diisi")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var oldTitle, department, sensitivity string
	var owner *string
	if tx.QueryRow(r.Context(), `SELECT title,department,sensitivity,pic_id FROM documents WHERE id=$1 AND archived_at IS NULL FOR UPDATE`, id).Scan(&oldTitle, &department, &sensitivity, &owner) != nil {
		fail(w, 404, "Dokumen aktif tidak ditemukan")
		return
	}
	if who(r).Role != "admin" && (sensitivity == "sensitive" || owner == nil || *owner != who(r).ID) {
		fail(w, 403, "Hanya pemilik dokumen atau administrator dapat mengubah metadata")
		return
	}
	action := "metadata_update"
	if input.Archive {
		action = "archive"
		input.Title = oldTitle
		input.Department = department
		_, err = tx.Exec(r.Context(), `UPDATE documents SET archived_at=now() WHERE id=$1`, id)
	} else {
		_, err = tx.Exec(r.Context(), `UPDATE documents SET title=$2,department=$3 WHERE id=$1`, id, input.Title, input.Department)
	}
	if err != nil {
		fail(w, 503, "Metadata belum tersimpan")
		return
	}
	var targetAllowed bool
	if tx.QueryRow(r.Context(), `SELECT wbl_document_allowed($1,$2,'asset_write')`, who(r).ID, id).Scan(&targetAllowed) != nil || !targetAllowed {
		fail(w, 403, "Departemen tujuan berada di luar cakupan dokumen Anda")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,$2,'document',$3,jsonb_build_object('before',jsonb_build_object('title',$4::text,'department',$5::text),'after',jsonb_build_object('title',$6::text,'department',$7::text,'archived',$8::boolean)))`, who(r).ID, action, id, oldTitle, department, input.Title, input.Department, input.Archive); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit dokumen belum tersimpan")
		return
	}
	respond(w, 200, map[string]string{"status": "updated"})
}

func (a app) documentVersions(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Dokumen tidak ditemukan")
		return
	}
	var allowed bool
	if a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM documents WHERE id=$1 AND (sensitivity='internal' OR $2='admin') AND wbl_document_allowed($3,id,'asset_read'))`, id, who(r).Role, who(r).ID).Scan(&allowed) != nil || !allowed {
		fail(w, 404, "Dokumen tidak ditemukan")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT v.id,v.version_no,v.filename,v.mime_type,v.size_bytes,v.created_at,u.full_name FROM document_versions v JOIN users u ON u.id=v.uploaded_by WHERE document_id=$1 ORDER BY version_no DESC`, id)
	if err != nil {
		fail(w, 503, "Versi belum tersedia")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var version, name, mime, person string
		var number int
		var size int64
		var created time.Time
		if rows.Scan(&version, &number, &name, &mime, &size, &created, &person) != nil {
			fail(w, 503, "Versi belum bisa dibaca")
			return
		}
		items = append(items, map[string]any{"id": version, "version_no": number, "filename": name, "mime_type": mime, "size_bytes": size, "created_at": created, "uploaded_by": person})
	}
	if rows.Err() != nil {
		fail(w, 503, "Versi belum lengkap")
		return
	}
	respond(w, 200, items)
}
