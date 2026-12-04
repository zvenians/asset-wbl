package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"time"
)

// Financial reads use the same SQL function as the dashboard, register and disposal snapshots.
func (a app) assetFinancialSummary(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	period := r.URL.Query().Get("period")
	if period == "" {
		period = time.Now().In(time.FixedZone("Asia/Makassar", 8*3600)).Format("2006-01")
	}
	month, err := time.Parse("2006-01", period)
	if err != nil || month.Year() < 1900 || month.Year() > 2200 {
		fail(w, 422, "Periode harus berupa bulan dan tahun yang valid")
		return
	}
	var result []byte
	err = a.db.QueryRow(r.Context(), `SELECT json_build_object(
 'asset_id',a.id,'period',$2::text,'calculation_state',CASE
 WHEN EXISTS(SELECT 1 FROM depreciation_periods p WHERE p.period_start=$3::date AND p.locked_at IS NOT NULL) THEN 'locked'
 WHEN EXISTS(SELECT 1 FROM wbl_asset_period_values v WHERE v.asset_id=a.id AND v.period_start=$3::date) THEN 'simulation_processed'
 WHEN $3::date>date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')::date THEN 'projection'
 WHEN $3::date=date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')::date THEN 'current' ELSE 'calculated' END,
 'last_processed_period',(SELECT to_char(max(v.period_start),'YYYY-MM') FROM wbl_asset_period_values v WHERE v.asset_id=a.id AND v.period_start<=$3::date),
 'period_locked',EXISTS(SELECT 1 FROM depreciation_periods p WHERE p.period_start=$3::date AND p.locked_at IS NOT NULL),
 'purchase_cost',f.purchase_cost::text,'acquired_on',f.acquired_on,'initial_life_months',f.life_months,
 'residual',f.residual::text,'basis',m.basis::text,'begins_on',m.begins_on,'active_life_months',m.months,
 'book_value',m.closing_value::text,'accumulated_depreciation',m.accumulated::text,
 'monthly_expense',m.expense::text,'revaluation_delta',m.revaluation_delta::text,
 'remaining_months',CASE WHEN m.months=0 THEN 0 ELSE greatest(0,m.months-greatest(0,(extract(year FROM age($3::date,m.begins_on))::int*12+extract(month FROM age($3::date,m.begins_on))::int)+1)) END,
 'complete',m.asset_id IS NOT NULL,
 'schedule',coalesce((SELECT json_agg(json_build_object('period',to_char(s.period,'YYYY-MM'),'expense',v.expense::text,'accumulated',v.accumulated::text,'book_value',v.closing_value::text,'revaluation_delta',v.revaluation_delta::text,
 'state',CASE WHEN EXISTS(SELECT 1 FROM depreciation_periods p WHERE p.period_start=s.period::date AND p.locked_at IS NOT NULL) THEN 'locked'
 WHEN EXISTS(SELECT 1 FROM wbl_asset_period_values x WHERE x.asset_id=a.id AND x.period_start=s.period::date) THEN 'simulation_processed'
 WHEN s.period::date>date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')::date THEN 'projection'
 WHEN s.period::date=date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')::date THEN 'current' ELSE 'calculated' END) ORDER BY s.period)
 FROM generate_series($3::date-interval '11 months',$3::date,interval '1 month') s(period)
 JOIN LATERAL wbl_asset_movement(s.period::date) v ON v.asset_id=a.id),'[]'::json))
 FROM assets a CROSS JOIN LATERAL wbl_financial_profile(a.id,$3::date) f LEFT JOIN wbl_asset_movement($3::date) m ON m.asset_id=a.id WHERE a.id=$1`, id, period, month).Scan(&result)
	if err != nil {
		fail(w, 404, "Profil keuangan aset belum tersedia")
		return
	}
	respond(w, 200, json.RawMessage(result))
}
