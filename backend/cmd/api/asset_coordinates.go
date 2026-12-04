package apiapp

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

func (a app) assetCoordinates(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	var result json.RawMessage
	err := a.db.QueryRow(r.Context(), `
WITH RECURSIVE selected AS (
 SELECT id,location_id FROM assets WHERE id=$1 AND wbl_asset_allowed($2,id,'asset_read')
), ancestors AS (
 SELECT l.*,0 AS depth,ARRAY[l.id] AS visited FROM locations l JOIN selected s ON l.id=s.location_id
 UNION ALL
 SELECT l.*,t.depth+1,t.visited||l.id FROM ancestors t JOIN locations l ON l.id=t.parent_id
 WHERE NOT l.id=ANY(t.visited)
)
SELECT jsonb_build_object(
 'revision',coalesce(c.revision,0),
 'location_path',coalesce((SELECT jsonb_agg(name ORDER BY depth DESC) FROM ancestors),'[]'::jsonb),
 'actual',CASE WHEN c.latitude IS NOT NULL THEN jsonb_build_object(
  'latitude',c.latitude,'longitude',c.longitude,'source',c.source,'accuracy',c.accuracy,'observed_at',c.observed_at) END,
 'inherited',(SELECT jsonb_build_object(
  'latitude',latitude,'longitude',longitude,'source',coordinate_source,'accuracy',coordinate_accuracy,
  'observed_at',coalesce(coordinate_observed_at,coordinate_recorded_at),'location',name)
  FROM ancestors WHERE latitude IS NOT NULL AND longitude IS NOT NULL ORDER BY depth LIMIT 1))
FROM selected s LEFT JOIN LATERAL (
 SELECT * FROM asset_coordinate_history WHERE asset_id=s.id ORDER BY revision DESC LIMIT 1
) c ON true`, id, who(r).ID).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	if err != nil {
		fail(w, 503, "Koordinat aset belum dapat dimuat")
		return
	}
	respond(w, 200, result)
}

type assetCoordinateUpdate struct {
	ExpectedRevision *int       `json:"expected_revision"`
	Latitude         *float64   `json:"latitude"`
	Longitude        *float64   `json:"longitude"`
	Source           *string    `json:"source"`
	Accuracy         *float64   `json:"accuracy"`
	ObservedAt       *time.Time `json:"observed_at"`
	Reason           string     `json:"reason"`
}

func (c assetCoordinateUpdate) valid(now time.Time) bool {
	if c.ExpectedRevision == nil || *c.ExpectedRevision < 0 ||
		utf8.RuneCountInString(c.Reason) < 8 || utf8.RuneCountInString(c.Reason) > 2000 ||
		(c.Latitude == nil) != (c.Longitude == nil) {
		return false
	}
	if c.Latitude == nil {
		return c.Source == nil && c.Accuracy == nil && c.ObservedAt == nil
	}
	return *c.Latitude >= -90 && *c.Latitude <= 90 && *c.Longitude >= -180 && *c.Longitude <= 180 &&
		c.Source != nil && (*c.Source == "manual" || *c.Source == "device" || *c.Source == "map_picker") &&
		(c.Accuracy == nil || (*c.Accuracy >= 0 && *c.Accuracy <= 9999999999)) &&
		c.ObservedAt != nil && c.ObservedAt.Year() >= 1900 && !c.ObservedAt.After(now.Add(time.Minute))
}

func (a app) updateAssetCoordinates(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var input assetCoordinateUpdate
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		fail(w, 422, "Data koordinat tidak valid")
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if !input.valid(time.Now()) {
		fail(w, 422, "Periksa koordinat, sumber, tanggal, dan alasan perubahan")
		return
	}
	ctx, id := r.Context(), chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	tx, err := a.db.Begin(ctx)
	if err != nil {
		fail(w, 503, "Koordinat aset belum dapat disimpan")
		return
	}
	defer tx.Rollback(ctx)
	var lockedID string
	err = tx.QueryRow(ctx, `SELECT id FROM assets WHERE id=$1 AND archived_at IS NULL FOR UPDATE`, id).Scan(&lockedID)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	if err != nil {
		fail(w, 503, "Koordinat aset belum dapat disimpan")
		return
	}
	var revision int
	if err := tx.QueryRow(ctx, `SELECT coalesce(max(revision),0) FROM asset_coordinate_history WHERE asset_id=$1`, id).Scan(&revision); err != nil {
		fail(w, 503, "Versi koordinat belum dapat dimuat")
		return
	}
	if revision != *input.ExpectedRevision {
		fail(w, 409, "Koordinat telah berubah. Muat ulang sebelum menyimpan")
		return
	}
	_, err = tx.Exec(ctx, `WITH saved AS (
 INSERT INTO asset_coordinate_history(asset_id,revision,actor_id,latitude,longitude,source,accuracy,observed_at,reason)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING *
) INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes)
SELECT s.actor_id,'coordinate_update','asset',s.asset_id,jsonb_build_object('reason',s.reason,'before',
 (SELECT to_jsonb(p)-ARRAY['actor_id','asset_id','created_at','reason'] FROM asset_coordinate_history p
 WHERE p.asset_id=s.asset_id AND p.revision=s.revision-1),'after',to_jsonb(s)-ARRAY['actor_id','asset_id','created_at','reason'])
FROM saved s`, id, revision+1, who(r).ID, input.Latitude, input.Longitude, input.Source, input.Accuracy, input.ObservedAt, input.Reason)
	if err != nil || tx.Commit(ctx) != nil {
		fail(w, 503, "Koordinat dan riwayatnya belum dapat disimpan")
		return
	}
	respond(w, 200, map[string]int{"revision": revision + 1})
}
