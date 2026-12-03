package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"io"
	"mime"
	"net/http"
)

func (a app) verificationPhotos(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	item := chi.URLParam(r, "item")
	if !disposalUUID.MatchString(item) {
		fail(w, 404, "Aset sesi tidak ditemukan.")
		return
	}
	const scope = ` FROM verification_items i JOIN verification_sessions s ON s.id=i.session_id WHERE i.id=$1 AND (wbl_verification_assigned($2,s.id) OR $3='admin')`
	var assigned, open bool
	if err := a.db.QueryRow(r.Context(), `SELECT wbl_verification_assigned($2,s.id),s.status='open'`+scope, item, who(r).ID, who(r).Role).Scan(&assigned, &open); err != nil {
		fail(w, 404, "Aset sesi tidak ditemukan.")
		return
	}
	if r.Method == http.MethodGet {
		photo := chi.URLParam(r, "photo")
		if photo == "" {
			var rows json.RawMessage
			if err := a.db.QueryRow(r.Context(), `SELECT coalesce(json_agg(x ORDER BY x.created_at),'[]') FROM (SELECT id,filename,size_bytes,created_at FROM verification_photos WHERE item_id=$1)x`, item).Scan(&rows); err != nil {
				fail(w, 503, "Foto belum tersedia.")
				return
			}
			respond(w, 200, rows)
			return
		}
		var key, name, content string
		if !disposalUUID.MatchString(photo) || a.db.QueryRow(r.Context(), `SELECT storage_key,filename,mime_type FROM verification_photos WHERE id=$1 AND item_id=$2`, photo, item).Scan(&key, &name, &content) != nil {
			fail(w, 404, "Foto tidak ditemukan.")
			return
		}
		file, err := openStoredFile(r.Context(), key)
		if err != nil {
			fail(w, 404, "Foto tidak tersedia.")
			return
		}
		defer file.Close()
		w.Header().Set("Cache-Control", "private, no-store")
		if r.URL.Query().Get("size") == "thumbnail" {
			serveThumbnail(w, file)
			return
		}
		w.Header().Set("Content-Type", content)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": name}))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		io.Copy(w, file)
		return
	}
	if !assigned || !open {
		fail(w, 403, "Hanya petugas sesi terbuka yang dapat menambahkan foto.")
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
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia.")
		return
	}
	defer tx.Rollback(r.Context())
	if err = tx.QueryRow(r.Context(), `SELECT wbl_verification_assigned($2,s.id),s.status='open'`+scope+` FOR UPDATE OF s`, item, who(r).ID, who(r).Role).Scan(&assigned, &open); err != nil || !assigned || !open {
		fail(w, 409, "Sesi telah berubah.")
		return
	}
	var existing *string
	var count int
	if err = tx.QueryRow(r.Context(), `SELECT min(id::text) FILTER(WHERE sha256=$2),count(*) FROM verification_photos WHERE item_id=$1`, item, file.sha256).Scan(&existing, &count); err != nil {
		fail(w, 503, "Foto belum dapat diperiksa.")
		return
	}
	if existing != nil {
		respond(w, 200, map[string]string{"id": *existing})
		return
	}
	if count >= 20 {
		fail(w, 422, "Maksimal 20 foto per aset dalam sesi.")
		return
	}
	var id string
	err = tx.QueryRow(r.Context(), `INSERT INTO verification_photos(item_id,uploaded_by,storage_key,filename,mime_type,size_bytes,sha256) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`, item, who(r).ID, file.key, file.name, file.mime, file.size, file.sha256).Scan(&id)
	if err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Foto belum tersimpan.")
		return
	}
	saved = true
	respond(w, 201, map[string]string{"id": id})
}
