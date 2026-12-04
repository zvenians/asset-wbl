package apiapp

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

var disposalUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

const disposalReasons = "|rusak|rusak_berat|hilang|tidak_layak|tidak_ekonomis|usang|dijual|dimusnahkan|dipindahtangankan|hibah|lainnya|"
const disposalMethods = "|dijual|dimusnahkan|hibah|dihapuskan|lainnya|"

func registerDisposals(r chi.Router, a app) {
	r.Get("/api/v1/assets/{id}/disposal-evidence", a.disposalEvidence)
	r.Get("/api/v1/disposals", a.listDisposals)
	r.Get("/api/v1/disposals/analytics", a.disposalAnalytics)
	r.Post("/api/v1/disposals", a.createDisposal)
	r.Post("/api/v1/disposals/groups", a.createDisposalGroup)
	r.Put("/api/v1/disposals/{id}/draft", a.createDisposal)
	r.Get("/api/v1/disposals/{id}", a.disposalDetail)
	r.Patch("/api/v1/disposals/{id}", a.reviseDisposal)
	r.Post("/api/v1/disposals/{id}/transition", a.transitionDisposal)
	r.Post("/api/v1/disposals/{id}/photos", a.addDisposalPhoto)
	r.Get("/api/v1/disposals/{id}/photos", a.listDisposalPhotos)
	r.Get("/api/v1/disposals/{id}/photos/{photoId}", a.downloadDisposalPhoto)
}

