-- +goose Up
ALTER TABLE locations ADD COLUMN latitude numeric(10,7),ADD COLUMN longitude numeric(11,7),ADD COLUMN coordinate_source text NOT NULL DEFAULT '',ADD COLUMN coordinate_accuracy numeric(12,2),ADD COLUMN coordinate_recorded_at timestamptz,
 ADD CONSTRAINT location_coordinate_pair CHECK((latitude IS NULL)=(longitude IS NULL)),ADD CONSTRAINT location_latitude_range CHECK(latitude BETWEEN -90 AND 90),ADD CONSTRAINT location_longitude_range CHECK(longitude BETWEEN -180 AND 180),ADD CONSTRAINT location_accuracy_positive CHECK(coordinate_accuracy IS NULL OR coordinate_accuracy>=0);
CREATE TABLE location_coordinate_history(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),location_id uuid NOT NULL REFERENCES locations(id),actor_id uuid NOT NULL REFERENCES users(id),previous_latitude numeric(10,7),previous_longitude numeric(11,7),latitude numeric(10,7),longitude numeric(11,7),reason text NOT NULL,created_at timestamptz NOT NULL DEFAULT now());
CREATE INDEX location_coordinate_history_location_idx ON location_coordinate_history(location_id,created_at);
-- +goose Down
DROP TABLE location_coordinate_history;
ALTER TABLE locations DROP CONSTRAINT location_coordinate_pair,DROP CONSTRAINT location_latitude_range,DROP CONSTRAINT location_longitude_range,DROP CONSTRAINT location_accuracy_positive,DROP COLUMN latitude,DROP COLUMN longitude,DROP COLUMN coordinate_source,DROP COLUMN coordinate_accuracy,DROP COLUMN coordinate_recorded_at;
