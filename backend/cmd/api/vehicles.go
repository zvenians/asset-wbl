package apiapp

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

var vehicleMoney = regexp.MustCompile(`^(0|[1-9][0-9]{0,15})(\.[0-9]{1,2})?$`)

func (a app) registerVehicle(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	if !a.assetAllowed(w, r, chi.URLParam(r, "id"), "asset_write") {
		return
	}
	var input struct {
		Plate string `json:"plate_no"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&input) != nil {
		fail(w, 422, "Plat kendaraan wajib diisi")
		return
	}
	plate := strings.ToUpper(strings.Join(strings.Fields(input.Plate), " "))
	if plate == "" || len(plate) > 24 {
		fail(w, 422, "Plat kendaraan wajib diisi dan maksimal 24 karakter")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Transaksi gagal")
		return
	}
	defer tx.Rollback(r.Context())
	id := chi.URLParam(r, "id")
	var assetID string
	if err = tx.QueryRow(r.Context(), `SELECT a.id FROM assets a JOIN categories c ON c.id=a.category_id WHERE a.id=$1 AND a.archived_at IS NULL AND c.kind='vehicle' FOR UPDATE OF a`, id).Scan(&assetID); err != nil {
		fail(w, 404, "Aset kendaraan tidak ditemukan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO vehicles(asset_id,plate_no) VALUES($1,$2)`, assetID, plate); err != nil {
		fail(w, 409, "Plat sudah digunakan atau legalitas aset sudah terdaftar")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id) VALUES($1,'register','vehicle',$2)`, who(r).ID, assetID); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 500, "Gagal menyimpan kendaraan")
		return
	}
	respond(w, 201, map[string]string{"plate_no": plate})
}

func (a app) vehicleRenewals(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	if !a.assetAllowed(w, r, chi.URLParam(r, "id"), "asset_read") {
		return
	}
	id := chi.URLParam(r, "id")
	var plate *string
	var odometer *int64
	var annual, five *time.Time
	if a.db.QueryRow(r.Context(), `SELECT v.plate_no,v.odometer_km,v.annual_due,v.five_year_due FROM assets a JOIN categories c ON c.id=a.category_id LEFT JOIN vehicles v ON v.asset_id=a.id WHERE a.id=$1 AND a.archived_at IS NULL AND c.kind='vehicle'`, id).Scan(&plate, &odometer, &annual, &five) != nil {
		fail(w, 404, "Kendaraan tidak ditemukan")
		return
	}
	if plate == nil {
		respond(w, 200, map[string]bool{"registered": false})
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT kind,old_due,new_due,coalesce(cost::text,''),created_at FROM vehicle_renewals WHERE asset_id=$1 ORDER BY created_at DESC,id DESC`, id)
	if err != nil {
		fail(w, 500, "Gagal memuat riwayat perpanjangan")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var kind, cost string
		var old *time.Time
		var due, created time.Time
		if rows.Scan(&kind, &old, &due, &cost, &created) == nil {
			items = append(items, map[string]any{"kind": kind, "old_due": vehicleDate(old), "new_due": due.Format("2006-01-02"), "cost": cost, "created_at": created})
		}
	}
	if rows.Err() != nil {
		fail(w, 500, "Gagal memuat riwayat perpanjangan")
		return
	}
	respond(w, 200, map[string]any{"registered": true, "plate_no": plate, "odometer_km": odometer, "annual_due": vehicleDate(annual), "five_year_due": vehicleDate(five), "renewals": items})
}

func vehicleDate(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}

