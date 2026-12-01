-- +goose Up
CREATE TABLE verification_sessions(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 160),
 unit_id uuid NOT NULL REFERENCES business_units(id),location_id uuid REFERENCES locations(id),
 assignee uuid NOT NULL REFERENCES users(id),created_by uuid NOT NULL REFERENCES users(id),
 starts_on date NOT NULL,due_on date NOT NULL CHECK(due_on>=starts_on),
 status text NOT NULL DEFAULT 'open' CHECK(status IN ('open','review','closed')),
 reviewed_by uuid REFERENCES users(id),review_note text,closed_at timestamptz,created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE verification_items(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),session_id uuid NOT NULL REFERENCES verification_sessions(id),
 asset_id uuid REFERENCES assets(id),inventory_no text NOT NULL,name text NOT NULL,expected_location text,expected_condition text,
 result text CHECK(result IN ('match','missing','location','condition','correction','unregistered')),
 actual_location text,actual_condition text,custodian text,notes text,verified_by uuid REFERENCES users(id),verified_at timestamptz,
 UNIQUE(session_id,asset_id),UNIQUE(session_id,inventory_no)
);
CREATE INDEX verification_items_session_result ON verification_items(session_id,result);
-- +goose Down
DROP TABLE verification_items,verification_sessions;
