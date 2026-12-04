-- +goose Up
CREATE TABLE verification_assignments(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),session_id uuid NOT NULL REFERENCES verification_sessions(id),user_id uuid NOT NULL REFERENCES users(id),assigned_by uuid NOT NULL REFERENCES users(id),assigned_at timestamptz NOT NULL DEFAULT now(),revoked_by uuid REFERENCES users(id),revoked_at timestamptz,CHECK((revoked_by IS NULL)=(revoked_at IS NULL)));
CREATE UNIQUE INDEX verification_assignment_active ON verification_assignments(session_id,user_id) WHERE revoked_at IS NULL;
CREATE INDEX verification_assignment_user ON verification_assignments(user_id,session_id) WHERE revoked_at IS NULL;
INSERT INTO verification_assignments(session_id,user_id,assigned_by,assigned_at) SELECT id,assignee,created_by,created_at FROM verification_sessions;
-- +goose StatementBegin
CREATE FUNCTION wbl_verification_assigned(actor uuid,session uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM verification_sessions s WHERE s.id=session AND (s.assignee=actor OR EXISTS(SELECT 1 FROM verification_assignments x WHERE x.session_id=s.id AND x.user_id=actor AND x.revoked_at IS NULL)));
$$;
CREATE FUNCTION wbl_verification_participant(actor uuid,session uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM verification_sessions s WHERE s.id=session AND (s.assignee=actor OR EXISTS(SELECT 1 FROM verification_assignments x WHERE x.session_id=s.id AND x.user_id=actor)));
$$;
CREATE FUNCTION wbl_protect_verification_assignment() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
  IF TG_OP='DELETE' OR OLD.revoked_at IS NOT NULL OR (to_jsonb(NEW)-'revoked_at'-'revoked_by') IS DISTINCT FROM (to_jsonb(OLD)-'revoked_at'-'revoked_by') OR NEW.revoked_at IS NULL THEN RAISE EXCEPTION 'Assignment history is immutable'; END IF;
  RETURN NEW;
 END;
$$;
-- +goose StatementEnd
CREATE TRIGGER preserve_verification_assignment BEFORE UPDATE OR DELETE ON verification_assignments FOR EACH ROW EXECUTE FUNCTION wbl_protect_verification_assignment();
ALTER TABLE verification_items ADD COLUMN revision integer NOT NULL DEFAULT 0 CHECK(revision>=0);
CREATE TABLE verification_observation_events(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),item_id uuid NOT NULL REFERENCES verification_items(id),revision integer NOT NULL,actor_id uuid NOT NULL REFERENCES users(id),before_values jsonb NOT NULL,after_values jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(item_id,revision));
CREATE INDEX verification_observation_events_item ON verification_observation_events(item_id,revision DESC);
CREATE TRIGGER preserve_verification_observation BEFORE UPDATE OR DELETE ON verification_observation_events FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();
-- +goose StatementBegin
CREATE FUNCTION wbl_capture_verification_observation() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
  NEW.revision=OLD.revision+1;
  IF NEW.verified_by IS NULL THEN RAISE EXCEPTION 'Observation actor required'; END IF;
  INSERT INTO verification_observation_events(item_id,revision,actor_id,before_values,after_values) VALUES(OLD.id,NEW.revision,NEW.verified_by,to_jsonb(OLD),to_jsonb(NEW));
  INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES(NEW.verified_by,'observation','verification_item',NEW.id,jsonb_build_object('before',to_jsonb(OLD),'after',to_jsonb(NEW)));
  RETURN NEW;
 END;
$$;
-- +goose StatementEnd
CREATE TRIGGER capture_verification_observation BEFORE UPDATE ON verification_items FOR EACH ROW EXECUTE FUNCTION wbl_capture_verification_observation();
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM verification_observation_events) OR EXISTS(SELECT 1 FROM verification_assignments x JOIN verification_sessions s ON s.id=x.session_id WHERE x.user_id<>s.assignee OR x.revoked_at IS NOT NULL) THEN RAISE EXCEPTION 'Verification team/observation history must be preserved'; END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER capture_verification_observation ON verification_items;
DROP FUNCTION wbl_capture_verification_observation();
DROP TABLE verification_observation_events;
ALTER TABLE verification_items DROP COLUMN revision;
DROP FUNCTION wbl_verification_assigned(uuid,uuid);
DROP FUNCTION wbl_verification_participant(uuid,uuid);
DROP TABLE verification_assignments;
DROP FUNCTION wbl_protect_verification_assignment();
