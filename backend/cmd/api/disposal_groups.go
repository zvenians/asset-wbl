package apiapp

import (
	"encoding/json"
	"net/http"
	"sort"
)

func (a app) createDisposalGroup(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var q struct{ Assets []string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&q) != nil || len(q.Assets) < 2 || len(q.Assets) > 100 {
		fail(w, 422, "Pilih antara 2 dan 100 aset.")
		return
	}
	sort.Strings(q.Assets)
	for i, id := range q.Assets {
		if !disposalUUID.MatchString(id) || (i > 0 && id == q.Assets[i-1]) {
			fail(w, 422, "Daftar aset tidak valid.")
			return
		}
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia.")
		return
	}
	defer tx.Rollback(r.Context())
	var group, number string
	if err = tx.QueryRow(r.Context(), `INSERT INTO disposal_groups(requested_by) VALUES($1) RETURNING id,number`, who(r).ID).Scan(&group, &number); err != nil {
		fail(w, 503, "Pengajuan belum tersedia.")
		return
	}
	for _, asset := range q.Assets {
		var item string
		err = tx.QueryRow(r.Context(), `WITH active AS (SELECT id FROM assets WHERE id=$1 AND archived_at IS NULL AND wbl_asset_allowed($3,id,'asset_read') FOR UPDATE)
 INSERT INTO disposal_requests(group_id,asset_id,reason,explanation,requested_by,status) SELECT $2,id,'lainnya','',$3,'draft' FROM active RETURNING id`, asset, group, who(r).ID).Scan(&item)
		if err != nil {
			fail(w, 409, "Salah satu aset sudah diarsipkan atau memiliki pengajuan aktif.")
			return
		}
		if _, err = tx.Exec(r.Context(), `INSERT INTO disposal_events(request_id,actor_id,to_status) VALUES($1,$2,'draft')`, item, who(r).ID); err != nil {
			fail(w, 503, "Draf belum dapat disimpan.")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id) VALUES($1,'create','disposal_group',$2)`, who(r).ID, group); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Pengajuan belum tersimpan.")
		return
	}
	respond(w, 201, map[string]any{"id": group, "number": number, "count": len(q.Assets)})
}
