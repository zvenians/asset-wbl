-- +goose Up
CREATE TABLE verification_reconciliations(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),item_id uuid NOT NULL REFERENCES verification_items(id),asset_id uuid NOT NULL REFERENCES assets(id),
 kind text NOT NULL CHECK(kind IN ('location','condition','custodian')),status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','rejected')),
 observed_revision integer NOT NULL CHECK(observed_revision>0),expected_asset_at timestamptz NOT NULL,before_values jsonb NOT NULL,proposal jsonb NOT NULL,
 reason text NOT NULL CHECK(length(trim(reason))>=8),requested_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),
 reviewed_by uuid REFERENCES users(id),reviewed_at timestamptz,review_note text,
 CHECK((status='pending' AND reviewed_by IS NULL AND reviewed_at IS NULL) OR (status<>'pending' AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND reviewed_by<>requested_by AND review_note IS NOT NULL AND length(trim(review_note))>=8))
);
CREATE UNIQUE INDEX verification_reconciliation_once ON verification_reconciliations(item_id,kind) WHERE status IN ('pending','approved');
CREATE INDEX verification_reconciliation_asset ON verification_reconciliations(asset_id,created_at DESC);
CREATE TABLE verification_reconciliation_photos(reconciliation_id uuid NOT NULL REFERENCES verification_reconciliations(id),photo_id uuid NOT NULL REFERENCES verification_photos(id),PRIMARY KEY(reconciliation_id,photo_id));
CREATE TRIGGER preserve_reconciliation_photo BEFORE UPDATE OR DELETE ON verification_reconciliation_photos FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();
ALTER TABLE transfers ADD COLUMN verification_reconciliation_id uuid UNIQUE REFERENCES verification_reconciliations(id);
-- +goose StatementBegin
CREATE FUNCTION wbl_protect_verification_reconciliation() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF TG_OP='DELETE' OR OLD.status<>'pending' OR NEW.status='pending' OR (to_jsonb(NEW)-'status'-'reviewed_by'-'reviewed_at'-'review_note') IS DISTINCT FROM (to_jsonb(OLD)-'status'-'reviewed_by'-'reviewed_at'-'review_note') THEN RAISE EXCEPTION 'Reconciliation snapshot and decisions are immutable'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER preserve_verification_reconciliation BEFORE UPDATE OR DELETE ON verification_reconciliations FOR EACH ROW EXECUTE FUNCTION wbl_protect_verification_reconciliation();
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM verification_reconciliations) THEN RAISE EXCEPTION 'Reconciliation evidence must be preserved'; END IF; END $$;
-- +goose StatementEnd
ALTER TABLE transfers DROP COLUMN verification_reconciliation_id;
DROP TABLE verification_reconciliation_photos,verification_reconciliations;
DROP FUNCTION wbl_protect_verification_reconciliation();
