package apiapp

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

type assetInput struct {
	InventoryNo    string  `json:"inventory_no"`
	Name           string  `json:"name"`
	CategoryID     string  `json:"category_id"`
	UnitID         string  `json:"unit_id"`
	DepartmentID   *string `json:"department_id"`
	LocationID     *string `json:"location_id"`
	BuildingID     string  `json:"building_id"`
	LocationDetail string  `json:"location_detail"`
	Condition      string  `json:"condition"`
	UsageStatus    string  `json:"usage_status"`
	PurchaseCost   *string `json:"purchase_cost"`
	AcquiredOn     string  `json:"acquired_on"`
	Life           *int    `json:"life_months"`
	Residual       string  `json:"residual"`
	Serial         string  `json:"serial_number"`
	Custodian      string  `json:"custodian"`
}

func (a app) createAsset(w http.ResponseWriter, r *http.Request) {
	var metadata io.Reader = http.MaxBytesReader(w, r.Body, 32<<10)
	var photo *documentFile
	committed := false
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType == "multipart/form-data" {
		var ok bool
		photo, ok = receiveAssetAttachment(w, r, 8, false)
		if !ok {
			return
		}
		defer func() {
			if !committed {
				removeStoredFile(r.Context(), photo.storedFile)
			}
		}()
		metadata = strings.NewReader(r.FormValue("metadata"))
	}
	var v assetInput
	if json.NewDecoder(metadata).Decode(&v) != nil {
		fail(w, 422, "Input aset tidak valid")
		return
	}
	v.InventoryNo = strings.TrimSpace(v.InventoryNo)
	v.Name = strings.TrimSpace(v.Name)
	if v.InventoryNo == "" || v.Name == "" || v.CategoryID == "" || v.UnitID == "" {
		fail(w, 422, "Nomor, nama, kategori, dan unit wajib diisi")
		return
	}
	if v.DepartmentID != nil && *v.DepartmentID == "" {
		v.DepartmentID = nil
	}
	if v.DepartmentID != nil {
		var valid bool
		if !disposalUUID.MatchString(*v.DepartmentID) || a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM departments WHERE id=$1 AND (unit_id IS NULL OR unit_id=$2))`, *v.DepartmentID, v.UnitID).Scan(&valid) != nil || !valid {
			fail(w, 422, "Departemen tidak sesuai unit bisnis")
			return
		}
	}
	var scopeGranted bool
	if a.db.QueryRow(r.Context(), `SELECT wbl_scope_granted($1,$2,$3,'asset_write')`, who(r).ID, v.UnitID, v.DepartmentID).Scan(&scopeGranted) != nil || !scopeGranted {
		fail(w, 403, "Anda tidak berwenang menambah aset pada unit/departemen ini")
		return
	}
	if v.Condition == "" {
		v.Condition = "baik"
	}
	if v.UsageStatus == "" {
		v.UsageStatus = "aktif"
	}
	if v.Residual == "" {
		v.Residual = "0"
	}
	if !vehicleMoney.MatchString(v.Residual) || (v.PurchaseCost != nil && !vehicleMoney.MatchString(*v.PurchaseCost)) {
		fail(w, 422, "Harga perolehan dan residu harus berupa nominal positif atau nol")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	defer tx.Rollback(ctx)
	var kind string
	if err = tx.QueryRow(ctx, `SELECT kind FROM categories WHERE id::text=$1`, v.CategoryID).Scan(&kind); err != nil {
		fail(w, 422, "Kategori tidak ditemukan")
		return
	}
	var acquired *time.Time
	if v.AcquiredOn != "" {
		parsed, err := time.Parse("2006-01-02", v.AcquiredOn)
		if err != nil || parsed.Year() < 1900 || v.PurchaseCost == nil {
			fail(w, 422, "Tanggal dan biaya perolehan wajib diisi bersama")
			return
		}
		acquired = &parsed
		life := defaultWBLLife(kind)
		if v.Life == nil {
			v.Life = &life
		}
		residual, _ := cents(v.Residual)
		cost, _ := cents(*v.PurchaseCost)
		if *v.Life < 0 || *v.Life > 1200 || (kind == "land" && (*v.Life != 0 || residual != 0)) || (kind != "land" && *v.Life == 0) || residual > cost {
			fail(w, 422, "Masa manfaat atau nilai residu tidak sesuai kategori dan biaya perolehan")
			return
		}
	} else if v.Life != nil || v.Residual != "0" {
		fail(w, 422, "Tanggal perolehan diperlukan untuk menetapkan profil penyusutan")
		return
	}
	if v.BuildingID != "" {
		var valid bool
		if v.LocationID == nil || tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM locations f
		  JOIN locations b ON b.id=f.parent_id WHERE f.id::text=$1 AND b.id::text=$2
		  AND b.parent_id IS NULL AND f.unit_id::text=$3 AND b.unit_id=f.unit_id)`, *v.LocationID, v.BuildingID, v.UnitID).Scan(&valid) != nil || !valid {
			fail(w, 422, "Pilih bangunan dan lantai atau area dari unit bisnis yang sama")
			return
		}
	}
	if v.LocationID != nil && *v.LocationID != "" {
		var unit string
		if !disposalUUID.MatchString(*v.LocationID) || tx.QueryRow(ctx, `WITH RECURSIVE ancestors AS(SELECT id,parent_id,unit_id,0 AS depth,ARRAY[id] AS path FROM locations WHERE id=$1 UNION ALL SELECT p.id,p.parent_id,p.unit_id,n.depth+1,n.path||p.id FROM locations p JOIN ancestors n ON p.id=n.parent_id WHERE NOT p.id=ANY(n.path)) SELECT unit_id FROM ancestors WHERE unit_id IS NOT NULL ORDER BY depth LIMIT 1`, *v.LocationID).Scan(&unit) != nil || unit != v.UnitID {
			fail(w, 422, "Lokasi harus berada pada hierarki unit bisnis aset")
			return
		}
		var locationDepartment *string
		var permitted bool
		if tx.QueryRow(ctx, effectiveLocationDepartmentSQL, *v.LocationID).Scan(&locationDepartment) != nil {
			fail(w, 422, "Lokasi tidak ditemukan")
			return
		}
		if locationDepartment != nil && (tx.QueryRow(ctx, `SELECT wbl_scope_granted($1,$2,$3,'asset_write')`, who(r).ID, v.UnitID, *locationDepartment).Scan(&permitted) != nil || !permitted) {
			fail(w, 403, "Departemen lokasi berada di luar kewenangan penempatan Anda")
			return
		}
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO assets(inventory_no,name,category_id,unit_id,location_id,condition,usage_status,purchase_cost,
	 acquired_on,wbl_life_months,wbl_residual,location_detail,serial_number,custodian,department_id)
	 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`,
		v.InventoryNo, v.Name, v.CategoryID, v.UnitID, v.LocationID, v.Condition, v.UsageStatus, v.PurchaseCost, acquired, v.Life,
		v.Residual, strings.TrimSpace(v.LocationDetail), strings.TrimSpace(v.Serial), strings.TrimSpace(v.Custodian), v.DepartmentID).Scan(&id)
	if err != nil {
		fail(w, 409, "Aset gagal disimpan. Periksa nomor inventaris dan referensi")
		return
	}
	if photo != nil {
		if _, err = tx.Exec(ctx, `INSERT INTO asset_photo_gallery(asset_id,storage_key,mime_type,filename,size_bytes,uploaded_by) VALUES($1,$2,$3,$4,$5,$6)`, id, photo.key, photo.mime, photo.name, photo.size, who(r).ID); err != nil {
			fail(w, 500, "Galeri foto aset gagal dicatat")
			return
		}
		if _, err = tx.Exec(ctx, `INSERT INTO asset_photos(asset_id,storage_key,mime_type) VALUES($1,$2,$3)`, id, photo.key, photo.mime); err != nil {
			fail(w, 500, "Foto aset gagal dicatat")
			return
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_log(actor_id,action,entity_type,entity_id) VALUES($1,'create','asset',$2)`, who(r).ID, id)
	if err != nil || tx.Commit(ctx) != nil {
		fail(w, 500, "Aset gagal disimpan")
		return
	}
	committed = true
	respond(w, 201, map[string]string{"id": id})
}

