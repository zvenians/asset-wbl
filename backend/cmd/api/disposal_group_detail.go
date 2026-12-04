package apiapp

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

func registerDisposalGroupDetails(r chi.Router, a app) {
	r.Get("/api/v1/disposals/groups/{id}", a.disposalGroupDetail)
}

func (a app) disposalGroupDetail(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	// The unique number is also accepted because the existing member summary exposes it.
	rows, err := a.db.Query(r.Context(), `SELECT g.id,g.number,d.requested_by,d.status,d.staged_review,
 wbl_disposal_grants($2,d.asset_id),jsonb_build_object(
 'id',d.id,'asset_id',d.asset_id,'requested_by',d.requested_by,'inventory_no',a.inventory_no,'asset',a.name,
 'unit',b.name,'unit_id',b.id,'reason',d.reason,'status',d.status,'explanation',d.explanation,
 'recommendation',coalesce(d.recommendation,''),'request_no',d.request_no,'created_at',d.created_at,
 'review_note',coalesce(d.review_note,''),'report_id',d.report_id,'effective_on',d.effective_on,'realized_on',d.realized_on,
 'disposal_method',d.disposal_method,'group_no',g.number,
 'estimated_proceeds',CASE WHEN $3='admin' OR d.requested_by=$2 OR 'account'=ANY(wbl_disposal_grants($2,d.asset_id)) THEN d.estimated_proceeds::text END,
 'actual_proceeds',CASE WHEN $3='admin' OR d.requested_by=$2 OR 'account'=ANY(wbl_disposal_grants($2,d.asset_id)) THEN d.actual_proceeds::text END,
 'documents',coalesce((SELECT jsonb_agg(jsonb_build_object('id',doc.id,'title',doc.title,
   'version_id',x.version_id,'version_no',v.version_no,'category',x.evidence_category,'stage',x.workflow_stage,
   'sha256',v.sha256,'uploaded_at',v.created_at) ORDER BY doc.title,doc.id)
   FROM disposal_request_documents x JOIN documents doc ON doc.id=x.document_id
   LEFT JOIN document_versions v ON v.id=x.version_id AND v.document_id=doc.id
   WHERE x.request_id=d.id AND wbl_document_allowed($2,doc.id,'asset_read')),'[]'::jsonb))
 FROM disposal_groups g JOIN disposal_requests d ON d.group_id=g.id JOIN assets a ON a.id=d.asset_id
 JOIN business_units b ON b.id=a.unit_id
 WHERE (g.id::text=$1 OR g.number=$1) AND (d.status<>'draft' OR d.requested_by=$2)
 AND wbl_asset_allowed($2,a.id,'asset_read') ORDER BY d.request_no,d.id`, chi.URLParam(r, "id"), who(r).ID, who(r).Role)
	if err != nil {
		fail(w, 503, "Detail kelompok belum bisa dimuat")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	counts := map[string]int{}
	var groupID, number string
	completed, open := 0, 0
	for rows.Next() {
		var owner, status string
		var staged bool
		var grants []string
		var raw json.RawMessage
		if err = rows.Scan(&groupID, &number, &owner, &status, &staged, &grants, &raw); err != nil {
			fail(w, 503, "Detail kelompok belum bisa dibaca")
			return
		}
		var item map[string]any
		if json.Unmarshal(raw, &item) != nil {
			fail(w, 503, "Detail kelompok belum bisa dibaca")
			return
		}
		item["available_actions"] = disposalActions(owner, status, who(r).ID, who(r).Role, staged, grants)
		item["document_count"] = len(item["documents"].([]any))
		items = append(items, item)
		counts[status]++
		if status == "completed" {
			completed++
		} else if status != "rejected" && status != "cancelled" {
			open++
		}
	}
	if rows.Err() != nil {
		fail(w, 503, "Detail kelompok belum lengkap")
		return
	}
	if len(items) == 0 {
		fail(w, 404, "Kelompok tidak ditemukan")
		return
	}
	respond(w, 200, map[string]any{"id": groupID, "number": number, "items": items,
		"progress": map[string]any{"total": len(items), "completed": completed, "open": open, "statuses": counts}})
}
