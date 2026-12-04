package apiapp

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
)

func registerOperations(r chi.Router, a app) {
	registerAccessScopes(r, a)
	registerDisposals(r, a)
	registerDisposalGroupDetails(r, a)
	registerVerification(r, a)
	registerLegal(r, a)
	registerLegalAmendments(r, a)
	registerLocationMetadata(r, a)
	r.Get("/api/v1/admin/responsibilities", a.responsibilities)
	r.Post("/api/v1/admin/responsibilities", a.responsibilities)
	r.Get("/api/v1/reports/export/{kind}/{format}", a.exportReport)
	r.Get("/api/v1/reports/catalog", a.reportCatalog)
	r.Get("/api/v1/storage/limits", uploadLimits)
	r.Get("/api/v1/admin/audit-feed", a.auditFeed)
	r.Get("/api/v1/admin/worker-status", a.workerStatus)
	r.Get("/api/v1/registers/{kind}", a.operationRegister)
	r.Get("/api/v1/locations/map", a.locationMap)
	r.Get("/api/v1/assets/{id}/coordinates", a.assetCoordinates)
	r.Patch("/api/v1/assets/{id}/coordinates", a.updateAssetCoordinates)
	r.Patch("/api/v1/locations/{id}/coordinates", a.updateLocationCoordinates)
	r.Put("/api/v1/assets/{id}", a.updateAsset)
	r.Get("/api/v1/master/asset-edit-options", a.assetEditOptions)
	r.Post("/api/v1/master/asset-subcategories", a.createSubcategory)
	r.Post("/api/v1/assets/{id}/transfer", a.transferAsset)
	r.Get("/api/v1/assets/{id}/transfers", a.assetTransfers)
	r.Get("/api/v1/assets/export.xlsx", a.exportAssets)
	r.Post("/api/v1/assets/import.xlsx", a.importAssets)
	r.Get("/api/v1/reporting/assets", a.reporterAssets)
	r.Get("/api/v1/locations/tree", a.locationTree)
	r.Post("/api/v1/locations", a.createLocation)
	r.Post("/api/v1/vehicles/{id}/odometer", a.recordOdometer)
	r.Post("/api/v1/vehicles/{id}/registration", a.registerVehicle)
	r.Get("/api/v1/vehicles/{id}/renewals", a.vehicleRenewals)
	r.Get("/api/v1/vehicles/{id}/documents", a.vehicleDocuments)
	r.Post("/api/v1/vehicles/{id}/documents/{category}", a.saveVehicleDocument)
	r.Post("/api/v1/vehicles/{id}/renewals", a.createVehicleRenewal)
	r.Get("/api/v1/admin/users", a.listUsers)
	r.Post("/api/v1/admin/users", a.createUser)
	r.Post("/api/v1/admin/users/{id}/account", a.updateAccount)
	r.Patch("/api/v1/admin/users/{id}/role", a.changeUserRole)
	r.Get("/api/v1/admin/audit", a.listAudit)
	r.Get("/api/v1/maintenance/plans", a.plans)
	r.Get("/api/v1/maintenance/work-orders", a.workOrders)
	r.Post("/api/v1/reports/{id}/review", a.reviewReport)
	r.Post("/api/v1/reports/{id}/photos", a.uploadReportPhoto)
	r.Get("/api/v1/reports/{id}/photos", a.listReportPhotos)
	r.Get("/api/v1/reports/{id}/photos/{photoId}", a.downloadReportPhoto)
	r.Patch("/api/v1/maintenance/work-orders/{id}", a.updateWorkOrder)
	r.Post("/api/v1/maintenance/work-orders/{id}/approval", a.maintenanceApproval)
	r.Get("/api/v1/maintenance/assignees", a.maintenanceAssignees)
	r.Get("/api/v1/maintenance/calendar", a.maintenanceCalendar)
	r.Post("/api/v1/maintenance/requests", a.createMaintenanceRequest)
	r.Get("/api/v1/maintenance/overview", a.maintenanceOverview)
	r.Get("/api/v1/maintenance/report-options", a.maintenanceReportOptions)
	r.Get("/api/v1/maintenance/work-orders/{id}/detail", a.maintenanceDetail)
	r.Get("/api/v1/maintenance/work-orders/{id}/evidence", a.maintenanceEvidence)
	r.Post("/api/v1/maintenance/work-orders/{id}/evidence", a.maintenanceEvidence)
	r.Get("/api/v1/maintenance/work-orders/{id}/evidence/{evidence}", a.maintenanceEvidence)
	r.Post("/api/v1/maintenance/work-orders/{id}/revision", a.maintenanceRevision)
	r.Post("/api/v1/maintenance/work-orders/{id}/costs", a.maintenanceCost)
	r.Patch("/api/v1/maintenance/work-orders/{id}/costs/{cost}/evidence", a.maintenanceCostEvidence)
	r.Get("/api/v1/assets/{id}/maintenance", a.assetMaintenanceHistory)
	r.Get("/api/v1/assets/{id}/history", a.assetHistory)
	r.Get("/api/v1/admin/maintenance-responsibilities", a.maintenanceResponsibilities)
	r.Post("/api/v1/admin/maintenance-responsibilities", a.maintenanceResponsibilities)
	r.Get("/api/v1/notifications", a.notifications)
	r.Patch("/api/v1/notifications/{id}/read", a.readNotification)
	r.Get("/api/v1/documents", a.documents)
	r.Get("/api/v1/document-archive", a.documentArchive)
	r.Post("/api/v1/documents", a.createDocument)
	r.Post("/api/v1/documents/{id}/versions", a.uploadDocument)
	r.Get("/api/v1/documents/{id}/versions", a.documentVersions)
	r.Patch("/api/v1/documents/{id}/metadata", a.documentMetadata)
	r.Get("/api/v1/documents/{id}/file", a.downloadDocument)
	r.Get("/api/v1/asset-accounting/categories", a.accountingCategories)
	r.Get("/api/v1/asset-accounting/movement", a.assetMovement)
	r.Get("/api/v1/asset-accounting/revaluations", a.listRevaluations)
	r.Post("/api/v1/asset-accounting/revaluations", a.draftRevaluation)
	r.Post("/api/v1/asset-accounting/revaluations/{id}/approve", a.approveRevaluation)
	r.Get("/api/v1/assets/{id}/photo", a.assetPhoto)
	r.Get("/api/v1/assets/{id}/financial-summary", a.assetFinancialSummary)
	r.Get("/api/v1/assets/{id}/financial-corrections", a.financialCorrection)
	r.Post("/api/v1/assets/{id}/financial-corrections", a.financialCorrection)
	r.Get("/api/v1/assets/{id}/photos", a.assetGallery)
	r.Post("/api/v1/assets/{id}/photos", a.uploadAssetGallery)
	r.Get("/api/v1/assets/{id}/photos/{photoId}", a.assetGalleryFile)
	r.Post("/api/v1/assets/{id}/photos/{photoId}/{action}", a.changeAssetGallery)
	r.Get("/api/v1/depreciation/policies", a.depreciationPolicies)
	r.Post("/api/v1/depreciation/policies", a.createDepreciationPolicy)
	r.Post("/api/v1/depreciation/periods", a.generateDepreciation)
	r.Get("/api/v1/depreciation/periods", a.depreciationPeriods)
	r.Post("/api/v1/depreciation/periods/{id}/lock", a.lockDepreciation)
}

