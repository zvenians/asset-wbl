package apiapp

import (
	"encoding/json"
	"net/http"
	"time"
)

const disposalAnalyticsFrom = ` FROM disposal_requests d JOIN assets a ON a.id=d.asset_id JOIN business_units u ON u.id=a.unit_id
 LEFT JOIN disposal_financial_snapshots f ON f.request_id=d.id AND f.asset_id=d.asset_id
 WHERE (d.status<>'draft' OR d.requested_by=$1) AND wbl_asset_allowed($1,a.id,'asset_read')
 AND (nullif($2,'') IS NULL OR d.created_at >= (nullif($2,'')::date::timestamp AT TIME ZONE 'Asia/Makassar'))
 AND (nullif($3,'') IS NULL OR d.created_at < ((nullif($3,'')::date+1)::timestamp AT TIME ZONE 'Asia/Makassar'))
 AND ($4='' OR u.id=nullif($4,'')::uuid) AND ($5='' OR d.reason=$5)
 AND ($6='' OR d.status=$6)`

func (a app) disposalAnalytics(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	q := r.URL.Query()
	for _, key := range []string{"from", "to"} {
		if value := q.Get(key); value != "" {
			if _, err := time.Parse("2006-01-02", value); err != nil {
				fail(w, 422, "Tanggal tidak valid")
				return
			}
		}
	}
	if q.Get("from") != "" && q.Get("to") != "" && q.Get("from") > q.Get("to") {
		fail(w, 422, "Rentang tanggal tidak valid")
		return
	}
	if unit := q.Get("unit"); unit != "" && !disposalUUID.MatchString(unit) {
		fail(w, 422, "Unit tidak valid")
		return
	}
	const query = `WITH scope AS MATERIALIZED (
 SELECT d.status,d.reason,u.name AS unit,to_char(d.created_at AT TIME ZONE 'Asia/Makassar','YYYY-MM') AS month,
 f.request_id AS snapshot,f.book_value,f.proceeds,f.costs
 ` + disposalAnalyticsFrom + `
 ), counts AS (
 SELECT status,reason,unit,month,count(*) AS n FROM scope GROUP BY GROUPING SETS ((status),(reason),(unit),(month))
 ) SELECT jsonb_build_object('total',count(*),
 'statuses',(SELECT coalesce(jsonb_object_agg(status,n),'{}') FROM counts WHERE status IS NOT NULL),
 'reasons',(SELECT coalesce(jsonb_object_agg(reason,n),'{}') FROM counts WHERE reason IS NOT NULL),
 'units',(SELECT coalesce(jsonb_object_agg(unit,n),'{}') FROM counts WHERE unit IS NOT NULL),
 'months',(SELECT coalesce(jsonb_object_agg(month,n),'{}') FROM counts WHERE month IS NOT NULL),
 'finance',CASE WHEN $7::boolean THEN jsonb_build_object('snapshots',count(snapshot),'book',sum(book_value)::text,'proceeds',sum(proceeds)::text,'costs',sum(costs)::text) END)
 FROM scope`
	var result json.RawMessage
	if err := a.db.QueryRow(r.Context(), query, who(r).ID, q.Get("from"), q.Get("to"), q.Get("unit"), q.Get("reason"), q.Get("status"), who(r).Role == "admin").Scan(&result); err != nil {
		fail(w, 503, "Ringkasan disposal belum dapat dimuat")
		return
	}
	respond(w, 200, result)
}
