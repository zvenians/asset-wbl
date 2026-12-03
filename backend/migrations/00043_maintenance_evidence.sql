-- +goose Up
CREATE TABLE maintenance_evidence(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),work_order_id uuid NOT NULL REFERENCES work_orders(id),
 kind text NOT NULL CHECK(kind IN ('before','during','after','invoice','quotation','handover','other')),
 caption text NOT NULL DEFAULT '',storage_key text NOT NULL UNIQUE,filename text NOT NULL,
 mime_type text NOT NULL CHECK(mime_type IN ('image/jpeg','image/png','application/pdf')),
 size_bytes bigint NOT NULL CHECK(size_bytes>0),sha256 text NOT NULL,uploaded_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(work_order_id,kind,sha256),UNIQUE(id,work_order_id),CHECK(kind NOT IN ('before','during','after') OR mime_type IN ('image/jpeg','image/png'))
);
CREATE INDEX maintenance_evidence_order_idx ON maintenance_evidence(work_order_id,created_at);
CREATE TRIGGER preserve_maintenance_evidence BEFORE UPDATE OR DELETE ON maintenance_evidence FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();
ALTER TABLE work_order_costs ADD COLUMN evidence_id uuid,ADD CONSTRAINT cost_evidence_order_fk FOREIGN KEY(evidence_id,work_order_id) REFERENCES maintenance_evidence(id,work_order_id);
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM maintenance_evidence) THEN RAISE EXCEPTION 'Maintenance evidence must be preserved before rollback'; END IF; END $$;
-- +goose StatementEnd
ALTER TABLE work_order_costs DROP CONSTRAINT cost_evidence_order_fk,DROP COLUMN evidence_id;
DROP TABLE maintenance_evidence;
