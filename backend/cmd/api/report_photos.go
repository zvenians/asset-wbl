package apiapp

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (a app) canAccessReport(w http.ResponseWriter, r *http.Request) bool {
	var owner string
	var scoped bool
	if a.db.QueryRow(r.Context(), `SELECT reporter_id,($2='admin' OR reporter_id=$3 OR ($2='staff' AND asset_id IS NOT NULL AND wbl_asset_allowed($3,asset_id,'asset_read'))) FROM damage_reports WHERE id=$1`, chi.URLParam(r, "id"), who(r).Role, who(r).ID).Scan(&owner, &scoped) != nil {
		fail(w, 404, "Laporan tidak ditemukan")
		return false
	}
	if !scoped || (who(r).Role == "reporter" && owner != who(r).ID) {
		fail(w, 403, "Akses ditolak")
		return false
	}
	return true
}
func (a app) uploadReportPhoto(w http.ResponseWriter, r *http.Request) {
	if !a.canAccessReport(w, r) {
		return
	}
	file, ok := receiveAssetAttachment(w, r, 8, false)
	if !ok {
		return
	}
	var id string
	err := a.db.QueryRow(r.Context(), `INSERT INTO report_photos(report_id,storage_key,filename,mime_type,size_bytes,uploaded_by) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, chi.URLParam(r, "id"), file.key, file.name, file.mime, file.size, who(r).ID).Scan(&id)
	if err != nil {
		removeStoredFile(r.Context(), file.storedFile)
		fail(w, 500, "Foto gagal dicatat")
		return
	}
	respond(w, 201, map[string]string{"id": id})
}
func (a app) listReportPhotos(w http.ResponseWriter, r *http.Request) {
	if !a.canAccessReport(w, r) {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id,filename,mime_type FROM report_photos WHERE report_id=$1 ORDER BY created_at`, chi.URLParam(r, "id"))
	if err != nil {
		fail(w, 500, "Foto gagal dimuat")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, name, mime string
		if rows.Scan(&id, &name, &mime) == nil {
			items = append(items, map[string]string{"id": id, "filename": name, "mime_type": mime})
		}
	}
	respond(w, 200, items)
}
func (a app) downloadReportPhoto(w http.ResponseWriter, r *http.Request) {
	if !a.canAccessReport(w, r) {
		return
	}
	var key, mime string
	if a.db.QueryRow(r.Context(), `SELECT storage_key,mime_type FROM report_photos WHERE id=$1 AND report_id=$2`, chi.URLParam(r, "photoId"), chi.URLParam(r, "id")).Scan(&key, &mime) != nil {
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
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, file)
}
