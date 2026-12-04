package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"strings"
)

func registerAccessScopes(r chi.Router, a app) {
	r.Get("/api/v1/admin/users/{id}/access-scopes", a.accessScopes)
	r.Post("/api/v1/admin/users/{id}/access-scopes", a.accessScopes)
}

const effectiveLocationDepartmentSQL = `WITH RECURSIVE lineage AS (
 SELECT id,parent_id,department_id,0 AS depth,ARRAY[id] AS visited FROM locations WHERE id=$1
 UNION ALL SELECT l.id,l.parent_id,l.department_id,p.depth+1,p.visited||l.id FROM locations l JOIN lineage p ON l.id=p.parent_id WHERE NOT l.id=ANY(p.visited)
) SELECT (SELECT department_id FROM lineage WHERE department_id IS NOT NULL ORDER BY depth LIMIT 1)`

func (a app) assetAllowed(w http.ResponseWriter, r *http.Request, id, capability string) bool {
	w.Header().Set("Cache-Control", "private, no-store")
	var granted bool
	if !disposalUUID.MatchString(id) || a.db.QueryRow(r.Context(), `SELECT wbl_asset_allowed($1,$2,$3)`, who(r).ID, id, capability).Scan(&granted) != nil || !granted {
		fail(w, 404, "Aset tidak ditemukan dalam lingkup Anda")
		return false
	}
	return true
}
func (a app) documentAllowed(w http.ResponseWriter, r *http.Request, id, capability string) bool {
	w.Header().Set("Cache-Control", "private, no-store")
	var granted bool
	if !disposalUUID.MatchString(id) || a.db.QueryRow(r.Context(), `SELECT wbl_document_allowed($1,$2,$3)`, who(r).ID, id, capability).Scan(&granted) != nil || !granted {
		fail(w, 404, "Dokumen tidak ditemukan dalam lingkup Anda")
		return false
	}
	return true
}
func (a app) accessScopes(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Pengguna tidak ditemukan")
		return
	}
	if r.Method == http.MethodGet {
		var result json.RawMessage
		err := a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('user_id',u.id,'name',u.full_name,'role',u.role,'revision',u.scope_revision,'items',coalesce((SELECT jsonb_agg(jsonb_build_object('id',s.id,'unit_id',s.unit_id,'unit',b.name,'department_id',s.department_id,'department',d.name,'capabilities',s.capabilities,'origin',s.origin,'reason',s.reason,'granted_by',actor.full_name,'granted_at',s.granted_at,'revoked_at',s.revoked_at) ORDER BY s.granted_at DESC) FROM user_access_scopes s LEFT JOIN business_units b ON b.id=s.unit_id LEFT JOIN departments d ON d.id=s.department_id JOIN users actor ON actor.id=s.granted_by WHERE s.user_id=u.id),'[]'),'units',(SELECT coalesce(jsonb_agg(jsonb_build_object('id',id,'name',name) ORDER BY name),'[]') FROM business_units WHERE archived_at IS NULL),'departments',(SELECT coalesce(jsonb_agg(jsonb_build_object('id',id,'name',name,'unit_id',unit_id) ORDER BY name),'[]') FROM departments)) FROM users u WHERE u.id=$1`, id).Scan(&result)
		if err != nil {
			fail(w, 404, "Pengguna tidak ditemukan")
			return
		}
		respond(w, 200, result)
		return
	}
	var input struct {
		Action       string   `json:"action"`
		Scope        string   `json:"scope_id"`
		Unit         string   `json:"unit_id"`
		Department   string   `json:"department_id"`
		Capabilities []string `json:"capabilities"`
		Reason       string   `json:"reason"`
		Revision     *int     `json:"expected_revision"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF || input.Revision == nil || len(strings.TrimSpace(input.Reason)) < 8 || len(input.Reason) > 2000 || (input.Action != "grant" && input.Action != "revoke") || (input.Unit != "" && !disposalUUID.MatchString(input.Unit)) || (input.Department != "" && !disposalUUID.MatchString(input.Department)) {
		fail(w, 422, "Lengkapi tindakan, cakupan, versi dan alasan minimal 8 karakter")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var role string
	var revision int
	if tx.QueryRow(r.Context(), `SELECT role,scope_revision FROM users WHERE id=$1 FOR UPDATE`, id).Scan(&role, &revision) != nil {
		fail(w, 404, "Pengguna tidak ditemukan")
		return
	}
	if role == "admin" {
		fail(w, 422, "Administrator memiliki kewenangan penuh melalui perannya")
		return
	}
	if revision != *input.Revision {
		fail(w, 409, "Cakupan pengguna berubah. Muat ulang sebelum menyimpan")
		return
	}
	if input.Action == "revoke" {
		if !disposalUUID.MatchString(input.Scope) {
			fail(w, 422, "Pilih cakupan yang akan dicabut")
			return
		}
		tag, err := tx.Exec(r.Context(), `UPDATE user_access_scopes SET revoked_by=$3,revoked_at=now() WHERE id=$1 AND user_id=$2 AND revoked_at IS NULL`, input.Scope, id, who(r).ID)
		if err != nil || tag.RowsAffected() != 1 {
			fail(w, 409, "Cakupan sudah dicabut atau tidak sesuai pengguna")
			return
		}
	} else {
		allowed := map[string]bool{}
		for _, capability := range input.Capabilities {
			if role == "reporter" && capability != "asset_report" || role == "staff" && capability != "asset_read" && capability != "asset_write" {
				fail(w, 422, "Capability tidak sesuai peran pengguna")
				return
			}
			allowed[capability] = true
		}
		if allowed["asset_write"] {
			allowed["asset_read"] = true
		}
		caps := []string{}
		for _, key := range []string{"asset_read", "asset_write", "asset_report"} {
			if allowed[key] {
				caps = append(caps, key)
			}
		}
		if len(caps) == 0 {
			fail(w, 422, "Pilih minimal satu kewenangan")
			return
		}
		input.Capabilities = caps
		var valid bool
		if tx.QueryRow(r.Context(), `SELECT ($1='' OR EXISTS(SELECT 1 FROM business_units WHERE id=nullif($1,'')::uuid AND archived_at IS NULL)) AND ($2='' OR EXISTS(SELECT 1 FROM departments WHERE id=nullif($2,'')::uuid AND ($1='' OR unit_id IS NULL OR unit_id=nullif($1,'')::uuid)))`, input.Unit, input.Department).Scan(&valid) != nil || !valid {
			fail(w, 422, "Departemen tidak sesuai unit bisnis")
			return
		}
		if _, err = tx.Exec(r.Context(), `UPDATE user_access_scopes SET revoked_by=$4,revoked_at=now() WHERE user_id=$1 AND unit_id IS NOT DISTINCT FROM nullif($2,'')::uuid AND department_id IS NOT DISTINCT FROM nullif($3,'')::uuid AND revoked_at IS NULL`, id, input.Unit, input.Department, who(r).ID); err != nil {
			fail(w, 503, "Versi cakupan lama belum tersimpan")
			return
		}
		if _, err = tx.Exec(r.Context(), `INSERT INTO user_access_scopes(user_id,unit_id,department_id,capabilities,reason,granted_by) VALUES($1,nullif($2,'')::uuid,nullif($3,'')::uuid,$4,$5,$6)`, id, input.Unit, input.Department, caps, strings.TrimSpace(input.Reason), who(r).ID); err != nil {
			fail(w, 503, "Cakupan belum tersimpan")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `UPDATE users SET scope_revision=scope_revision+1 WHERE id=$1`, id); err != nil {
		fail(w, 503, "Versi izin belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'access_scope','user',$2,jsonb_build_object('action',$3::text,'scope_id',$4::text,'unit_id',$5::text,'department_id',$6::text,'capabilities',$7::text[],'reason',$8::text,'revision',$9::int))`, who(r).ID, id, input.Action, input.Scope, input.Unit, input.Department, input.Capabilities, input.Reason, revision+1); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit izin belum tersimpan")
		return
	}
	respond(w, 200, map[string]any{"status": "saved", "revision": revision + 1})
}
