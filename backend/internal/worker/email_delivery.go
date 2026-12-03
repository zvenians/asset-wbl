package worker

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"time"
)

func SendPending(ctx context.Context, db *pgxpool.Pool) error {
	host, port := os.Getenv("SMTP_HOST"), os.Getenv("SMTP_PORT")
	allow := strings.Split(strings.ToLower(os.Getenv("DEMO_EMAIL_ALLOWLIST")), ",")
	if host == "" || port == "" || len(allow) == 0 || strings.TrimSpace(allow[0]) == "" {
		return nil
	}
	if _, err := db.Exec(ctx, `UPDATE email_deliveries SET status='failed',last_error='lease expired after final attempt',lease_token=NULL,lease_until=NULL WHERE status='sending' AND lease_until<now() AND attempts>=5`); err != nil {
		return err
	}
	for range 20 {
		if err := ctx.Err(); err != nil {
			return err
		}
		var id, lease, address, title, body string
		var attempt int
		var active, authorized bool
		err := db.QueryRow(ctx, `WITH candidate AS (
 SELECT id FROM email_deliveries WHERE attempts<5 AND ((status='pending' AND next_attempt_at<=now()) OR (status='sending' AND lease_until<now())) ORDER BY next_attempt_at,id FOR UPDATE SKIP LOCKED LIMIT 1
 ), claimed AS (UPDATE email_deliveries d SET status='sending',lease_token=gen_random_uuid(),lease_until=now()+interval '2 minutes',attempts=attempts+1 FROM candidate c WHERE d.id=c.id RETURNING d.*)
 SELECT c.id,c.lease_token,c.attempts,u.email,n.title,n.body,u.active,wbl_notification_allowed(u.id,n.id) FROM claimed c JOIN notifications n ON n.id=c.notification_id JOIN users u ON u.id=n.recipient_id`).Scan(&id, &lease, &attempt, &address, &title, &body, &active, &authorized)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		permitted := false
		for _, allowed := range allow {
			if strings.TrimSpace(allowed) == strings.ToLower(address) {
				permitted = true
			}
		}
		outcome, lastError := "sent", ""
		if !active || !permitted || !authorized {
			outcome = "skipped"
			lastError = "recipient inactive, no longer authorized or outside demo allowlist"
		} else if err = sendSMTP(ctx, host, port, address, title, body); err != nil {
			outcome = "pending"
			if attempt >= 5 {
				outcome = "failed"
			}
			lastError = err.Error()
			if password := os.Getenv("SMTP_PASSWORD"); password != "" {
				lastError = strings.ReplaceAll(lastError, password, "[redacted]")
			}
		}
		_, err = db.Exec(ctx, `WITH finished AS (UPDATE email_deliveries SET status=$3,last_error=nullif($4,''),lease_token=NULL,lease_until=NULL,next_attempt_at=now()+interval '1 minute'*power(2,least(attempts,6)) WHERE id=$1 AND lease_token=$2 AND status='sending' RETURNING id,attempts)
 INSERT INTO email_delivery_attempts(delivery_id,attempt,outcome,error) SELECT id,attempts,$3,nullif($4,'') FROM finished`, id, lease, outcome, lastError)
		if err != nil {
			return err
		}
	}
	return nil
}

func sendSMTP(ctx context.Context, host, port, address, title, body string) error {
	from := os.Getenv("SMTP_FROM")
	if from == "" {
		from = "wbl-demo@localhost"
	}
	if _, err := mail.ParseAddress(address); err != nil {
		return errors.New("invalid recipient address")
	}
	if _, err := mail.ParseAddress(from); err != nil {
		return errors.New("invalid sender address")
	}
	connection, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 10*time.Second)
	if err != nil {
		return err
	}
	defer connection.Close()
	deadline := time.Now().Add(30 * time.Second)
	if limit, ok := ctx.Deadline(); ok && limit.Before(deadline) {
		deadline = limit
	}
	if err = connection.SetDeadline(deadline); err != nil {
		return err
	}
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err = client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if user := os.Getenv("SMTP_USER"); user != "" {
		if err = client.Auth(smtp.PlainAuth("", user, os.Getenv("SMTP_PASSWORD"), host)); err != nil {
			return err
		}
	}
	if err = client.Mail(from); err != nil {
		return err
	}
	if err = client.Rcpt(address); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	title = strings.NewReplacer("\r", " ", "\n", " ").Replace(title)
	if _, err = fmt.Fprintf(writer, "From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", from, address, title, body); err != nil {
		return err
	}
	if err = writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}
