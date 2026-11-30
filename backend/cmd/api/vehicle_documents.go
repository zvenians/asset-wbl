package apiapp

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

func (a app) vehicleDocuments(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	asset := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(asset) {
		fail(w, 404, "Kendaraan tidak ditemukan")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT d.id,d.category,v.id,v.version_no,v.filename,v.created_at FROM asset_documents ad
 JOIN documents d ON d.id=ad.document_id JOIN document_versions v ON v.document_id=d.id
 JOIN assets a ON a.id=ad.asset_id JOIN categories c ON c.id=a.category_id
 WHERE ad.asset_id=$1 AND c.kind='vehicle' AND d.category IN ('stnk','bpkb') AND d.sensitivity='sensitive'
 ORDER BY d.category,v.created_at DESC,v.version_no DESC`, asset)
	if err != nil {
		fail(w, 503, "Riwayat kendaraan belum tersedia")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var document, category, version, name string
		var number int
		var at time.Time
		if err = rows.Scan(&document, &category, &version, &number, &name, &at); err != nil {
			fail(w, 503, "Riwayat kendaraan belum lengkap")
			return
		}
		items = append(items, map[string]any{"document": document, "category": category, "version": version, "number": number, "filename": name, "at": at})
	}
	if rows.Err() != nil {
		fail(w, 503, "Riwayat kendaraan belum lengkap")
		return
	}
	respond(w, 200, items)
}

func (a app) saveVehicleDocument(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	asset, category := chi.URLParam(r, "id"), chi.URLParam(r, "category")
	titles := map[string]string{"stnk": "STNK", "bpkb": "BPKB"}
	title, ok := titles[category]
	if !ok || !disposalUUID.MatchString(asset) {
		fail(w, 422, "Kendaraan atau jenis dokumen tidak valid")
		return
	}
	file, ok := receiveDocument(w, r)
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
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var inventory string
	err = tx.QueryRow(r.Context(), `SELECT a.inventory_no FROM assets a JOIN categories c ON c.id=a.category_id
 WHERE a.id=$1 AND c.kind='vehicle' AND a.archived_at IS NULL FOR UPDATE OF a`, asset).Scan(&inventory)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Kendaraan aktif tidak ditemukan")
		return
	}
	if err != nil {
		fail(w, 503, "Kendaraan belum dapat diperiksa")
		return
	}
	var document string
	err = tx.QueryRow(r.Context(), `SELECT d.id FROM documents d JOIN asset_documents ad ON ad.document_id=d.id
 WHERE ad.asset_id=$1 AND d.category=$2 AND d.sensitivity='sensitive' ORDER BY d.created_at,d.id LIMIT 1 FOR UPDATE OF d`, asset, category).Scan(&document)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(r.Context(), `INSERT INTO documents(title,category,sensitivity,pic_id) VALUES($1,$2,'sensitive',$3) RETURNING id`, title+" · "+inventory, category, who(r).ID).Scan(&document)
		if err == nil {
			_, err = tx.Exec(r.Context(), `INSERT INTO asset_documents(asset_id,document_id) VALUES($1,$2)`, asset, document)
		}
	}
	if err != nil {
		fail(w, 503, "Dokumen kendaraan belum dapat disimpan")
		return
	}
	var next int
	err = tx.QueryRow(r.Context(), `SELECT coalesce(max(version_no),0)+1 FROM document_versions WHERE document_id=$1`, document).Scan(&next)
	if err != nil {
		fail(w, 503, "Versi belum dapat ditentukan")
		return
	}
	version, err := insertDocumentVersion(r.Context(), tx, document, who(r).ID, next, file)
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id) VALUES($1,'upload','document',$2)`, who(r).ID, document)
	}
	if err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Versi dokumen belum tersimpan")
		return
	}
	saved = true
	respond(w, 201, map[string]any{"document": document, "version": version, "number": next})
}
