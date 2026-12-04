-- +goose Up
ALTER TABLE property_legal_records ADD COLUMN revision bigint NOT NULL DEFAULT 1 CHECK(revision>0);
ALTER TABLE property_legal_records ADD COLUMN original_record jsonb;
-- Existing records retain the state known at migration time, not a reconstructed past.
UPDATE property_legal_records SET original_record=to_jsonb(property_legal_records)-'original_record';
ALTER TABLE property_legal_records ALTER COLUMN original_record SET NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION wbl_legal_record_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  RAISE EXCEPTION 'Legal evidence cannot be deleted';
 ELSIF TG_OP='INSERT' THEN
  NEW.revision:=1;
  NEW.original_record:=to_jsonb(NEW)-'original_record';
 ELSE
  IF NEW.original_record IS DISTINCT FROM OLD.original_record
     OR NEW.document_id IS DISTINCT FROM OLD.document_id
     OR NEW.asset_id IS DISTINCT FROM OLD.asset_id THEN
   RAISE EXCEPTION 'Original legal evidence and identity are immutable';
  END IF;
  NEW.revision:=OLD.revision+1;
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER legal_record_revision BEFORE INSERT OR UPDATE OR DELETE ON property_legal_records
 FOR EACH ROW EXECUTE FUNCTION wbl_legal_record_revision();

CREATE TABLE property_legal_amendments(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 record_id uuid NOT NULL REFERENCES property_legal_records(id),
 revision bigint NOT NULL CHECK(revision>1),
 kind text NOT NULL CHECK(kind IN ('amendment','renewal')),
 reason text NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 4000),
 actor_id uuid NOT NULL REFERENCES users(id),
 before_record jsonb NOT NULL,
 after_record jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(record_id,revision)
);
CREATE TRIGGER preserve_legal_amendment BEFORE UPDATE OR DELETE ON property_legal_amendments
 FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM property_legal_amendments) OR EXISTS(SELECT 1 FROM property_legal_records WHERE revision>1) THEN RAISE EXCEPTION 'Legal amendment history must be preserved'; END IF; END $$;
-- +goose StatementEnd
DROP TABLE property_legal_amendments;
DROP TRIGGER legal_record_revision ON property_legal_records;
DROP FUNCTION wbl_legal_record_revision();
ALTER TABLE property_legal_records DROP COLUMN original_record, DROP COLUMN revision;
