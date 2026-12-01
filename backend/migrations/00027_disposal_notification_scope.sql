-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION wbl_notify_disposal() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 subject text;
BEGIN
 subject := CASE NEW.to_status
  WHEN 'submitted' THEN 'Pengajuan disposal perlu diperiksa'
  WHEN 'accounting' THEN 'Pengajuan disposal menunggu review Accounting'
  WHEN 'pending_approval' THEN 'Pengajuan disposal menunggu persetujuan'
  WHEN 'revision' THEN 'Pengajuan disposal perlu diperbaiki'
  WHEN 'rejected' THEN 'Pengajuan disposal ditolak'
  WHEN 'approved' THEN 'Disposal disetujui dan menunggu realisasi'
  WHEN 'completed' THEN 'Realisasi disposal selesai'
  WHEN 'cancelled' THEN 'Pengajuan disposal dibatalkan'
 END;
 IF subject IS NULL THEN RETURN NEW; END IF;
 WITH created AS (
  INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id)
  SELECT u.id,'disposal:' || NEW.id::text,subject,d.request_no || ' · ' || a.inventory_no,'disposal',d.id
  FROM disposal_requests d JOIN assets a ON a.id=d.asset_id
  JOIN users u ON u.active AND (
   (u.id=d.requested_by AND u.id<>NEW.actor_id) OR
   (u.id<>d.requested_by AND u.role IN ('admin','staff') AND
    CASE NEW.to_status WHEN 'submitted' THEN CASE WHEN d.staged_review THEN 'verify' ELSE 'approve' END
     WHEN 'accounting' THEN 'account' WHEN 'pending_approval' THEN 'approve' WHEN 'approved' THEN 'complete'
    END = ANY(wbl_disposal_grants(u.id,d.asset_id))))
  WHERE d.id=NEW.request_id
  ON CONFLICT(recipient_id,event_key) DO NOTHING RETURNING id
 )
 INSERT INTO email_deliveries(notification_id) SELECT id FROM created ON CONFLICT DO NOTHING;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION wbl_notify_disposal() RETURNS trigger LANGUAGE plpgsql AS $$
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
