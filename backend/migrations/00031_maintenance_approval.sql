-- +goose Up
CREATE TABLE maintenance_responsibilities(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),user_id uuid NOT NULL REFERENCES users(id),
 capability text NOT NULL CHECK(capability IN ('approve','verify')),unit_id uuid REFERENCES business_units(id),department_id uuid REFERENCES departments(id),
 UNIQUE NULLS NOT DISTINCT(user_id,capability,unit_id,department_id)
);
INSERT INTO maintenance_responsibilities(user_id,capability) SELECT id,c FROM users CROSS JOIN unnest(ARRAY['approve','verify']) c WHERE email='admin@demo.wbl.test';
CREATE FUNCTION wbl_maintenance_granted(actor uuid,asset uuid,permission text) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM maintenance_responsibilities g JOIN assets a ON a.id=asset JOIN users u ON u.id=g.user_id
 WHERE g.user_id=actor AND u.active AND g.capability=permission AND (g.unit_id IS NULL OR g.unit_id=a.unit_id) AND (g.department_id IS NULL OR g.department_id=a.department_id))
$$;
ALTER TABLE work_orders ADD COLUMN requested_by uuid REFERENCES users(id),
 ADD COLUMN approval_status text NOT NULL DEFAULT 'pending' CHECK(approval_status IN ('pending','approved','revision','rejected')),
 ADD COLUMN approved_by uuid REFERENCES users(id),ADD COLUMN approved_at timestamptz,
 ADD COLUMN verified_by uuid REFERENCES users(id),ADD COLUMN verified_at timestamptz,
 ADD CONSTRAINT maintenance_independent_approval CHECK(approved_by IS NULL OR approved_by IS DISTINCT FROM requested_by),
 ADD CONSTRAINT maintenance_independent_verification CHECK(verified_by IS NULL OR (verified_by IS DISTINCT FROM assignee_id AND verified_by IS DISTINCT FROM requested_by));
CREATE TABLE maintenance_events(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),work_order_id uuid NOT NULL REFERENCES work_orders(id),actor_id uuid NOT NULL REFERENCES users(id),action text NOT NULL,from_status text NOT NULL,to_status text NOT NULL,note text NOT NULL DEFAULT '',created_at timestamptz NOT NULL DEFAULT now());
CREATE INDEX maintenance_events_order_idx ON maintenance_events(work_order_id,created_at);
CREATE INDEX maintenance_pending_idx ON work_orders(approval_status,created_at);
-- +goose Down
DROP TABLE maintenance_events;
ALTER TABLE work_orders DROP CONSTRAINT maintenance_independent_approval,DROP CONSTRAINT maintenance_independent_verification,DROP COLUMN requested_by,DROP COLUMN approval_status,DROP COLUMN approved_by,DROP COLUMN approved_at,DROP COLUMN verified_by,DROP COLUMN verified_at;
DROP FUNCTION wbl_maintenance_granted(uuid,uuid,text);
DROP TABLE maintenance_responsibilities;