func (a app) reporterAssets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if len(q) < 2 {
		respond(w, 200, []any{})
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT a.id,a.inventory_no,a.name,coalesce(l.name,'') FROM assets a LEFT JOIN locations l ON l.id=a.location_id WHERE a.archived_at IS NULL AND wbl_asset_allowed($2,a.id,'asset_report') AND (a.inventory_no ILIKE '%'||$1||'%' OR a.name ILIKE '%'||$1||'%') ORDER BY a.inventory_no LIMIT 20`, q, who(r).ID)
	if err != nil {
		fail(w, 500, "Pencarian gagal")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, no, name, location string
		if rows.Scan(&id, &no, &name, &location) == nil {
			items = append(items, map[string]string{"id": id, "inventory_no": no, "name": name, "location": location})
		}
	}
	respond(w, 200, items)
}

func (a app) plans(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT p.id,a.name,p.title,CASE WHEN p.interval_km IS NULL THEN p.next_due::text ELSE p.next_due_km::text||' km' END,p.active FROM maintenance_plans p JOIN assets a ON a.id=p.asset_id WHERE wbl_asset_allowed($1,a.id,'asset_read') ORDER BY p.next_due LIMIT 100`, who(r).ID)
	if err != nil {
		fail(w, 500, "Gagal memuat rencana")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, name, title string
		var due string
		var active bool
		if rows.Scan(&id, &name, &title, &due, &active) == nil {
			items = append(items, map[string]any{"id": id, "asset": name, "title": title, "next_due": due, "active": active})
		}
	}
	respond(w, 200, items)
}
func (a app) workOrders(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT w.id,a.name,w.status,w.created_at,w.diagnosis,w.action_taken,w.approval_status,
 wbl_maintenance_granted($1,w.asset_id,'approve') AND w.requested_by IS DISTINCT FROM $1::uuid AND w.approval_status='pending' AS can_approve,
 w.assignee_id=$1::uuid AND w.approval_status='approved' AS can_execute,
 wbl_maintenance_granted($1,w.asset_id,'verify') AND w.assignee_id IS DISTINCT FROM $1::uuid AND w.requested_by IS DISTINCT FROM $1::uuid AND w.approval_status='approved' AS can_verify
 FROM work_orders w JOIN assets a ON a.id=w.asset_id WHERE w.requested_by=$1 OR w.assignee_id=$1 OR wbl_maintenance_granted($1,w.asset_id,'approve') OR wbl_maintenance_granted($1,w.asset_id,'verify') ORDER BY w.created_at DESC LIMIT 100`, who(r).ID)
	if err != nil {
		fail(w, 500, "Gagal memuat pekerjaan")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, name, status, approval string
		var canApprove, canVerify bool
		var canExecute *bool
		var created time.Time
		var diagnosis, action *string
		if rows.Scan(&id, &name, &status, &created, &diagnosis, &action, &approval, &canApprove, &canExecute, &canVerify) == nil {
			items = append(items, map[string]any{"id": id, "asset": name, "status": status, "created_at": created, "diagnosis": diagnosis, "action_taken": action, "approval_status": approval, "can_approve": canApprove, "can_execute": canExecute, "can_verify": canVerify})
		}
	}
	respond(w, 200, items)
}
func (a app) reviewReport(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var input struct {
		IncidentType string  `json:"incident_type"`
		Accept       bool    `json:"accept"`
		Reason       string  `json:"reason"`
		AssetID      *string `json:"asset_id"`
		DueOn        string  `json:"due_on"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		fail(w, 400, "Input tidak valid")
		return
	}
	if !input.Accept && input.Reason == "" {
		fail(w, 422, "Alasan penolakan wajib diisi")
		return
	}
	if input.DueOn != "" {
		if _, err := time.Parse(time.DateOnly, input.DueOn); err != nil {
			fail(w, 422, "Target pekerjaan tidak valid")
			return
		}
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	defer tx.Rollback(r.Context())
	var assetID *string
	var reporterID string
	var status, incidentType string
	err = tx.QueryRow(r.Context(), `SELECT asset_id,reporter_id,status,incident_type FROM damage_reports WHERE id=$1 FOR UPDATE`, chi.URLParam(r, "id")).Scan(&assetID, &reporterID, &status, &incidentType)
	if err != nil {
		fail(w, 404, "Laporan tidak ditemukan")
		return
	}
	if status != "baru" {
		fail(w, 409, "Laporan sudah ditinjau")
		return
	}
	if input.AssetID != nil {
		assetID = input.AssetID
	}
	if assetID != nil {
		var granted bool
		if tx.QueryRow(r.Context(), `SELECT wbl_asset_allowed($1,$2,'asset_read')`, who(r).ID, *assetID).Scan(&granted) != nil || !granted {
			fail(w, 404, "Aset laporan berada di luar cakupan Anda")
			return
		}
	}
	if assetID == nil && who(r).Role != "admin" && reporterID != who(r).ID {
		fail(w, 404, "Laporan belum memiliki aset dalam lingkup Anda")
		return
	}
	if input.Accept && incidentType == "unclassified" {
		if input.IncidentType != "damage" && input.IncidentType != "loss" && input.IncidentType != "other" {
			fail(w, 422, "Pilih jenis insiden sebelum meninjau")
			return
		}
		incidentType = input.IncidentType
	}
	next := "ditolak"
	if input.Accept {
		next = "diterima"
		if assetID == nil {
			fail(w, 422, "Aset harus diidentifikasi sebelum work order")
			return
		}
	}
	_, err = tx.Exec(r.Context(), `UPDATE damage_reports SET status=$2,asset_id=$3,incident_type=$4 WHERE id=$1`, chi.URLParam(r, "id"), next, assetID, incidentType)
	if err != nil {
		fail(w, 422, "Pembaruan laporan gagal")
		return
	}
	if input.Accept && incidentType == "damage" {
		var work string
		err = tx.QueryRow(r.Context(), `INSERT INTO work_orders(asset_id,report_id,status,requested_by,title,description,priority,starts_on,due_on) SELECT $1,r.id,'menunggu_persetujuan',$3,'Corrective · '||a.name,r.description,CASE r.urgency WHEN 'tinggi' THEN 'high' WHEN 'rendah' THEN 'low' ELSE 'normal' END,(now() AT TIME ZONE 'Asia/Makassar')::date,nullif($4,'')::date FROM damage_reports r JOIN assets a ON a.id=$1 WHERE r.id=$2 RETURNING id`, assetID, chi.URLParam(r, "id"), who(r).ID, input.DueOn).Scan(&work)
		if err != nil {
			fail(w, 409, "Work order sudah ada")
			return
		}
		if _, err = tx.Exec(r.Context(), `INSERT INTO maintenance_events(work_order_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,'submit','draft','menunggu_persetujuan','Pengajuan corrective dari review laporan kerusakan')`, work, who(r).ID); err != nil {
			fail(w, 503, "Riwayat pengajuan belum tersimpan")
			return
		}
	}
	if !input.Accept || incidentType != "damage" {
		ticket := chi.URLParam(r, "id")
		title := "Laporan ditolak"
		if input.Accept {
			title = "Laporan diterima"
		}
		_, err = tx.Exec(r.Context(), `WITH created AS (INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id) VALUES($1,$2,$3,$4,'report',$5) ON CONFLICT DO NOTHING RETURNING id) INSERT INTO email_deliveries(notification_id) SELECT id FROM created ON CONFLICT DO NOTHING`, reporterID, "report-review-"+ticket, title, "Nomor tiket "+ticket, ticket)
		if err != nil {
			fail(w, 500, "Notifikasi gagal")
			return
		}
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id) VALUES($1,$2,'report',$3)`, who(r).ID, next, chi.URLParam(r, "id"))
	if err != nil {
		fail(w, 500, "Audit gagal")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	respond(w, 200, map[string]string{"status": next})
}
func (a app) updateWorkOrder(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var input struct {
		Status      string                 `json:"status"`
		Diagnosis   string                 `json:"diagnosis"`
		Action      string                 `json:"action_taken"`
		RootCause   string                 `json:"root_cause"`
		TestResults string                 `json:"test_results"`
		Downtime    int                    `json:"downtime_minutes"`
		Checklist   []maintenanceCheck     `json:"checklist"`
		Inspection  *maintenanceInspection `json:"inspection_result"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&input) != nil || len(input.Diagnosis) > 4000 || len(input.Action) > 4000 || len(input.RootCause) > 4000 || len(input.TestResults) > 4000 || input.Downtime < 0 || input.Downtime > 5256000 || (input.Inspection != nil && !input.Inspection.valid()) {
		fail(w, 400, "Input tidak valid")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	defer tx.Rollback(r.Context())
	var current string
	var reportID *string
	err = tx.QueryRow(r.Context(), `SELECT status,report_id FROM work_orders WHERE id=$1 AND (requested_by=$2 OR assignee_id=$2 OR wbl_maintenance_granted($2,asset_id,'approve') OR wbl_maintenance_granted($2,asset_id,'verify')) FOR UPDATE`, chi.URLParam(r, "id"), who(r).ID).Scan(&current, &reportID)
	if err != nil {
		fail(w, 404, "Pekerjaan tidak ditemukan")
		return
	}
	var beforeResult []byte
	if tx.QueryRow(r.Context(), `SELECT jsonb_build_object('status',status,'diagnosis',diagnosis,'action_taken',action_taken,'root_cause',root_cause,'test_results',test_results,'downtime_minutes',downtime_minutes,'inspection_result',inspection_result,'checklist',checklist) FROM work_orders WHERE id=$1`, chi.URLParam(r, "id")).Scan(&beforeResult) != nil {
		fail(w, 503, "Snapshot hasil pekerjaan belum tersedia")
		return
	}
	var approval string
	var assignee, owner *string
	var canVerify bool
	if err = tx.QueryRow(r.Context(), `SELECT approval_status,assignee_id,requested_by,wbl_maintenance_granted($2,asset_id,'verify') FROM work_orders WHERE id=$1`, chi.URLParam(r, "id"), who(r).ID).Scan(&approval, &assignee, &owner, &canVerify); err != nil {
		fail(w, 503, "Izin pekerjaan belum tersedia")
		return
	}
	if approval != "approved" {
		fail(w, 403, "Pekerjaan memerlukan persetujuan Pengelola Aset")
		return
	}
	if current == "verifikasi" {
		if !canVerify || (assignee != nil && *assignee == who(r).ID) || (owner != nil && *owner == who(r).ID) {
			fail(w, 403, "Verifikasi memerlukan petugas berwenang yang independen")
			return
		}
	} else if assignee == nil || *assignee != who(r).ID {
		fail(w, 403, "Hanya teknisi yang ditugaskan dapat menjalankan pekerjaan")
		return
	}
	allowed := map[string][]string{"terjadwal": {"dikerjakan"}, "dikerjakan": {"menunggu_material", "verifikasi"}, "menunggu_material": {"dikerjakan"}, "verifikasi": {"selesai", "dikerjakan"}}
	valid := false
	for _, s := range allowed[current] {
		if s == input.Status {
			valid = true
		}
	}
	if !valid {
		fail(w, 409, "Transisi status tidak diizinkan")
		return
	}
	if input.Status == "verifikasi" && (input.Diagnosis == "" || input.Action == "" || input.TestResults == "") {
		fail(w, 422, "Diagnosis, tindakan dan hasil pengujian wajib diisi")
		return
	}
	var encodedChecklist any
	if input.Status == "verifikasi" {
		var stored []byte
		if tx.QueryRow(r.Context(), `SELECT checklist FROM work_orders WHERE id=$1`, chi.URLParam(r, "id")).Scan(&stored) != nil {
			fail(w, 503, "Checklist belum tersedia")
			return
		}
		labels, ok := maintenanceLabels(stored)
		if !ok || len(labels) != len(input.Checklist) {
			fail(w, 422, "Lengkapi seluruh checklist yang disetujui")
			return
		}
		for index, item := range input.Checklist {
			if !item.Checked || item.Label != labels[index] {
				fail(w, 422, "Checklist pemeriksaan belum lengkap atau berbeda dari rencana")
				return
			}
		}
		checks := input.Checklist
		if checks == nil {
			checks = []maintenanceCheck{}
		}
		encodedChecklist, _ = json.Marshal(checks)
	}
	_, err = tx.Exec(r.Context(), `UPDATE work_orders SET status=$2,diagnosis=coalesce(nullif($3,''),diagnosis),action_taken=coalesce(nullif($4,''),action_taken) WHERE id=$1`, chi.URLParam(r, "id"), input.Status, input.Diagnosis, input.Action)
	if err != nil {
		fail(w, 500, "Pembaruan gagal")
		return
	}
	if input.Status == "verifikasi" {
		if _, err = tx.Exec(r.Context(), `UPDATE work_orders SET root_cause=$2,test_results=$3,downtime_minutes=$4,checklist=$5::jsonb WHERE id=$1`, chi.URLParam(r, "id"), input.RootCause, input.TestResults, input.Downtime, encodedChecklist); err != nil {
			fail(w, 503, "Hasil pemeriksaan belum tersimpan")
			return
		}
	}
	if input.Status == "verifikasi" && input.Inspection != nil {
		inspection, _ := json.Marshal(input.Inspection)
		if _, err = tx.Exec(r.Context(), `UPDATE work_orders SET inspection_result=$2 WHERE id=$1`, chi.URLParam(r, "id"), inspection); err != nil {
			fail(w, 503, "Hasil inspeksi belum tersimpan")
			return
		}
	}
	if reportID != nil {
		_, err = tx.Exec(r.Context(), `UPDATE damage_reports SET status=$2 WHERE id=$1`, reportID, input.Status)
		if err != nil {
			fail(w, 500, "Pembaruan laporan gagal")
			return
		}
	}
	if input.Status == "selesai" {
		var incomplete bool
		if tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM work_order_costs c LEFT JOIN maintenance_evidence e ON e.id=c.evidence_id WHERE c.work_order_id=$1 AND c.stage='actual' AND c.subtotal>0 AND (e.id IS NULL OR e.kind NOT IN ('invoice','handover','other')))`, chi.URLParam(r, "id")).Scan(&incomplete) != nil || incomplete {
			fail(w, 422, "Lengkapi bukti untuk realisasi biaya sebelum verifikasi final")
			return
		}
		if _, err = tx.Exec(r.Context(), `UPDATE work_orders SET verified_by=$2,verified_at=now(),completed_on=(now() AT TIME ZONE 'Asia/Makassar')::date WHERE id=$1`, chi.URLParam(r, "id"), who(r).ID); err != nil {
			fail(w, 503, "Verifikasi belum tersimpan")
			return
		}
		if _, err = tx.Exec(r.Context(), `UPDATE work_order_costs SET verified_by=$2,verified_at=now() WHERE work_order_id=$1 AND stage='actual' AND verified_at IS NULL`, chi.URLParam(r, "id"), who(r).ID); err != nil {
			fail(w, 503, "Verifikasi biaya belum tersimpan")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO maintenance_events(work_order_id,actor_id,action,from_status,to_status) VALUES($1,$2,'status',$3,$4)`, chi.URLParam(r, "id"), who(r).ID, current, input.Status); err != nil {
		fail(w, 503, "Riwayat pekerjaan belum tersimpan")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) SELECT $1,'status','work_order',id,jsonb_build_object('from',$3::text,'to',$4::text,'before',$5::jsonb,'after',jsonb_build_object('status',status,'diagnosis',diagnosis,'action_taken',action_taken,'root_cause',root_cause,'test_results',test_results,'downtime_minutes',downtime_minutes,'inspection_result',inspection_result,'checklist',checklist)) FROM work_orders WHERE id=$2`, who(r).ID, chi.URLParam(r, "id"), current, input.Status, string(beforeResult))
	if err != nil {
		fail(w, 500, "Audit gagal")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	respond(w, 200, map[string]string{"status": input.Status})
}
func (a app) notifications(w http.ResponseWriter, r *http.Request) {
	if requested := r.URL.Query().Get("page"); requested != "" {
		page, err := strconv.Atoi(requested)
		if err != nil || page < 1 || page > 100000 {
			fail(w, 422, "Halaman notifikasi tidak valid")
			return
		}
		var feed json.RawMessage
		err = a.db.QueryRow(r.Context(), `
