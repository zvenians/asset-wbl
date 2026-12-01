-- +goose Up
CREATE TABLE disposal_unit_settings(unit_id uuid PRIMARY KEY REFERENCES business_units(id),accounting_review boolean NOT NULL DEFAULT true);
-- +goose StatementBegin
CREATE FUNCTION wbl_apply_unit_disposal_review() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 NEW.accounting_review:=coalesce((SELECT s.accounting_review FROM assets a JOIN disposal_unit_settings s ON s.unit_id=a.unit_id WHERE a.id=NEW.asset_id),true);
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER choose_unit_review BEFORE INSERT ON disposal_requests FOR EACH ROW EXECUTE FUNCTION wbl_apply_unit_disposal_review();
-- Management demo provisioning must explicitly bind the isolated database and private store.
CREATE TABLE wbl_demo_environment_binding(singleton boolean PRIMARY KEY CHECK(singleton),environment_id uuid NOT NULL,private_store_host text NOT NULL);
-- +goose Down
DROP TABLE wbl_demo_environment_binding;
DROP TRIGGER choose_unit_review ON disposal_requests;
DROP FUNCTION wbl_apply_unit_disposal_review();
DROP TABLE disposal_unit_settings;
