-- +goose Up
ALTER TABLE maintenance_plans ADD COLUMN requested_by uuid REFERENCES users(id);
ALTER TABLE work_orders ADD COLUMN title text NOT NULL DEFAULT '',ADD COLUMN description text NOT NULL DEFAULT '',ADD COLUMN priority text NOT NULL DEFAULT 'normal' CHECK(priority IN ('low','normal','high','urgent')),
 ADD COLUMN vendor text NOT NULL DEFAULT '',ADD COLUMN starts_on date,ADD COLUMN completed_on date,ADD COLUMN root_cause text NOT NULL DEFAULT '',ADD COLUMN test_results text NOT NULL DEFAULT '',ADD COLUMN downtime_minutes integer NOT NULL DEFAULT 0 CHECK(downtime_minutes>=0);
CREATE TABLE work_order_costs(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),work_order_id uuid NOT NULL REFERENCES work_orders(id),kind text NOT NULL CHECK(kind IN ('labor','material','spare_part','vendor','transport','other')),stage text NOT NULL CHECK(stage IN ('estimate','actual')),description text NOT NULL,unit text NOT NULL DEFAULT '',quantity numeric(12,3) NOT NULL CHECK(quantity>0),unit_price numeric(18,2) NOT NULL CHECK(unit_price>=0),subtotal numeric(24,2) GENERATED ALWAYS AS (round(quantity*unit_price,2)) STORED,document_id uuid REFERENCES documents(id),created_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now());
ALTER TABLE work_order_costs ADD COLUMN verified_by uuid REFERENCES users(id),ADD COLUMN verified_at timestamptz,ADD COLUMN request_key uuid UNIQUE;
CREATE INDEX work_order_costs_order_idx ON work_order_costs(work_order_id,stage);
-- +goose Down
DROP TABLE work_order_costs;
ALTER TABLE work_orders DROP COLUMN title,DROP COLUMN description,DROP COLUMN priority,DROP COLUMN vendor,DROP COLUMN starts_on,DROP COLUMN completed_on,DROP COLUMN root_cause,DROP COLUMN test_results,DROP COLUMN downtime_minutes;
ALTER TABLE maintenance_plans DROP COLUMN requested_by;
