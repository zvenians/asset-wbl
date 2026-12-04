package apiapp

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func redactAudit(value any) any {
	switch value := value.(type) {
	case map[string]any:
		result := map[string]any{}
		for key, item := range value {
			lower := strings.ToLower(key)
			sensitive := false
			for _, term := range []string{"password", "token", "secret", "credential", "signed_url", "storage_key", "cookie"} {
				if strings.Contains(lower, term) {
					sensitive = true
					break
				}
			}
			if sensitive {
				result[key] = "[disamarkan]"
			} else {
				result[key] = redactAudit(item)
			}
		}
		return result
	case []any:
		result := make([]any, len(value))
		for i, item := range value {
			result[i] = redactAudit(item)
		}
		return result
	case string:
		lower := strings.ToLower(value)
		for _, term := range []string{"token=", "x-amz-signature=", "?signature=", "bearer "} {
			if strings.Contains(lower, term) {
				return "[disamarkan]"
			}
		}
		return value
	default:
		return value
	}
}

func (a app) auditFeed(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	if page > 100000 {
		page = 100000
	}
	size, _ := strconv.Atoi(q.Get("page_size"))
	if size != 10 && size != 25 && size != 50 && size != 100 {
		size = 25
	}
	search := strings.TrimSpace(q.Get("q"))
	if len(search) > 200 {
		fail(w, 422, "Pencarian terlalu panjang")
		return
	}
	for _, key := range []string{"from", "to"} {
		if q.Get(key) != "" {
			if _, err := time.Parse("2006-01-02", q.Get(key)); err != nil {
				fail(w, 422, "Tanggal filter tidak valid")
				return
			}
		}
	}
	filter := ` FROM audit_log l LEFT JOIN users u ON u.id=l.actor_id LEFT JOIN assets a ON l.entity_type='asset' AND a.id=l.entity_id
 WHERE ($1='' OR concat_ws(' ',u.full_name,a.name,a.inventory_no,l.action,l.entity_type) ILIKE '%'||$1||'%')
 AND ($2='' OR l.entity_type=$2) AND ($3='' OR l.action=$3)
 AND ($4='' OR (l.created_at AT TIME ZONE 'Asia/Makassar')::date>=nullif($4,'')::date)
 AND ($5='' OR (l.created_at AT TIME ZONE 'Asia/Makassar')::date<=nullif($5,'')::date)
 AND ($6='' OR (l.entity_type='asset' AND l.entity_id::text=$6))`
	args := []any{search, q.Get("entity"), q.Get("action"), q.Get("from"), q.Get("to"), q.Get("asset")}
	var total int
	if a.db.QueryRow(r.Context(), `SELECT count(*)`+filter, args...).Scan(&total) != nil {
		fail(w, 503, "Riwayat belum tersedia")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT l.id,coalesce(u.full_name,'Sistem'),coalesce(u.role,'system'),l.action,l.entity_type,l.entity_id,coalesce(a.name,''),coalesce(a.inventory_no,''),coalesce(l.changes,'{}'::jsonb),l.created_at`+filter+` ORDER BY l.created_at DESC,l.id DESC LIMIT $7 OFFSET $8`, append(args, size, (page-1)*size)...)
	if err != nil {
		fail(w, 503, "Riwayat belum tersedia")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, actor, role, action, entity, name, number string
		var entityID *string
		var raw []byte
		var created time.Time
		if rows.Scan(&id, &actor, &role, &action, &entity, &entityID, &name, &number, &raw, &created) != nil {
			fail(w, 503, "Riwayat belum bisa dibaca")
			return
		}
		var changes any
		if json.Unmarshal(raw, &changes) != nil {
			changes = map[string]any{}
		}
		items = append(items, map[string]any{"id": id, "actor": actor, "role": role, "action": action, "entity": entity, "entity_id": entityID, "record_name": name, "inventory_no": number, "changes": redactAudit(changes), "created_at": created})
	}
	if rows.Err() != nil {
		fail(w, 503, "Riwayat belum lengkap")
		return
	}
	respond(w, 200, map[string]any{"items": items, "total": total, "page": page, "page_size": size})
}
