package apiapp

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

func (a app) createMaintenanceRequest(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var input struct {
		Kind        string           `json:"kind"`
		Asset       string           `json:"asset_id"`
		Report      string           `json:"report_id"`
		Title       string           `json:"title"`
		Description string           `json:"description"`
		Priority    string           `json:"priority"`
		Vendor      string           `json:"vendor"`
		Starts      string           `json:"starts_on"`
		Due         string           `json:"due_on"`
		Interval    int              `json:"interval_days"`
		Distance    int              `json:"interval_km"`
		Checklist   []string         `json:"checklist"`
		Scope       maintenanceScope `json:"scope"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || !input.Scope.valid() || !disposalUUID.MatchString(input.Asset) || len([]rune(strings.TrimSpace(input.Title))) < 4 || len(input.Title) > 240 || len(input.Description) > 4000 || len(input.Vendor) > 240 || len(input.Checklist) > 100 {
		fail(w, 422, "Lengkapi aset, judul dan rincian pekerjaan")
		return
	}
	if input.Kind != "preventive" && input.Kind != "corrective" {
		fail(w, 422, "Pilih preventive atau corrective")
		return
	}
	if input.Priority == "" {
		input.Priority = "normal"
	}
	if !strings.Contains("|low|normal|high|urgent|", "|"+input.Priority+"|") {
		fail(w, 422, "Prioritas tidak valid")
		return
	}
	start, err := time.Parse("2006-01-02", input.Starts)
	due, dueErr := time.Parse("2006-01-02", input.Due)
	if err != nil || dueErr != nil || due.Before(start) || input.Interval < 0 || input.Interval > 3660 || input.Distance < 0 || input.Distance > 1000000 || (input.Distance > 0 && (input.Interval != 0 || input.Kind != "preventive")) {
		fail(w, 422, "Periksa tanggal mulai, target dan interval")
		return
	}
	checklist := []map[string]any{}
	for _, item := range input.Checklist {
		item = strings.TrimSpace(item)
		if item == "" || len(item) > 240 {
			fail(w, 422, "Checklist tidak valid")
			return
		}
		checklist = append(checklist, map[string]any{"label": item, "checked": false})
	}
	if !a.assetAllowed(w, r, input.Asset, "asset_read") {
		return
	}
	encoded, _ := json.Marshal(checklist)
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var active bool
	if tx.QueryRow(r.Context(), `SELECT archived_at IS NULL FROM assets WHERE id=$1 FOR NO KEY UPDATE`, input.Asset).Scan(&active) != nil || !active {
		fail(w, 404, "Aset aktif tidak ditemukan")
		return
	}
	var planID, reportID any
	occurrence := ""
	if input.Kind == "preventive" {
		var plan string
		err = tx.QueryRow(r.Context(), `INSERT INTO maintenance_plans(asset_id,title,interval_days,next_due,checklist,active,requested_by) VALUES($1,$2,nullif($3,0),$4::date+greatest($3,0),$5,false,$6) RETURNING id`, input.Asset, input.Title, input.Interval, due, encoded, who(r).ID).Scan(&plan)
		if err != nil {
			fail(w, 422, "Rencana belum tersimpan")
			return
		}
		if input.Distance > 0 {
			tag, err := tx.Exec(r.Context(), `UPDATE maintenance_plans p SET interval_km=$2::integer,next_due_km=v.odometer_km+$2 FROM vehicles v WHERE p.id=$1 AND v.asset_id=p.asset_id`, plan, input.Distance)
			if err != nil || tag.RowsAffected() != 1 {
				fail(w, 422, "Jadwal kilometer memerlukan aset kendaraan dengan odometer")
				return
			}
		}
		planID = plan
		occurrence = plan + ":" + input.Due
	} else {
		if !disposalUUID.MatchString(input.Report) {
			fail(w, 422, "Pilih laporan kerusakan terkait")
			return
		}
		var reportStatus string
		if tx.QueryRow(r.Context(), `SELECT status FROM damage_reports WHERE id=$1 AND asset_id=$2 AND incident_type='damage' FOR UPDATE`, input.Report, input.Asset).Scan(&reportStatus) != nil {
			fail(w, 422, "Laporan kerusakan tidak sesuai aset")
			return
		}
		if reportStatus != "baru" && reportStatus != "diterima" {
			fail(w, 409, "Laporan tidak berada pada tahap review atau telah ditutup")
			return
		}
		if reportStatus == "baru" {
			if _, err = tx.Exec(r.Context(), `UPDATE damage_reports SET status='diterima' WHERE id=$1`, input.Report); err != nil {
				fail(w, 503, "Hasil review laporan belum tersimpan")
				return
			}
			if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'maintenance_review','report',$2,jsonb_build_object('from','baru','to','diterima','asset_id',$3::text,'reason',$4::text))`, who(r).ID, input.Report, input.Asset, input.Title); err != nil {
				fail(w, 503, "Audit review laporan belum tersimpan")
				return
			}
		}
		reportID = input.Report
	}
	var id string
	err = tx.QueryRow(r.Context(), `INSERT INTO work_orders(asset_id,plan_id,report_id,occurrence_key,status,requested_by,title,description,priority,vendor,starts_on,due_on,checklist,initial_plan_request) VALUES($1,$2,$3,nullif($4,''),'menunggu_persetujuan',$5,$6,$7,$8,$9,$10,$11,$12,$2::uuid IS NOT NULL) RETURNING id`, input.Asset, planID, reportID, occurrence, who(r).ID, input.Title, input.Description, input.Priority, input.Vendor, start, due, encoded).Scan(&id)
	if err != nil {
		fail(w, 409, "Pekerjaan sudah ada untuk laporan atau jadwal ini")
		return
	}
	scope, _ := json.Marshal(input.Scope)
	if _, err = tx.Exec(r.Context(), `UPDATE work_orders SET scope=$2 WHERE id=$1`, id, scope); err != nil {
		fail(w, 503, "Rincian pekerjaan belum tersimpan")
		return
	}
	if input.Kind == "preventive" {
		template, _ := json.Marshal(map[string]any{"scope": input.Scope, "description": input.Description, "priority": input.Priority, "vendor": input.Vendor})
		if _, err = tx.Exec(r.Context(), `UPDATE maintenance_plans SET request_template=$2 WHERE id=$1`, planID, template); err != nil {
			fail(w, 503, "Template rencana belum tersimpan")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO maintenance_events(work_order_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,'submit','draft','menunggu_persetujuan',$3)`, id, who(r).ID, input.Description); err != nil {
		fail(w, 503, "Riwayat pengajuan belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'submit','work_order',$2,jsonb_build_object('kind',$3::text,'title',$4::text,'asset_id',$5::text))`, who(r).ID, id, input.Kind, input.Title, input.Asset); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Pengajuan belum tersimpan")
		return
	}
	respond(w, 201, map[string]string{"id": id, "status": "menunggu_persetujuan"})
}
