package worker

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Run(ctx context.Context, db *pgxpool.Pool) error {
	if err:=ProcessDepreciation(ctx,db);err!=nil{return err}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT p.id,p.asset_id,p.next_due,p.interval_days,p.checklist
	FROM maintenance_plans p JOIN assets a ON a.id=p.asset_id
	WHERE p.active AND a.archived_at IS NULL AND p.next_due<=(now() AT TIME ZONE 'Asia/Makassar')::date
	AND p.interval_days IS NOT NULL FOR UPDATE OF p SKIP LOCKED`)
	if err != nil {
		return err
	}
	type plan struct {
		id, asset string
		due       time.Time
		days      int
		checklist []byte
	}
	plans := []plan{}
	for rows.Next() {
		var p plan
		if err := rows.Scan(&p.id, &p.asset, &p.due, &p.days, &p.checklist); err != nil {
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
		if _, err = tx.Exec(ctx, `INSERT INTO work_orders(asset_id,plan_id,occurrence_key,status,due_on,checklist) VALUES($1,$2,$3,'menunggu_persetujuan',$4,$5) ON CONFLICT(occurrence_key) DO NOTHING`, p.asset, p.id, key, p.due, p.checklist); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `WITH created AS (INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id)
 SELECT u.id,$1,'Persetujuan preventive maintenance',a.name||' ('||a.inventory_no||') · '||p.title||' · Jadwal '||$3::text||' · PIC belum ditugaskan','asset',a.id
 FROM assets a JOIN maintenance_plans p ON p.id=$4 JOIN users u ON u.active
 WHERE a.id=$2 AND wbl_maintenance_granted(u.id,a.id,'approve')
 ON CONFLICT(recipient_id,event_key) DO NOTHING RETURNING id) INSERT INTO email_deliveries(notification_id) SELECT id FROM created ON CONFLICT DO NOTHING`, "preventive:"+key, p.asset,p.due.Format("2006-01-02"),p.id); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE maintenance_plans SET next_due=next_due+$2::integer WHERE id=$1`, p.id, p.days); err != nil {
			return err
		}
	}
	// One reminder per recipient, deadline type, asset/document and due date.
	_, err = tx.Exec(ctx, `WITH deadlines AS (
   SELECT 'document' AS kind,d.id,d.expires_on AS due,'Dokumen mendekati jatuh tempo' AS title,
    d.title AS description,d.sensitivity='sensitive' AS restricted
   FROM documents d WHERE d.expires_on IS NOT NULL
   UNION ALL SELECT 'legal',r.id,r.deadline,'Batas pengurusan legalitas',a.inventory_no,true FROM property_legal_records r JOIN assets a ON a.id=r.asset_id WHERE r.deadline IS NOT NULL
   UNION ALL
   SELECT t.kind,v.asset_id,t.due,t.title,a.inventory_no,false
   FROM vehicles v JOIN assets a ON a.id=v.asset_id
   CROSS JOIN LATERAL (VALUES ('annual',v.annual_due,'Perpanjangan tahunan kendaraan'),
    ('five_year',v.five_year_due,'Perpanjangan lima tahunan kendaraan')) t(kind,due,title)
   WHERE a.archived_at IS NULL AND t.due IS NOT NULL
 ), created AS (
   INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id)
   SELECT u.id,'due:'||d.kind||':'||d.id::text||':'||d.due::text,d.title,d.description||' · '||d.due::text,
     CASE WHEN d.kind IN ('legal','document') THEN d.kind ELSE 'vehicle' END,d.id
   FROM deadlines d JOIN users u ON u.active AND (u.role='admin' OR (u.role='staff' AND NOT d.restricted))
   WHERE d.due BETWEEN (now() AT TIME ZONE 'Asia/Makassar')::date AND (now() AT TIME ZONE 'Asia/Makassar')::date+30
   ON CONFLICT(recipient_id,event_key) DO NOTHING RETURNING id
 ) INSERT INTO email_deliveries(notification_id) SELECT id FROM created ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func SendPending(ctx context.Context, db *pgxpool.Pool) error {
	host, port := os.Getenv("SMTP_HOST"), os.Getenv("SMTP_PORT")
	allow := strings.Split(strings.ToLower(os.Getenv("DEMO_EMAIL_ALLOWLIST")), ",")
	if host == "" || port == "" || len(allow) == 0 || allow[0] == "" {
		return nil
	}
	rows, err := db.Query(ctx, `SELECT d.id,u.email,n.title,n.body FROM email_deliveries d JOIN notifications n ON n.id=d.notification_id JOIN users u ON u.id=n.recipient_id WHERE d.status='pending' AND d.next_attempt_at<=now() ORDER BY d.next_attempt_at LIMIT 20`)
	if err != nil {
		return err
	}
	type email struct{ id, address, title, body string }
	items := []email{}
	for rows.Next() {
		var e email
		if err = rows.Scan(&e.id, &e.address, &e.title, &e.body); err != nil {
			rows.Close()
			return err
		}
		items = append(items, e)
	}
	rows.Close()
	for _, e := range items {
		allowed := false
		for _, address := range allow {
			if strings.TrimSpace(address) == strings.ToLower(e.address) {
				allowed = true
			}
		}
		if !allowed {
			if _, err = db.Exec(ctx, `UPDATE email_deliveries SET status='skipped',last_error='recipient not in demo allowlist' WHERE id=$1`, e.id); err != nil {
				return err
			}
			continue
		}
		from := os.Getenv("SMTP_FROM")
		if from == "" {
			from = "wbl-demo@localhost"
		}
		message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", from, e.address, e.title, e.body)
		var auth smtp.Auth
		if user := os.Getenv("SMTP_USER"); user != "" {
			auth = smtp.PlainAuth("", user, os.Getenv("SMTP_PASSWORD"), host)
		}
		sendErr := smtp.SendMail(net.JoinHostPort(host, port), auth, from, []string{e.address}, []byte(message))
		if sendErr != nil {
			_, err = db.Exec(ctx, `UPDATE email_deliveries SET attempts=attempts+1,last_error=$2,next_attempt_at=now()+interval '1 minute'*power(2,least(attempts,6)),status=CASE WHEN attempts>=4 THEN 'failed' ELSE 'pending' END WHERE id=$1`, e.id, sendErr.Error())
		} else {
			_, err = db.Exec(ctx, `UPDATE email_deliveries SET attempts=attempts+1,status='sent',last_error=NULL WHERE id=$1`, e.id)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
