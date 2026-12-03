package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
)

func (a app) assetHistory(w http.ResponseWriter, r *http.Request) {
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
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	if page > 100000 {
		fail(w, 422, "Halaman di luar batas")
		return
	}
	kind := r.URL.Query().Get("kind")
	var source string
	args := []any{id, who(r).Role, who(r).ID, (page - 1) * 25}
	switch kind {
	case "documents":
		source = `SELECT d.id,d.title,d.category AS kind,d.created_at AS at,u.full_name AS actor,d.department AS detail FROM asset_documents ad JOIN documents d ON d.id=ad.document_id LEFT JOIN users u ON u.id=d.pic_id WHERE ad.asset_id=$1 AND d.archived_at IS NULL AND ($2='admin' OR d.sensitivity='internal') AND wbl_document_allowed($3,d.id,'asset_read')`
	case "verification":
		source = `SELECT i.id,s.name AS title,coalesce(i.result,'Belum diperiksa') AS kind,coalesce(i.verified_at,s.created_at) AS at,u.full_name AS actor,concat_ws(' · ',i.actual_location,i.actual_condition,i.notes) AS detail FROM verification_items i JOIN verification_sessions s ON s.id=i.session_id LEFT JOIN users u ON u.id=i.verified_by WHERE i.asset_id=$1 AND ($2='admin' OR wbl_verification_assigned($3,s.id))`
	case "revaluation":
		if !adminOnly(w, r) {
			return
		}
		source = `SELECT v.id,v.reference_no AS title,CASE WHEN v.approved_at IS NULL THEN 'Menunggu persetujuan' ELSE 'Disetujui' END AS kind,v.created_at AS at,u.full_name AS actor,jsonb_build_object('nilai_usulan',v.proposed_value::text,'periode_efektif',v.applies_from,'nilai_sebelumnya',v.previous_value::text) AS detail FROM asset_revaluations v JOIN users u ON u.id=v.created_by WHERE v.asset_id=$1 AND $2='admin' AND $3::uuid IS NOT NULL`
	default:
		fail(w, 422, "Jenis riwayat tidak dikenal")
		return
	}
	var data json.RawMessage
	err := a.db.QueryRow(r.Context(), `WITH records AS (`+source+`),subset AS (SELECT * FROM records ORDER BY at DESC,id DESC LIMIT 25 OFFSET $4) SELECT jsonb_build_object('page',$5::integer,'page_size',25,'total',(SELECT count(*) FROM records),'items',coalesce((SELECT jsonb_agg(to_jsonb(s) ORDER BY at DESC,id DESC) FROM subset s),'[]'))`, append(args, page)...).Scan(&data)
	if err != nil {
		fail(w, 503, "Riwayat aset belum tersedia")
		return
	}
	respond(w, 200, data)
}
