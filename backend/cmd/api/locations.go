package apiapp

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (a app) locationTree(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	rows, err := a.db.Query(r.Context(), `WITH RECURSIVE tree(root,id) AS (SELECT id,id FROM locations UNION SELECT t.root,l.id FROM tree t JOIN locations l ON l.parent_id=t.id)
 SELECT l.id,l.name,l.parent_id,b.id,b.name,count(a.id) FROM locations l JOIN business_units b ON b.id=l.unit_id AND b.archived_at IS NULL JOIN tree t ON t.root=l.id
 LEFT JOIN assets a ON a.location_id=t.id AND a.archived_at IS NULL AND wbl_asset_allowed($1,a.id,'asset_read') WHERE wbl_location_allowed($1,l.id) GROUP BY l.id,b.id,b.name ORDER BY b.name,l.parent_id NULLS FIRST,l.name`, who(r).ID)
	if err != nil {
		fail(w, 500, "Peta lokasi gagal dimuat")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, name, unitID, unit string
		var parent *string
		var count int
		if rows.Scan(&id, &name, &parent, &unitID, &unit, &count) == nil {
			items = append(items, map[string]any{"id": id, "name": name, "parent_id": parent, "unit": unit, "unit_id": unitID, "asset_count": count})
		}
	}
	respond(w, 200, items)
}

func (a app) createLocation(w http.ResponseWriter, r *http.Request) {
	if who(r).Role != "admin" {
		fail(w, 403, "Hanya administrator yang dapat mengubah master lokasi")
		return
	}
	var v struct {
		Name   string `json:"name"`
		Unit   string `json:"unit_id"`
		Parent string `json:"parent_id"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&v) != nil {
		fail(w, 422, "Data lokasi tidak valid")
		return
	}
	v.Name = strings.Join(strings.Fields(v.Name), " ")
	if v.Name == "" || len(v.Name) > 160 || v.Unit == "" {
		fail(w, 422, "Nama lokasi dan unit bisnis wajib diisi")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	defer tx.Rollback(ctx)
	var unit string
	if err = tx.QueryRow(ctx, `SELECT id FROM business_units WHERE id::text=$1 AND archived_at IS NULL FOR UPDATE`, v.Unit).Scan(&unit); err != nil {
		fail(w, 422, "Unit bisnis tidak ditemukan")
		return
	}
	var id string
	if _, err = tx.Exec(ctx, `SELECT set_config('wbl.location_actor',$1,true),set_config('wbl.location_reason','Legacy location creation',true)`, who(r).ID); err != nil {
		fail(w, 503, "Audit lokasi belum tersedia")
		return
	}
	err = tx.QueryRow(ctx, `
 INSERT INTO locations(name,unit_id,parent_id)
 SELECT $1,$2,NULLIF($3,'')::uuid
 WHERE ($3='' OR EXISTS(SELECT 1 FROM locations WHERE id::text=$3 AND unit_id=$2))
   AND NOT EXISTS(SELECT 1 FROM locations WHERE unit_id=$2 AND lower(name)=lower($1)
     AND parent_id::text IS NOT DISTINCT FROM NULLIF($3,''))
 RETURNING id`, v.Name, unit, v.Parent).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 409, "Nama lokasi sudah dipakai atau bangunan induk tidak sesuai")
		return
	}
	if err != nil {
		fail(w, 500, "Lokasi gagal disimpan")
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO audit_log(actor_id,action,entity_type,entity_id) VALUES($1,'create','location',$2)`, who(r).ID, id); err != nil || tx.Commit(ctx) != nil {
		fail(w, 500, "Lokasi gagal disimpan")
		return
	}
	respond(w, 201, map[string]string{"id": id})
}
