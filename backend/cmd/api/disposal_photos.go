package apiapp

import (
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

func (a app) addDisposalPhoto(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Pengajuan tidak ditemukan")
		return
	}
	var owner, status string
	var mayRealize bool
	if a.db.QueryRow(r.Context(), `SELECT requested_by,status,'complete'=ANY(wbl_disposal_grants($2,asset_id)) FROM disposal_requests WHERE id=$1 AND wbl_asset_allowed($2,asset_id,'asset_read')`, id, who(r).ID).Scan(&owner, &status, &mayRealize) != nil {
		fail(w, 404, "Pengajuan tidak ditemukan")
		return
	}
	if !canUploadDisposalPhoto(owner, status, who(r).ID, mayRealize) {
		fail(w, 403, "Foto tidak dapat ditambahkan pada tahap ini")
		return
	}
	file, ok := receiveAssetAttachment(w, r, 8, false)
	if !ok {
		return
	}
	saved := false
	defer func() {
		if !saved {
			removeStoredFile(r.Context(), file.storedFile)
		}
	}()
	ext := strings.ToLower(filepath.Ext(file.name))
	if (file.mime == "image/jpeg" && ext != ".jpg" && ext != ".jpeg") || (file.mime == "image/png" && ext != ".png") {
		fail(w, 422, "Ekstensi foto tidak sesuai isi file")
		return
	}
	caption := strings.TrimSpace(r.FormValue("caption"))
	if len([]rune(caption)) > 300 {
		fail(w, 422, "Keterangan foto terlalu panjang")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Foto belum bisa disimpan")
		return
	}
	defer tx.Rollback(r.Context())
	if tx.QueryRow(r.Context(), `SELECT requested_by,status,'complete'=ANY(wbl_disposal_grants($2,asset_id)) FROM disposal_requests WHERE id=$1 FOR UPDATE`, id, who(r).ID).Scan(&owner, &status, &mayRealize) != nil || !canUploadDisposalPhoto(owner, status, who(r).ID, mayRealize) {
		fail(w, 409, "Status pengajuan telah berubah")
		return
	}
	purpose := r.FormValue("purpose")
	// Older clients did not collect a purpose. Keep it unknown rather than inferring it from the stage.
	if purpose != "" && purpose != "damage" && purpose != "inspection" && purpose != "identification" && purpose != "condition" && !(purpose == "realization" && status == "approved") {
		fail(w, 422, "Tujuan foto tidak sesuai tahap.")
		return
	}
	// The request row lock serializes retries and enforces the batch capacity.
	var duplicate, previousPurpose *string
	if err = tx.QueryRow(r.Context(), `SELECT min(id::text),min(purpose) FROM disposal_photos WHERE request_id=$1 AND sha256=$2`, id, file.sha256).Scan(&duplicate, &previousPurpose); err != nil {
		fail(w, 503, "Foto belum dapat diperiksa")
		return
	}
	if duplicate != nil {
		if purpose != "" && (previousPurpose == nil || purpose != *previousPurpose) {
			fail(w, 409, "File ini sudah tercatat dengan tujuan berbeda.")
			return
		}
		respond(w, 200, map[string]string{"id": *duplicate})
		return
	}
	var count int
	if tx.QueryRow(r.Context(), `SELECT count(*) FROM disposal_photos WHERE request_id=$1`, id).Scan(&count) != nil {
		fail(w, 503, "Foto belum bisa dihitung")
		return
	}
	if count >= 20 {
		fail(w, 422, "Maksimal 20 foto per pengajuan")
		return
	}
	var photoID string
	err = tx.QueryRow(r.Context(), `INSERT INTO disposal_photos(request_id,storage_key,filename,mime_type,size_bytes,sha256,caption,uploaded_by,purpose)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,nullif($9,'')) RETURNING id`, id, file.key, file.name, file.mime, file.size, file.sha256, caption, who(r).ID, purpose).Scan(&photoID)
	if err != nil {
		fail(w, 503, "Foto belum bisa dicatat")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'upload','disposal',$2,jsonb_build_object('photo_id',$3::text))`, who(r).ID, id, photoID); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Foto belum bisa dicatat")
		return
	}
	saved = true
	respond(w, 201, map[string]string{"id": photoID})
}

func canUploadDisposalPhoto(owner, status, userID string, mayRealize bool) bool {
	return (owner == userID && (status == "draft" || status == "submitted" || status == "revision")) || (mayRealize && owner != userID && status == "approved")
}

func (a app) listDisposalPhotos(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Pengajuan tidak ditemukan")
		return
	}
	if !a.canReadDisposal(w, r, id) {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id,caption,filename,created_at,purpose FROM disposal_photos WHERE request_id=$1 ORDER BY created_at,id`, id)
	if err != nil {
		fail(w, 503, "Foto belum bisa dimuat")
		return
	}
	defer rows.Close()
	photos := []any{}
	for rows.Next() {
		var photoID, caption, name string
		var created time.Time
		var purpose *string
		if rows.Scan(&photoID, &caption, &name, &created, &purpose) != nil {
			fail(w, 503, "Foto belum bisa dibaca")
			return
		}
		photos = append(photos, map[string]any{"id": photoID, "caption": caption, "filename": name, "created_at": created, "purpose": purpose})
	}
	if rows.Err() != nil {
		fail(w, 503, "Foto belum bisa dibaca")
		return
	}
	respond(w, 200, photos)
}

func (a app) downloadDisposalPhoto(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id, photoID := chi.URLParam(r, "id"), chi.URLParam(r, "photoId")
	if !disposalUUID.MatchString(id) || !disposalUUID.MatchString(photoID) {
		fail(w, 404, "Foto tidak ditemukan")
		return
	}
	if !a.canReadDisposal(w, r, id) {
		return
	}
	var key, contentType, name string
	if a.db.QueryRow(r.Context(), `SELECT storage_key,mime_type,filename FROM disposal_photos WHERE id=$1 AND request_id=$2`, photoID, id).Scan(&key, &contentType, &name) != nil {
		fail(w, 404, "Foto tidak ditemukan")
		return
	}
	file, err := openStoredFile(r.Context(), key)
	if err != nil {
		fail(w, 404, "Foto tidak tersedia")
		return
	}
	defer file.Close()
	if r.URL.Query().Get("size") == "thumbnail" {
		serveThumbnail(w, file)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": filepath.Base(name)}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, file)
}
