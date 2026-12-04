package apiapp

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"
	"strings"
	"time"
)

func (a app) assetGallery(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	if !a.assetAllowed(w, r, chi.URLParam(r, "id"), "asset_read") {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT g.id,g.filename,g.caption,g.created_at,g.archived_at IS NOT NULL,coalesce(p.storage_key=g.storage_key,false),coalesce(u.full_name,'Pengunggah historis belum tercatat') FROM asset_photo_gallery g LEFT JOIN asset_photos p ON p.asset_id=g.asset_id LEFT JOIN users u ON u.id=g.uploaded_by WHERE g.asset_id=$1 ORDER BY g.created_at DESC,g.id`, id)
	if err != nil {
		fail(w, 503, "Galeri belum bisa dimuat")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var photo, name, caption, uploader string
		var created time.Time
		var archived, cover bool
		if rows.Scan(&photo, &name, &caption, &created, &archived, &cover, &uploader) != nil {
			fail(w, 503, "Galeri belum bisa dibaca")
			return
		}
		items = append(items, map[string]any{"id": photo, "filename": name, "caption": caption, "created_at": created, "archived": archived, "cover": cover, "uploaded_by": uploader})
	}
	if rows.Err() != nil {
		fail(w, 503, "Galeri belum lengkap")
		return
	}
	respond(w, 200, items)
}

func (a app) uploadAssetGallery(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	if !a.assetAllowed(w, r, chi.URLParam(r, "id"), "asset_write") {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Aset tidak ditemukan")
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
	caption := strings.TrimSpace(r.FormValue("caption"))
	uploadKey := r.FormValue("request_key")
	if uploadKey != "" && !disposalUUID.MatchString(uploadKey) {
		fail(w, 422, "Kunci unggahan tidak valid")
		return
	}
	if len([]rune(caption)) > 300 {
		fail(w, 422, "Keterangan maksimal 300 karakter")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var active bool
	if tx.QueryRow(r.Context(), `SELECT archived_at IS NULL FROM assets WHERE id=$1 FOR UPDATE`, id).Scan(&active) != nil || !active {
		fail(w, 404, "Aset aktif tidak ditemukan")
		return
	}
	var count int
	if uploadKey != "" {
		var existing string
		var matches bool
		duplicateErr := tx.QueryRow(r.Context(), `SELECT id,sha256=$3 AND uploaded_by=$4 AND caption=$5 FROM asset_photo_gallery WHERE asset_id=$1 AND upload_key=$2`, id, uploadKey, file.sha256, who(r).ID, caption).Scan(&existing, &matches)
		if duplicateErr == nil {
			if !matches {
				fail(w, 409, "Kunci unggahan telah dipakai untuk foto atau keterangan berbeda")
				return
			}
			respond(w, 200, map[string]string{"id": existing})
			return
		}
		if duplicateErr != pgx.ErrNoRows {
			fail(w, 503, "Riwayat unggahan belum bisa diperiksa")
			return
		}
	}
	if tx.QueryRow(r.Context(), `SELECT count(*) FROM asset_photo_gallery WHERE asset_id=$1 AND archived_at IS NULL`, id).Scan(&count) != nil || count >= 30 {
		fail(w, 422, "Maksimal 30 foto aktif per aset")
		return
	}
	var photo string
	err = tx.QueryRow(r.Context(), `INSERT INTO asset_photo_gallery(asset_id,storage_key,mime_type,filename,caption,size_bytes,uploaded_by,upload_key,sha256) VALUES($1,$2,$3,$4,$5,$6,$7,nullif($8,'')::uuid,$9) RETURNING id`, id, file.key, file.mime, file.name, caption, file.size, who(r).ID, uploadKey, file.sha256).Scan(&photo)
	if err != nil {
		fail(w, 503, "Foto belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO asset_photos(asset_id,storage_key,mime_type) VALUES($1,$2,$3) ON CONFLICT(asset_id) DO NOTHING`, id, file.key, file.mime); err != nil {
		fail(w, 503, "Cover belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'upload','asset',$2,jsonb_build_object('photo_id',$3::text))`, who(r).ID, id, photo); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit foto belum tersimpan")
		return
	}
	saved = true
	respond(w, 201, map[string]string{"id": photo})
}

func (a app) assetGalleryFile(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	if !a.assetAllowed(w, r, chi.URLParam(r, "id"), "asset_read") {
		return
	}
	id, photo := chi.URLParam(r, "id"), chi.URLParam(r, "photoId")
	if !disposalUUID.MatchString(id) || !disposalUUID.MatchString(photo) {
		fail(w, 404, "Foto tidak ditemukan")
		return
	}
	var key, mime string
	if a.db.QueryRow(r.Context(), `SELECT storage_key,mime_type FROM asset_photo_gallery WHERE id=$1 AND asset_id=$2`, photo, id).Scan(&key, &mime) != nil {
		fail(w, 404, "Foto tidak ditemukan")
		return
	}
	file, err := openStoredFile(r.Context(), key)
	if err != nil {
		fail(w, 404, "File foto tidak tersedia")
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, file)
}

func (a app) changeAssetGallery(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	if !a.assetAllowed(w, r, chi.URLParam(r, "id"), "asset_write") {
		return
	}
	id, photo := chi.URLParam(r, "id"), chi.URLParam(r, "photoId")
	if !disposalUUID.MatchString(id) || !disposalUUID.MatchString(photo) {
		fail(w, 404, "Foto tidak ditemukan")
		return
	}
	action := chi.URLParam(r, "action")
	if action != "cover" && action != "archive" {
		fail(w, 422, "Tindakan tidak valid")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var active bool
	if tx.QueryRow(r.Context(), `SELECT archived_at IS NULL FROM assets WHERE id=$1 FOR UPDATE`, id).Scan(&active) != nil || !active {
		fail(w, 404, "Aset aktif tidak ditemukan")
		return
	}
	var key, mime string
	if tx.QueryRow(r.Context(), `SELECT storage_key,mime_type FROM asset_photo_gallery WHERE id=$1 AND asset_id=$2 AND archived_at IS NULL`, photo, id).Scan(&key, &mime) != nil {
		fail(w, 404, "Foto aktif tidak ditemukan")
		return
	}
	if action == "cover" {
		_, err = tx.Exec(r.Context(), `INSERT INTO asset_photos(asset_id,storage_key,mime_type) VALUES($1,$2,$3) ON CONFLICT(asset_id) DO UPDATE SET storage_key=excluded.storage_key,mime_type=excluded.mime_type`, id, key, mime)
	} else {
		var cover bool
		if tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM asset_photos WHERE asset_id=$1 AND storage_key=$2)`, id, key).Scan(&cover) != nil {
			fail(w, 503, "Cover belum bisa diperiksa")
			return
		}
		if cover {
			fail(w, 409, "Pilih foto utama lain sebelum mengarsipkan foto ini")
			return
		}
		_, err = tx.Exec(r.Context(), `UPDATE asset_photo_gallery SET archived_at=now() WHERE id=$1`, photo)
	}
	if err != nil {
		fail(w, 503, "Foto belum bisa diperbarui")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,$2,'asset',$3,jsonb_build_object('photo_id',$4::text))`, who(r).ID, "photo_"+action, id, photo); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit foto belum tersimpan")
		return
	}
	respond(w, 200, map[string]string{"status": "updated"})
}
