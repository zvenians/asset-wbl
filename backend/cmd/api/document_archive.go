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
	year, from, to := q.Get("year"), q.Get("from"), q.Get("to")
	if year != "" {
		number, err := strconv.Atoi(year)
		if err != nil || number < 1900 || number > 2200 {
			fail(w, 422, "Tahun arsip tidak valid")
			return
		}
	}
	for _, value := range []string{from, to} {
		if value != "" {
			if _, err := time.Parse(time.DateOnly, value); err != nil {
				fail(w, 422, "Tanggal upload tidak valid")
				return
			}
		}
	}
	if from != "" && to != "" && from > to {
		fail(w, 422, "Rentang tanggal terbalik")
		return
	}
	if q.Get("global") == "1" && search != "" {
		month = ""
	}
	column := strings.TrimPrefix(q.Get("sort"), "-")
	if column == "" {
		column = "upload_time"
	}
	if column == "created_at" {
		column = "upload_time"
	}
	if !map[string]bool{"upload_time": true, "title": true, "department": true, "category": true}[column] {
		fail(w, 422, "Kolom pengurutan tidak valid")
		return
	}
	direction := "ASC"
	if q.Get("sort") == "" || strings.HasPrefix(q.Get("sort"), "-") {
		direction = "DESC"
	}
	uploadedAt := `coalesce((SELECT min(v.created_at) FROM document_versions v WHERE v.document_id=d.id),d.created_at)`
	filter := ` FROM documents d WHERE d.archived_at IS NULL AND (d.sensitivity='internal' OR $1='admin')
 AND ($2='' OR d.title ILIKE '%'||$2||'%') AND ($3='' OR d.department=$3)
	AND ($4='' OR d.category=$4) AND ($5='' OR to_char(` + uploadedAt + ` AT TIME ZONE 'Asia/Makassar','YYYY-MM')=$5)
	AND ($6='' OR to_char(` + uploadedAt + ` AT TIME ZONE 'Asia/Makassar','YYYY')=$6)
	AND ($7='' OR (` + uploadedAt + ` AT TIME ZONE 'Asia/Makassar')::date>=nullif($7,'')::date)
	AND ($8='' OR (` + uploadedAt + ` AT TIME ZONE 'Asia/Makassar')::date<=nullif($8,'')::date) AND wbl_document_allowed($9,d.id,'asset_read')`
	args := []any{who(r).Role, search, department, category, month, year, from, to, who(r).ID}
	var total int
	if err := a.db.QueryRow(r.Context(), `SELECT count(*)`+filter, args...).Scan(&total); err != nil {
		fail(w, 503, "Arsip belum bisa dimuat")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT d.id,d.title,d.category,d.department,d.upload_time,
 coalesce(v.filename,''),coalesce(v.mime_type,''),coalesce(v.size_bytes,0),coalesce(v.version_no,0),coalesce(u.full_name,'Pengguna tidak tersedia'),
 coalesce(first_u.full_name,'Pengguna tidak tersedia'),v.created_at,((d.pic_id=$9::uuid OR $1='admin') AND wbl_document_allowed($9,d.id,'asset_write'))
 FROM (`+`SELECT d.*,`+uploadedAt+` AS upload_time`+filter+` ORDER BY `+column+` `+direction+`,d.id LIMIT $10 OFFSET $11) d
 LEFT JOIN LATERAL (SELECT * FROM document_versions WHERE document_id=d.id ORDER BY version_no DESC LIMIT 1) v ON true
 LEFT JOIN users u ON u.id=coalesce(v.uploaded_by,d.pic_id)
 LEFT JOIN LATERAL (SELECT uploaded_by FROM document_versions WHERE document_id=d.id ORDER BY version_no LIMIT 1) first_v ON true
 LEFT JOIN users first_u ON first_u.id=coalesce(first_v.uploaded_by,d.pic_id)
 ORDER BY d.`+column+` `+direction+`,d.id`, append(args, size, (page-1)*size)...)
	if err != nil {
		fail(w, 503, "Arsip belum bisa dimuat")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, title, cat, dep, filename, mime, uploader, firstUploader string
		var updated *time.Time
		var canManage *bool
		var created time.Time
		var bytes int64
		var version int
		if err = rows.Scan(&id, &title, &cat, &dep, &created, &filename, &mime, &bytes, &version, &uploader, &firstUploader, &updated, &canManage); err != nil {
			fail(w, 503, "Metadata arsip belum bisa dibaca")
			return
		}
		items = append(items, map[string]any{"id": id, "title": title, "category": cat, "department": dep, "created_at": created, "filename": filename, "mime_type": mime, "size_bytes": bytes, "version": version, "uploaded_by": uploader, "first_uploaded_by": firstUploader, "updated_at": updated, "can_manage": canManage})
	}
	if rows.Err() != nil {
		fail(w, 503, "Arsip belum lengkap")
		return
	}
	rows.Close()
	folderRows, err := a.db.Query(r.Context(), `WITH stamped AS (SELECT d.*,`+uploadedAt+` AS upload_time FROM documents d) SELECT to_char(upload_time AT TIME ZONE 'Asia/Makassar','YYYY-MM'),count(*) FROM stamped WHERE archived_at IS NULL AND (sensitivity='internal' OR $1='admin') AND wbl_document_allowed($2,id,'asset_read') GROUP BY 1 ORDER BY 1 DESC`, who(r).Role, who(r).ID)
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
	folderRows.Close()
	categoryRows, err := a.db.Query(r.Context(), `SELECT DISTINCT category FROM documents WHERE archived_at IS NULL AND (sensitivity='internal' OR $1='admin') AND wbl_document_allowed($2,id,'asset_read') ORDER BY category`, who(r).Role, who(r).ID)
	if err != nil {
		fail(w, 503, "Jenis dokumen belum tersedia")
		return
	}
	defer categoryRows.Close()
	categories := []string{}
	for categoryRows.Next() {
		var value string
		if categoryRows.Scan(&value) != nil {
			fail(w, 503, "Jenis dokumen belum lengkap")
			return
		}
		categories = append(categories, value)
	}
	if categoryRows.Err() != nil {
		fail(w, 503, "Jenis dokumen belum lengkap")
		return
	}
	respond(w, 200, map[string]any{"items": items, "total": total, "page": page, "page_size": size, "folders": folders, "categories": categories})
}
