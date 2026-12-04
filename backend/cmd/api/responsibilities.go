package apiapp

import (
	"encoding/json"
	"net/http"
)

func (a app) responsibilities(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	if r.Method == "GET" {
		var result json.RawMessage
		err := a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('grants',coalesce((SELECT jsonb_agg(to_jsonb(x) ORDER BY x.person,x.capability) FROM
 (SELECT g.*,u.full_name AS person,b.name AS unit,p.name AS department FROM disposal_responsibilities g JOIN users u ON u.id=g.user_id LEFT JOIN business_units b ON b.id=g.unit_id LEFT JOIN departments p ON p.id=g.department_id)x),'[]'),
 'policies',(SELECT jsonb_agg(jsonb_build_object('id',b.id,'unit',b.name,'accounting',coalesce(s.accounting_review,true)) ORDER BY b.name) FROM business_units b LEFT JOIN disposal_unit_settings s ON s.unit_id=b.id WHERE b.archived_at IS NULL))`).Scan(&result)
		if err != nil {
			fail(w, 503, "Izin belum tersedia.")
			return
		}
		respond(w, 200, result)
		return
	}
	var q struct {
		Action, User, Capability, Unit, Department, ID string
		Accounting                                     *bool
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil {
		fail(w, 422, "Pengaturan tidak valid.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia.")
		return
	}
	defer tx.Rollback(r.Context())
	var id string
	switch q.Action {
	case "grant":
		err = tx.QueryRow(r.Context(), `INSERT INTO disposal_responsibilities(user_id,capability,unit_id,department_id)
 SELECT id,$2,nullif($3,'')::uuid,nullif($4,'')::uuid FROM users WHERE id=$1 AND active AND role IN ('staff','admin') RETURNING id`, q.User, q.Capability, q.Unit, q.Department).Scan(&id)
	case "revoke":
		err = tx.QueryRow(r.Context(), `DELETE FROM disposal_responsibilities WHERE id=$1 RETURNING id`, q.ID).Scan(&id)
	case "policy":
		if q.Accounting == nil {
			fail(w, 422, "Aturan review belum dipilih.")
			return
		}
		err = tx.QueryRow(r.Context(), `INSERT INTO disposal_unit_settings(unit_id,accounting_review) VALUES($1,$2) ON CONFLICT(unit_id) DO UPDATE SET accounting_review=EXCLUDED.accounting_review RETURNING unit_id`, q.Unit, *q.Accounting).Scan(&id)
	default:
		fail(w, 422, "Tindakan tidak dikenal.")
		return
	}
	if err != nil {
		fail(w, 422, "Periksa identitas, izin duplikat dan lingkup.")
		return
	}
	changes, _ := json.Marshal(q)
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,entity_type,entity_id,action,changes) VALUES($1,'disposal_permission',$2,$3,$4)`, who(r).ID, id, q.Action, changes); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Perubahan izin belum tersimpan.")
		return
	}
	respond(w, 200, map[string]string{"id": id})
}
