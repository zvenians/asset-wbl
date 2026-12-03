-- +goose Up
ALTER TABLE locations
 ADD COLUMN code text NOT NULL DEFAULT '',
 ADD COLUMN location_type text NOT NULL DEFAULT '',
 ADD COLUMN department_id uuid REFERENCES departments(id),
 ADD COLUMN address text NOT NULL DEFAULT '',
 ADD COLUMN notes text NOT NULL DEFAULT '',
 ADD COLUMN coordinate_observed_at timestamptz,
 ADD COLUMN metadata_version bigint NOT NULL DEFAULT 1 CHECK (metadata_version > 0),
 ADD CONSTRAINT location_metadata_lengths CHECK (length(code)<=80 AND length(location_type)<=80 AND length(address)<=2000 AND length(notes)<=4000);
CREATE UNIQUE INDEX locations_unit_code_unique ON locations(unit_id,lower(code)) WHERE code<>'';

CREATE TABLE location_metadata_history (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 location_id uuid NOT NULL REFERENCES locations(id),
 actor_id uuid REFERENCES users(id),
 version bigint NOT NULL,
 before_values jsonb,
 after_values jsonb NOT NULL,
 reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(location_id,version)
);
INSERT INTO location_metadata_history(location_id,version,after_values,reason)
 SELECT id,metadata_version,to_jsonb(l)-ARRAY['latitude','longitude','coordinate_source','coordinate_accuracy','coordinate_recorded_at'],'Initial metadata snapshot' FROM locations l;

-- +goose StatementBegin
CREATE FUNCTION wbl_location_metadata_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (to_jsonb(NEW)-ARRAY['latitude','longitude','coordinate_source','coordinate_accuracy','coordinate_recorded_at','metadata_version'])
 IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['latitude','longitude','coordinate_source','coordinate_accuracy','coordinate_recorded_at','metadata_version']) THEN
  NEW.metadata_version := OLD.metadata_version+1;
 ELSE
  NEW.metadata_version := OLD.metadata_version;
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER location_metadata_version BEFORE UPDATE ON locations FOR EACH ROW EXECUTE FUNCTION wbl_location_metadata_version();
-- +goose StatementBegin
CREATE FUNCTION wbl_location_metadata_history() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' OR NEW.metadata_version<>OLD.metadata_version THEN
  INSERT INTO location_metadata_history(location_id,actor_id,version,before_values,after_values,reason)
  VALUES(NEW.id,NULLIF(current_setting('wbl.location_actor',true),'')::uuid,NEW.metadata_version,
   CASE WHEN TG_OP='UPDATE' THEN to_jsonb(OLD)-ARRAY['latitude','longitude','coordinate_source','coordinate_accuracy','coordinate_recorded_at'] END,
   to_jsonb(NEW)-ARRAY['latitude','longitude','coordinate_source','coordinate_accuracy','coordinate_recorded_at'],
   COALESCE(current_setting('wbl.location_reason',true),''));
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER location_metadata_history AFTER INSERT OR UPDATE ON locations FOR EACH ROW EXECUTE FUNCTION wbl_location_metadata_history();
CREATE TRIGGER preserve_location_metadata_history BEFORE UPDATE OR DELETE ON location_metadata_history FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();
CREATE TRIGGER preserve_location_metadata_truncate BEFORE TRUNCATE ON location_metadata_history FOR EACH STATEMENT EXECUTE FUNCTION wbl_preserve_evidence_history();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM location_metadata_history WHERE version>1 OR reason<>'Initial metadata snapshot') THEN RAISE EXCEPTION 'Location metadata history must be preserved'; END IF; END $$;
-- +goose StatementEnd
DROP TRIGGER preserve_location_metadata_history ON location_metadata_history;
DROP TRIGGER location_metadata_history ON locations;
DROP TRIGGER location_metadata_version ON locations;
DROP FUNCTION wbl_location_metadata_history();
DROP FUNCTION wbl_location_metadata_version();
DROP TABLE location_metadata_history;
DROP INDEX locations_unit_code_unique;
ALTER TABLE locations DROP CONSTRAINT location_metadata_lengths,DROP COLUMN code,DROP COLUMN location_type,DROP COLUMN department_id,DROP COLUMN address,DROP COLUMN notes,DROP COLUMN coordinate_observed_at,DROP COLUMN metadata_version;
