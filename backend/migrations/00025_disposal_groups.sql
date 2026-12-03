-- +goose Up
CREATE SEQUENCE disposal_group_number;
CREATE TABLE disposal_groups(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),number text NOT NULL UNIQUE DEFAULT ('DSP-G-'||lpad(nextval('disposal_group_number')::text,8,'0')),
 requested_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now());
-- Each existing request remains a complete, independently auditable item.
ALTER TABLE disposal_requests ADD COLUMN group_id uuid REFERENCES disposal_groups(id);
CREATE INDEX disposal_requests_group ON disposal_requests(group_id) WHERE group_id IS NOT NULL;
-- +goose Down
ALTER TABLE disposal_requests DROP COLUMN group_id;
DROP TABLE disposal_groups;
DROP SEQUENCE disposal_group_number;
