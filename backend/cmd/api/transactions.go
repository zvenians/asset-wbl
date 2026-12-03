package apiapp

import (
	"crypto/sha256"
	"encoding/hex"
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

func (a app) assetTransfers(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	if !a.assetAllowed(w, r, chi.URLParam(r, "id"), "asset_read") {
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
