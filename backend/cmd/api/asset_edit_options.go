package apiapp

import (
	"encoding/json"
	"net/http"
	"strings"
)

func (a app) assetEditOptions(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var data json.RawMessage
	err := a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('departments',(SELECT coalesce(jsonb_agg(jsonb_build_object('id',id,'name',name,'unit_id',unit_id) ORDER BY name),'[]') FROM departments),'categories',(SELECT coalesce(jsonb_agg(jsonb_build_object('id',id,'name',name,'kind',kind) ORDER BY name),'[]') FROM categories),'subcategories',(SELECT coalesce(jsonb_agg(jsonb_build_object('id',id,'name',name,'category_id',category_id) ORDER BY name),'[]') FROM asset_subcategories),'people',(SELECT coalesce(jsonb_agg(jsonb_build_object('id',id,'name',full_name) ORDER BY full_name),'[]') FROM users WHERE active))`).Scan(&data)
	if err != nil {
		fail(w, 503, "Pilihan identitas aset belum tersedia")
		return
	}
	respond(w, 200, data)
}
func (a app) createSubcategory(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var input struct {
		Category string `json:"category_id"`
		Name     string `json:"name"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil || !disposalUUID.MatchString(input.Category) || len([]rune(strings.TrimSpace(input.Name))) < 2 || len(input.Name) > 120 {
		fail(w, 422, "Isi kategori induk dan nama subkategori 2–120 karakter")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var id string
	if tx.QueryRow(r.Context(), `INSERT INTO asset_subcategories(category_id,name) VALUES($1,$2) RETURNING id`, input.Category, strings.TrimSpace(input.Name)).Scan(&id) != nil {
		fail(w, 409, "Subkategori sudah ada atau kategori tidak valid")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'create','asset_subcategory',$2,jsonb_build_object('name',$3::text,'category_id',$4::text))`, who(r).ID, id, input.Name, input.Category); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit subkategori belum tersimpan")
		return
	}
	respond(w, 201, map[string]string{"id": id})
}