func (a app) listDisposals(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	if page > 100000 {
		page = 100000
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(query) > 120 {
		fail(w, 422, "Pencarian terlalu panjang")
		return
	}
	status := r.URL.Query().Get("status")
	if status != "" && !strings.Contains("|draft|submitted|accounting|pending_approval|revision|rejected|approved|completed|cancelled|", "|"+status+"|") {
		fail(w, 422, "Filter status tidak valid")
		return
	}
	filter := ` FROM disposal_requests d JOIN assets a ON a.id=d.asset_id LEFT JOIN disposal_groups g ON g.id=d.group_id
 WHERE ($1='' OR d.request_no ILIKE '%'||$1||'%' OR a.inventory_no ILIKE '%'||$1||'%' OR a.name ILIKE '%'||$1||'%' OR g.number ILIKE '%'||$1||'%')
 AND ($2='' OR d.status=$2) AND (d.status<>'draft' OR d.requested_by=$3) AND wbl_asset_allowed($3,a.id,'asset_read')`
	var total int
	if err = a.db.QueryRow(r.Context(), "SELECT count(*)"+filter, query, status, who(r).ID).Scan(&total); err != nil {
		fail(w, 503, "Jumlah pengajuan belum bisa dimuat")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT d.id,d.asset_id,a.inventory_no,a.name,d.reason,d.status,d.explanation,
  d.created_at,coalesce(d.review_note,''),d.effective_on,d.realized_on,d.report_id,
  d.request_no,coalesce(d.recommendation,''),d.estimated_proceeds::text,d.disposal_method,d.actual_proceeds::text,d.requested_by,
  (SELECT count(*) FROM disposal_request_documents x WHERE x.request_id=d.id),d.staged_review,wbl_disposal_grants($3,d.asset_id),g.number`+filter+
		` ORDER BY d.created_at DESC,d.id DESC LIMIT 25 OFFSET $4`, query, status, who(r).ID, (page-1)*25)
	if err != nil {
		fail(w, 503, "Daftar disposal belum bisa dimuat")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, assetID, no, name, reason, status, explanation, note string
		var created time.Time
		var effective, realized *time.Time
		var reportID, estimated, method, actual *string
		var requestNo, recommendation, requestedBy string
		var groupNo *string
		var staged bool
		var grants []string
		var evidence int
		if err = rows.Scan(&id, &assetID, &no, &name, &reason, &status, &explanation, &created, &note, &effective, &realized, &reportID, &requestNo, &recommendation, &estimated, &method, &actual, &requestedBy, &evidence, &staged, &grants, &groupNo); err != nil {
			fail(w, 503, "Data disposal belum bisa dibaca")
			return
		}
		if who(r).Role != "admin" && requestedBy != who(r).ID && !slices.Contains(grants, "account") {
			actual = nil
			estimated = nil
		}
		items = append(items, map[string]any{"id": id, "asset_id": assetID, "requested_by": requestedBy, "inventory_no": no, "asset": name, "reason": reason, "status": status, "explanation": explanation, "created_at": created, "review_note": note, "effective_on": effective, "realized_on": realized, "report_id": reportID, "request_no": requestNo, "recommendation": recommendation, "estimated_proceeds": estimated, "disposal_method": method, "actual_proceeds": actual, "document_count": evidence, "group_no": groupNo, "available_actions": disposalActions(requestedBy, status, who(r).ID, who(r).Role, staged, grants)})
	}
	if rows.Err() != nil {
		fail(w, 503, "Daftar disposal belum lengkap")
		return
	}
	respond(w, 200, map[string]any{"items": items, "page": page, "page_size": 25, "total": total})
}

func (a app) createDisposal(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var q struct {
		Draft             bool     `json:"draft"`
		AssetID           string   `json:"asset_id"`
		Reason            string   `json:"reason"`
		Explanation       string   `json:"explanation"`
		Recommendation    string   `json:"recommendation"`
		EstimatedProceeds *string  `json:"estimated_proceeds"`
		ReportID          *string  `json:"report_id"`
		DocumentIDs       []string `json:"document_ids"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&q) != nil {
		fail(w, 422, "Isi pengajuan tidak valid")
		return
	}
	q.Explanation = strings.TrimSpace(q.Explanation)
	if !disposalUUID.MatchString(q.AssetID) || (!q.Draft && len([]rune(q.Explanation)) < 12) || len(q.Explanation) > 4000 ||
		!strings.Contains(disposalReasons, "|"+q.Reason+"|") || len(q.Recommendation) > 2000 ||
		(q.EstimatedProceeds != nil && !vehicleMoney.MatchString(*q.EstimatedProceeds)) {
		fail(w, 422, "Aset, alasan, dan uraian minimal 12 karakter wajib diisi")
		return
	}
	if (!q.Draft && len(q.DocumentIDs) == 0) || len(q.DocumentIDs) > 12 {
		fail(w, 422, "Lampirkan setidaknya satu dokumen aset sebelum mengajukan disposal")
		return
	}
	seen := map[string]bool{}
	for _, id := range q.DocumentIDs {
		if !disposalUUID.MatchString(id) || seen[id] {
			fail(w, 422, "Daftar dokumen tidak valid")
			return
		}
		seen[id] = true
	}
	if q.ReportID != nil && !disposalUUID.MatchString(*q.ReportID) {
		fail(w, 422, "Laporan tidak valid")
		return
	}
	if !a.assetAllowed(w, r, q.AssetID, "asset_read") {
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum bisa dibuka")
		return
	}
	defer tx.Rollback(r.Context())
	id := chi.URLParam(r, "id")
	editing := id != ""
	if editing {
		if !disposalUUID.MatchString(id) {
			fail(w, 404, "Draf tidak ditemukan")
			return
		}
		var owner, status, asset string
		err = tx.QueryRow(r.Context(), `SELECT requested_by,status,asset_id FROM disposal_requests WHERE id=$1 FOR UPDATE`, id).Scan(&owner, &status, &asset)
		if err != nil || owner != who(r).ID {
			fail(w, 404, "Draf tidak ditemukan")
			return
		}
		if status != "draft" || asset != q.AssetID {
			fail(w, 409, "Draf sudah berubah atau aset tidak sesuai")
			return
		}
	}
	var active bool
	err = tx.QueryRow(r.Context(), `SELECT archived_at IS NULL FROM assets WHERE id=$1 FOR UPDATE`, q.AssetID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) || !active {
		fail(w, 404, "Aset aktif tidak ditemukan")
		return
	}
	if err != nil {
		fail(w, 503, "Aset belum bisa diperiksa")
		return
	}
	requiredCategory := ""
	if q.Reason == "rusak" || q.Reason == "rusak_berat" {
		requiredCategory = "berita_acara_kerusakan"
	}
	if q.Reason == "hilang" {
		requiredCategory = "berita_acara_kehilangan"
	}
	hasRequiredDocument := false
	for _, doc := range q.DocumentIDs {
		var category string
		err = tx.QueryRow(r.Context(), `SELECT d.category FROM asset_documents ad JOIN documents d ON d.id=ad.document_id
   WHERE ad.asset_id=$1 AND ad.document_id=$2 AND wbl_document_allowed($3,d.id,'asset_read')
   AND EXISTS(SELECT 1 FROM document_versions v WHERE v.document_id=d.id)`, q.AssetID, doc, who(r).ID).Scan(&category)
		if err != nil {
			fail(w, 422, "Dokumen harus terhubung ke aset dan memiliki file yang bisa diakses")
			return
		}
		if category == requiredCategory {
			hasRequiredDocument = true
		}
	}
	if !q.Draft && requiredCategory != "" && !hasRequiredDocument {
		fail(w, 422, "Berita acara dengan kategori yang sesuai wajib dilampirkan")
		return
	}
	if !q.Draft && (q.Reason == "rusak" || q.Reason == "rusak_berat" || q.Reason == "hilang") {
		if q.ReportID == nil {
			fail(w, 422, "Laporan terkait wajib dilampirkan")
			return
		}
		var evidence bool
		err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM damage_reports dr
   WHERE dr.id=$1 AND dr.asset_id=$2 AND (($3='hilang' AND dr.incident_type='loss' AND dr.status='diterima') OR ($3<>'hilang' AND dr.incident_type='damage' AND EXISTS(SELECT 1 FROM report_photos p WHERE p.report_id=dr.id))))`, q.ReportID, q.AssetID, q.Reason).Scan(&evidence)
		if err != nil || !evidence {
			fail(w, 422, "Laporan terkait atau foto bukti kerusakan tidak ditemukan")
			return
		}
	}
	status, action := "submitted", "submit"
	var previous *string
	if q.Draft {
		status, action = "draft", "save_draft"
	}
	if q.ReportID != nil {
		var linked bool
		if err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM damage_reports WHERE id=$1 AND asset_id=$2)`, q.ReportID, q.AssetID).Scan(&linked); err != nil || !linked {
			fail(w, 422, "Laporan bukan milik aset ini")
			return
		}
	}
	if editing {
		draft := "draft"
		previous = &draft
		_, err = tx.Exec(r.Context(), `UPDATE disposal_requests SET reason=$2,explanation=$3,report_id=$4,status=$5,recommendation=$6,estimated_proceeds=$7,updated_at=now() WHERE id=$1`, id, q.Reason, q.Explanation, q.ReportID, status, strings.TrimSpace(q.Recommendation), q.EstimatedProceeds)
		if err == nil {
			_, err = tx.Exec(r.Context(), `DELETE FROM disposal_request_documents WHERE request_id=$1`, id)
		}
	} else {
		err = tx.QueryRow(r.Context(), `INSERT INTO disposal_requests(asset_id,reason,explanation,report_id,requested_by,status,recommendation,estimated_proceeds)
   VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, q.AssetID, q.Reason, q.Explanation, q.ReportID, who(r).ID, status, strings.TrimSpace(q.Recommendation), q.EstimatedProceeds).Scan(&id)
	}
	if err != nil {
		fail(w, 409, "Draf gagal disimpan atau aset sudah memiliki pengajuan aktif")
		return
	}
	for _, doc := range q.DocumentIDs {
		if _, err = tx.Exec(r.Context(), `INSERT INTO disposal_request_documents(request_id,document_id) VALUES($1,$2)`, id, doc); err != nil {
			fail(w, 503, "Gagal menautkan dokumen")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO disposal_events(request_id,actor_id,from_status,to_status) VALUES($1,$2,$3,$4)`, id, who(r).ID, previous, status); err != nil {
		fail(w, 503, "Gagal mencatat riwayat")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id) VALUES($1,$3,'disposal',$2)`, who(r).ID, id, action); err != nil {
		fail(w, 503, "Gagal mencatat audit")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 503, "Pengajuan belum tersimpan")
		return
	}
	code := 201
	if editing {
		code = 200
	}
	respond(w, code, map[string]string{"id": id, "status": status})
}

func (a app) disposalDetail(w http.ResponseWriter, r *http.Request) {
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
	rows, err := a.db.Query(r.Context(), `SELECT d.id,doc.id,doc.title,doc.sensitivity,x.version_id,x.evidence_category,x.workflow_stage,v.sha256,v.uploaded_by,v.created_at
 FROM disposal_requests d JOIN disposal_request_documents x ON x.request_id=d.id
 JOIN documents doc ON doc.id=x.document_id LEFT JOIN document_versions v ON v.id=x.version_id AND v.document_id=doc.id
 WHERE d.id=$1 AND wbl_document_allowed($2,doc.id,'asset_read')`, id, who(r).ID)
	if err != nil {
		fail(w, 503, "Bukti belum bisa dimuat")
		return
	}
	docs := []any{}
	for rows.Next() {
		var requestID, docID, title, sensitivity string
		var version, category, stage, checksum, uploader *string
		var uploadedAt *time.Time
		if err = rows.Scan(&requestID, &docID, &title, &sensitivity, &version, &category, &stage, &checksum, &uploader, &uploadedAt); err != nil {
			rows.Close()
			fail(w, 503, "Bukti belum bisa dibaca")
			return
		}
		docs = append(docs, map[string]any{"id": docID, "title": title, "sensitivity": sensitivity, "version_id": version, "category": category, "stage": stage, "sha256": checksum, "uploaded_by": uploader, "uploaded_at": uploadedAt})
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		fail(w, 503, "Bukti belum lengkap")
		return
	}
	history, err := a.db.Query(r.Context(), `SELECT e.id,e.actor_role,e.from_status,e.to_status,coalesce(e.note,''),e.created_at,u.full_name
 FROM disposal_events e JOIN users u ON u.id=e.actor_id WHERE e.request_id=$1 ORDER BY e.created_at,e.id`, id)
	if err != nil {
		fail(w, 503, "Riwayat belum bisa dimuat")
		return
	}
	defer history.Close()
	events := []any{}
	for history.Next() {
		var eventID string
		var from, actorRole *string
		var to, note, actor string
		var at time.Time
		if err = history.Scan(&eventID, &actorRole, &from, &to, &note, &at, &actor); err != nil {
			fail(w, 503, "Riwayat belum bisa dibaca")
			return
		}
		events = append(events, map[string]any{"id": eventID, "role": actorRole, "from": from, "to": to, "note": note, "at": at, "actor": actor})
	}
	if history.Err() != nil {
		fail(w, 503, "Riwayat belum lengkap")
		return
	}
	approved, err := a.db.Query(r.Context(), `SELECT e.id,d.id,d.title,x.version_id,e.created_at,v.version_no FROM disposal_approval_documents x
 JOIN disposal_events e ON e.id=x.event_id JOIN documents d ON d.id=x.document_id JOIN document_versions v ON v.id=x.version_id
 WHERE e.request_id=$1 AND wbl_document_allowed($2,d.id,'asset_read') ORDER BY e.created_at DESC,d.title`, id, who(r).ID)
	if err != nil {
		fail(w, 503, "Bukti persetujuan belum bisa dimuat")
		return
	}
	defer approved.Close()
	snapshots := []any{}
	for approved.Next() {
		var eventID, doc, title, version string
		var at time.Time
		var number int
		if err = approved.Scan(&eventID, &doc, &title, &version, &at, &number); err != nil {
			fail(w, 503, "Versi persetujuan belum bisa dibaca")
			return
		}
		snapshots = append(snapshots, map[string]any{"event_id": eventID, "id": doc, "title": title, "version_id": version, "at": at, "version_no": number})
	}
	if approved.Err() != nil {
		fail(w, 503, "Riwayat persetujuan belum lengkap")
		return
	}
	result := map[string]any{"documents": docs, "events": events, "approved_documents": snapshots}
	var unit, applicant, owner, status string
	var department *string
	var estimated, actual *string
	var grants []string
	if err = a.db.QueryRow(r.Context(), `SELECT b.name,p.name,u.full_name,d.requested_by,d.status,
 d.estimated_proceeds::text,d.actual_proceeds::text,wbl_disposal_grants($2,d.asset_id) FROM disposal_requests d JOIN assets a ON a.id=d.asset_id
 JOIN business_units b ON b.id=a.unit_id LEFT JOIN departments p ON p.id=a.department_id JOIN users u ON u.id=d.requested_by
 WHERE d.id=$1`, id, who(r).ID).Scan(&unit, &department, &applicant, &owner, &status, &estimated, &actual, &grants); err != nil {
		fail(w, 503, "Identitas pengajuan belum tersedia")
		return
	}
	result["unit"] = unit
	result["department"] = department
	result["applicant"] = applicant
	canReadFinancials := who(r).Role == "admin" || slices.Contains(grants, "account")
	if canReadFinancials || owner == who(r).ID {
		result["estimated_proceeds"] = estimated
		result["actual_proceeds"] = actual
	}
	var group json.RawMessage
	if err = a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('id',g.id,'number',g.number,'total',count(*),'completed',count(*) FILTER(WHERE member.status='completed'),'open',count(*) FILTER(WHERE member.status NOT IN ('cancelled','rejected','completed')))
 FROM disposal_requests item JOIN disposal_groups g ON g.id=item.group_id JOIN disposal_requests member ON member.group_id=g.id
 WHERE item.id=$1 AND (member.status<>'draft' OR member.requested_by=$2) AND wbl_asset_allowed($2,member.asset_id,'asset_read') GROUP BY g.id`, id, who(r).ID).Scan(&group); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		fail(w, 503, "Ringkasan kelompok belum tersedia.")
		return
	}
	result["group"] = group
	if canReadFinancials {
		var snapshot json.RawMessage
		err = a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('effective_on',effective_on,'policy_version',policy_version,
    'acquisition',acquisition::text,'basis',basis::text,'accumulated',accumulated::text,'revaluation_delta',revaluation_delta::text,
    'book_value',book_value::text,'residual',residual::text,'proceeds',proceeds::text,'costs',costs::text)
    FROM disposal_financial_snapshots WHERE request_id=$1`, id).Scan(&snapshot)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			fail(w, 503, "Ringkasan keuangan belum tersedia")
			return
		}
		result["financial_snapshot"] = snapshot
		if len(snapshot) == 0 && slices.Contains([]string{"submitted", "accounting", "pending_approval", "approved"}, status) {
			// Match realization's opening-month value without creating a historical snapshot.
			var projection json.RawMessage
			err = a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('kind','projection','effective_on',p.day,
 'policy_version','demo-opening-v1','acquisition',f.purchase_cost::text,'basis',m.basis::text,
 'accumulated',(m.accumulated-m.expense)::text,'book_value',(m.closing_value+m.expense)::text,
 'residual',coalesce(rv.residual,f.residual)::text,'revaluation_delta',(rv.proposed_value-rv.previous_value)::text)
 FROM disposal_requests d JOIN assets a ON a.id=d.asset_id
 CROSS JOIN (SELECT (now() AT TIME ZONE 'Asia/Makassar')::date AS day) p
 JOIN LATERAL wbl_asset_movement(date_trunc('month',p.day)::date) m ON m.asset_id=a.id
 CROSS JOIN LATERAL wbl_financial_profile(a.id,date_trunc('month',p.day)::date) f
 LEFT JOIN LATERAL (SELECT proposed_value,previous_value,residual FROM asset_revaluations
 WHERE asset_id=a.id AND approved_at IS NOT NULL AND applies_from<=date_trunc('month',p.day)::date
 ORDER BY applies_from DESC LIMIT 1) rv ON true WHERE d.id=$1`, id).Scan(&projection)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				fail(w, 503, "Proyeksi keuangan belum tersedia")
				return
			}
			result["financial_projection"] = projection
		}
	}
	respond(w, 200, result)
}

