-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION wbl_notification_allowed(actor uuid,notification uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM notifications n JOIN users u ON u.id=n.recipient_id AND u.active
 WHERE n.id=notification AND u.id=actor AND (u.role='admin' OR CASE n.entity_type
 WHEN 'asset' THEN wbl_asset_allowed(actor,n.entity_id,'asset_read')
 WHEN 'vehicle' THEN wbl_asset_allowed(actor,n.entity_id,'asset_read')
 WHEN 'document' THEN wbl_document_allowed(actor,n.entity_id,'asset_read')
 WHEN 'legal' THEN EXISTS(SELECT 1 FROM property_legal_records r WHERE r.id=n.entity_id AND r.responsible=actor AND wbl_asset_allowed(actor,r.asset_id,'asset_read'))
 WHEN 'work_order' THEN EXISTS(SELECT 1 FROM work_orders w WHERE w.id=n.entity_id AND (w.requested_by=actor OR w.assignee_id=actor OR wbl_maintenance_granted(actor,w.asset_id,'approve') OR wbl_maintenance_granted(actor,w.asset_id,'verify') OR EXISTS(SELECT 1 FROM damage_reports r WHERE r.id=w.report_id AND r.reporter_id=actor)))
 WHEN 'report' THEN EXISTS(SELECT 1 FROM damage_reports r WHERE r.id=n.entity_id AND (r.reporter_id=actor OR (u.role='staff' AND wbl_asset_allowed(actor,r.asset_id,'asset_read'))))
 WHEN 'verification' THEN wbl_verification_participant(actor,n.entity_id)
 WHEN 'disposal' THEN EXISTS(SELECT 1 FROM disposal_requests r WHERE r.id=n.entity_id AND (r.status<>'draft' OR r.requested_by=actor) AND wbl_asset_allowed(actor,r.asset_id,'asset_read'))
 ELSE false END));
$$;
-- +goose StatementEnd
-- +goose Down
DROP FUNCTION wbl_notification_allowed(uuid,uuid);