func (a app) assetRecord(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "private, no-store")
	var data []byte
	err := a.db.QueryRow(r.Context(), `SELECT json_build_object(
	 'id',a.id,'inventory_no',a.inventory_no,'name',a.name,'category',c.name,'kind',c.kind,'unit',u.name,
	 'condition',a.condition,'usage_status',a.usage_status,'serial_number',a.serial_number,'custodian',a.custodian,
	 'brand',a.brand,'model',a.model,'description',a.description,
	 'can_write',wbl_asset_allowed($3,a.id,'asset_write'),'location_id',a.location_id,'category_id',a.category_id,'subcategory_id',a.subcategory_id,'subcategory',sc.name,'assigned_user_id',a.assigned_user_id,'updated_at',a.updated_at,'department',dept.name,'unit_id',a.unit_id,'department_id',a.department_id,
	 'building',coalesce(b.name,l.name),'area',CASE WHEN b.id IS NOT NULL THEN l.name END,
	 'location_detail',a.location_detail,'has_photo',p.asset_id IS NOT NULL,
     'purchase_cost',CASE WHEN $2='admin' THEN a.purchase_cost::text END,
     'financial_period',to_char((now() AT TIME ZONE 'Asia/Makassar')::date,'YYYY-MM'),
     'book_value',CASE WHEN $2='admin' THEN m.closing_value::text END,
     'accumulated_depreciation',CASE WHEN $2='admin' THEN m.accumulated::text END,
     'monthly_expense',CASE WHEN $2='admin' THEN m.expense::text END,
     'life_months',CASE WHEN $2='admin' THEN a.wbl_life_months END,
     'residual',CASE WHEN $2='admin' THEN a.wbl_residual::text END)
	 FROM assets a JOIN categories c ON c.id=a.category_id JOIN business_units u ON u.id=a.unit_id
	 LEFT JOIN locations l ON l.id=a.location_id LEFT JOIN locations b ON b.id=l.parent_id
	 LEFT JOIN asset_subcategories sc ON sc.id=a.subcategory_id LEFT JOIN departments dept ON dept.id=a.department_id
	 LEFT JOIN wbl_asset_movement(date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')::date) m ON m.asset_id=a.id
	 LEFT JOIN asset_photos p ON p.asset_id=a.id WHERE a.id::text=$1 AND a.archived_at IS NULL AND wbl_asset_allowed($3,a.id,'asset_read')`, id, who(r).Role, who(r).ID).Scan(&data)
	if err != nil {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	respond(w, 200, json.RawMessage(data))
}

func (a app) assetPhoto(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if !staff(w, r) {
		return
	}
	var key, contentType string
	err := a.db.QueryRow(r.Context(), `SELECT p.storage_key,p.mime_type FROM asset_photos p
	 JOIN assets a ON a.id=p.asset_id WHERE p.asset_id::text=$1 AND a.archived_at IS NULL AND wbl_asset_allowed($2,a.id,'asset_read')`, chi.URLParam(r, "id"), who(r).ID).Scan(&key, &contentType)
	if err != nil {
		fail(w, 404, "Foto aset tidak ditemukan")
		return
	}
	f, err := openStoredFile(r.Context(), key)
	if err != nil {
		fail(w, 404, "Foto aset tidak tersedia")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, f)
}
