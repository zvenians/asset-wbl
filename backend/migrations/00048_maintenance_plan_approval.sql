-- +goose Up
ALTER TABLE work_orders ADD COLUMN initial_plan_request boolean NOT NULL DEFAULT false,
 ADD CONSTRAINT initial_plan_request_has_plan CHECK (NOT initial_plan_request OR plan_id IS NOT NULL);

-- Submitted requests have a submit event. Worker-generated orders and seeded plans do not.
UPDATE work_orders w SET initial_plan_request=true
FROM (
 SELECT DISTINCT ON (o.plan_id) o.id
 FROM work_orders o
 WHERE o.plan_id IS NOT NULL AND EXISTS (
  SELECT 1 FROM maintenance_events e WHERE e.work_order_id=o.id AND e.action='submit'
 )
 ORDER BY o.plan_id,o.created_at,o.id
) submitted
WHERE w.id=submitted.id;
CREATE UNIQUE INDEX work_orders_initial_plan_request_idx ON work_orders(plan_id) WHERE initial_plan_request;

UPDATE maintenance_plans p SET active=false
FROM work_orders w
WHERE w.initial_plan_request AND w.plan_id=p.id AND p.active
 AND (w.approval_status<>'approved' OR w.approved_at IS NULL OR w.approved_by IS NULL);

-- +goose Down
-- Keep deactivated plans inactive; an unapproved plan must not resume during rollback.
DROP INDEX work_orders_initial_plan_request_idx;
ALTER TABLE work_orders DROP CONSTRAINT initial_plan_request_has_plan, DROP COLUMN initial_plan_request;
