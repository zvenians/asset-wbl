package apiapp

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

func defaultWBLLife(kind string) int {
	switch kind {
	case "land":
		return 0
	case "building":
		return 240
	case "equipment":
		return 48
	case "machine", "vehicle":
		return 96
	}
	return -1
}

func (a app) accountingCategories(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id,name,kind FROM categories ORDER BY name`)
	if err != nil {
		fail(w, 500, "Kategori gagal dimuat")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name, kind string
		if err = rows.Scan(&id, &name, &kind); err != nil {
			fail(w, 500, "Kategori gagal dibaca")
			return
		}
		items = append(items, map[string]any{"id": id, "name": name, "kind": kind, "life_months": defaultWBLLife(kind)})
	}
	if rows.Err() != nil {
		fail(w, 500, "Kategori gagal dimuat")
		return
	}
	respond(w, 200, items)
}

func (a app) assetMovement(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	query := r.URL.Query()
	month, err := time.Parse("2006-01", query.Get("period"))
	if err != nil || month.Year() < 1900 {
		fail(w, 422, "Pilih bulan dan tahun")
		return
	}
	var limit *int
	offset := 0
	if rawPage := query.Get("page"); rawPage != "" {
		page, invalid := strconv.Atoi(rawPage)
		if invalid != nil || page < 1 || page > 100000 {
			fail(w, 422, "Halaman penyusutan tidak valid")
			return
		}
		size := 30
		limit = &size
		offset = (page - 1) * size
	}
	var data []byte
	err = a.db.QueryRow(r.Context(), `
	WITH detail AS (
	  SELECT a.id,a.inventory_no,a.name,c.name AS category,u.name AS unit,
	    f.acquired_on,f.purchase_cost,m.begins_on,m.months,m.basis,m.expense,
	    m.accumulated,m.closing_value,m.revaluation_delta
	  FROM assets a JOIN categories c ON c.id=a.category_id JOIN business_units u ON u.id=a.unit_id
	  CROSS JOIN LATERAL wbl_financial_profile(a.id,$1) f
	  LEFT JOIN wbl_asset_movement($1) m ON m.asset_id=a.id
	  WHERE (f.acquired_on < $1::date + interval '1 month' OR f.acquired_on IS NULL)
	    AND (a.archived_at IS NULL OR coalesce((SELECT d.effective_on FROM disposal_requests d WHERE d.asset_id=a.id AND d.status='completed' ORDER BY d.realized_on DESC LIMIT 1),(a.archived_at AT TIME ZONE 'Asia/Makassar')::date) >= $1::date + interval '1 month')
	    AND ($2='' OR u.id::text=$2) AND ($3='' OR c.id::text=$3)
	)
	SELECT json_build_object('total',count(*),'incomplete',count(*) FILTER(WHERE basis IS NULL),
	  'expense',coalesce(sum(expense),0)::text,'accumulated',coalesce(sum(accumulated),0)::text,
	  'closing_value',coalesce(sum(closing_value),0)::text,'revaluation_delta',coalesce(sum(revaluation_delta),0)::text,
	  'rows',coalesce((SELECT json_agg(json_build_object('id',id,'inventory_no',inventory_no,'name',name,
	    'category',category,'unit',unit,'acquired_on',acquired_on,'cost',purchase_cost::text,
	    'begins_on',begins_on,'months',months,'basis',basis::text,'expense',expense::text,
	    'accumulated',accumulated::text,'closing_value',closing_value::text,'revaluation_delta',revaluation_delta::text)
	    ORDER BY category,unit,inventory_no,id) FROM (
	      SELECT * FROM detail ORDER BY category,unit,inventory_no,id LIMIT $4 OFFSET $5
	    ) page_rows),'[]'::json))
	FROM detail`, month, query.Get("unit"), query.Get("category"), limit, offset).Scan(&data)
	if err != nil {
		fail(w, 500, "Pergerakan penyusutan gagal dimuat")
		return
	}
	respond(w, 200, json.RawMessage(data))
}

func (a app) listRevaluations(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var data []byte
	err := a.db.QueryRow(r.Context(), `
	WITH draft_months AS (
	 SELECT DISTINCT (applies_from-interval '1 month')::date AS report_month FROM asset_revaluations WHERE approved_at IS NULL
	), previews AS (
	 SELECT m.report_month,p.asset_id,p.closing_value FROM draft_months m CROSS JOIN LATERAL wbl_asset_movement(m.report_month) p
	)
	SELECT coalesce(json_agg(json_build_object('id',v.id,'asset_id',v.asset_id,'asset',a.name,'inventory_no',a.inventory_no,
	 'reference_no',v.reference_no,'appraisal_on',v.appraisal_on,'applies_from',v.applies_from,'proposed_value',v.proposed_value::text,
	 'remaining_months',v.remaining_months,'residual',v.residual::text,'previous_value',coalesce(v.previous_value,p.closing_value)::text,
	 'adjustment',(v.proposed_value-coalesce(v.previous_value,p.closing_value))::text,'approved_at',v.approved_at) ORDER BY v.created_at DESC),'[]'::json)
	FROM asset_revaluations v JOIN assets a ON a.id=v.asset_id
	LEFT JOIN previews p ON v.approved_at IS NULL AND p.asset_id=v.asset_id AND p.report_month=(v.applies_from-interval '1 month')::date`).Scan(&data)
	if err != nil {
		fail(w, 500, "Riwayat revaluasi gagal dimuat")
		return
	}
	respond(w, 200, json.RawMessage(data))
}

func (a app) draftRevaluation(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var v struct {
		Asset     string `json:"asset_id"`
		Reference string `json:"reference_no"`
		Appraisal string `json:"appraisal_on"`
		Value     string `json:"proposed_value"`
		Residual  string `json:"residual"`
		Months    int    `json:"remaining_months"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&v) != nil {
		fail(w, 422, "Input revaluasi tidak valid")
		return
	}
	v.Reference = strings.TrimSpace(v.Reference)
	appraisal, err := time.Parse("2006-01-02", v.Appraisal)
	if err != nil || appraisal.Year() < 1900 || v.Reference == "" || len(v.Reference) > 200 || !vehicleMoney.MatchString(v.Value) || !vehicleMoney.MatchString(v.Residual) || v.Months < 0 || v.Months > 1200 {
		fail(w, 422, "Lengkapi tanggal, referensi KJPP, nilai wajar, residu, dan sisa umur manfaat")
		return
	}
	value, _ := cents(v.Value)
	residual, _ := cents(v.Residual)
	if residual > value {
		fail(w, 422, "Residu tidak boleh melebihi nilai wajar")
		return
	}
	month := time.Date(appraisal.Year(), appraisal.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	var id string
	err = a.db.QueryRow(r.Context(), `INSERT INTO asset_revaluations(asset_id,appraisal_on,applies_from,reference_no,proposed_value,residual,remaining_months,created_by)
	 SELECT a.id,$2,$3,$4,$5,$6,$7,$8 FROM assets a JOIN categories c ON c.id=a.category_id
	 WHERE a.id::text=$1 AND a.archived_at IS NULL AND a.wbl_life_months IS NOT NULL AND a.acquired_on<=$2::date
	  AND ((c.kind='land' AND $7=0 AND $6::numeric=0) OR (c.kind<>'land' AND $7>0))
	 RETURNING id`, v.Asset, appraisal, month, v.Reference, v.Value, v.Residual, v.Months, who(r).ID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 422, "Profil penyusutan, tanggal penilaian, atau sisa umur manfaat aset belum sesuai")
		return
	}
	if err != nil {
		fail(w, 500, "Usulan revaluasi gagal disimpan")
		return
	}
	respond(w, 201, map[string]string{"id": id})
}