func (a app) transitionDisposal(w http.ResponseWriter, r *http.Request) {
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
	var q struct {
		Costs          *string  `json:"costs"`
		VersionIDs     []string `json:"realization_versions"`
		Action         string   `json:"action"`
		Note           string   `json:"note"`
		EffectiveOn    string   `json:"effective_on"`
		Method         string   `json:"method"`
		ActualProceeds *string  `json:"actual_proceeds"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&q) != nil {
		fail(w, 422, "Keputusan tidak valid")
		return
	}
	q.Note = strings.TrimSpace(q.Note)
	if len(q.Note) > 2000 {
		fail(w, 422, "Catatan terlalu panjang")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum bisa dibuka")
		return
	}
	defer tx.Rollback(r.Context())
	var old, assetID, owner string
	var staged, accounting bool
	var grants []string
	err = tx.QueryRow(r.Context(), `SELECT status,asset_id,requested_by,staged_review,accounting_review,wbl_disposal_grants($2,asset_id) FROM disposal_requests WHERE id=$1 FOR UPDATE`, id, who(r).ID).Scan(&old, &assetID, &owner, &staged, &accounting, &grants)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Pengajuan tidak ditemukan")
		return
	}
	if err != nil {
		fail(w, 503, "Pengajuan belum bisa diperiksa")
		return
	}
	destinations := map[string]string{"approve": "approved", "reject": "rejected", "request_revision": "revision", "resubmit": "submitted", "cancel": "cancelled", "complete": "completed"}
	destinations["verify"] = "pending_approval"
	if accounting {
		destinations["verify"] = "accounting"
	}
	destinations["account"] = "pending_approval"
	next, known := destinations[q.Action]
	if !known {
		fail(w, 422, "Tindakan tidak dikenal")
		return
	}
	if !slices.Contains(disposalActions(owner, old, who(r).ID, who(r).Role, staged, grants), q.Action) || (q.Action != "approve" && len([]rune(q.Note)) < 8) {
		fail(w, 409, "Peran, catatan, atau tahap pengajuan tidak sesuai")
		return
	}
	if next == "approved" || next == "completed" || next == "accounting" || next == "pending_approval" {
		if _, err = tx.Exec(r.Context(), `SELECT d.id FROM documents d JOIN disposal_request_documents x ON x.document_id=d.id WHERE x.request_id=$1 ORDER BY d.id FOR SHARE OF d`, id); err != nil {
			fail(w, 503, "Bukti belum bisa dikunci")
			return
		}
		var stale bool
		err = tx.QueryRow(r.Context(), `SELECT NOT EXISTS(SELECT 1 FROM disposal_request_documents WHERE request_id=$1) OR EXISTS(SELECT 1 FROM disposal_request_documents x
   WHERE x.request_id=$1 AND (x.version_id IS NULL OR x.version_id IS DISTINCT FROM
   (SELECT v.id FROM document_versions v WHERE v.document_id=x.document_id ORDER BY version_no DESC LIMIT 1)))`, id).Scan(&stale)
		if err != nil {
			fail(w, 503, "Versi bukti belum bisa diperiksa")
			return
		}
		if stale {
			fail(w, 409, "Bukti berubah atau versi lama belum terverifikasi. Kembalikan pengajuan untuk revisi.")
			return
		}
	}
	var effective any
	if next == "completed" {
		if !strings.Contains(disposalMethods, "|"+q.Method+"|") || (q.ActualProceeds != nil && !vehicleMoney.MatchString(*q.ActualProceeds)) {
			fail(w, 422, "Metode disposal atau nilai realisasi tidak valid")
			return
		}
		day, parseErr := time.Parse("2006-01-02", q.EffectiveOn)
		today := time.Now().In(time.FixedZone("WITA", 8*3600)).Format("2006-01-02")
		if parseErr != nil || q.EffectiveOn > today {
			fail(w, 422, "Tanggal realisasi harus valid dan tidak boleh di masa depan")
			return
		}
		var beforeAcquisition bool
		err = tx.QueryRow(r.Context(), `SELECT acquired_on IS NOT NULL AND acquired_on > $2::date FROM assets WHERE id=$1`, assetID, q.EffectiveOn).Scan(&beforeAcquisition)
		if err != nil || beforeAcquisition {
			fail(w, 422, "Tanggal realisasi tidak boleh mendahului perolehan aset")
			return
		}
		if _, err = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtext('wbl-depreciation-commercial'))`); err != nil {
			fail(w, 503, "Kunci periode belum tersedia")
			return
		}
		var locked bool
		err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM depreciation_periods
   WHERE locked_at IS NOT NULL AND period_start>=date_trunc('month',$1::date)::date)`, q.EffectiveOn).Scan(&locked)
		if err != nil || locked {
			fail(w, 409, "Periksa periode penyusutan yang terkunci sebelum realisasi")
			return
		}
		if !simulationAllowed(r.Context(), tx) {
			fail(w, 409, "Kebijakan akuntansi disposal belum diaktifkan untuk lingkungan ini.")
			return
		}
		if q.Costs != nil && !vehicleMoney.MatchString(*q.Costs) {
			fail(w, 422, "Biaya disposal tidak valid")
			return
		}
		if q.Method == "dijual" && q.ActualProceeds == nil {
			fail(w, 422, "Isi nilai realisasi penjualan")
			return
		}
		if _, err = tx.Exec(r.Context(), `SELECT id FROM assets WHERE id=$1 FOR UPDATE`, assetID); err != nil {
			fail(w, 503, "Aset belum dapat dikunci")
			return
		}
		tag, err := tx.Exec(r.Context(), `INSERT INTO disposal_financial_snapshots(request_id,asset_id,effective_on,policy_version,acquisition,basis,accumulated,revaluation_delta,book_value,residual,proceeds,costs)
  SELECT $1,a.id,$3,'demo-opening-v1',f.purchase_cost,m.basis,m.accumulated-m.expense,
    rv.proposed_value-rv.previous_value,m.closing_value+m.expense,coalesce(rv.residual,f.residual),$4,$5
  FROM assets a JOIN wbl_asset_movement(date_trunc('month',$3::date)::date) m ON m.asset_id=a.id
  CROSS JOIN LATERAL wbl_financial_profile(a.id,date_trunc('month',$3::date)::date) f
  LEFT JOIN LATERAL (SELECT proposed_value,previous_value,residual FROM asset_revaluations
    WHERE asset_id=a.id AND approved_at IS NOT NULL AND applies_from<=date_trunc('month',$3::date)::date
    ORDER BY applies_from DESC LIMIT 1) rv ON true WHERE a.id=$2`, id, assetID, q.EffectiveOn, q.ActualProceeds, q.Costs)
		if err != nil {
			fail(w, 503, "Snapshot keuangan belum dapat disimpan")
			return
		}
		if tag.RowsAffected() != 1 {
			fail(w, 422, "Lengkapi profil penyusutan sebelum realisasi")
			return
		}
		tag, execErr := tx.Exec(r.Context(), `UPDATE assets SET archived_at=now(),usage_status='disposed',updated_at=now()
   WHERE id=$1 AND archived_at IS NULL`, assetID)
		if execErr != nil || tag.RowsAffected() != 1 {
			fail(w, 409, "Aset sudah tidak aktif")
			return
		}
		if _, err = tx.Exec(r.Context(), `UPDATE maintenance_plans SET active=false WHERE asset_id=$1`, assetID); err != nil {
			fail(w, 503, "Jadwal perawatan belum bisa dihentikan")
			return
		}
		effective = day.Format("2006-01-02")
	}
	_, err = tx.Exec(r.Context(), `UPDATE disposal_requests SET status=$2,reviewed_by=$3,review_note=$4,
  effective_on=coalesce($5::date,effective_on),
  realized_on=CASE WHEN $2='completed' THEN (now() AT TIME ZONE 'Asia/Makassar')::date ELSE realized_on END,
  realization_note=CASE WHEN $2='completed' THEN $4 ELSE realization_note END,
  disposal_method=CASE WHEN $2='completed' THEN $6 ELSE disposal_method END,
  actual_proceeds=CASE WHEN $2='completed' THEN $7::numeric ELSE actual_proceeds END,updated_at=now()
  WHERE id=$1`, id, next, who(r).ID, q.Note, effective, q.Method, q.ActualProceeds)
	if err != nil {
		fail(w, 503, "Status belum bisa diperbarui")
		return
	}
	var eventID string
	if err = tx.QueryRow(r.Context(), `INSERT INTO disposal_events(request_id,actor_id,from_status,to_status,note)
 VALUES($1,$2,$3,$4,$5) RETURNING id`, id, who(r).ID, old, next, q.Note).Scan(&eventID); err != nil {
		fail(w, 503, "Riwayat belum bisa disimpan")
		return
	}
	if next == "completed" {
		err = pinRealizationEvidence(r.Context(), tx, id, assetID, eventID, q.Method, q.VersionIDs)
		if errors.Is(err, errRealizationEvidence) {
			fail(w, 422, err.Error())
			return
		}
		if err != nil {
			fail(w, 503, "Bukti realisasi belum tersimpan")
			return
		}
	}
	if next == "approved" || next == "accounting" || next == "pending_approval" {
		if _, err = tx.Exec(r.Context(), `INSERT INTO disposal_approval_documents(event_id,document_id,version_id,evidence_category)
    SELECT $1,document_id,version_id,evidence_category FROM disposal_request_documents WHERE request_id=$2`, eventID, id); err != nil {
			fail(w, 503, "Versi persetujuan belum tersimpan")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes)
 VALUES($1,$2,'disposal',$3,jsonb_build_object('from',$4::text,'to',$5::text))`, who(r).ID, q.Action, id, old, next); err != nil {
		fail(w, 503, "Audit belum bisa disimpan")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 503, "Keputusan belum tersimpan")
		return
	}
	respond(w, 200, map[string]string{"id": id, "status": next})
}

