package apiapp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

func (a app) logout(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	h := sha256.Sum256([]byte(token))
	_, err := a.db.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash=$1`, hex.EncodeToString(h[:]))
	if err != nil {
		fail(w, 500, "Gagal keluar")
		return
	}
	respond(w, 200, map[string]string{"status": "logged_out"})
}
func (a app) updateAsset(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var q struct {
		Name        string `json:"name"`
		Condition   string `json:"condition"`
		UsageStatus string `json:"usage_status"`
		SerialNumber *string `json:"serial_number"`
		Custodian *string `json:"custodian"`
		Brand *string `json:"brand"`
		Model *string `json:"model"`
		Description *string `json:"description"`
	}
	decoder:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16<<10));decoder.DisallowUnknownFields()
	if decoder.Decode(&q) != nil || strings.TrimSpace(q.Name) == "" || len(q.Name)>240 || q.Condition == "" || q.UsageStatus == "" {
		fail(w, 422, "Nama, kondisi, dan status wajib diisi")
		return
	}
	for _,value:=range []*string{q.Brand,q.Model,q.SerialNumber,q.Custodian}{if value!=nil&&len(*value)>240{fail(w,422,"Identitas aset maksimal 240 karakter per field");return}}
	if q.Description!=nil&&len(*q.Description)>4000{fail(w,422,"Deskripsi maksimal 4000 karakter");return}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	defer tx.Rollback(r.Context())
	var before []byte
	if err=tx.QueryRow(r.Context(),`SELECT jsonb_build_object('name',name,'condition',condition,'usage_status',usage_status,'serial_number',serial_number,'custodian',custodian,'brand',brand,'model',model,'description',description) FROM assets WHERE id=$1 AND archived_at IS NULL FOR UPDATE`,chi.URLParam(r,"id")).Scan(&before);err!=nil {fail(w,404,"Aset tidak ditemukan");return}
	tag, err := tx.Exec(r.Context(), `UPDATE assets SET name=$2,condition=$3,usage_status=$4,serial_number=coalesce($5,serial_number),custodian=coalesce($6,custodian),brand=coalesce($7,brand),model=coalesce($8,model),description=coalesce($9,description),updated_at=now() WHERE id=$1 AND archived_at IS NULL`, chi.URLParam(r, "id"), strings.TrimSpace(q.Name), q.Condition, q.UsageStatus,q.SerialNumber,q.Custodian,q.Brand,q.Model,q.Description)
	if err != nil {
		fail(w, 422, "Aset gagal diubah")
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) SELECT $1,'update','asset',id,jsonb_build_object('before',$3::jsonb,'after',jsonb_build_object('name',name,'condition',condition,'usage_status',usage_status,'serial_number',serial_number,'custodian',custodian,'brand',brand,'model',model,'description',description)) FROM assets WHERE id=$2`, who(r).ID, chi.URLParam(r, "id"),string(before))
	if err != nil {
		fail(w, 500, "Audit gagal")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	respond(w, 200, map[string]string{"status": "updated"})
}
func (a app) transferAsset(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var q struct {
		LocationID   string  `json:"location_id"`
		DepartmentID *string `json:"department_id"`
		Reason       string  `json:"reason"`
	}
	if json.NewDecoder(r.Body).Decode(&q) != nil || q.LocationID == "" || strings.TrimSpace(q.Reason) == "" {
		fail(w, 422, "Lokasi tujuan dan alasan wajib diisi")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	defer tx.Rollback(r.Context())
	var oldLocation, oldDepartment *string
	err = tx.QueryRow(r.Context(), `SELECT location_id,department_id FROM assets WHERE id=$1 AND archived_at IS NULL FOR UPDATE`, chi.URLParam(r, "id")).Scan(&oldLocation, &oldDepartment)
	if err != nil {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	_, err = tx.Exec(r.Context(), `UPDATE assets SET location_detail=CASE WHEN location_id IS DISTINCT FROM $2 THEN '' ELSE location_detail END,location_id=$2,department_id=coalesce($3,department_id),updated_at=now() WHERE id=$1`, chi.URLParam(r, "id"), q.LocationID, q.DepartmentID)
	if err != nil {
		fail(w, 422, "Lokasi atau departemen tujuan tidak valid")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO transfers(asset_id,from_location_id,to_location_id,from_department_id,to_department_id,reason,actor_id) VALUES($1,$2,$3,$4,coalesce($5::uuid,$4::uuid),$6,$7)`, chi.URLParam(r, "id"), oldLocation, q.LocationID, oldDepartment, q.DepartmentID, q.Reason, who(r).ID)
	if err != nil {
		fail(w, 500, "Riwayat mutasi gagal")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'transfer','asset',$2,jsonb_build_object('reason',$3::text))`, who(r).ID, chi.URLParam(r, "id"), q.Reason)
	if err != nil {
		fail(w, 500, "Audit gagal")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	respond(w, 200, map[string]string{"status": "transferred"})
}

func (a app) assetTransfers(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	rows, err := a.db.Query(r.Context(), `
 SELECT t.id,coalesce(concat_ws(' / ',origin_parent.name,origin.name),''),concat_ws(' / ',target_parent.name,target.name),
 t.reason,u.full_name,t.created_at
 FROM transfers t JOIN assets a ON a.id=t.asset_id JOIN users u ON u.id=t.actor_id
 LEFT JOIN locations origin ON origin.id=t.from_location_id LEFT JOIN locations origin_parent ON origin_parent.id=origin.parent_id
 LEFT JOIN locations target ON target.id=t.to_location_id LEFT JOIN locations target_parent ON target_parent.id=target.parent_id
 WHERE a.id::text=$1 AND a.archived_at IS NULL ORDER BY t.created_at DESC,t.id DESC LIMIT 100`, chi.URLParam(r, "id"))
	if err != nil {
		fail(w, 500, "Riwayat lokasi belum bisa dibuka")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, from, to, reason, actor string
		var createdAt time.Time
		if err = rows.Scan(&id, &from, &to, &reason, &actor, &createdAt); err != nil {
			fail(w, 500, "Riwayat lokasi belum bisa dibaca")
			return
		}
		items = append(items, map[string]any{"id": id, "from": from, "to": to, "reason": reason, "actor": actor, "created_at": createdAt})
	}
	if rows.Err() != nil {
		fail(w, 500, "Riwayat lokasi belum bisa dibuka")
		return
	}
	respond(w, 200, items)
}