WITH visible AS (
 SELECT id,title,body,read_at,created_at FROM notifications
 WHERE recipient_id=$1 AND wbl_notification_allowed($1,id)
), page_items AS (
 SELECT * FROM visible ORDER BY created_at DESC,id DESC LIMIT 20 OFFSET $2
)
SELECT jsonb_build_object(
 'items',coalesce((SELECT jsonb_agg(to_jsonb(i) ORDER BY i.created_at DESC,i.id DESC) FROM page_items i),'[]'::jsonb),
 'unread',count(*) FILTER (WHERE read_at IS NULL),'total',count(*),'page_size',20)
FROM visible`, who(r).ID, (page-1)*20).Scan(&feed)
		if err != nil {
			fail(w, 503, "Gagal memuat notifikasi")
			return
		}
		respond(w, 200, feed)
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id,title,body,read_at,created_at FROM notifications WHERE recipient_id=$1 AND wbl_notification_allowed($1,id) ORDER BY created_at DESC LIMIT 100`, who(r).ID)
	if err != nil {
		fail(w, 500, "Gagal memuat notifikasi")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, title, body string
		var read *time.Time
		var created time.Time
		if rows.Scan(&id, &title, &body, &read, &created) == nil {
			items = append(items, map[string]any{"id": id, "title": title, "body": body, "read_at": read, "created_at": created})
		}
	}
	respond(w, 200, items)
}
func (a app) readNotification(w http.ResponseWriter, r *http.Request) {
	tag, err := a.db.Exec(r.Context(), `UPDATE notifications SET read_at=coalesce(read_at,now()) WHERE id=$1 AND recipient_id=$2 AND wbl_notification_allowed($2,id)`, chi.URLParam(r, "id"), who(r).ID)
	if err != nil || tag.RowsAffected() == 0 {
		fail(w, 404, "Notifikasi tidak ditemukan")
		return
	}
	respond(w, 200, map[string]string{"status": "read"})
}
func (a app) documents(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id,coalesce(number,''),title,category,coalesce(expires_on::text,'') FROM documents WHERE (sensitivity='internal' OR $1='admin') AND wbl_document_allowed($2,id,'asset_read') ORDER BY created_at DESC LIMIT 100`, who(r).Role, who(r).ID)
	if err != nil {
		fail(w, 500, "Gagal memuat dokumen")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, no, title, category, expires string
		if rows.Scan(&id, &no, &title, &category, &expires) == nil {
			items = append(items, map[string]string{"id": id, "number": no, "title": title, "category": category, "expires_on": expires})
		}
	}
	respond(w, 200, items)
}
