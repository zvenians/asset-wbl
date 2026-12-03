-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION wbl_notify_maintenance_event() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.action NOT IN ('submit','approve','reject','revision','resubmit','revise','status','pause','resume','reopen','cancel','cost_reapproval') THEN RETURN NEW; END IF;
 WITH created AS (
 INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id)
 SELECT u.id,'maintenance-event:'||NEW.id::text,'Perkembangan pemeliharaan aset',
 a.name||' ('||a.inventory_no||') · '||coalesce(nullif(w.title,''),'Pemeliharaan aset')||' · '||replace(NEW.to_status,'_',' ')||' · Target '||coalesce(w.due_on::text,'belum ditetapkan')||' · PIC '||coalesce(technician.full_name,'belum ditugaskan'),
 CASE WHEN u.role='reporter' THEN 'report' ELSE 'work_order' END,
 CASE WHEN u.role='reporter' THEN w.report_id ELSE w.id END
 FROM work_orders w JOIN assets a ON a.id=w.asset_id LEFT JOIN damage_reports r ON r.id=w.report_id LEFT JOIN users technician ON technician.id=w.assignee_id
 JOIN users u ON u.active AND u.id IS DISTINCT FROM NEW.actor_id
 WHERE w.id=NEW.work_order_id AND (
 (u.role='reporter' AND u.id=r.reporter_id)
 OR (u.role IN ('admin','staff') AND (u.id=w.requested_by OR u.id=w.assignee_id OR u.id=r.reporter_id
 OR (w.approval_status='pending' AND w.requested_by IS DISTINCT FROM u.id AND wbl_maintenance_granted(u.id,w.asset_id,'approve'))
 OR (w.status='verifikasi' AND w.requested_by IS DISTINCT FROM u.id AND w.assignee_id IS DISTINCT FROM u.id AND wbl_maintenance_granted(u.id,w.asset_id,'verify')))))
 ON CONFLICT(recipient_id,event_key) DO NOTHING RETURNING id)
 INSERT INTO email_deliveries(notification_id) SELECT id FROM created ON CONFLICT DO NOTHING;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER notify_maintenance_event AFTER INSERT ON maintenance_events FOR EACH ROW EXECUTE FUNCTION wbl_notify_maintenance_event();
-- +goose Down
DROP TRIGGER notify_maintenance_event ON maintenance_events;
DROP FUNCTION wbl_notify_maintenance_event();
