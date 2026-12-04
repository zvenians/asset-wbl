-- +goose Up
ALTER TABLE business_units ADD COLUMN archived_at timestamptz;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS (SELECT 1 FROM business_units WHERE archived_at IS NOT NULL) THEN
  RAISE EXCEPTION 'Archived business units must remain archived; rollback refused';
 END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE business_units DROP COLUMN archived_at;
