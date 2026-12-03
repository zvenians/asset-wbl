-- +goose Up
CREATE TABLE disposal_responsibilities(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),user_id uuid NOT NULL REFERENCES users(id),
 capability text NOT NULL CHECK(capability IN ('verify','account','approve','complete')),
 unit_id uuid REFERENCES business_units(id),department_id uuid REFERENCES departments(id),
 UNIQUE NULLS NOT DISTINCT (user_id,capability,unit_id,department_id)
);
-- Grant the named simulation user the demo responsibilities. Newly created administrators have no business grants.
INSERT INTO disposal_responsibilities(user_id,capability)
 SELECT u.id,c FROM users u CROSS JOIN unnest(ARRAY['verify','account','approve','complete']) c WHERE u.email='admin@demo.wbl.test';
CREATE FUNCTION wbl_disposal_grants(actor uuid,asset uuid) RETURNS text[] LANGUAGE sql STABLE AS $$
 SELECT ARRAY(SELECT DISTINCT g.capability FROM disposal_responsibilities g JOIN assets a ON a.id=asset
 WHERE g.user_id=actor AND (g.unit_id IS NULL OR g.unit_id=a.unit_id) AND (g.department_id IS NULL OR g.department_id=a.department_id))
$$;
ALTER TABLE disposal_requests ADD COLUMN staged_review boolean NOT NULL DEFAULT false;
ALTER TABLE disposal_requests ALTER COLUMN staged_review SET DEFAULT true;
ALTER TABLE disposal_requests ADD COLUMN accounting_review boolean NOT NULL DEFAULT true;
ALTER TABLE disposal_requests DROP CONSTRAINT disposal_requests_status_check;
ALTER TABLE disposal_requests ADD CHECK(status IN ('draft','submitted','accounting','pending_approval','approved','revision','completed','cancelled','rejected'));
DROP INDEX disposal_one_open_request_per_asset;
CREATE UNIQUE INDEX disposal_one_open_request_per_asset ON disposal_requests(asset_id)
 WHERE status IN ('draft','submitted','accounting','pending_approval','revision','approved');
-- +goose Down
DROP INDEX disposal_one_open_request_per_asset;
CREATE UNIQUE INDEX disposal_one_open_request_per_asset ON disposal_requests(asset_id) WHERE status IN ('draft','submitted','revision','approved');
ALTER TABLE disposal_requests DROP CONSTRAINT disposal_requests_status_check;
ALTER TABLE disposal_requests ADD CHECK(status IN ('draft','submitted','approved','revision','completed','cancelled','rejected'));
ALTER TABLE disposal_requests DROP COLUMN staged_review,DROP COLUMN accounting_review;
DROP FUNCTION wbl_disposal_grants(uuid,uuid);
DROP TABLE disposal_responsibilities;
