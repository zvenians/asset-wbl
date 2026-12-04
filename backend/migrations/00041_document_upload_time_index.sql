-- +goose Up
CREATE INDEX document_versions_uploaded_idx ON document_versions(document_id,created_at);
-- +goose Down
DROP INDEX document_versions_uploaded_idx;
