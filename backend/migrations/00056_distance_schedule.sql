-- +goose Up
ALTER TABLE maintenance_plans
  ADD COLUMN interval_km integer,
  ADD COLUMN next_due_km bigint,
  ADD CONSTRAINT maintenance_distance_schedule CHECK (
    (interval_km IS NULL AND next_due_km IS NULL) OR
    (interval_km IS NOT NULL AND interval_km > 0 AND next_due_km IS NOT NULL AND next_due_km >= 0 AND interval_days IS NULL)
  );

-- +goose Down
-- Preserve distance schedules until deliberately retired.
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS (SELECT FROM maintenance_plans WHERE interval_km IS NOT NULL) THEN
    RAISE EXCEPTION 'Distance schedules must be exported and retired before rollback';
  END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE maintenance_plans DROP COLUMN next_due_km, DROP COLUMN interval_km;
