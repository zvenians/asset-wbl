package worker

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
)

func remindDeadlines(ctx context.Context, tx pgx.Tx) error {
	days, err := maintenanceReminderDays(os.Getenv("WBL_DEADLINE_REMINDER_DAYS"))
	if err != nil {
		return fmt.Errorf("deadline reminder configuration: %w", err)
	}
	_, err = tx.Exec(ctx, `WITH deadlines AS (
 SELECT 'document' AS kind,d.id,NULL::uuid AS asset_id,d.pic_id AS owner,d.expires_on AS due,
 'Masa berlaku dokumen' AS title,d.title AS description,'document' AS entity_type
 FROM documents d WHERE d.expires_on IS NOT NULL AND d.archived_at IS NULL
 AND NOT EXISTS(SELECT 1 FROM property_legal_records legal WHERE legal.document_id=d.id)
 UNION ALL
 SELECT event.kind,r.id,a.id,r.responsible,event.due,event.title,
 a.name||' ('||a.inventory_no||') · '||t.name||' · Tahap '||s.name,'legal'
 FROM property_legal_records r JOIN assets a ON a.id=r.asset_id
 JOIN documents d ON d.id=r.document_id JOIN property_legal_types t ON t.id=r.type_id JOIN property_legal_stages s ON s.id=r.stage_id
 CROSS JOIN LATERAL(VALUES('legal',r.deadline,'Target pengurusan legalitas'),('legal_expiry',r.expires_on,'Masa berlaku legalitas')) event(kind,due,title)
 WHERE a.archived_at IS NULL AND d.archived_at IS NULL AND event.due IS NOT NULL
 UNION ALL
 SELECT event.kind,a.id,a.id,a.assigned_user_id,event.due,event.title,a.name||' ('||a.inventory_no||') · '||v.plate_no,'vehicle'
 FROM vehicles v JOIN assets a ON a.id=v.asset_id
 CROSS JOIN LATERAL(VALUES('annual',v.annual_due,'Perpanjangan tahunan kendaraan'),('five_year',v.five_year_due,'Perpanjangan lima tahunan kendaraan')) event(kind,due,title)
 WHERE a.archived_at IS NULL AND event.due IS NOT NULL
 ), candidates AS (
 SELECT d.*, (now() AT TIME ZONE 'Asia/Makassar')::date AS today,coalesce(pic.full_name,'Belum ditugaskan') AS pic
 FROM deadlines d LEFT JOIN users pic ON pic.id=d.owner
 ),created AS (
 INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id)
 SELECT u.id,'deadline:'||d.kind||':'||d.id::text||':'||d.due::text||':'||d.today::text,
 CASE WHEN d.due<d.today THEN d.title||' melewati tenggat' ELSE d.title END,
 d.description||' · Jadwal '||d.due::text||' · PIC '||d.pic,d.entity_type,d.id
 FROM candidates d JOIN users u ON u.active AND u.role IN ('admin','staff')
 WHERE (d.due-d.today=ANY($1::integer[]) OR d.due<d.today)
 AND (u.role='admin' OR (u.id=d.owner AND CASE WHEN d.kind='document' THEN wbl_document_allowed(u.id,d.id,'asset_read') ELSE wbl_asset_allowed(u.id,d.asset_id,'asset_read') END))
 ON CONFLICT(recipient_id,event_key) DO NOTHING RETURNING id)
 INSERT INTO email_deliveries(notification_id) SELECT id FROM created ON CONFLICT DO NOTHING`, days)
	return err
}
