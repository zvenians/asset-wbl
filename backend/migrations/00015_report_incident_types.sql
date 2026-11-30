-- +goose Up
ALTER TABLE damage_reports ADD COLUMN incident_type text NOT NULL DEFAULT 'unclassified'
 CHECK (incident_type IN ('unclassified','damage','loss','other'));
-- +goose Down
ALTER TABLE damage_reports DROP COLUMN incident_type;
