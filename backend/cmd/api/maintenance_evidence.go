package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"io"
	"mime"
	"net/http"
	"strings"
)

func maintenanceEvidenceKinds(actor string, owner, assignee *string, status, approval string) []string {
	kinds := []string{}
	if status == "selesai" || status == "ditolak" || status == "dibatalkan" {
		return kinds
	}
	if owner != nil && *owner == actor {
		kinds = append(kinds, "before", "quotation", "other")
		if approval == "approved" {
			kinds = append(kinds, "invoice", "handover")
		}
	}
	if assignee != nil && *assignee == actor && approval == "approved" {
		kinds = append(kinds, "before", "quotation", "other")
		if status != "terjadwal" {
			kinds = append(kinds, "during", "after", "invoice", "handover")
		}
	}
	return kinds
}
func hasMaintenanceKind(kinds []string, kind string) bool {
	for _, item := range kinds {
		if item == kind {
			return true
		}
	}
	return false
}
func (a app) maintenanceEvidence(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Pekerjaan tidak ditemukan")
		return
	}
	const scope = ` FROM work_orders w WHERE w.id=$1 AND (w.requested_by=$2 OR w.assignee_id=$2 OR wbl_maintenance_granted($2,w.asset_id,'approve') OR wbl_maintenance_granted($2,w.asset_id,'verify'))`
	var owner, assignee *string
	var status, approval string
	if a.db.QueryRow(r.Context(), `SELECT requested_by,assignee_id,status,approval_status`+scope, id, who(r).ID).Scan(&owner, &assignee, &status, &approval) != nil {
		fail(w, 404, "Pekerjaan tidak ditemukan atau di luar lingkup Anda")
		return
	}
	if r.Method == http.MethodGet {
		evidence := chi.URLParam(r, "evidence")
		if evidence == "" {
			var data json.RawMessage
			if a.db.QueryRow(r.Context(), `SELECT coalesce(jsonb_agg(jsonb_build_object('id',e.id,'kind',e.kind,'caption',e.caption,'filename',e.filename,'mime_type',e.mime_type,'size_bytes',e.size_bytes,'uploaded_by',u.full_name,'created_at',e.created_at) ORDER BY e.created_at,e.id),'[]') FROM maintenance_evidence e JOIN users u ON u.id=e.uploaded_by WHERE e.work_order_id=$1`, id).Scan(&data) != nil {
				fail(w, 503, "Bukti pekerjaan belum tersedia")
				return
			}
			respond(w, 200, map[string]any{"items": data, "allowed_kinds": maintenanceEvidenceKinds(who(r).ID, owner, assignee, status, approval)})
			return
		}
		var key, name, content string
		if !disposalUUID.MatchString(evidence) || a.db.QueryRow(r.Context(), `SELECT storage_key,filename,mime_type FROM maintenance_evidence WHERE id=$1 AND work_order_id=$2`, evidence, id).Scan(&key, &name, &content) != nil {
			fail(w, 404, "Bukti tidak ditemukan")
			return
		}
		file, err := openStoredFile(r.Context(), key)
		if err != nil {
			fail(w, 404, "File bukti belum tersedia")
			return
		}
		defer file.Close()
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Query().Get("size") == "thumbnail" && strings.HasPrefix(content, "image/") {
			serveThumbnail(w, file)
			return
		}
		w.Header().Set("Content-Type", content)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": name}))
		io.Copy(w, file)
		return
	}
	if len(maintenanceEvidenceKinds(who(r).ID, owner, assignee, status, approval)) == 0 {
		fail(w, 403, "Anda tidak dapat menambah bukti pada tahap pekerjaan ini")
		return
	}
	file, ok := receiveAssetAttachment(w, r, 8, true)
	if !ok {
		return
	}
	saved := false
	defer func() {
		if !saved {
			removeStoredFile(r.Context(), file.storedFile)
		}
	}()
	kind, caption := r.FormValue("kind"), strings.TrimSpace(r.FormValue("caption"))
	if len(caption) > 1000 {
		fail(w, 422, "Keterangan maksimal 1.000 karakter")
		return
	}
	if (kind == "before" || kind == "during" || kind == "after") && !strings.HasPrefix(file.mime, "image/") {
		fail(w, 422, "Bukti tahap pekerjaan harus berupa foto JPEG/PNG")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	if tx.QueryRow(r.Context(), `SELECT requested_by,assignee_id,status,approval_status`+scope+` FOR UPDATE OF w`, id, who(r).ID).Scan(&owner, &assignee, &status, &approval) != nil || !hasMaintenanceKind(maintenanceEvidenceKinds(who(r).ID, owner, assignee, status, approval), kind) {
		fail(w, 403, "Jenis bukti tidak diizinkan atau tahap pekerjaan telah berubah")
		return
	}
	var existing *string
	var count int
	if tx.QueryRow(r.Context(), `SELECT min(id::text) FILTER(WHERE sha256=$2 AND kind=$3),count(*) FROM maintenance_evidence WHERE work_order_id=$1`, id, file.sha256, kind).Scan(&existing, &count) != nil {
		fail(w, 503, "Bukti belum dapat diperiksa")
		return
	}
	if existing != nil {
		respond(w, 200, map[string]string{"id": *existing})
		return
	}
	if count >= 100 {
		fail(w, 422, "Maksimal 100 file bukti per pekerjaan")
		return
	}
	var evidence string
	if tx.QueryRow(r.Context(), `INSERT INTO maintenance_evidence(work_order_id,kind,caption,storage_key,filename,mime_type,size_bytes,sha256,uploaded_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, id, kind, caption, file.key, file.name, file.mime, file.size, file.sha256, who(r).ID).Scan(&evidence) != nil {
		fail(w, 503, "Bukti belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO maintenance_events(work_order_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,'evidence_upload',$3,$3,$4)`, id, who(r).ID, status, kind+": "+caption); err != nil {
		fail(w, 503, "Riwayat bukti belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'evidence_upload','work_order',$2,jsonb_build_object('evidence_id',$3::text,'kind',$4::text,'filename',$5::text))`, who(r).ID, id, evidence, kind, file.name); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit bukti belum tersimpan")
		return
	}
	saved = true
	respond(w, 201, map[string]string{"id": evidence})
}
