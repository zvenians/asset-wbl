package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strings"
	"time"
)

const operationalAssetSnapshot = `jsonb_build_object('name',name,'condition',condition,'usage_status',usage_status,'serial_number',serial_number,'custodian',custodian,'brand',brand,'model',model,'description',description,'category_id',category_id,'subcategory_id',subcategory_id,'assigned_user_id',assigned_user_id)`

func (a app) updateAsset(w http.ResponseWriter, r *http.Request) {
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
		Name        string     `json:"name"`
		Condition   string     `json:"condition"`
		Status      string     `json:"usage_status"`
		Serial      *string    `json:"serial_number"`
		Custodian   *string    `json:"custodian"`
		Brand       *string    `json:"brand"`
		Model       *string    `json:"model"`
		Description *string    `json:"description"`
		Category    *string    `json:"category_id"`
		Subcategory *string    `json:"subcategory_id"`
		Assigned    *string    `json:"assigned_user_id"`
		Expected    *time.Time `json:"expected_updated_at"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || strings.TrimSpace(input.Name) == "" || len(input.Name) > 240 || len(input.Status) == 0 || len(input.Status) > 80 || input.Expected == nil {
		fail(w, 422, "Lengkapi nama, kondisi, status dan versi record yang sedang diubah")
		return
	}
	if input.Condition != "baik" && input.Condition != "perlu_perbaikan" && input.Condition != "rusak" {
		fail(w, 422, "Kondisi aset tidak valid")
		return
	}
	for _, value := range []*string{input.Serial, input.Custodian, input.Brand, input.Model} {
		if value != nil && len(*value) > 240 {
			fail(w, 422, "Identitas maksimal 240 karakter per field")
			return
		}
	}
	if input.Description != nil && len(*input.Description) > 4000 {
		fail(w, 422, "Deskripsi maksimal 4.000 karakter")
		return
	}
	for _, value := range []*string{input.Category, input.Subcategory, input.Assigned} {
		if value != nil && *value != "" && !disposalUUID.MatchString(*value) {
			fail(w, 422, "Pilihan kategori atau pengguna tidak valid")
			return
		}
	}
	if input.Category != nil && *input.Category == "" {
		fail(w, 422, "Pilih kategori aset")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var before []byte
	var updated time.Time
	var category string
	if tx.QueryRow(r.Context(), `SELECT `+operationalAssetSnapshot+`,updated_at,category_id FROM assets WHERE id=$1 AND archived_at IS NULL FOR UPDATE`, id).Scan(&before, &updated, &category) != nil {
		fail(w, 404, "Aset aktif tidak ditemukan")
		return
	}
	if !updated.Equal(*input.Expected) {
		fail(w, 409, "Data aset sudah berubah. Muat ulang sebelum menyimpan agar perubahan pengguna lain tidak tertimpa")
		return
	}
	if input.Category != nil {
		var compatible bool
		if tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM categories old JOIN categories next ON next.kind=old.kind WHERE old.id=$1 AND next.id=$2)`, category, *input.Category).Scan(&compatible) != nil || !compatible {
			fail(w, 422, "Perubahan kategori harus mempertahankan jenis aset beserta data kendaraan/properti dan profil keuangannya")
			return
		}
		category = *input.Category
	}
	if input.Subcategory != nil && *input.Subcategory != "" {
		var valid bool
		if tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM asset_subcategories WHERE id=$1 AND category_id=$2)`, *input.Subcategory, category).Scan(&valid) != nil || !valid {
			fail(w, 422, "Subkategori tidak sesuai kategori induk")
			return
		}
	}
	if input.Assigned != nil && *input.Assigned != "" {
		var name string
		if tx.QueryRow(r.Context(), `SELECT full_name FROM users WHERE id=$1 AND active`, *input.Assigned).Scan(&name) != nil {
			fail(w, 422, "PIC tidak aktif atau tidak ditemukan")
			return
		}
		input.Custodian = &name
	}
	err = tx.QueryRow(r.Context(), `UPDATE assets SET name=$2,condition=$3,usage_status=$4,serial_number=coalesce($5,serial_number),custodian=coalesce($6,custodian),brand=coalesce($7,brand),model=coalesce($8,model),description=coalesce($9,description),
 subcategory_id=CASE WHEN $11::text IS NOT NULL THEN nullif($11,'')::uuid WHEN category_id IS DISTINCT FROM coalesce($10::uuid,category_id) THEN NULL ELSE subcategory_id END,category_id=coalesce($10::uuid,category_id),assigned_user_id=CASE WHEN $12::text IS NULL THEN assigned_user_id ELSE nullif($12,'')::uuid END,updated_at=now() WHERE id=$1 RETURNING updated_at`, id, strings.TrimSpace(input.Name), input.Condition, input.Status, input.Serial, input.Custodian, input.Brand, input.Model, input.Description, input.Category, input.Subcategory, input.Assigned).Scan(&updated)
	if err != nil {
		fail(w, 422, "Perubahan identitas aset belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) SELECT $1,'update','asset',id,jsonb_build_object('before',$3::jsonb,'after',`+operationalAssetSnapshot+`) FROM assets WHERE id=$2`, who(r).ID, id, string(before)); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit perubahan belum tersimpan")
		return
	}
	respond(w, 200, map[string]any{"status": "updated", "updated_at": updated})
}