func (a app) approveRevaluation(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}

	var input struct {
		Previous string `json:"expected_previous_value"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&input) != nil || !vehicleMoney.MatchString(input.Previous) {
		fail(w, 422, "Tinjau nilai buku sebelum menerapkan usulan")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('wbl-depreciation-commercial'))`); err != nil {
		fail(w, 500, "Kunci transaksi gagal")
		return
	}
	id := chi.URLParam(r, "id")
	var asset, newValue string
	var applies time.Time
	err = tx.QueryRow(ctx, `SELECT v.asset_id,v.applies_from,v.proposed_value::text FROM asset_revaluations v
	  JOIN assets a ON a.id=v.asset_id WHERE v.id::text=$1 AND v.approved_at IS NULL AND a.archived_at IS NULL FOR UPDATE OF v,a`, id).Scan(&asset, &applies, &newValue)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 409, "Usulan sudah diterapkan atau aset tidak aktif")
		return
	}
	if err != nil {
		fail(w, 500, "Usulan gagal dibaca")
		return
	}
	var blocked bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM asset_revaluations WHERE asset_id=$1 AND approved_at IS NOT NULL AND applies_from >= $2)
	 OR EXISTS(SELECT 1 FROM depreciation_periods WHERE book='commercial' AND locked_at IS NOT NULL AND period_start >= $2)`, asset, applies).Scan(&blocked)
	if err != nil {
		fail(w, 500, "Validasi periode gagal")
		return
	}
	if blocked {
		fail(w, 409, "Periode sudah dikunci atau terdapat revaluasi aktif dengan tanggal sama atau lebih baru")
		return
	}
	var previous string
	err = tx.QueryRow(ctx, `SELECT closing_value::text FROM wbl_asset_movement($1) WHERE asset_id=$2`, applies.AddDate(0, -1, 0), asset).Scan(&previous)
	if err != nil {
		fail(w, 422, "Nilai buku sebelum revaluasi belum tersedia")
		return
	}
	expected, _ := cents(input.Previous)
	current, err := cents(previous)
	if err != nil || current != expected {
		fail(w, 409, "Nilai buku telah berubah. Muat ulang usulan dan tinjau kembali")
		return
	}

	_, err = tx.Exec(ctx, `UPDATE asset_revaluations SET approved_at=now(),approved_by=$2,previous_value=$3 WHERE id=$1`, id, who(r).ID, previous)
	if err != nil {
		fail(w, 500, "Revaluasi gagal diterapkan")
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'approve','asset_revaluation',$2,
	  jsonb_build_object('asset_id',$3::uuid,'previous_value',$4::numeric,'new_value',$5::numeric,'applies_from',$6::date))`, who(r).ID, id, asset, previous, newValue, applies)
	if err != nil || tx.Commit(ctx) != nil {
		fail(w, 500, "Revaluasi gagal diterapkan")
		return
	}
	respond(w, 200, map[string]string{"id": id})
}
