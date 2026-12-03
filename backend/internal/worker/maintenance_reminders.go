package worker

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"os"
	"strconv"
	"strings"
)

func maintenanceReminderDays(raw string) ([]int, error) {
	if strings.TrimSpace(raw) == "" {
		raw = "30,14,7,3,1,0"
	}
	parts := strings.Split(raw, ",")
	if len(parts) > 16 {
		return nil, fmt.Errorf("WBL_MAINTENANCE_REMINDER_DAYS: maximum 16 intervals")
	}
	days := []int{}
	seen := map[int]bool{}
	for _, part := range parts {
		day, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || day < 0 || day > 365 {
			return nil, fmt.Errorf("WBL_MAINTENANCE_REMINDER_DAYS: expected days between 0 and 365")
		}
		if !seen[day] {
			days = append(days, day)
			seen[day] = true
		}
	}
	return days, nil
}
func remindMaintenance(ctx context.Context, tx pgx.Tx) error {
	days, err := maintenanceReminderDays(os.Getenv("WBL_MAINTENANCE_REMINDER_DAYS"))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `WITH candidates AS (
 SELECT w.*,a.name,a.inventory_no,coalesce(nullif(w.title,''),p.title,'Pemeliharaan aset') AS job_title,
 coalesce(technician.full_name,'Belum ditugaskan') AS technician,
 EXISTS(SELECT 1 FROM work_order_costs c LEFT JOIN maintenance_evidence e ON e.id=c.evidence_id WHERE c.work_order_id=w.id AND c.stage='actual' AND c.subtotal>0 AND (e.id IS NULL OR e.kind NOT IN ('invoice','handover','other'))) AS missing_evidence,
 (now() AT TIME ZONE 'Asia/Makassar')::date AS today
 FROM work_orders w JOIN assets a ON a.id=w.asset_id LEFT JOIN maintenance_plans p ON p.id=w.plan_id LEFT JOIN users technician ON technician.id=w.assignee_id
 WHERE a.archived_at IS NULL AND w.status NOT IN ('selesai','dibatalkan','ditolak','draft') AND w.due_on IS NOT NULL
 ),created AS (
 INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id)
 SELECT u.id,'maintenance:'||w.id::text||':'||w.status||':'||w.due_on::text||':'||w.today::text,
 CASE WHEN w.approval_status='pending' THEN 'Persetujuan pemeliharaan tertunda' WHEN w.status='verifikasi' AND w.missing_evidence THEN 'Bukti biaya pemeliharaan belum lengkap' WHEN w.status='verifikasi' THEN 'Hasil pemeliharaan menunggu verifikasi' WHEN w.due_on<w.today THEN 'Pekerjaan pemeliharaan melewati tenggat' ELSE 'Pengingat jadwal pemeliharaan' END,
 w.name||' ('||w.inventory_no||') · '||w.job_title||' · Jadwal '||w.due_on::text||' · PIC '||w.technician,'work_order',w.id
 FROM candidates w JOIN users u ON u.active AND u.role IN ('admin','staff')
 WHERE (w.due_on-w.today=ANY($1::integer[]) OR w.due_on<w.today OR w.status='verifikasi' OR (w.approval_status='pending' AND w.created_at<now()-interval '1 day') OR (w.report_id IS NOT NULL AND w.priority IN ('high','urgent')))
 AND (u.id=w.requested_by OR u.id=w.assignee_id
 OR (w.approval_status='pending' AND u.id IS DISTINCT FROM w.requested_by AND wbl_maintenance_granted(u.id,w.asset_id,'approve'))
 OR (w.status='verifikasi' AND u.id IS DISTINCT FROM w.requested_by AND u.id IS DISTINCT FROM w.assignee_id AND wbl_maintenance_granted(u.id,w.asset_id,'verify')))
 ON CONFLICT(recipient_id,event_key) DO NOTHING RETURNING id)
 INSERT INTO email_deliveries(notification_id) SELECT id FROM created ON CONFLICT DO NOTHING`, days)
	return err
}
