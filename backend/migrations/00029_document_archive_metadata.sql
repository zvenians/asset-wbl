-- +goose Up
ALTER TABLE documents ADD COLUMN department text NOT NULL DEFAULT '';
CREATE INDEX documents_department_created_idx ON documents(department,created_at DESC,id);
CREATE INDEX documents_upload_month_idx ON documents ((date_trunc('month',created_at AT TIME ZONE 'Asia/Makassar')));

-- +goose Down
DROP INDEX documents_upload_month_idx;
DROP INDEX documents_department_created_idx;
ALTER TABLE documents DROP COLUMN department;
