package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func financialCorrectionsEnabled() bool {
	if os.Getenv("WBL_FINANCIAL_CORRECTIONS") != "simulation" {
		return false
	}
	switch os.Getenv("WBL_APP_ENV") {
	case "local", "preview", "management-demo":
		return true
	}
	return false
}
func (a app) financialCorrection(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	if r.Method == http.MethodGet {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		if page > 100000 {
			fail(w, 422, "Halaman di luar batas")
			return
		}
		var data json.RawMessage
		err := a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('revision',a.financial_revision,'purchase_cost',a.purchase_cost::text,'acquired_on',a.acquired_on,'life_months',a.wbl_life_months,'residual',a.wbl_residual::text,'enabled',$2::boolean,'history_total',(SELECT count(*) FROM asset_financial_corrections WHERE asset_id=a.id),'history',coalesce((SELECT jsonb_agg(jsonb_build_object('revision',v.revision,'effective_period',v.effective_period,'reason',v.reason,'actor',u.full_name,'at',v.created_at,'before',v.before_values,'after',jsonb_build_object('purchase_cost',v.purchase_cost::text,'acquired_on',v.acquired_on,'life_months',v.life_months,'residual',v.residual::text)) ORDER BY v.revision DESC) FROM (SELECT * FROM asset_financial_corrections WHERE asset_id=$1 ORDER BY revision DESC LIMIT 25 OFFSET $3) v JOIN users u ON u.id=v.actor_id WHERE v.asset_id=a.id),'[]')) FROM assets a WHERE a.id=$1 AND a.archived_at IS NULL`, id, financialCorrectionsEnabled(), (page-1)*25).Scan(&data)
		if err != nil {
			fail(w, 404, "Profil aset tidak ditemukan")
			return
		}
		respond(w, 200, data)
		return
	}
	if !financialCorrectionsEnabled() {
		fail(w, 409, "Koreksi simulasi belum diaktifkan pada lingkungan ini. Posting perusahaan memerlukan kebijakan yang disetujui")
		return
	}
	var input struct {
		Revision int    `json:"expected_revision"`
		Cost     string `json:"purchase_cost"`
		Acquired string `json:"acquired_on"`
		Life     int    `json:"life_months"`
		Residual string `json:"residual"`
		Period   string `json:"effective_period"`
		Reason   string `json:"reason"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || !vehicleMoney.MatchString(input.Cost) || !vehicleMoney.MatchString(input.Residual) || input.Life < 0 || input.Life > 1200 || len([]rune(strings.TrimSpace(input.Reason))) < 12 || len(input.Reason) > 2000 {
		fail(w, 422, "Lengkapi nilai, masa manfaat dan alasan koreksi minimal 12 karakter")
		return
	}
	period, err := time.Parse("2006-01", input.Period)
	acquired, dateErr := time.Parse(time.DateOnly, input.Acquired)
	today := time.Now().In(time.FixedZone("Asia/Makassar", 8*3600))
	current := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	if err != nil || dateErr != nil || period.Year() < 1900 || period.After(current) || acquired.Year() < 1900 || acquired.After(today) {
		fail(w, 422, "Periode efektif dan tanggal perolehan harus valid dan tidak di masa mendatang")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(739241,32)`); err != nil {
		fail(w, 503, "Perhitungan sedang diproses")
		return
	}
	var revision int
	var before []byte
	if tx.QueryRow(r.Context(), `SELECT financial_revision,jsonb_build_object('purchase_cost',purchase_cost::text,'acquired_on',acquired_on,'life_months',wbl_life_months,'residual',wbl_residual::text) FROM assets WHERE id=$1 AND archived_at IS NULL FOR UPDATE`, id).Scan(&revision, &before) != nil {
		fail(w, 404, "Aset aktif tidak ditemukan")
		return
	}
	if revision != input.Revision {
		fail(w, 409, "Profil telah diubah pengguna lain. Muat ulang sebelum koreksi")
		return
	}
	var blocked, valid bool
	if tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM depreciation_periods WHERE locked_at IS NOT NULL AND period_start>=$2::date) OR EXISTS(SELECT 1 FROM wbl_calculation_periods WHERE period_start>=$2::date) OR EXISTS(SELECT 1 FROM asset_financial_corrections WHERE asset_id=$1 AND effective_period>$2::date) OR EXISTS(SELECT 1 FROM asset_revaluations WHERE asset_id=$1 AND approved_at IS NOT NULL) OR EXISTS(SELECT 1 FROM disposal_requests WHERE asset_id=$1 AND status NOT IN ('draft','rejected','cancelled')), $3::numeric >= $4::numeric`, id, period, input.Cost, input.Residual).Scan(&blocked, &valid) != nil {
		fail(w, 503, "Perlindungan periode belum tersedia")
		return
	}
	if !valid {
		fail(w, 422, "Nilai residu tidak boleh melebihi harga perolehan")
		return
	}
	if blocked {
		fail(w, 409, "Koreksi menyentuh periode terkunci/diproses, revaluasi disetujui, atau transaksi disposal. Gunakan proses penyesuaian Accounting setelah kebijakan disetujui")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO asset_financial_baselines(asset_id,purchase_cost,acquired_on,life_months,residual) SELECT id,purchase_cost,acquired_on,wbl_life_months,wbl_residual FROM assets WHERE id=$1 ON CONFLICT DO NOTHING`, id); err != nil {
		fail(w, 503, "Saldo awal koreksi belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO asset_financial_corrections(asset_id,revision,effective_period,reason,purchase_cost,acquired_on,life_months,residual,before_values,actor_id) VALUES($1,$2,$3,$4,$5::numeric,$6,$7,$8::numeric,$9::jsonb,$10)`, id, revision+1, period, strings.TrimSpace(input.Reason), input.Cost, acquired, input.Life, input.Residual, string(before), who(r).ID); err != nil {
		fail(w, 503, "Versi koreksi belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `UPDATE assets SET purchase_cost=$2::numeric,acquired_on=$3,wbl_life_months=$4,wbl_residual=$5::numeric,financial_revision=financial_revision+1,updated_at=now() WHERE id=$1`, id, input.Cost, acquired, input.Life, input.Residual); err != nil {
		fail(w, 503, "Profil koreksi belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) SELECT $1,'financial_correction','asset',id,jsonb_build_object('reason',$3::text,'effective_period',$4::text,'simulation',true,'before',$5::jsonb,'after',jsonb_build_object('purchase_cost',purchase_cost::text,'acquired_on',acquired_on,'life_months',wbl_life_months,'residual',wbl_residual::text)) FROM assets WHERE id=$2`, who(r).ID, id, input.Reason, input.Period, string(before)); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit koreksi belum tersimpan")
		return
	}
	respond(w, 200, map[string]any{"revision": revision + 1, "simulation": true})
}
