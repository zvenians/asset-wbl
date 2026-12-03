-- +goose Up
ALTER TABLE documents ADD COLUMN archived_at timestamptz;
CREATE INDEX documents_active_archive_idx ON documents(created_at DESC,id) WHERE archived_at IS NULL;
-- +goose Down
DROP INDEX documents_active_archive_idx;
ALTER TABLE documents DROP COLUMN archived_at;
