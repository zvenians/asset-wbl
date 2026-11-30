-- +goose Up
-- Corrections are new decisions or file versions. Keep previously reviewed bytes attributable.
-- +goose StatementBegin
CREATE FUNCTION wbl_preserve_evidence_history() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 RAISE EXCEPTION 'Historical records in % are append-only', TG_TABLE_NAME;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER preserve_disposal_decision BEFORE UPDATE OR DELETE ON disposal_events
 FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();
CREATE TRIGGER preserve_reviewed_document BEFORE UPDATE OR DELETE ON disposal_approval_documents
 FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();
CREATE TRIGGER preserve_document_version BEFORE UPDATE OR DELETE ON document_versions
 FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();
-- +goose Down
DROP TRIGGER preserve_document_version ON document_versions;
DROP TRIGGER preserve_reviewed_document ON disposal_approval_documents;
DROP TRIGGER preserve_disposal_decision ON disposal_events;
DROP FUNCTION wbl_preserve_evidence_history();
