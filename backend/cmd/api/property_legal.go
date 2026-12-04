package apiapp

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

func registerLegal(r chi.Router, a app) {
	r.Get("/api/v1/legal", a.legalRegister)
	r.Post("/api/v1/legal", a.createLegal)
	r.Post("/api/v1/legal/options/{kind}", a.addLegalOption)
	r.Post("/api/v1/legal/{id}/stage", a.changeLegalStage)
}
func (a app) legalRegister(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	if r.URL.Query().Get("options_only") == "1" {
		var options json.RawMessage
		err := a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('types',(SELECT coalesce(jsonb_agg(to_jsonb(t) ORDER BY name),'[]') FROM property_legal_types t),'stages',(SELECT coalesce(jsonb_agg(to_jsonb(t) ORDER BY name),'[]') FROM property_legal_stages t),'records','[]'::jsonb)`).Scan(&options)
		if err != nil {
			fail(w, 503, "Pilihan legalitas belum tersedia")
			return
		}
		respond(w, 200, options)
		return
	}
	var data json.RawMessage
	err := a.db.QueryRow(r.Context(), `SELECT jsonb_build_object(
 'types',(SELECT coalesce(jsonb_agg(to_jsonb(t) ORDER BY name),'[]') FROM property_legal_types t),
 'stages',(SELECT coalesce(jsonb_agg(to_jsonb(t) ORDER BY name),'[]') FROM property_legal_stages t),
 'records',(SELECT coalesce(jsonb_agg(to_jsonb(rec) ORDER BY rec.created_at DESC),'[]') FROM (
 SELECT r.*,a.name AS asset,a.inventory_no,b.name AS unit,l.name AS location,t.name AS type,s.name AS stage,u.full_name AS owner,
 (SELECT jsonb_agg(jsonb_build_object('stage',st.name,'actor',usr.full_name,'note',e.note,'at',e.created_at) ORDER BY e.created_at,e.id)
 FROM property_legal_events e JOIN property_legal_stages st ON st.id=e.stage_id JOIN users usr ON usr.id=e.actor_id WHERE e.record_id=r.id) AS history,
 (SELECT coalesce(jsonb_agg(jsonb_build_object('id',v.id,'number',v.version_no,'name',v.filename) ORDER BY v.version_no DESC),'[]') FROM document_versions v WHERE v.document_id=r.document_id) AS versions
 FROM property_legal_records r JOIN assets a ON a.id=r.asset_id JOIN business_units b ON b.id=a.unit_id LEFT JOIN locations l ON l.id=a.location_id
 JOIN property_legal_types t ON t.id=r.type_id JOIN property_legal_stages s ON s.id=r.stage_id JOIN users u ON u.id=r.responsible) rec))`).Scan(&data)
	if err != nil {
		fail(w, 503, "Register legalitas belum tersedia.")
		return
	}
	respond(w, 200, data)
}
func (a app) addLegalOption(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	tables := map[string]string{"types": "property_legal_types", "stages": "property_legal_stages"}
	table := tables[chi.URLParam(r, "kind")]
	var q struct{ Name string }
	if table == "" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&q) != nil {
		fail(w, 422, "Opsi tidak valid.")
		return
	}
	var id string
	if err := a.db.QueryRow(r.Context(), "INSERT INTO "+table+"(name) VALUES($1) RETURNING id", strings.TrimSpace(q.Name)).Scan(&id); err != nil {
		fail(w, 422, "Nama kosong atau sudah digunakan.")
		return
	}
	respond(w, 201, map[string]string{"id": id})
}
func (a app) createLegal(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var q struct{ Asset, Type, Stage, Reference, Issued, Expires, Processing, Deadline, Agency, Responsible, Land, Building, Notes string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&q) != nil || !disposalUUID.MatchString(q.Asset) || !disposalUUID.MatchString(q.Responsible) {
		fail(w, 422, "Pilih aset dan penanggung jawab.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia.")
		return
	}
	defer tx.Rollback(r.Context())
	var doc, id string
	err = tx.QueryRow(r.Context(), `INSERT INTO documents(title,number,category,sensitivity,expires_on,pic_id)
 SELECT t.name||' · '||a.inventory_no,nullif($3,''),'legalitas','sensitive',nullif($4,'')::date,u.id
 FROM assets a JOIN categories c ON c.id=a.category_id CROSS JOIN property_legal_types t JOIN users u ON u.id=$5 AND u.active AND u.role IN ('admin','staff')
 WHERE a.id=$1 AND t.id=$2 AND c.kind IN ('land','building') AND a.archived_at IS NULL RETURNING id`, q.Asset, q.Type, q.Reference, q.Expires, q.Responsible).Scan(&doc)
	if err != nil {
		fail(w, 422, "Periksa properti, dokumen dan penanggung jawab.")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO asset_documents(asset_id,document_id) VALUES($1,$2)`, q.Asset, doc)
	if err == nil {
		err = tx.QueryRow(r.Context(), `INSERT INTO property_legal_records(asset_id,document_id,type_id,stage_id,reference,issued_on,expires_on,processing_on,deadline,agency,responsible,land_area,building_area,notes)
 VALUES($1,$2,$3,$4,$5,nullif($6,'')::date,nullif($7,'')::date,$8,nullif($9,'')::date,$10,$11,nullif($12,'')::numeric,nullif($13,'')::numeric,$14) RETURNING id`, q.Asset, doc, q.Type, q.Stage, q.Reference, q.Issued, q.Expires, q.Processing, q.Deadline, q.Agency, q.Responsible, q.Land, q.Building, q.Notes).Scan(&id)
	}
	if err != nil {
		fail(w, 422, "Periksa tahap, luas dan tanggal pengurusan.")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO property_legal_events(record_id,stage_id,actor_id,note) VALUES($1,$2,$3,$4)`, id, q.Stage, who(r).ID, q.Notes)
	if err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Berkas belum tersimpan.")
		return
	}
	respond(w, 201, map[string]string{"id": id, "document": doc})
}
func (a app) changeLegalStage(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var q struct{ Previous, Stage, Note string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || q.Previous == q.Stage || strings.TrimSpace(q.Note) == "" {
		fail(w, 422, "Pilih tahap baru dan isi catatan.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia.")
		return
	}
	defer tx.Rollback(r.Context())
	id := chi.URLParam(r, "id")
	tag, err := tx.Exec(r.Context(), `UPDATE property_legal_records SET stage_id=$2 WHERE id=$1 AND stage_id=$3`, id, q.Stage, q.Previous)
	if err != nil || tag.RowsAffected() != 1 {
		fail(w, 409, "Periksa kembali tahap berkas.")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO property_legal_events(record_id,stage_id,actor_id,note) VALUES($1,$2,$3,$4)`, id, q.Stage, who(r).ID, q.Note)
	if err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Riwayat belum tersimpan.")
		return
	}
	respond(w, 200, map[string]string{"id": id})
}
