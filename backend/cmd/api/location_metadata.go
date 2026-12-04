package apiapp

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Register inside the existing authenticated router, alongside registerOperations.
func registerLocationMetadata(r chi.Router, a app) {
	r.Get("/api/v1/locations/metadata/options", a.locationMetadataOptions)
	r.Post("/api/v1/locations/metadata", a.saveLocationMetadata)
	r.Get("/api/v1/locations/{id}/metadata", a.getLocationMetadata)
	r.Put("/api/v1/locations/{id}/metadata", a.saveLocationMetadata)
	r.Get("/api/v1/locations/{id}/metadata/history", a.locationMetadataHistory)
}

type locationMetadataInput struct {
	Code            string     `json:"code"`
	Name            string     `json:"name"`
	Type            string     `json:"location_type"`
	Parent          string     `json:"parent_id"`
	Unit            string     `json:"unit_id"`
	Department      string     `json:"department_id"`
	Address         string     `json:"address"`
	Notes           string     `json:"notes"`
	ObservedAt      *time.Time `json:"coordinate_observed_at"`
	ExpectedVersion int64      `json:"expected_version"`
	Reason          string     `json:"reason"`
}

func (v *locationMetadataInput) validate(edit bool) bool {
	v.Name = strings.Join(strings.Fields(v.Name), " ")
	v.Code = strings.TrimSpace(v.Code)
	v.Type = strings.TrimSpace(v.Type)
	v.Address = strings.TrimSpace(v.Address)
	v.Notes = strings.TrimSpace(v.Notes)
	v.Reason = strings.TrimSpace(v.Reason)
	if v.Name == "" || utf8.RuneCountInString(v.Name) > 160 || !disposalUUID.MatchString(v.Unit) {
		return false
	}
	for _, id := range []string{v.Parent, v.Department} {
		if id != "" && !disposalUUID.MatchString(id) {
			return false
		}
	}
	return utf8.RuneCountInString(v.Code) <= 80 && utf8.RuneCountInString(v.Type) <= 80 && utf8.RuneCountInString(v.Address) <= 2000 && utf8.RuneCountInString(v.Notes) <= 4000 && utf8.RuneCountInString(v.Reason) >= 8 && utf8.RuneCountInString(v.Reason) <= 2000 && (!edit || v.ExpectedVersion > 0)
}

const locationMetadataJSON = `jsonb_build_object('id',l.id,'code',l.code,'name',l.name,'location_type',l.location_type,'parent_id',l.parent_id,'unit_id',l.unit_id,'department_id',l.department_id,'address',l.address,'notes',l.notes,'metadata_version',l.metadata_version,'coordinate_observed_at',l.coordinate_observed_at,'latitude',l.latitude::text,'longitude',l.longitude::text,'coordinate_source',l.coordinate_source,'accuracy',l.coordinate_accuracy::text,'coordinate_recorded_at',l.coordinate_recorded_at)`

func (a app) getLocationMetadata(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Lokasi tidak ditemukan")
		return
	}
	var data json.RawMessage
	err := a.db.QueryRow(r.Context(), `SELECT `+locationMetadataJSON+` FROM locations l WHERE l.id=$1`, id).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Lokasi tidak ditemukan")
		return
	}
	if err != nil {
		fail(w, 503, "Metadata lokasi belum dapat dimuat")
		return
	}
	respond(w, 200, data)
}

func (a app) locationMetadataOptions(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var data json.RawMessage
	err := a.db.QueryRow(r.Context(), `SELECT COALESCE(jsonb_agg(jsonb_build_object('id',id,'name',name,'unit_id',unit_id) ORDER BY name,id),'[]'::jsonb) FROM departments`).Scan(&data)
	if err != nil {
		fail(w, 503, "Departemen belum dapat dimuat")
		return
	}
	respond(w, 200, map[string]any{"departments": data})
}

