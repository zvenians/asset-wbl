-- +goose Up
-- Existing completions have no reliable historical snapshot.
CREATE TABLE disposal_financial_snapshots (
 request_id uuid NOT NULL REFERENCES disposal_requests(id),
 asset_id uuid NOT NULL REFERENCES assets(id),
 effective_on date NOT NULL,
 policy_version text NOT NULL,
 acquisition numeric(18,2) NOT NULL,
 basis numeric(18,2) NOT NULL,
 accumulated numeric(18,2) NOT NULL,
 revaluation_delta numeric(18,2),
 book_value numeric(18,2) NOT NULL,
 residual numeric(18,2) NOT NULL,
 proceeds numeric(18,2),
 costs numeric(18,2),
 recorded_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(request_id,asset_id),
 CHECK (book_value=basis-accumulated)
);
-- +goose StatementBegin
CREATE FUNCTION wbl_protect_disposal_snapshot() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 RAISE EXCEPTION 'Disposal financial snapshots are immutable';
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER protect_disposal_snapshot BEFORE UPDATE OR DELETE ON disposal_financial_snapshots
 FOR EACH ROW EXECUTE FUNCTION wbl_protect_disposal_snapshot();
-- +goose Down
DROP TABLE disposal_financial_snapshots;
DROP FUNCTION wbl_protect_disposal_snapshot();
