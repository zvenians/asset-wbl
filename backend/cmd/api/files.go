package apiapp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

func (a app) createDocument(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var input struct {
		Number           string  `json:"number"`
		Title            string  `json:"title"`
		Category         string  `json:"category"`
		Sensitivity      string  `json:"sensitivity"`
		ExpiresOn        *string `json:"expires_on"`
		PhysicalLocation string  `json:"physical_location"`
		AssetID          string  `json:"asset_id"`
		Department       string  `json:"department"`
	}
	var metadata io.Reader = io.LimitReader(r.Body, 64*1024)
	var upload *documentFile
	var saved bool
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType == "multipart/form-data" {
		var ok bool
		upload, ok = receiveDocument(w, r)
		if !ok {
			return
		}
		defer func() {
			if !saved {
				removeStoredFile(r.Context(), upload.storedFile)
			}
		}()
		metadata = strings.NewReader(r.FormValue("metadata"))
	}
	if json.NewDecoder(metadata).Decode(&input) != nil || strings.TrimSpace(input.Title) == "" || strings.TrimSpace(input.Category) == "" {
		fail(w, 422, "Judul dan kategori wajib diisi")
		return
	}
	if input.Sensitivity == "" {
		input.Sensitivity = "internal"
	}
	if input.Department != "" && !strings.Contains("|Developer|Estate|CNC|Ewalk|Pentacity|", "|"+input.Department+"|") {
		fail(w, 422, "Departemen arsip tidak valid")
		return
	}
	if input.Sensitivity != "internal" && input.Sensitivity != "sensitive" {
		fail(w, 422, "Klasifikasi tidak valid")
		return
	}
	if input.Sensitivity == "sensitive" && who(r).Role != "admin" {
		fail(w, 403, "Izin dokumen sensitif diperlukan")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	defer tx.Rollback(r.Context())
	var id string
	err = tx.QueryRow(r.Context(), `INSERT INTO documents(number,title,category,sensitivity,expires_on,physical_location,pic_id,department) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, input.Number, input.Title, input.Category, input.Sensitivity, input.ExpiresOn, input.PhysicalLocation, who(r).ID, input.Department).Scan(&id)
	if err != nil {
		fail(w, 422, "Dokumen gagal disimpan")
		return
	}
	if input.AssetID != "" {
		if !disposalUUID.MatchString(input.AssetID) {
			fail(w, 422, "Aset tidak valid")
			return
		}
		var active bool
		if err = tx.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM assets WHERE id=$1 AND archived_at IS NULL)", input.AssetID).Scan(&active); err != nil || !active {
			fail(w, 422, "Aset aktif tidak ditemukan")
			return
		}
		if _, err = tx.Exec(r.Context(), "INSERT INTO asset_documents(asset_id,document_id) VALUES($1,$2)", input.AssetID, id); err != nil {
			fail(w, 500, "Dokumen gagal dihubungkan ke aset")
			return
		}
	}
	var scoped bool
	if tx.QueryRow(r.Context(), `SELECT wbl_document_allowed($1,$2,'asset_write')`, who(r).ID, id).Scan(&scoped) != nil || !scoped {
		fail(w, 403, "Dokumen berada di luar cakupan unit/departemen Anda")
		return
	}
	if upload != nil {
		if _, err = insertDocumentVersion(r.Context(), tx, id, who(r).ID, 1, upload); err != nil {
			fail(w, 500, "Gagal menyimpan versi dokumen")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id) VALUES($1,'create','document',$2)`, who(r).ID, id); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 500, "Gagal menyimpan dokumen")
		return
	}
	saved = true
	respond(w, 201, map[string]string{"id": id})
}

type documentFile struct {
	storedFile
	path, key, name, mime, sha256 string
	size                          int64
}

func insertDocumentVersion(ctx context.Context, tx pgx.Tx, documentID, userID string, version int, file *documentFile) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO document_versions(document_id,version_no,storage_key,filename,mime_type,size_bytes,sha256,uploaded_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, documentID, version, file.key, file.name, file.mime, file.size, file.sha256, userID).Scan(&id)
	return id, err
}

func receiveDocument(w http.ResponseWriter, r *http.Request) (*documentFile, bool) {
	return receiveAssetAttachment(w, r, 20, true)
}

