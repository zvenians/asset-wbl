-- +goose Up
-- Write the inbox and its delivery queue in the same transaction as the decision.
-- +goose StatementBegin
CREATE FUNCTION wbl_notify_disposal() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 subject text;
BEGIN
 subject := CASE NEW.to_status
  WHEN 'submitted' THEN 'Pengajuan disposal perlu diperiksa'
  WHEN 'revision' THEN 'Pengajuan disposal perlu diperbaiki'
  WHEN 'rejected' THEN 'Pengajuan disposal ditolak'
  WHEN 'approved' THEN 'Pengajuan disposal disetujui'
  WHEN 'completed' THEN 'Realisasi disposal selesai'
 END;
 IF subject IS NULL THEN RETURN NEW; END IF;
 WITH created AS (
  INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id)
  SELECT u.id,'disposal:' || NEW.id::text,subject,d.request_no || ' · ' || a.inventory_no,'disposal',d.id
  FROM disposal_requests d JOIN assets a ON a.id=d.asset_id
  JOIN users u ON u.active AND u.id<>NEW.actor_id AND
    ((NEW.to_status='submitted' AND u.role='admin') OR
     (NEW.to_status<>'submitted' AND u.id=d.requested_by))
  WHERE d.id=NEW.request_id
  ON CONFLICT(recipient_id,event_key) DO NOTHING RETURNING id
 )
 INSERT INTO email_deliveries(notification_id) SELECT id FROM created ON CONFLICT DO NOTHING;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER notify_disposal_event AFTER INSERT ON disposal_events
 FOR EACH ROW EXECUTE FUNCTION wbl_notify_disposal();
-- +goose Down
DROP TRIGGER notify_disposal_event ON disposal_events;
DROP FUNCTION wbl_notify_disposal();
