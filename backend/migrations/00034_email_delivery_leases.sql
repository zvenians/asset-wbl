-- +goose Up
ALTER TABLE email_deliveries ADD COLUMN lease_token uuid,ADD COLUMN lease_until timestamptz;
CREATE INDEX email_pending_claim_idx ON email_deliveries(next_attempt_at,lease_until) WHERE status IN ('pending','sending');
CREATE TABLE email_delivery_attempts(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),delivery_id uuid NOT NULL REFERENCES email_deliveries(id),attempt integer NOT NULL,outcome text NOT NULL,finished_at timestamptz NOT NULL DEFAULT now(),error text,UNIQUE(delivery_id,attempt));
-- +goose Down
DROP TABLE email_delivery_attempts;
DROP INDEX email_pending_claim_idx;
ALTER TABLE email_deliveries DROP COLUMN lease_token,DROP COLUMN lease_until;