func receiveAssetAttachment(w http.ResponseWriter, r *http.Request, maxMB int, allowPDF bool) (*documentFile, bool) {
	limit := attachmentLimit(maxMB)
	r.Body = http.MaxBytesReader(w, r.Body, limit+(128<<10))
	file, header, err := r.FormFile("file")
	if err != nil {
		fail(w, 422, "File tidak ditemukan atau ukurannya terlalu besar")
		return nil, false
	}
	defer file.Close()
	defer r.MultipartForm.RemoveAll()
	if header.Size > limit {
		fail(w, 422, "File melebihi batas ukuran")
		return nil, false
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	mime := http.DetectContentType(head[:n])
	if mime != "image/jpeg" && mime != "image/png" && (!allowPDF || mime != "application/pdf") {
		fail(w, 422, "Tipe file tidak diizinkan")
		return nil, false
	}
	if !attachmentNameMatches(header.Filename, mime) {
		fail(w, 422, "Ekstensi tidak sesuai isi file")
		return nil, false
	}
	if strings.HasPrefix(mime, "image/") {
		if _, err = decodeEvidence(file); err != nil {
			fail(w, 422, "Foto rusak atau dimensi terlalu besar")
			return nil, false
		}
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		fail(w, 500, "Gagal membaca file")
		return nil, false
	}
	random := make([]byte, 24)
	if _, err = rand.Read(random); err != nil {
		fail(w, 500, "Gagal membuat kunci file")
		return nil, false
	}
	key := hex.EncodeToString(random)
	stored, err := persistFile(r.Context(), key, mime, file)
	if err != nil {
		fail(w, 500, "Gagal menyimpan file")
		return nil, false
	}
	return &documentFile{storedFile: stored, path: stored.path, key: stored.key, name: filepath.Base(header.Filename), mime: mime, size: stored.size, sha256: stored.sha256}, true
}

func (a app) uploadDocument(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	documentID := chi.URLParam(r, "id")
	if !a.documentAllowed(w, r, documentID, "asset_write") {
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	defer tx.Rollback(r.Context())
	var sensitivity string
	if tx.QueryRow(r.Context(), `SELECT sensitivity FROM documents WHERE id=$1 FOR UPDATE`, documentID).Scan(&sensitivity) != nil {
		fail(w, 404, "Dokumen tidak ditemukan")
		return
	}
	if sensitivity == "sensitive" && who(r).Role != "admin" {
		fail(w, 403, "Izin dokumen sensitif diperlukan")
		return
	}
	var canUpload bool
	if tx.QueryRow(r.Context(), `SELECT archived_at IS NULL AND (pic_id=$2 OR $3='admin') FROM documents WHERE id=$1`, documentID, who(r).ID, who(r).Role).Scan(&canUpload) != nil || !canUpload {
		fail(w, 403, "Hanya pemilik dokumen atau administrator dapat menambah versi")
		return
	}
	file, ok := receiveDocument(w, r)
	if !ok {
		return
	}
	var saved bool
	defer func() {
		if !saved {
			removeStoredFile(r.Context(), file.storedFile)
		}
	}()
	var version int
	if err = tx.QueryRow(r.Context(), `SELECT coalesce(max(version_no),0)+1 FROM document_versions WHERE document_id=$1`, documentID).Scan(&version); err != nil {
		fail(w, 500, "Versi gagal")
		return
	}
	id, err := insertDocumentVersion(r.Context(), tx, documentID, who(r).ID, version, file)
	if err != nil {
		fail(w, 500, "Gagal menyimpan versi dokumen")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id) VALUES($1,'upload','document',$2)`, who(r).ID, documentID); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 500, "Gagal menyimpan dokumen")
		return
	}
	saved = true
	respond(w, 201, map[string]any{"id": id, "version": version})
}
func (a app) downloadDocument(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	if !a.documentAllowed(w, r, chi.URLParam(r, "id"), "asset_read") {
		return
	}
	var key, name, contentType string
	err := a.db.QueryRow(r.Context(), `SELECT v.storage_key,v.filename,v.mime_type FROM document_versions v JOIN documents d ON d.id=v.document_id WHERE v.document_id=$1 AND (d.sensitivity='internal' OR $2='admin') AND ($3='' OR v.id::text=$3) ORDER BY v.version_no DESC LIMIT 1`, chi.URLParam(r, "id"), who(r).Role, r.URL.Query().Get("version")).Scan(&key, &name, &contentType)
	if err != nil {
		fail(w, 404, "File tidak ditemukan")
		return
	}
	file, err := openStoredFile(r.Context(), key)
	if err != nil {
		fail(w, 404, "File tidak tersedia")
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": filepath.Base(name)}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, file)
}
