-- +goose Up
-- Preserve prior decisions without inferring historical roles from current membership.
ALTER TABLE disposal_events ADD COLUMN actor_role text;
-- +goose StatementBegin
CREATE FUNCTION wbl_capture_decision_role() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 SELECT role INTO STRICT NEW.actor_role FROM users WHERE id=NEW.actor_id;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER capture_disposal_role BEFORE INSERT ON disposal_events FOR EACH ROW EXECUTE FUNCTION wbl_capture_decision_role();
-- +goose Down
DROP TRIGGER capture_disposal_role ON disposal_events;
DROP FUNCTION wbl_capture_decision_role();
ALTER TABLE disposal_events DROP COLUMN actor_role;
