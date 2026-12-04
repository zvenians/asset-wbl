package apiapp

import (
	"net/http"
	"time"
)

func (a app) assetRegister(w http.ResponseWriter, r *http.Request) {
	filters, ok := parseAssetRegister(w, r)
	if !ok {
		return
	}
	var total int
	if a.db.QueryRow(r.Context(), `SELECT count(*)`+assetRegisterFrom+assetRegisterWhere, filters.Args...).Scan(&total) != nil {
		fail(w, 503, "Jumlah aset belum tersedia")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT a.id,a.inventory_no,a.name,c.name,c.kind,b.name,a.condition,a.usage_status,coalesce(parent.name,l.name),CASE WHEN parent.id IS NOT NULL THEN l.name END,a.location_detail,a.custodian,
 CASE WHEN $14='admin' THEN a.purchase_cost::text END,CASE WHEN $14='admin' THEN m.closing_value::text END,EXISTS(SELECT 1 FROM asset_photos WHERE asset_id=a.id),a.category_id,a.unit_id,a.department_id,a.updated_at,wbl_asset_allowed($11,a.id,'asset_write')`+assetRegisterFrom+` LEFT JOIN wbl_asset_movement(date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')::date) m ON m.asset_id=a.id`+assetRegisterWhere+` ORDER BY `+filters.Order+` NULLS LAST,a.id LIMIT $12 OFFSET $13`, append(filters.Args, filters.Size, (filters.Page-1)*filters.Size, who(r).Role)...)
	if err != nil {
		fail(w, 503, "Register aset belum tersedia")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, number, name, category, kind, unit, condition, status, detail, custodian, categoryID, unitID string
		var building, area, cost, book, department *string
		var hasPhoto, canWrite bool
		var updated time.Time
		if rows.Scan(&id, &number, &name, &category, &kind, &unit, &condition, &status, &building, &area, &detail, &custodian, &cost, &book, &hasPhoto, &categoryID, &unitID, &department, &updated, &canWrite) != nil {
			fail(w, 503, "Baris aset belum lengkap")
			return
		}
		items = append(items, map[string]any{"id": id, "inventory_no": number, "name": name, "category": category, "kind": kind, "unit": unit, "condition": condition, "usage_status": status, "building": building, "area": area, "location_detail": detail, "custodian": custodian, "purchase_cost": cost, "book_value": book, "has_photo": hasPhoto, "category_id": categoryID, "unit_id": unitID, "department_id": department, "updated_at": updated, "can_write": canWrite})
	}
	if rows.Err() != nil {
		fail(w, 503, "Register aset belum lengkap")
		return
	}
	respond(w, 200, map[string]any{"items": items, "total": total, "page": filters.Page, "page_size": filters.Size})
}
