-- +goose Up
-- Leave pre-migration links unresolved. The version reviewed in the past
-- cannot be inferred from the latest version available today.
ALTER TABLE disposal_request_documents
 ADD COLUMN version_id uuid REFERENCES document_versions(id),
 ADD COLUMN evidence_category text,
 ADD COLUMN workflow_stage text;

-- +goose StatementBegin
CREATE FUNCTION wbl_pin_disposal_evidence() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 SELECT v.id,d.category INTO STRICT NEW.version_id,NEW.evidence_category
 FROM documents d JOIN document_versions v ON v.document_id=d.id
 WHERE d.id=NEW.document_id ORDER BY v.version_no DESC LIMIT 1;
 SELECT status INTO STRICT NEW.workflow_stage FROM disposal_requests WHERE id=NEW.request_id;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER pin_disposal_evidence BEFORE INSERT ON disposal_request_documents
 FOR EACH ROW EXECUTE FUNCTION wbl_pin_disposal_evidence();

CREATE TABLE disposal_approval_documents (
 event_id uuid NOT NULL REFERENCES disposal_events(id),
 document_id uuid NOT NULL REFERENCES documents(id),
 version_id uuid NOT NULL REFERENCES document_versions(id),
 evidence_category text NOT NULL,
 PRIMARY KEY(event_id,document_id)
);

-- +goose Down
DROP TABLE disposal_approval_documents;
DROP TRIGGER pin_disposal_evidence ON disposal_request_documents;
DROP FUNCTION wbl_pin_disposal_evidence();
ALTER TABLE disposal_request_documents DROP COLUMN workflow_stage, DROP COLUMN evidence_category, DROP COLUMN version_id;
