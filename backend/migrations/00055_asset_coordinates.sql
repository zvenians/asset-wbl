-- +goose Up
CREATE TABLE asset_coordinate_history (
 asset_id uuid NOT NULL REFERENCES assets(id),
 revision integer NOT NULL CHECK (revision > 0),
 actor_id uuid NOT NULL REFERENCES users(id),
 latitude numeric(10,7),
 longitude numeric(10,7),
 source text,
 accuracy numeric(12,2),
 observed_at timestamptz,
 reason text NOT NULL CHECK (length(trim(reason)) BETWEEN 8 AND 2000),
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (asset_id, revision),
 CHECK ((latitude IS NULL) = (longitude IS NULL)),
 CHECK (latitude BETWEEN -90 AND 90 AND longitude BETWEEN -180 AND 180),
 CHECK (accuracy >= 0),
 CHECK ((latitude IS NULL AND source IS NULL AND accuracy IS NULL AND observed_at IS NULL)
     OR (latitude IS NOT NULL AND source IS NOT NULL AND source IN ('manual','device','map_picker') AND observed_at IS NOT NULL))
);
CREATE TRIGGER preserve_asset_coordinate_history BEFORE UPDATE OR DELETE ON asset_coordinate_history
 FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();
CREATE TRIGGER preserve_asset_coordinate_truncate BEFORE TRUNCATE ON asset_coordinate_history
 FOR EACH STATEMENT EXECUTE FUNCTION wbl_preserve_evidence_history();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM asset_coordinate_history) THEN
  RAISE EXCEPTION 'Asset coordinate history must be preserved';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE asset_coordinate_history;
