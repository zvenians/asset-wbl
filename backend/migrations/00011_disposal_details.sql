-- +goose Up
CREATE SEQUENCE disposal_request_seq;
ALTER TABLE disposal_requests
 ADD COLUMN request_no text UNIQUE,
 ADD COLUMN recommendation text,
 ADD COLUMN estimated_proceeds numeric(18,2) CHECK (estimated_proceeds >= 0),
 ADD COLUMN disposal_method text CHECK (disposal_method IN ('dijual','dimusnahkan','hibah','dihapuskan','lainnya')),
 ADD COLUMN actual_proceeds numeric(18,2) CHECK (actual_proceeds >= 0);
UPDATE disposal_requests
 SET request_no = 'DSP-' || to_char(created_at AT TIME ZONE 'Asia/Makassar','YYYY') || '-' || lpad(nextval('disposal_request_seq')::text,6,'0');
ALTER TABLE disposal_requests
 ALTER COLUMN request_no SET NOT NULL,
 ALTER COLUMN request_no SET DEFAULT ('DSP-' || to_char(now() AT TIME ZONE 'Asia/Makassar','YYYY') || '-' || lpad(nextval('disposal_request_seq')::text,6,'0'));
ALTER TABLE disposal_requests DROP CONSTRAINT disposal_requests_reason_check;
ALTER TABLE disposal_requests ADD CONSTRAINT disposal_requests_reason_check
 CHECK (reason IN ('rusak','rusak_berat','hilang','tidak_layak','tidak_ekonomis','usang','dijual','dimusnahkan','dipindahtangankan','hibah','lainnya'));
ALTER TABLE disposal_requests DROP CONSTRAINT disposal_requests_status_check;
ALTER TABLE disposal_requests ADD CONSTRAINT disposal_requests_status_check
 CHECK (status IN ('draft','submitted','revision','rejected','approved','completed','cancelled'));
ALTER TABLE disposal_requests ADD CONSTRAINT disposal_completion_fields_check
 CHECK (status <> 'completed' OR (effective_on IS NOT NULL AND disposal_method IS NOT NULL AND realization_note IS NOT NULL));
-- +goose Down
ALTER TABLE disposal_requests DROP CONSTRAINT disposal_completion_fields_check;
ALTER TABLE disposal_requests DROP CONSTRAINT disposal_requests_status_check;
ALTER TABLE disposal_requests ADD CONSTRAINT disposal_requests_status_check
 CHECK (status IN ('draft','submitted','revision','rejected','approved','completed'));
ALTER TABLE disposal_requests DROP CONSTRAINT disposal_requests_reason_check;
ALTER TABLE disposal_requests ADD CONSTRAINT disposal_requests_reason_check
 CHECK (reason IN ('rusak','hilang','usang','dijual','hibah','lainnya'));
ALTER TABLE disposal_requests DROP COLUMN actual_proceeds, DROP COLUMN disposal_method,
 DROP COLUMN estimated_proceeds, DROP COLUMN recommendation, DROP COLUMN request_no;
DROP SEQUENCE disposal_request_seq;
