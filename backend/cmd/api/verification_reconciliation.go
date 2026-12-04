package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (a app) verificationReconciliations(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	session := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(session) {
		fail(w, 404, "Sesi tidak ditemukan")
		return
	}
	if r.Method == http.MethodGet {
		var canRequest, canDecide bool
		if a.db.QueryRow(r.Context(), `SELECT status='closed' AND wbl_verification_assigned($2,id),$3='admin' AND NOT wbl_verification_participant($2,id) FROM verification_sessions WHERE id=$1 AND ($3='admin' OR wbl_verification_assigned($2,id))`, session, who(r).ID, who(r).Role).Scan(&canRequest, &canDecide) != nil {
			fail(w, 404, "Sesi tidak ditemukan dalam lingkup Anda")
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		if page > 100000 {
			fail(w, 422, "Halaman di luar batas")
			return
		}
		var result json.RawMessage
		err := a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('can_request',$4::boolean,'can_decide',$5::boolean,'total',(SELECT count(*) FROM verification_reconciliations x JOIN verification_items i ON i.id=x.item_id WHERE i.session_id=$1),'page',$3::int,'items',coalesce((SELECT jsonb_agg(to_jsonb(x)) FROM(SELECT x.*,a.inventory_no,a.name AS asset,u.full_name AS requester,reviewer.full_name AS reviewer,(SELECT count(*) FROM verification_reconciliation_photos p WHERE p.reconciliation_id=x.id) AS evidence_count FROM verification_reconciliations x JOIN verification_items i ON i.id=x.item_id JOIN assets a ON a.id=x.asset_id JOIN users u ON u.id=x.requested_by LEFT JOIN users reviewer ON reviewer.id=x.reviewed_by WHERE i.session_id=$1 ORDER BY x.created_at DESC,x.id LIMIT 25 OFFSET $2)x),'[]'))`, session, (page-1)*25, page, canRequest, canDecide).Scan(&result)
		if err != nil {
			fail(w, 503, "Rekonsiliasi belum tersedia")
			return
		}
		respond(w, 200, result)
		return
	}
	var input struct {
		Item      string `json:"item_id"`
		Kind      string `json:"kind"`
		Location  string `json:"location_id"`
		Condition string `json:"condition"`
		Reason    string `json:"reason"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || !disposalUUID.MatchString(input.Item) || len(strings.TrimSpace(input.Reason)) < 8 || len(input.Reason) > 2000 || (input.Kind != "location" && input.Kind != "condition" && input.Kind != "custodian") {
		fail(w, 422, "Pilih hasil, jenis koreksi dan alasan minimal 8 karakter")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var asset *string
	var result, custodian string
	var observed int
	if tx.QueryRow(r.Context(), `SELECT i.asset_id,coalesce(i.result,''),coalesce(i.custodian,''),i.revision FROM verification_items i JOIN verification_sessions s ON s.id=i.session_id WHERE i.id=$1 AND s.id=$2 AND s.status='closed' AND wbl_verification_assigned($3,s.id) FOR UPDATE OF s,i`, input.Item, session, who(r).ID).Scan(&asset, &result, &custodian, &observed) != nil || asset == nil {
		fail(w, 403, "Rekonsiliasi memerlukan hasil aset terdaftar pada sesi selesai dan petugas yang ditugaskan")
		return
	}
	var expected time.Time
	var unit, currentCondition, currentCustodian string
	var currentLocation *string
	var before []byte
	if tx.QueryRow(r.Context(), `SELECT a.updated_at,a.unit_id,a.condition,coalesce(a.custodian,''),a.location_id,jsonb_build_object('asset',a.name,'inventory_no',a.inventory_no,'location',l.name,'condition',a.condition,'custodian',a.custodian) FROM assets a LEFT JOIN locations l ON l.id=a.location_id WHERE a.id=$1 AND a.archived_at IS NULL FOR UPDATE OF a`, *asset).Scan(&expected, &unit, &currentCondition, &currentCustodian, &currentLocation, &before) != nil {
		fail(w, 409, "Aset tidak lagi aktif untuk rekonsiliasi")
		return
	}
	var handled bool
	if tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM verification_reconciliations WHERE item_id=$1 AND kind=$2 AND status IN ('pending','approved'))`, input.Item, input.Kind).Scan(&handled) != nil || handled {
		fail(w, 409, "Jenis koreksi ini sudah diajukan atau disetujui")
		return
	}
	proposal := map[string]any{}
	switch input.Kind {
	case "location":
		if (result != "location" && result != "correction") || !disposalUUID.MatchString(input.Location) || (currentLocation != nil && *currentLocation == input.Location) {
			fail(w, 422, "Pilih lokasi koreksi yang berbeda dari posisi master")
			return
		}
		var locationUnit, locationName string
		if tx.QueryRow(r.Context(), `WITH RECURSIVE ancestors AS(SELECT id,parent_id,unit_id,0 AS depth,ARRAY[id] AS path FROM locations WHERE id=$1 UNION ALL SELECT p.id,p.parent_id,p.unit_id,n.depth+1,n.path||p.id FROM locations p JOIN ancestors n ON p.id=n.parent_id WHERE NOT p.id=ANY(n.path)) SELECT unit_id,(SELECT name FROM locations WHERE id=$1) FROM ancestors WHERE unit_id IS NOT NULL ORDER BY depth LIMIT 1`, input.Location).Scan(&locationUnit, &locationName) != nil || locationUnit != unit {
			fail(w, 422, "Lokasi harus berada pada unit aset. Gunakan workflow mutasi untuk perpindahan lintas unit")
			return
		}
		proposal = map[string]any{"location_id": input.Location, "location": locationName}
	case "condition":
		if (result != "condition" && result != "correction") || (input.Condition != "baik" && input.Condition != "perlu_perbaikan" && input.Condition != "rusak") || input.Condition == currentCondition {
			fail(w, 422, "Pilih kondisi koreksi yang berbeda dari master")
			return
		}
		proposal["condition"] = input.Condition
	case "custodian":
		if result != "correction" || strings.TrimSpace(custodian) == "" || custodian == currentCustodian {
			fail(w, 422, "Hasil pemeriksaan belum mencatat koreksi penanggung jawab")
			return
		}
		proposal["custodian"] = custodian
	}
	var hasEvidence bool
	if tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM verification_photos WHERE item_id=$1)`, input.Item).Scan(&hasEvidence) != nil || !hasEvidence {
		fail(w, 422, "Lengkapi foto pemeriksaan sebelum mengajukan perubahan master")
		return
	}
	encoded, _ := json.Marshal(proposal)
	var id string
	if tx.QueryRow(r.Context(), `INSERT INTO verification_reconciliations(item_id,asset_id,kind,observed_revision,expected_asset_at,before_values,proposal,reason,requested_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, input.Item, *asset, input.Kind, observed, expected, before, encoded, strings.TrimSpace(input.Reason), who(r).ID).Scan(&id) != nil {
		fail(w, 409, "Pengajuan koreksi sudah ada")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO verification_reconciliation_photos(reconciliation_id,photo_id) SELECT $1,id FROM verification_photos WHERE item_id=$2`, id, input.Item); err != nil {
		fail(w, 503, "Snapshot bukti belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'propose_reconciliation','asset',$2,jsonb_build_object('request_id',$3::text,'reason',$4::text,'before',$5::jsonb,'proposal',$6::jsonb))`, who(r).ID, *asset, id, input.Reason, before, encoded); err != nil {
		fail(w, 503, "Audit rekonsiliasi belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `WITH n AS(INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id) SELECT u.id,'reconciliation:'||$1::text,'Persetujuan rekonsiliasi stock opname',a.name||' ('||a.inventory_no||') · '||s.name||' · Koreksi '||$3::text,'verification',s.id FROM users u JOIN assets a ON a.id=$2 JOIN verification_sessions s ON s.id=$4 WHERE u.active AND u.role='admin' AND NOT wbl_verification_participant(u.id,s.id) ON CONFLICT DO NOTHING RETURNING id) INSERT INTO email_deliveries(notification_id) SELECT id FROM n`, id, *asset, input.Kind, session); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Pengajuan rekonsiliasi belum tersimpan")
		return
	}
	respond(w, 201, map[string]string{"id": id, "status": "pending"})
}

func (a app) decideVerificationReconciliation(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	id := chi.URLParam(r, "request")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Pengajuan tidak ditemukan")
		return
	}
	var input struct {
		Action string `json:"action"`
		Note   string `json:"note"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || (input.Action != "approve" && input.Action != "reject") || len(strings.TrimSpace(input.Note)) < 8 || len(input.Note) > 2000 {
		fail(w, 422, "Pilih keputusan dan alasan minimal 8 karakter")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var asset, session, kind, status, owner string
	var independent bool
	var expected time.Time
	var proposal, before []byte
	if tx.QueryRow(r.Context(), `SELECT x.asset_id,i.session_id,x.kind,x.status,x.requested_by,NOT wbl_verification_participant($2,i.session_id),x.expected_asset_at,x.proposal,x.before_values FROM verification_reconciliations x JOIN verification_items i ON i.id=x.item_id WHERE x.id=$1 FOR UPDATE OF x`, id, who(r).ID).Scan(&asset, &session, &kind, &status, &owner, &independent, &expected, &proposal, &before) != nil {
		fail(w, 404, "Pengajuan tidak ditemukan")
		return
	}
	if !independent || owner == who(r).ID {
		fail(w, 403, "Persetujuan membutuhkan administrator yang tidak pernah menjadi petugas sesi")
		return
	}
	if status != "pending" {
		fail(w, 409, "Keputusan sudah dicatat")
		return
	}
	next := "rejected"
	if input.Action == "approve" {
		var updated time.Time
		var unit string
		var location, department *string
		if tx.QueryRow(r.Context(), `SELECT updated_at,unit_id,location_id,department_id FROM assets WHERE id=$1 AND archived_at IS NULL FOR UPDATE`, asset).Scan(&updated, &unit, &location, &department) != nil || !updated.Equal(expected) {
			fail(w, 409, "Master aset berubah sejak pengajuan. Tolak pengajuan ini dan minta rekonsiliasi ulang")
			return
		}
		var target struct {
			Location  string `json:"location_id"`
			Condition string `json:"condition"`
			Custodian string `json:"custodian"`
		}
		if json.Unmarshal(proposal, &target) != nil {
			fail(w, 503, "Snapshot usulan tidak valid")
			return
		}
		switch kind {
		case "location":
			var targetUnit string
			if tx.QueryRow(r.Context(), `WITH RECURSIVE ancestors AS(SELECT id,parent_id,unit_id,0 AS depth,ARRAY[id] AS path FROM locations WHERE id=$1 UNION ALL SELECT p.id,p.parent_id,p.unit_id,n.depth+1,n.path||p.id FROM locations p JOIN ancestors n ON p.id=n.parent_id WHERE NOT p.id=ANY(n.path)) SELECT unit_id FROM ancestors WHERE unit_id IS NOT NULL ORDER BY depth LIMIT 1`, target.Location).Scan(&targetUnit) != nil || targetUnit != unit {
				fail(w, 409, "Hierarki lokasi tujuan berubah. Tinjau ulang pengajuan")
				return
			}
			if _, err = tx.Exec(r.Context(), `UPDATE assets SET location_id=$2,location_detail='',updated_at=now() WHERE id=$1`, asset, target.Location); err == nil {
				_, err = tx.Exec(r.Context(), `INSERT INTO transfers(asset_id,from_location_id,to_location_id,from_department_id,to_department_id,from_unit_id,to_unit_id,reason,actor_id,verification_reconciliation_id) VALUES($1,$2,$3,$4,$4,$5,$5,$6,$7,$8)`, asset, location, target.Location, department, unit, "Rekonsiliasi stock opname: "+input.Note, who(r).ID, id)
			}
		case "condition":
			_, err = tx.Exec(r.Context(), `UPDATE assets SET condition=$2,updated_at=now() WHERE id=$1`, asset, target.Condition)
		case "custodian":
			_, err = tx.Exec(r.Context(), `UPDATE assets SET custodian=$2,assigned_user_id=NULL,updated_at=now() WHERE id=$1`, asset, target.Custodian)
		}
		if err != nil {
			fail(w, 503, "Perubahan master dan riwayat belum tersimpan")
			return
		}
		next = "approved"
	}
	if _, err = tx.Exec(r.Context(), `UPDATE verification_reconciliations SET status=$2,reviewed_by=$3,reviewed_at=now(),review_note=$4 WHERE id=$1`, id, next, who(r).ID, strings.TrimSpace(input.Note)); err != nil {
		fail(w, 503, "Keputusan belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) SELECT $1,'reconcile','asset',a.id,jsonb_build_object('request_id',$2::text,'decision',$3::text,'reason',$4::text,'before',$5::jsonb,'after',jsonb_build_object('asset',a.name,'inventory_no',a.inventory_no,'location',l.name,'condition',a.condition,'custodian',a.custodian)) FROM assets a LEFT JOIN locations l ON l.id=a.location_id WHERE a.id=$6`, who(r).ID, id, next, input.Note, before, asset); err != nil {
		fail(w, 503, "Audit keputusan belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `WITH n AS(INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id) SELECT u.id,'reconciliation-decision:'||$1::text,'Hasil rekonsiliasi stock opname',a.name||' ('||a.inventory_no||') · '||$3::text,'verification',$4 FROM users u JOIN assets a ON a.id=$2 WHERE u.id=$5 AND u.active ON CONFLICT DO NOTHING RETURNING id) INSERT INTO email_deliveries(notification_id) SELECT id FROM n`, id, asset, next, session, owner); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Keputusan belum tersimpan")
		return
	}
	respond(w, 200, map[string]string{"status": next})
}
