package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strings"
	"time"
)

func (a app) transferAsset(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !a.assetAllowed(w, r, id, "asset_write") {
		return
	}
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	var input struct {
		Location   string  `json:"location_id"`
		Unit       *string `json:"unit_id"`
		Department *string `json:"department_id"`
		Reason     string  `json:"reason"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || !disposalUUID.MatchString(input.Location) || len([]rune(strings.TrimSpace(input.Reason))) < 8 || len(input.Reason) > 2000 {
		fail(w, 422, "Pilih lokasi dan isi alasan mutasi minimal 8 karakter")
		return
	}
	if input.Unit != nil && !disposalUUID.MatchString(*input.Unit) {
		fail(w, 422, "Unit tujuan tidak valid")
		return
	}
	if input.Department != nil && *input.Department != "" && !disposalUUID.MatchString(*input.Department) {
		fail(w, 422, "Departemen tujuan tidak valid")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var oldLocation, oldDepartment *string
	var oldUnit string
	var before []byte
	if tx.QueryRow(r.Context(), `SELECT a.location_id,a.department_id,a.unit_id,jsonb_build_object('location',l.name,'department',d.name,'unit',b.name) FROM assets a JOIN business_units b ON b.id=a.unit_id LEFT JOIN locations l ON l.id=a.location_id LEFT JOIN departments d ON d.id=a.department_id WHERE a.id=$1 AND a.archived_at IS NULL FOR UPDATE OF a`, id).Scan(&oldLocation, &oldDepartment, &oldUnit, &before) != nil {
		fail(w, 404, "Aset aktif tidak ditemukan")
		return
	}
	targetUnit := oldUnit
	if input.Unit != nil {
		targetUnit = *input.Unit
	}
	var locationUnit string
	if tx.QueryRow(r.Context(), `WITH RECURSIVE ancestors AS (SELECT id,parent_id,unit_id,0 AS depth,ARRAY[id] AS path FROM locations WHERE id=$1 UNION ALL SELECT p.id,p.parent_id,p.unit_id,n.depth+1,n.path||p.id FROM locations p JOIN ancestors n ON p.id=n.parent_id WHERE NOT p.id=ANY(n.path)) SELECT unit_id FROM ancestors WHERE unit_id IS NOT NULL ORDER BY depth LIMIT 1`, input.Location).Scan(&locationUnit) != nil || locationUnit != targetUnit {
		fail(w, 422, "Unit bisnis tujuan harus sesuai dengan unit pada hierarki lokasi. Konfirmasikan unit untuk mutasi lintas unit")
		return
	}
	var locationDepartment *string
	var locationGranted bool
	if tx.QueryRow(r.Context(), effectiveLocationDepartmentSQL, input.Location).Scan(&locationDepartment) != nil {
		fail(w, 422, "Lokasi tujuan tidak ditemukan")
		return
	}
	if locationDepartment != nil && (tx.QueryRow(r.Context(), `SELECT wbl_scope_granted($1,$2,$3,'asset_write')`, who(r).ID, targetUnit, *locationDepartment).Scan(&locationGranted) != nil || !locationGranted) {
		fail(w, 403, "Departemen lokasi tujuan berada di luar kewenangan Anda")
		return
	}
	targetDepartment := oldDepartment
	if targetUnit != oldUnit {
		targetDepartment = nil
	}
	if input.Department != nil {
		if *input.Department == "" {
			targetDepartment = nil
		} else {
			targetDepartment = input.Department
		}
	}
	if targetDepartment != nil {
		var valid bool
		if tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM departments WHERE id=$1 AND (unit_id=$2 OR unit_id IS NULL))`, *targetDepartment, targetUnit).Scan(&valid) != nil || !valid {
			fail(w, 422, "Departemen tidak berada pada unit bisnis tujuan")
			return
		}
	}
	var targetGranted bool
	if tx.QueryRow(r.Context(), `SELECT wbl_scope_granted($1,$2,$3,'asset_write')`, who(r).ID, targetUnit, targetDepartment).Scan(&targetGranted) != nil || !targetGranted {
		fail(w, 403, "Unit/departemen tujuan berada di luar kewenangan mutasi Anda")
		return
	}
	sameDepartment := (oldDepartment == nil && targetDepartment == nil) || (oldDepartment != nil && targetDepartment != nil && *oldDepartment == *targetDepartment)
	if oldLocation != nil && *oldLocation == input.Location && oldUnit == targetUnit && sameDepartment {
		fail(w, 409, "Lokasi dan organisasi tujuan sama dengan posisi saat ini")
		return
	}
	var updated time.Time
	if tx.QueryRow(r.Context(), `UPDATE assets SET location_detail=CASE WHEN location_id IS DISTINCT FROM $2::uuid THEN '' ELSE location_detail END,location_id=$2,department_id=$3,unit_id=$4,updated_at=now() WHERE id=$1 RETURNING updated_at`, id, input.Location, targetDepartment, targetUnit).Scan(&updated) != nil {
		fail(w, 422, "Mutasi belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO transfers(asset_id,from_location_id,to_location_id,from_department_id,to_department_id,from_unit_id,to_unit_id,reason,actor_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, oldLocation, input.Location, oldDepartment, targetDepartment, oldUnit, targetUnit, strings.TrimSpace(input.Reason), who(r).ID); err != nil {
		fail(w, 503, "Riwayat mutasi belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) SELECT $1,'transfer','asset',a.id,jsonb_build_object('reason',$3::text,'before',$4::jsonb,'after',jsonb_build_object('location',l.name,'department',d.name,'unit',b.name)) FROM assets a JOIN business_units b ON b.id=a.unit_id LEFT JOIN locations l ON l.id=a.location_id LEFT JOIN departments d ON d.id=a.department_id WHERE a.id=$2`, who(r).ID, id, input.Reason, string(before)); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit mutasi belum tersimpan")
		return
	}
	respond(w, 200, map[string]any{"status": "transferred", "updated_at": updated})
}
