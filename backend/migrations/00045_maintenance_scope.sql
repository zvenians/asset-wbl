-- +goose Up
ALTER TABLE work_orders ADD COLUMN scope jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(scope)='object'), ADD COLUMN inspection_result jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(inspection_result)='object');
ALTER TABLE maintenance_plans ADD COLUMN request_template jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(request_template)='object');
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM work_orders WHERE scope<>'{}' OR inspection_result<>'{}') OR EXISTS(SELECT 1 FROM maintenance_plans WHERE request_template<>'{}') THEN
  RAISE EXCEPTION 'Maintenance scope/result history must be preserved; rollback refused';
 END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE maintenance_plans DROP COLUMN request_template;
ALTER TABLE work_orders DROP COLUMN scope,DROP COLUMN inspection_result;
