package apiapp

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
)

func (a app) canAccessReport(w http.ResponseWriter, r *http.Request) bool {
	var owner string
	if a.db.QueryRow(r.Context(), `SELECT reporter_id FROM damage_reports WHERE id=$1`, chi.URLParam(r, "id")).Scan(&owner) != nil {
		fail(w, 404, "Laporan tidak ditemukan")
		return false
	}
	if who(r).Role == "reporter" && owner != who(r).ID {
		fail(w, 403, "Akses ditolak")
		return false
	}
	return true
}
func (a app) uploadReportPhoto(w http.ResponseWriter, r *http.Request) {
	if !a.canAccessReport(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 9<<20)
	file, header, err := r.FormFile("file")
	if err != nil {
		fail(w, 422, "Foto JPEG/PNG maksimal 8 MB diperlukan")
		return
	}
	defer file.Close()
	defer r.MultipartForm.RemoveAll()
	if header.Size > 8<<20 {
		fail(w, 422, "Foto maksimal 8 MB")
		return
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	mime := http.DetectContentType(head[:n])
	if mime != "image/jpeg" && mime != "image/png" {
		fail(w, 422, "Foto harus JPEG atau PNG")
		return
	}
	if !attachmentNameMatches(header.Filename, mime) {
		fail(w, 422, "Ekstensi tidak sesuai isi file")
		return
	}
	if strings.HasPrefix(mime, "image/") {
		if _, err = decodeEvidence(file); err != nil {
			fail(w, 422, "Foto rusak atau dimensi terlalu besar")
			return
		}
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		fail(w, 500, "Foto gagal dibaca")
		return
	}
	random := make([]byte, 24)
	if _, err = rand.Read(random); err != nil {
		fail(w, 500, "Gagal membuat kunci foto")
		return
	}
	key := hex.EncodeToString(random)
	stored, err := persistFile(r.Context(), key, mime, file)
	if err != nil {
		fail(w, 500, "Gagal menyimpan foto")
		return
	}
	var id string
	err = a.db.QueryRow(r.Context(), `INSERT INTO report_photos(report_id,storage_key,filename,mime_type,size_bytes,uploaded_by) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, chi.URLParam(r, "id"), stored.key, filepath.Base(header.Filename), mime, stored.size, who(r).ID).Scan(&id)
	if err != nil {
		removeStoredFile(r.Context(), stored)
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