func (a app) saveLocationMetadata(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	edit := r.Method == http.MethodPut
	if edit && !disposalUUID.MatchString(id) {
		fail(w, 404, "Lokasi tidak ditemukan")
		return
	}
	var v locationMetadataInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&v) != nil || decoder.Decode(new(any)) != io.EOF || !v.validate(edit) {
		fail(w, 422, "Periksa metadata, unit, versi, dan alasan (minimal 8 karakter)")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		fail(w, 503, "Transaksi lokasi belum tersedia")
		return
	}
	defer tx.Rollback(ctx)
	// Legacy creation locks its unit first. Use the same ordering, locking both
	// units for a move, so topology changes cannot race or invert those locks.
	unitRows, err := tx.Query(ctx, `SELECT id::text FROM business_units WHERE id::text=$1 OR id=(SELECT unit_id FROM locations WHERE id::text=$2) ORDER BY id FOR UPDATE`, v.Unit, id)
	if err != nil {
		fail(w, 503, "Unit lokasi belum dapat dikunci")
		return
	}
	lockedUnits := map[string]bool{}
	for unitRows.Next() {
		var locked string
		if err = unitRows.Scan(&locked); err != nil {
			break
		}
		lockedUnits[locked] = true
	}
	if err == nil {
		err = unitRows.Err()
	}
	unitRows.Close()
	if err != nil {
		fail(w, 503, "Unit lokasi belum dapat dibaca")
		return
	}
	unit := v.Unit
	if !lockedUnits[unit] {
		fail(w, 422, "Unit bisnis tidak ditemukan")
		return
	}
	if edit {
		var version int64
		var oldUnit string
		err = tx.QueryRow(ctx, `SELECT metadata_version,unit_id::text FROM locations WHERE id=$1 FOR UPDATE`, id).Scan(&version, &oldUnit)
		if errors.Is(err, pgx.ErrNoRows) {
			fail(w, 404, "Lokasi tidak ditemukan")
			return
		}
		if err != nil {
			fail(w, 503, "Lokasi belum dapat dibaca")
			return
		}
		if version != v.ExpectedVersion {
			fail(w, 409, "Lokasi telah diubah. Muat ulang sebelum menyimpan")
			return
		}
		if !lockedUnits[oldUnit] {
			fail(w, 409, "Organisasi lokasi telah diubah. Muat ulang sebelum menyimpan")
			return
		}
		if oldUnit != unit {
			var bound bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM locations WHERE parent_id=$1) OR EXISTS(SELECT 1 FROM assets WHERE location_id=$1) OR EXISTS(SELECT 1 FROM transfers WHERE from_location_id=$1 OR to_location_id=$1)`, id).Scan(&bound)
			if err != nil {
				fail(w, 503, "Keterkaitan lokasi belum dapat diperiksa")
				return
			}
			if bound {
				fail(w, 409, "Unit lokasi dengan turunan, aset, atau riwayat mutasi tidak dapat diganti")
				return
			}
		}
	}
	if v.Parent != "" {
		var valid bool
		err = tx.QueryRow(ctx, `WITH RECURSIVE ancestors(id,parent_id,unit_id) AS (
   SELECT id,parent_id,unit_id FROM locations WHERE id::text=$1
   UNION SELECT l.id,l.parent_id,l.unit_id FROM locations l JOIN ancestors a ON l.id=a.parent_id)
   SELECT EXISTS(SELECT 1 FROM ancestors WHERE parent_id IS NULL) AND NOT EXISTS(SELECT 1 FROM ancestors WHERE id::text=$2 OR unit_id IS DISTINCT FROM $3::uuid)`, v.Parent, id, unit).Scan(&valid)
		if err != nil {
			fail(w, 503, "Hierarki lokasi belum dapat diperiksa")
			return
		}
		if !valid {
			fail(w, 422, "Induk harus berada di unit yang sama dan tidak membentuk siklus")
			return
		}
	}
	if v.Department != "" {
		var department string
		err = tx.QueryRow(ctx, `SELECT id FROM departments WHERE id::text=$1 AND (unit_id=$2 OR unit_id IS NULL) FOR SHARE`, v.Department, unit).Scan(&department)
		if err != nil {
			fail(w, 422, "Departemen harus berada di unit lokasi")
			return
		}
	}
	var duplicate bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM locations WHERE unit_id=$1 AND lower(name)=lower($2) AND parent_id IS NOT DISTINCT FROM NULLIF($3,'')::uuid AND id::text<>$4)`, unit, v.Name, v.Parent, id).Scan(&duplicate)
	if err != nil {
		fail(w, 503, "Nama lokasi belum dapat diperiksa")
		return
	}
	if duplicate {
		fail(w, 409, "Nama lokasi sudah digunakan pada induk ini")
		return
	}
	if _, err = tx.Exec(ctx, `SELECT set_config('wbl.location_actor',$1,true),set_config('wbl.location_reason',$2,true)`, who(r).ID, v.Reason); err != nil {
		fail(w, 503, "Audit lokasi belum tersedia")
		return
	}
	if edit {
		_, err = tx.Exec(ctx, `UPDATE locations SET code=$2,name=$3,location_type=$4,parent_id=NULLIF($5,'')::uuid,unit_id=$6,department_id=NULLIF($7,'')::uuid,address=$8,notes=$9,coordinate_observed_at=$10 WHERE id=$1 AND metadata_version=$11`, id, v.Code, v.Name, v.Type, v.Parent, unit, v.Department, v.Address, v.Notes, v.ObservedAt, v.ExpectedVersion)
	} else {
		err = tx.QueryRow(ctx, `INSERT INTO locations(code,name,location_type,parent_id,unit_id,department_id,address,notes,coordinate_observed_at) VALUES($1,$2,$3,NULLIF($4,'')::uuid,$5,NULLIF($6,'')::uuid,$7,$8,$9) RETURNING id`, v.Code, v.Name, v.Type, v.Parent, unit, v.Department, v.Address, v.Notes, v.ObservedAt).Scan(&id)
	}
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			fail(w, 409, "Kode lokasi sudah digunakan dalam unit ini")
			return
		}
		fail(w, 503, "Metadata lokasi belum tersimpan")
		return
	}
	var data json.RawMessage
	if err = tx.QueryRow(ctx, `SELECT `+locationMetadataJSON+` FROM locations l WHERE id=$1`, id).Scan(&data); err != nil {
		fail(w, 503, "Hasil penyimpanan belum dapat dibaca")
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,$2,'location',$3,jsonb_build_object('metadata',$4::jsonb,'reason',$5::text))`, who(r).ID, map[bool]string{true: "metadata_update", false: "create"}[edit], id, data, v.Reason); err != nil {
		fail(w, 503, "Audit lokasi belum tersimpan")
		return
	}
	if tx.Commit(ctx) != nil {
		fail(w, 503, "Transaksi lokasi belum tersimpan")
		return
	}
	status := 201
	if edit {
		status = 200
	}
	respond(w, status, data)
}

func (a app) locationMetadataHistory(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Lokasi tidak ditemukan")
		return
	}
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 1000000 {
			fail(w, 422, "Halaman riwayat tidak valid")
			return
		}
		offset = n
	}
	var data json.RawMessage
	err := a.db.QueryRow(r.Context(), `SELECT COALESCE(jsonb_agg(to_jsonb(h) ORDER BY version DESC),'[]'::jsonb) FROM (SELECT * FROM location_metadata_history WHERE location_id=$1 ORDER BY version DESC LIMIT 50 OFFSET $2) h`, id, offset).Scan(&data)
	if err != nil {
		fail(w, 503, "Riwayat metadata belum dapat dimuat")
		return
	}
	respond(w, 200, map[string]any{"items": data, "offset": offset, "limit": 50})
}
