-- +goose Up
CREATE TABLE worker_executions(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),job text NOT NULL,started_at timestamptz NOT NULL DEFAULT now(),finished_at timestamptz,status text NOT NULL DEFAULT 'running' CHECK(status IN ('running','completed','failed')),error_code text);
CREATE INDEX worker_executions_recent_idx ON worker_executions(started_at DESC);
CREATE TRIGGER preserve_maintenance_event BEFORE UPDATE OR DELETE ON maintenance_events FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();
-- +goose StatementBegin
CREATE FUNCTION wbl_protect_verified_maintenance_cost() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' OR OLD.verified_at IS NOT NULL THEN RAISE EXCEPTION 'Maintenance evidence is immutable after verification'; END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER protect_verified_maintenance_cost BEFORE UPDATE OR DELETE ON work_order_costs FOR EACH ROW EXECUTE FUNCTION wbl_protect_verified_maintenance_cost();
-- +goose Down
DROP TRIGGER protect_verified_maintenance_cost ON work_order_costs;
DROP FUNCTION wbl_protect_verified_maintenance_cost();
DROP TRIGGER preserve_maintenance_event ON maintenance_events;
DROP TABLE worker_executions;
