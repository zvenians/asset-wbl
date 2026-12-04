package apiapp

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

const assetRegisterFrom = ` FROM assets a JOIN categories c ON c.id=a.category_id JOIN business_units b ON b.id=a.unit_id LEFT JOIN locations l ON l.id=a.location_id LEFT JOIN locations parent ON parent.id=l.parent_id LEFT JOIN departments dept ON dept.id=a.department_id`
const assetRegisterWhere = ` WHERE a.archived_at IS NULL AND ($1='' OR concat_ws(' ',a.inventory_no,a.name,a.serial_number,a.brand,a.model) ILIKE '%'||$1||'%')
 AND ($2='' OR ($2='property' AND c.kind IN ('land','building')) OR c.kind=$2)
 AND ($3='' OR a.location_id IN (WITH RECURSIVE tree(id) AS(SELECT nullif($3,'')::uuid UNION SELECT child.id FROM locations child JOIN tree ON child.parent_id=tree.id) SELECT id FROM tree))
 AND ($4='' OR b.name=$4) AND ($5='' OR a.category_id=nullif($5,'')::uuid) AND ($6='' OR a.department_id=nullif($6,'')::uuid)
 AND ($7='' OR a.condition=$7) AND ($8='' OR a.usage_status=$8)
 AND ($9='' OR a.acquired_on>=nullif($9,'')::date) AND ($10='' OR a.acquired_on<=nullif($10,'')::date) AND wbl_asset_allowed($11,a.id,'asset_read')`

type assetRegisterFilters struct {
	Args       []any
	Page, Size int
	Order      string
}

func parseAssetRegister(w http.ResponseWriter, r *http.Request) (assetRegisterFilters, bool) {
	q := r.URL.Query()
	result := assetRegisterFilters{Page: 1, Size: 25, Order: "a.created_at DESC"}
	page, _ := strconv.Atoi(q.Get("page"))
	if page > 0 {
		result.Page = page
	}
	if result.Page > 100000 {
		fail(w, 422, "Halaman di luar batas")
		return result, false
	}
	size, _ := strconv.Atoi(q.Get("page_size"))
	if size == 10 || size == 25 || size == 50 || size == 100 {
		result.Size = size
	}
	for _, key := range []string{"location_id", "category_id", "department_id"} {
		if q.Get(key) != "" && !disposalUUID.MatchString(q.Get(key)) {
			fail(w, 422, "Pilihan lokasi, kategori atau departemen tidak valid")
			return result, false
		}
	}
	if len(q.Get("q")) > 200 || len(q.Get("condition")) > 80 || len(q.Get("usage_status")) > 80 {
		fail(w, 422, "Filter terlalu panjang")
		return result, false
	}
	if kind := q.Get("kind"); kind != "" && kind != "vehicle" && kind != "property" && kind != "machine" && kind != "equipment" && kind != "land" && kind != "building" {
		fail(w, 422, "Jenis aset tidak valid")
		return result, false
	}
	for _, key := range []string{"from", "to"} {
		if q.Get(key) != "" {
			if _, err := time.Parse(time.DateOnly, q.Get(key)); err != nil {
				fail(w, 422, "Tanggal perolehan tidak valid")
				return result, false
			}
		}
	}
	if q.Get("from") != "" && q.Get("to") != "" && q.Get("from") > q.Get("to") {
		fail(w, 422, "Rentang tanggal terbalik")
		return result, false
	}
	if sort := q.Get("sort"); sort != "" {
		fields := map[string]string{"name": "a.name", "inventory_no": "a.inventory_no", "category": "c.name", "unit": "b.name", "location": "coalesce(parent.name,l.name)", "condition": "a.condition", "usage_status": "a.usage_status", "custodian": "a.custodian", "acquired_on": "a.acquired_on"}
		if who(r).Role == "admin" {
			fields["purchase_cost"] = "a.purchase_cost"
		}
		key := strings.TrimPrefix(sort, "-")
		column, ok := fields[key]
		if !ok {
			fail(w, 422, "Kolom pengurutan tidak tersedia")
			return result, false
		}
		result.Order = column + " ASC"
		if key != sort {
			result.Order = column + " DESC"
		}
	}
	result.Args = []any{q.Get("q"), q.Get("kind"), q.Get("location_id"), q.Get("unit"), q.Get("category_id"), q.Get("department_id"), q.Get("condition"), q.Get("usage_status"), q.Get("from"), q.Get("to"), who(r).ID}
	return result, true
}
