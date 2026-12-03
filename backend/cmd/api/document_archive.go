package apiapp

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (a app) documentArchive(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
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
	department := q.Get("department")
	category := q.Get("category")
	month := q.Get("month")
	if len(search) > 200 {
		fail(w, 422, "Pencarian terlalu panjang")
		return
	}
	if month != "" {
		if _, err := time.Parse("2006-01", month); err != nil {
			fail(w, 422, "Bulan upload tidak valid")
			return
		}
	}
	filter := ` FROM documents d WHERE d.archived_at IS NULL AND (d.sensitivity='internal' OR $1='admin')
 AND ($2='' OR d.title ILIKE '%'||$2||'%') AND ($3='' OR d.department=$3)
 AND ($4='' OR d.category=$4) AND ($5='' OR to_char(d.created_at AT TIME ZONE 'Asia/Makassar','YYYY-MM')=$5)`
	args := []any{who(r).Role, search, department, category, month}
	var total int
	if err := a.db.QueryRow(r.Context(), `SELECT count(*)`+filter, args...).Scan(&total); err != nil {
		fail(w, 503, "Arsip belum bisa dimuat")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT d.id,d.title,d.category,d.department,d.created_at,
 coalesce(v.filename,''),coalesce(v.mime_type,''),coalesce(v.size_bytes,0),coalesce(v.version_no,0),coalesce(u.full_name,'Pengguna tidak tersedia'),
 coalesce(first_u.full_name,'Pengguna tidak tersedia'),v.created_at,(d.pic_id=$8::uuid OR $1='admin')
 FROM (`+`SELECT d.*`+filter+` ORDER BY d.created_at DESC,d.id LIMIT $6 OFFSET $7) d
 LEFT JOIN LATERAL (SELECT * FROM document_versions WHERE document_id=d.id ORDER BY version_no DESC LIMIT 1) v ON true
 LEFT JOIN users u ON u.id=coalesce(v.uploaded_by,d.pic_id)
 LEFT JOIN LATERAL (SELECT uploaded_by FROM document_versions WHERE document_id=d.id ORDER BY version_no LIMIT 1) first_v ON true
 LEFT JOIN users first_u ON first_u.id=coalesce(first_v.uploaded_by,d.pic_id)
 ORDER BY d.created_at DESC,d.id`, append(args, size, (page-1)*size,who(r).ID)...)
	if err != nil {
		fail(w, 503, "Arsip belum bisa dimuat")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, title, cat, dep, filename, mime, uploader,firstUploader string
		var updated *time.Time
		var canManage *bool
		var created time.Time
		var bytes int64
		var version int
		if err = rows.Scan(&id, &title, &cat, &dep, &created, &filename, &mime, &bytes, &version, &uploader,&firstUploader,&updated,&canManage); err != nil {
			fail(w, 503, "Metadata arsip belum bisa dibaca")
			return
		}
		items = append(items, map[string]any{"id": id, "title": title, "category": cat, "department": dep, "created_at": created, "filename": filename, "mime_type": mime, "size_bytes": bytes, "version": version, "uploaded_by": uploader,"first_uploaded_by":firstUploader,"updated_at":updated,"can_manage":canManage})
	}
	if rows.Err() != nil {
		fail(w, 503, "Arsip belum lengkap")
		return
	}
	rows.Close()
	folderRows, err := a.db.Query(r.Context(), `SELECT to_char(created_at AT TIME ZONE 'Asia/Makassar','YYYY-MM'),count(*) FROM documents WHERE archived_at IS NULL AND (sensitivity='internal' OR $1='admin') GROUP BY 1 ORDER BY 1 DESC`, who(r).Role)
	if err != nil {
		fail(w, 503, "Folder arsip belum bisa dimuat")
		return
	}
	defer folderRows.Close()
	folders := []any{}
	for folderRows.Next() {
		var month string
		var count int
		if folderRows.Scan(&month, &count) != nil {
			fail(w, 503, "Folder arsip belum bisa dibaca")
			return
		}
		folders = append(folders, map[string]any{"month": month, "count": count})
	}
	if folderRows.Err() != nil {
		fail(w, 503, "Folder arsip belum lengkap")
		return
	}
	respond(w, 200, map[string]any{"items": items, "total": total, "page": page, "page_size": size, "folders": folders})
}
