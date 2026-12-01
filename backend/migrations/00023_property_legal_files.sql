-- +goose Up
CREATE TABLE property_legal_types(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),name text UNIQUE NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 120));
CREATE TABLE property_legal_stages(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),name text UNIQUE NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 120));
-- Editable demo labels. No official legal procedure is inferred.
INSERT INTO property_legal_types(name) VALUES('Sertifikat tanah'),('Perizinan bangunan');
INSERT INTO property_legal_stages(name) VALUES('Persiapan'),('Dalam pengurusan'),('Selesai');
CREATE TABLE property_legal_records(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),asset_id uuid NOT NULL REFERENCES assets(id),document_id uuid NOT NULL UNIQUE REFERENCES documents(id),
 type_id uuid NOT NULL REFERENCES property_legal_types(id),stage_id uuid NOT NULL REFERENCES property_legal_stages(id),
 reference text,issued_on date,expires_on date,processing_on date NOT NULL,deadline date,agency text,
 responsible uuid NOT NULL REFERENCES users(id),land_area numeric(16,2) CHECK(land_area>=0),building_area numeric(16,2) CHECK(building_area>=0),
 notes text,created_at timestamptz NOT NULL DEFAULT now(),CHECK(expires_on IS NULL OR issued_on IS NULL OR expires_on>=issued_on)
);
CREATE TABLE property_legal_events(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),record_id uuid NOT NULL REFERENCES property_legal_records(id),
 stage_id uuid NOT NULL REFERENCES property_legal_stages(id),actor_id uuid NOT NULL REFERENCES users(id),
 note text NOT NULL,created_at timestamptz NOT NULL DEFAULT now());
CREATE TRIGGER preserve_legal_history BEFORE UPDATE OR DELETE ON property_legal_events FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();
-- +goose Down
DROP TABLE property_legal_events,property_legal_records,property_legal_stages,property_legal_types;
