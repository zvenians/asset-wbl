package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Run(ctx context.Context, db *pgxpool.Pool) (runErr error) {
	var execution string
	if err := db.QueryRow(ctx, `INSERT INTO worker_executions(job) VALUES('scheduled_processing') RETURNING id`).Scan(&execution); err != nil {
		return err
	}
	defer func() {
		logCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		status := "completed"
		var code *string
		if runErr != nil {
			status = "failed"
			value := "processing_failed"
			code = &value
		}
		_, logErr := db.Exec(logCtx, `UPDATE worker_executions SET finished_at=now(),status=$2,error_code=$3 WHERE id=$1`, execution, status, code)
		if runErr == nil {
			runErr = logErr
		}
	}()
	if err := ProcessDepreciation(ctx, db); err != nil {
		return err
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT p.id,p.asset_id,CASE WHEN p.interval_km IS NULL THEN p.next_due ELSE (now() AT TIME ZONE 'Asia/Makassar')::date END,coalesce(p.interval_days,0),p.next_due_km,p.checklist,p.title,p.requested_by
	FROM maintenance_plans p JOIN assets a ON a.id=p.asset_id
	LEFT JOIN vehicles v ON v.asset_id=a.id
 WHERE p.active AND a.archived_at IS NULL AND ((p.interval_days IS NOT NULL AND p.next_due<=(now() AT TIME ZONE 'Asia/Makassar')::date
	) OR v.odometer_km>=p.next_due_km) FOR UPDATE OF p SKIP LOCKED`)
	if err != nil {
		return err
	}
	type plan struct {
		id, asset string
		due       time.Time
		distance  *int64
		days      int
		checklist []byte
		title     string
		owner     *string
	}
	plans := []plan{}
	for rows.Next() {
		var p plan
		if err := rows.Scan(&p.id, &p.asset, &p.due, &p.days, &p.distance, &p.checklist, &p.title, &p.owner); err != nil {
			rows.Close()
			return err
		}
		plans = append(plans, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range plans {
		key := p.id + ":" + p.due.Format("2006-01-02")
		if p.distance != nil {
			key = fmt.Sprintf("%s:km:%d", p.id, *p.distance)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO work_orders(asset_id,plan_id,occurrence_key,status,due_on,checklist,title,requested_by,scope,description,priority,vendor) SELECT $1,$2,$3,'menunggu_persetujuan',$4,$5,$6,$7,coalesce(request_template->'scope','{}'::jsonb),coalesce(request_template->>'description',''),coalesce(request_template->>'priority','normal'),coalesce(request_template->>'vendor','') FROM maintenance_plans WHERE id=$2 ON CONFLICT(occurrence_key) DO NOTHING`, p.asset, p.id, key, p.due, p.checklist, p.title, p.owner); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `WITH created AS (INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id)
 SELECT u.id,$1,'Persetujuan preventive maintenance',a.name||' ('||a.inventory_no||') · '||p.title||' · Jadwal '||$3::text||' · PIC belum ditugaskan','asset',a.id
 FROM assets a JOIN maintenance_plans p ON p.id=$4 JOIN users u ON u.active
 WHERE a.id=$2 AND wbl_maintenance_granted(u.id,a.id,'approve') AND p.requested_by IS DISTINCT FROM u.id
 ON CONFLICT(recipient_id,event_key) DO NOTHING RETURNING id) INSERT INTO email_deliveries(notification_id) SELECT id FROM created ON CONFLICT DO NOTHING`, "preventive:"+key, p.asset, p.due.Format("2006-01-02"), p.id); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE maintenance_plans SET next_due=next_due+$2::integer,next_due_km=CASE WHEN interval_km IS NOT NULL THEN next_due_km+interval_km*(1+((SELECT odometer_km FROM vehicles WHERE asset_id=maintenance_plans.asset_id)-next_due_km)/interval_km) END WHERE id=$1`, p.id, p.days); err != nil {
			return err
		}
	}
	if err = remindDeadlines(ctx, tx); err != nil {
		return err
	}
	if err = remindMaintenance(ctx, tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
