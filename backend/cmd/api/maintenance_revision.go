package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strings"
	"time"
)

func (a app) maintenanceRevision(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var input struct {
		Action      string            `json:"action"`
		Note        string            `json:"note"`
		Title       string            `json:"title"`
		Description string            `json:"description"`
		Vendor      string            `json:"vendor"`
		Due         string            `json:"due_on"`
		Scope       *maintenanceScope `json:"scope"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || len([]rune(strings.TrimSpace(input.Note))) < 8 || len(input.Note) > 2000 || len(input.Title) > 240 || len(input.Description) > 4000 || len(input.Vendor) > 240 {
		fail(w, 422, "Lengkapi alasan minimal 8 karakter dan rincian yang valid")
		return
	}
	if input.Due != "" {
		if _, err := time.Parse(time.DateOnly, input.Due); err != nil {
			fail(w, 422, "Target selesai tidak valid")
			return
		}
	}
	if input.Scope != nil && !input.Scope.valid() {
		fail(w, 422, "Rincian lingkup pekerjaan tidak valid")
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Pekerjaan tidak ditemukan")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var status, approval string
	var owner, assignee *string
	var verify, approve bool
	if tx.QueryRow(r.Context(), `SELECT status,approval_status,requested_by,assignee_id,wbl_maintenance_granted($2,asset_id,'verify'),wbl_maintenance_granted($2,asset_id,'approve') FROM work_orders WHERE id=$1 FOR UPDATE`, id, who(r).ID).Scan(&status, &approval, &owner, &assignee, &verify, &approve) != nil {
		fail(w, 404, "Pekerjaan tidak ditemukan")
		return
	}
	isOwner := owner != nil && *owner == who(r).ID
	isTech := assignee != nil && *assignee == who(r).ID
	next, nextApproval := status, approval
	permitted := false
	switch input.Action {
	case "resubmit":
		permitted = isOwner && (status == "perlu_revisi" || status == "draft")
		next = "menunggu_persetujuan"
		nextApproval = "pending"
	case "revise":
		permitted = isOwner && (status == "menunggu_persetujuan" || status == "terjadwal")
		next = "menunggu_persetujuan"
		nextApproval = "pending"
	case "cancel":
		permitted = (isOwner || approve) && (status == "draft" || status == "perlu_revisi" || status == "menunggu_persetujuan" || status == "terjadwal")
		next = "dibatalkan"
		nextApproval = "rejected"
	case "pause":
		permitted = isTech && approval == "approved" && status == "dikerjakan"
		next = "ditunda"
	case "resume":
		permitted = isTech && approval == "approved" && status == "ditunda"
		next = "dikerjakan"
	case "reopen":
		permitted = verify && !isOwner && !isTech && status == "selesai"
		next = "dikerjakan"
	default:
		fail(w, 422, "Tindakan tidak dikenal")
		return
	}
	if !permitted {
		fail(w, 403, "Tindakan tidak diizinkan untuk peran atau tahap pekerjaan ini")
		return
	}
	editing := input.Action == "revise" || input.Action == "resubmit"
	if !editing && (input.Title != "" || input.Description != "" || input.Vendor != "" || input.Due != "" || input.Scope != nil) {
		fail(w, 422, "Rincian hanya dapat diubah melalui revisi pengajuan")
		return
	}
	if input.Due != "" {
		var valid bool
		if tx.QueryRow(r.Context(), `SELECT starts_on IS NULL OR starts_on<=$2::date FROM work_orders WHERE id=$1`, id, input.Due).Scan(&valid) != nil || !valid {
			fail(w, 422, "Target mendahului tanggal mulai")
			return
		}
	}
	var before []byte
	if tx.QueryRow(r.Context(), `SELECT jsonb_build_object('title',title,'description',description,'vendor',vendor,'due_on',due_on,'status',status,'scope',scope) FROM work_orders WHERE id=$1`, id).Scan(&before) != nil {
		fail(w, 503, "Snapshot revisi belum tersedia")
		return
	}
	_, err = tx.Exec(r.Context(), `UPDATE work_orders SET status=$2,approval_status=$3,title=coalesce(nullif($4,''),title),description=CASE WHEN $8 THEN $5 ELSE description END,vendor=CASE WHEN $8 THEN $6 ELSE vendor END,due_on=coalesce(nullif($7,'')::date,due_on),approved_by=CASE WHEN $3='approved' THEN approved_by ELSE NULL END,approved_at=CASE WHEN $3='approved' THEN approved_at ELSE NULL END WHERE id=$1`, id, next, nextApproval, input.Title, input.Description, input.Vendor, input.Due, editing)
	if err != nil {
		fail(w, 503, "Revisi belum tersimpan")
		return
	}
	if editing && input.Scope != nil {
		scope, _ := json.Marshal(input.Scope)
		if _, err = tx.Exec(r.Context(), `UPDATE work_orders SET scope=$2 WHERE id=$1`, id, scope); err != nil {
			fail(w, 503, "Rincian revisi belum tersimpan")
			return
		}
	}
	if editing || input.Action == "cancel" {
		if _, err = tx.Exec(r.Context(), `UPDATE maintenance_plans p SET active=false
 FROM work_orders w WHERE w.id=$1 AND w.initial_plan_request AND w.plan_id=p.id AND p.active`, id); err != nil {
			fail(w, 503, "Jadwal rutin belum bisa dijeda")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `UPDATE damage_reports r SET status=CASE WHEN $2::text IN ('menunggu_persetujuan','perlu_revisi') THEN 'diterima' ELSE $2::text END FROM work_orders w WHERE w.id=$1 AND r.id=w.report_id`, id, next); err != nil {
		fail(w, 503, "Perkembangan laporan belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO maintenance_events(work_order_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,$4,$5,$6)`, id, who(r).ID, input.Action, status, next, input.Note); err != nil {
		fail(w, 503, "Riwayat belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) SELECT $1,$2,'work_order',id,jsonb_build_object('reason',$3::text,'before',$4::jsonb,'after',jsonb_build_object('title',title,'description',description,'vendor',vendor,'due_on',due_on,'status',status,'scope',scope)) FROM work_orders WHERE id=$5`, who(r).ID, input.Action, input.Note, string(before), id); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit revisi belum tersimpan")
		return
	}
	respond(w, 200, map[string]string{"status": next})
}