func (a app) disposalEvidence(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	if !a.assetAllowed(w, r, id, "asset_read") {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT d.id,d.title,v.id,d.category FROM asset_documents ad
 JOIN documents d ON d.id=ad.document_id
 JOIN LATERAL (SELECT id FROM document_versions WHERE document_id=d.id ORDER BY version_no DESC LIMIT 1) v ON true
 WHERE ad.asset_id=$1
 AND wbl_document_allowed($2,d.id,'asset_read') ORDER BY d.created_at DESC`, id, who(r).ID)
	if err != nil {
		fail(w, 503, "Dokumen aset belum bisa dimuat")
		return
	}
	docs := []any{}
	for rows.Next() {
		var docID, title, version, category string
		if err = rows.Scan(&docID, &title, &version, &category); err != nil {
			rows.Close()
			fail(w, 503, "Dokumen aset belum bisa dibaca")
			return
		}
		docs = append(docs, map[string]string{"id": docID, "title": title, "version_id": version, "category": category})
	}
	rows.Close()
	if rows.Err() != nil {
		fail(w, 503, "Dokumen belum lengkap")
		return
	}
	reports, err := a.db.Query(r.Context(), `SELECT dr.id,dr.description,dr.incident_type,dr.status,EXISTS(SELECT 1 FROM report_photos p WHERE p.report_id=dr.id) FROM damage_reports dr
 WHERE dr.asset_id=$1
 ORDER BY dr.created_at DESC LIMIT 20`, id)
	if err != nil {
		fail(w, 503, "Laporan bukti belum bisa dimuat")
		return
	}
	defer reports.Close()
	items := []any{}
	for reports.Next() {
		var reportID, description, incidentType, status string
		var hasPhoto bool
		if err = reports.Scan(&reportID, &description, &incidentType, &status, &hasPhoto); err != nil {
			fail(w, 503, "Laporan bukti belum bisa dibaca")
			return
		}
		items = append(items, map[string]any{"id": reportID, "description": description, "incident_type": incidentType, "status": status, "has_photo": hasPhoto})
	}
	if reports.Err() != nil {
		fail(w, 503, "Laporan bukti belum lengkap")
		return
	}
	respond(w, 200, map[string]any{"documents": docs, "reports": items})
}

func (a app) reviseDisposal(w http.ResponseWriter, r *http.Request) {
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
	var q struct {
		Reason            string   `json:"reason"`
		Explanation       string   `json:"explanation"`
		Recommendation    string   `json:"recommendation"`
		EstimatedProceeds *string  `json:"estimated_proceeds"`
		ReportID          *string  `json:"report_id"`
		DocumentIDs       []string `json:"document_ids"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&q) != nil {
		fail(w, 422, "Perubahan tidak valid")
		return
	}
	q.Explanation = strings.TrimSpace(q.Explanation)
	if !strings.Contains(disposalReasons, "|"+q.Reason+"|") ||
		len([]rune(q.Explanation)) < 12 || len(q.Explanation) > 4000 || len(q.DocumentIDs) == 0 || len(q.DocumentIDs) > 12 ||
		len(q.Recommendation) > 2000 || (q.EstimatedProceeds != nil && !vehicleMoney.MatchString(*q.EstimatedProceeds)) {
		fail(w, 422, "Alasan, uraian, dan dokumen pendukung wajib diisi")
		return
	}
	seen := map[string]bool{}
	for _, doc := range q.DocumentIDs {
		if !disposalUUID.MatchString(doc) || seen[doc] {
			fail(w, 422, "Daftar dokumen tidak valid")
			return
		}
		seen[doc] = true
	}
	if q.ReportID != nil && !disposalUUID.MatchString(*q.ReportID) {
		fail(w, 422, "Laporan tidak valid")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum bisa dibuka")
		return
	}
	defer tx.Rollback(r.Context())
	var assetID, owner, status string
	err = tx.QueryRow(r.Context(), `SELECT asset_id,requested_by,status FROM disposal_requests WHERE id=$1 FOR UPDATE`, id).Scan(&assetID, &owner, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Pengajuan tidak ditemukan")
		return
	}
	if err != nil {
		fail(w, 503, "Pengajuan belum bisa diperiksa")
		return
	}
	if owner != who(r).ID || status != "revision" {
		fail(w, 403, "Hanya pemohon dapat memperbaiki pengajuan yang dikembalikan")
		return
	}
	requiredCategory := ""
	if q.Reason == "rusak" || q.Reason == "rusak_berat" {
		requiredCategory = "berita_acara_kerusakan"
	}
	if q.Reason == "hilang" {
		requiredCategory = "berita_acara_kehilangan"
	}
	hasRequiredDocument := false
	for _, doc := range q.DocumentIDs {
		var category string
		err = tx.QueryRow(r.Context(), `SELECT d.category FROM asset_documents ad JOIN documents d ON d.id=ad.document_id
   WHERE ad.asset_id=$1 AND ad.document_id=$2 AND wbl_document_allowed($3,d.id,'asset_read')
   AND EXISTS(SELECT 1 FROM document_versions v WHERE v.document_id=d.id)`, assetID, doc, who(r).ID).Scan(&category)
		if err != nil {
			fail(w, 422, "Dokumen harus terhubung ke aset dan memiliki file")
			return
		}
		if category == requiredCategory {
			hasRequiredDocument = true
		}
	}
	if requiredCategory != "" && !hasRequiredDocument {
		fail(w, 422, "Berita acara dengan kategori yang sesuai wajib dilampirkan")
		return
	}
	if q.Reason == "rusak" || q.Reason == "rusak_berat" || q.Reason == "hilang" {
		if q.ReportID == nil {
			fail(w, 422, "Laporan terkait wajib dilampirkan")
			return
		}
		var evidence bool
		err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM damage_reports dr
   WHERE dr.id=$1 AND dr.asset_id=$2 AND (($3='hilang' AND dr.incident_type='loss' AND dr.status='diterima') OR ($3<>'hilang' AND dr.incident_type='damage' AND EXISTS(SELECT 1 FROM report_photos p WHERE p.report_id=dr.id))))`, q.ReportID, assetID, q.Reason).Scan(&evidence)
		if err != nil || !evidence {
			fail(w, 422, "Laporan terkait atau foto bukti kerusakan tidak ditemukan")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `UPDATE disposal_requests SET reason=$2,explanation=$3,report_id=$4,recommendation=$5,estimated_proceeds=$6,updated_at=now() WHERE id=$1`,
		id, q.Reason, q.Explanation, q.ReportID, strings.TrimSpace(q.Recommendation), q.EstimatedProceeds); err != nil {
		fail(w, 503, "Perubahan gagal disimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `DELETE FROM disposal_request_documents WHERE request_id=$1`, id); err != nil {
		fail(w, 503, "Perubahan dokumen gagal")
		return
	}
	for _, doc := range q.DocumentIDs {
		if _, err = tx.Exec(r.Context(), `INSERT INTO disposal_request_documents(request_id,document_id) VALUES($1,$2)`, id, doc); err != nil {
			fail(w, 503, "Dokumen gagal ditautkan")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id)
 VALUES($1,'revise','disposal',$2)`, who(r).ID, id); err != nil {
		fail(w, 503, "Audit gagal disimpan")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 503, "Perubahan belum tersimpan")
		return
	}
	respond(w, 200, map[string]string{"id": id, "status": "revision"})
}

func (a app) canReadDisposal(w http.ResponseWriter, r *http.Request, id string) bool {
	var allowed bool
	err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM disposal_requests WHERE id=$1 AND (status<>'draft' OR requested_by=$2) AND wbl_asset_allowed($2,asset_id,'asset_read'))`, id, who(r).ID).Scan(&allowed)
	if err != nil {
		fail(w, 503, "Pengajuan belum dapat diperiksa")
		return false
	}
	if !allowed {
		fail(w, 404, "Pengajuan tidak ditemukan")
		return false
	}
	return true
}
