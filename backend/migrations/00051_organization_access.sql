-- +goose Up
ALTER TABLE users ADD COLUMN scope_revision integer NOT NULL DEFAULT 0 CHECK(scope_revision>=0);
CREATE TABLE user_access_scopes(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),user_id uuid NOT NULL REFERENCES users(id),unit_id uuid REFERENCES business_units(id),department_id uuid REFERENCES departments(id),
 capabilities text[] NOT NULL CHECK(cardinality(capabilities)>0 AND capabilities<@ARRAY['asset_read','asset_write','asset_report']::text[]),
 origin text NOT NULL DEFAULT 'manual' CHECK(origin IN ('manual','legacy')),reason text NOT NULL CHECK(length(trim(reason))>=8),
 granted_by uuid NOT NULL REFERENCES users(id),granted_at timestamptz NOT NULL DEFAULT now(),revoked_by uuid REFERENCES users(id),revoked_at timestamptz,
 CHECK((revoked_by IS NULL)=(revoked_at IS NULL))
);
CREATE INDEX user_access_scopes_user ON user_access_scopes(user_id,unit_id,department_id) WHERE revoked_at IS NULL;
CREATE UNIQUE INDEX user_access_scope_active ON user_access_scopes(user_id,coalesce(unit_id,'00000000-0000-0000-0000-000000000000'::uuid),coalesce(department_id,'00000000-0000-0000-0000-000000000000'::uuid)) WHERE revoked_at IS NULL;
INSERT INTO user_access_scopes(user_id,capabilities,origin,reason,granted_by)
 SELECT u.id,CASE WHEN u.role='staff' THEN ARRAY['asset_read','asset_write'] ELSE ARRAY['asset_report'] END,'legacy','Migrasi cakupan akses lama sebelum pembatasan organisasi',admin.id
 FROM users u CROSS JOIN LATERAL(SELECT id FROM users WHERE role='admin' ORDER BY created_at LIMIT 1)admin WHERE u.role IN ('staff','reporter');
-- +goose StatementBegin
CREATE FUNCTION wbl_scope_granted(actor uuid,business_unit uuid,department uuid,capability text) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM users u WHERE u.id=actor AND u.active AND (u.role='admin' OR EXISTS(
 SELECT 1 FROM user_access_scopes s WHERE s.user_id=u.id AND s.revoked_at IS NULL AND (s.unit_id IS NULL OR s.unit_id=business_unit) AND (s.department_id IS NULL OR s.department_id=department)
 AND ((u.role='staff' AND capability IN ('asset_read','asset_write') AND capability=ANY(s.capabilities)) OR (capability='asset_report' AND ((u.role='reporter' AND capability=ANY(s.capabilities)) OR (u.role='staff' AND 'asset_read'=ANY(s.capabilities))))))));
$$;
CREATE FUNCTION wbl_asset_allowed(actor uuid,asset uuid,capability text) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM assets a JOIN users u ON u.id=actor AND u.active WHERE a.id=asset AND (
 wbl_scope_granted(actor,a.unit_id,a.department_id,capability)
 OR (u.role='staff' AND capability='asset_read' AND (
 EXISTS(SELECT 1 FROM work_orders w WHERE w.asset_id=a.id AND (w.requested_by=actor OR w.assignee_id=actor))
 OR wbl_maintenance_granted(actor,a.id,'approve') OR wbl_maintenance_granted(actor,a.id,'verify')
 OR EXISTS(SELECT 1 FROM verification_items i WHERE i.asset_id=a.id AND wbl_verification_assigned(actor,i.session_id))))));
$$;
CREATE FUNCTION wbl_document_allowed(actor uuid,document uuid,capability text) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM documents d JOIN users u ON u.id=actor AND u.active WHERE d.id=document AND (u.role='admin' OR (u.role='staff' AND d.sensitivity='internal' AND (
 (EXISTS(SELECT 1 FROM asset_documents x WHERE x.document_id=d.id) AND NOT EXISTS(SELECT 1 FROM asset_documents x WHERE x.document_id=d.id AND NOT wbl_asset_allowed(actor,x.asset_id,capability)))
 OR (NOT EXISTS(SELECT 1 FROM asset_documents x WHERE x.document_id=d.id) AND EXISTS(SELECT 1 FROM user_access_scopes s WHERE s.user_id=actor AND s.revoked_at IS NULL AND capability=ANY(s.capabilities) AND ((s.department_id IS NULL AND (s.unit_id IS NULL OR EXISTS(SELECT 1 FROM business_units b WHERE b.id=s.unit_id AND b.name=d.department))) OR EXISTS(SELECT 1 FROM departments dept WHERE dept.id=s.department_id AND dept.name=d.department))))))));
$$;
CREATE FUNCTION wbl_preserve_access_scope() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF TG_OP='DELETE' OR OLD.revoked_at IS NOT NULL OR NEW.revoked_at IS NULL OR (to_jsonb(NEW)-'revoked_at'-'revoked_by') IS DISTINCT FROM (to_jsonb(OLD)-'revoked_at'-'revoked_by') THEN RAISE EXCEPTION 'Access scope history is immutable'; END IF; RETURN NEW;
END $$;
CREATE FUNCTION wbl_location_allowed(actor uuid,location uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM locations l JOIN users u ON u.id=actor AND u.active WHERE l.id=location AND (u.role='admin' OR (u.role='staff' AND (
 EXISTS(SELECT 1 FROM user_access_scopes s WHERE s.user_id=actor AND s.revoked_at IS NULL AND 'asset_read'=ANY(s.capabilities) AND (s.unit_id IS NULL OR s.unit_id=l.unit_id) AND (s.department_id IS NULL OR s.department_id=l.department_id OR (l.department_id IS NULL AND EXISTS(SELECT 1 FROM departments dept WHERE dept.id=s.department_id AND (dept.unit_id IS NULL OR dept.unit_id=l.unit_id)))))
 OR EXISTS(WITH RECURSIVE tree AS(SELECT l.id UNION SELECT child.id FROM locations child JOIN tree ON child.parent_id=tree.id) SELECT 1 FROM assets a WHERE a.location_id IN(SELECT id FROM tree) AND wbl_asset_allowed(actor,a.id,'asset_read'))))));
$$;
-- +goose StatementEnd
CREATE TRIGGER preserve_access_scope BEFORE UPDATE OR DELETE ON user_access_scopes FOR EACH ROW EXECUTE FUNCTION wbl_preserve_access_scope();
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM user_access_scopes WHERE origin<>'legacy' OR revoked_at IS NOT NULL) THEN RAISE EXCEPTION 'Access grant history must be preserved'; END IF; END $$;
-- +goose StatementEnd
DROP FUNCTION wbl_document_allowed(uuid,uuid,text);
DROP FUNCTION wbl_location_allowed(uuid,uuid);
DROP FUNCTION wbl_asset_allowed(uuid,uuid,text);
DROP FUNCTION wbl_scope_granted(uuid,uuid,uuid,text);
DROP TABLE user_access_scopes;
DROP FUNCTION wbl_preserve_access_scope();
ALTER TABLE users DROP COLUMN scope_revision;
