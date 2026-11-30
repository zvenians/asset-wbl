package apiapp

import (
	"net/http"
	"time"
)

type activityMonth struct {
	Month     string `json:"month"`
	Additions int    `json:"additions"`
	Disposals int    `json:"disposals"`
}

// Dates apply to acquisition and effective disposal separately. Classification
// filters describe the current asset register, including archived assets.
func (a app) assetActivity(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	q := r.URL.Query()
	start, end := q.Get("from"), q.Get("to")
	for _, date := range []string{start, end} {
		if date != "" {
			if _, err := time.Parse(time.DateOnly, date); err != nil {
				fail(w, 422, "Tanggal tidak valid.")
				return
			}
		}
	}
	if start != "" && end != "" && end < start {
		fail(w, 422, "Tanggal akhir mendahului tanggal awal.")
		return
	}
	rows, err := a.db.Query(r.Context(), `WITH selected AS (
 SELECT id,acquired_on FROM assets WHERE ($1='' OR unit_id::text=$1)
 AND ($2='' OR category_id::text=$2) AND ($3='' OR condition=$3)
 AND ($4='' OR usage_status=$4) AND ($5='' OR department_id::text=$5)
 ), events AS (
 SELECT acquired_on AS day,false AS disposal FROM selected
 UNION ALL
 SELECT d.effective_on,true FROM disposal_requests d JOIN selected s ON s.id=d.asset_id WHERE d.status='completed'
 ) SELECT to_char(day,'YYYY-MM'),count(*) FILTER (WHERE NOT disposal),count(*) FILTER (WHERE disposal)
 FROM events WHERE day IS NOT NULL AND (nullif($6,'') IS NULL OR day>=nullif($6,'')::date)
 AND (nullif($7,'') IS NULL OR day<=nullif($7,'')::date) GROUP BY 1 ORDER BY 1`,
		q.Get("unit"), q.Get("category"), q.Get("condition"), q.Get("status"), q.Get("department"), start, end)
	if err != nil {
		fail(w, 503, "Riwayat aset belum bisa dimuat.")
		return
	}
	defer rows.Close()
	result := []activityMonth{}
	for rows.Next() {
		var item activityMonth
		if err := rows.Scan(&item.Month, &item.Additions, &item.Disposals); err != nil {
			fail(w, 503, "Riwayat aset belum bisa dibaca.")
			return
		}
		result = append(result, item)
	}
	if rows.Err() != nil {
		fail(w, 503, "Riwayat aset belum bisa dibaca.")
		return
	}
	respond(w, 200, result)
}