func (a app) createVehicleRenewal(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	if !a.assetAllowed(w, r, chi.URLParam(r, "id"), "asset_write") {
		return
	}
	id := chi.URLParam(r, "id")
	var q struct {
		Kind   string `json:"kind"`
		NewDue string `json:"new_due"`
		Cost   string `json:"cost"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&q) != nil {
		fail(w, 400, "Input tidak valid")
		return
	}
	if q.Kind != "annual" && q.Kind != "five_year" {
		fail(w, 422, "Jenis perpanjangan tidak valid")
		return
	}
	due, err := time.Parse("2006-01-02", q.NewDue)
	if err != nil || due.Format("2006-01-02") != q.NewDue {
		fail(w, 422, "Tanggal jatuh tempo tidak valid")
		return
	}
	if q.Cost != "" && !vehicleMoney.MatchString(q.Cost) {
		fail(w, 422, "Biaya tidak valid")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Gagal menyimpan perpanjangan")
		return
	}
	defer tx.Rollback(r.Context())
	var old *time.Time
	var column string
	if q.Kind == "annual" {
		column = "annual_due"
	} else {
		column = "five_year_due"
	}
	if err = tx.QueryRow(r.Context(), `SELECT `+column+` FROM vehicles v JOIN assets a ON a.id=v.asset_id WHERE v.asset_id=$1 AND a.archived_at IS NULL FOR UPDATE OF a,v`, id).Scan(&old); err != nil {
		fail(w, 404, "Kendaraan tidak ditemukan")
		return
	}
	if old != nil && !due.After(*old) {
		fail(w, 422, "Jatuh tempo baru harus setelah tanggal sebelumnya")
		return
	}
	var renewalID string
	if err = tx.QueryRow(r.Context(), `INSERT INTO vehicle_renewals(asset_id,kind,old_due,new_due,cost) VALUES($1,$2,$3,$4,NULLIF($5,'')::numeric) RETURNING id`, id, q.Kind, old, due, q.Cost).Scan(&renewalID); err != nil {
		fail(w, 500, "Gagal mencatat perpanjangan")
		return
	}
	if _, err = tx.Exec(r.Context(), `UPDATE vehicles SET `+column+`=$2 WHERE asset_id=$1`, id, due); err != nil {
		fail(w, 500, "Gagal memperbarui kendaraan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'renewal','vehicle',$2,jsonb_build_object('kind',$3::text,'new_due',$4::date))`, who(r).ID, id, q.Kind, due); err != nil {
		fail(w, 500, "Gagal mencatat audit")
		return
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Gagal menyimpan perpanjangan")
		return
	}
	respond(w, 201, map[string]string{"id": renewalID})
}

func (a app) recordOdometer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !staff(w, r) || !a.assetAllowed(w, r, id, "asset_write") {
		return
	}
	var input struct {
		Previous *int64 `json:"previous_km"`
		Reading  *int64 `json:"reading_km"`
		Reason   string `json:"reason"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil || input.Previous == nil || input.Reading == nil || *input.Reading < 0 || *input.Reading > 999999999 || len(input.Reason) > 1000 {
		fail(w, 422, "Periksa angka odometer dan catatan")
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if *input.Reading < *input.Previous && (who(r).Role != "admin" || len([]rune(input.Reason)) < 8) {
		fail(w, 422, "Koreksi turun memerlukan administrator dan alasan minimal 8 karakter")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE vehicles v SET odometer_km=$2 FROM assets a WHERE v.asset_id=$1 AND a.id=v.asset_id AND a.archived_at IS NULL AND v.odometer_km=$3 AND v.odometer_km<>$2`, id, *input.Reading, *input.Previous)
	if err != nil {
		fail(w, 503, "Pembacaan belum tersimpan")
		return
	}
	if tag.RowsAffected() != 1 {
		fail(w, 409, "Periksa kembali pembacaan terakhir kendaraan")
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'odometer','vehicle',$2,jsonb_build_object('before',jsonb_build_object('odometer_km',$3::bigint),'after',jsonb_build_object('odometer_km',$4::bigint),'reason',$5::text))`, who(r).ID, id, *input.Previous, *input.Reading, input.Reason)
	if err != nil || tx.Commit(ctx) != nil {
		fail(w, 503, "Riwayat odometer belum tersimpan")
		return
	}
	respond(w, 200, map[string]int64{"odometer_km": *input.Reading})
}
