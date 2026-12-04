package worker

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/textproto"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type caughtEmail struct {
	from, recipient string
	data            []byte
}

// Only loopback SMTP is exposed; no TLS or AUTH is advertised by the catcher.
type deliverySMTPCatcher struct {
	listener                    net.Listener
	mu                          sync.Mutex
	connections                 map[net.Conn]bool
	accepted, rcpts, rejectRCPT int
	messages                    []caughtEmail
	dataReceived                chan struct{}
	releaseData                 chan struct{}
	releaseOnce                 sync.Once
	wg                          sync.WaitGroup
}

func newDeliverySMTPCatcher(t *testing.T, rejectRCPT int, holdData bool) *deliverySMTPCatcher {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &deliverySMTPCatcher{listener: listener, connections: map[net.Conn]bool{}, rejectRCPT: rejectRCPT, dataReceived: make(chan struct{}, 16)}
	if holdData {
		s.releaseData = make(chan struct{})
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.accepted++
			s.connections[conn] = true
			s.mu.Unlock()
			s.wg.Add(1)
			go s.serve(conn)
		}
	}()
	t.Cleanup(func() {
		s.release()
		_ = listener.Close()
		// Wait for Accept to stop before taking the final connection snapshot.
		s.mu.Lock()
		for conn := range s.connections {
			_ = conn.Close()
		}
		s.mu.Unlock()
		s.wg.Wait()
	})
	return s
}

func (s *deliverySMTPCatcher) release() {
	s.releaseOnce.Do(func() {
		if s.releaseData != nil {
			close(s.releaseData)
		}
	})
}

func (s *deliverySMTPCatcher) serve(conn net.Conn) {
	defer s.wg.Done()
	defer func() { _ = conn.Close(); s.mu.Lock(); delete(s.connections, conn); s.mu.Unlock() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	wire := textproto.NewConn(conn)
	if wire.PrintfLine("220 localhost test catcher") != nil {
		return
	}
	var from, recipient string
	for {
		line, err := wire.ReadLine()
		if err != nil {
			return
		}
		command := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
		reply := "250 OK"
		switch command {
		case "EHLO", "HELO":
			reply = "250 localhost"
		case "MAIL":
			from = strings.TrimPrefix(line, "MAIL FROM:")
		case "RCPT":
			s.mu.Lock()
			s.rcpts++
			reject := s.rejectRCPT > 0
			if reject {
				s.rejectRCPT--
			}
			s.mu.Unlock()
			if reject {
				reply = "451 4.3.0 temporary RCPT failure"
			} else {
				recipient = strings.TrimPrefix(line, "RCPT TO:")
			}
		case "DATA":
			if from == "" || recipient == "" {
				reply = "503 MAIL and RCPT required"
				break
			}
			if wire.PrintfLine("354 finish with a dot") != nil {
				return
			}
			data, err := wire.ReadDotBytes()
			if err != nil {
				return
			}
			s.dataReceived <- struct{}{}
			if s.releaseData != nil {
				<-s.releaseData
			}
			s.mu.Lock()
			s.messages = append(s.messages, caughtEmail{from: from, recipient: recipient, data: data})
			s.mu.Unlock()
		case "RSET":
			from, recipient = "", ""
		case "NOOP":
		case "QUIT":
			_ = wire.PrintfLine("221 bye")
			return
		default:
			reply = "502 unsupported test SMTP command"
		}
		if wire.PrintfLine("%s", reply) != nil {
			return
		}
	}
}

func (s *deliverySMTPCatcher) snapshot() ([]caughtEmail, int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]caughtEmail(nil), s.messages...), s.accepted, s.rcpts
}

func (s *deliverySMTPCatcher) configure(t *testing.T, allow string) {
	t.Helper()
	host, port, err := net.SplitHostPort(s.listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMTP_HOST", host)
	t.Setenv("SMTP_PORT", port)
	t.Setenv("SMTP_FROM", "worker-test@example.invalid")
	t.Setenv("SMTP_USER", "")
	t.Setenv("SMTP_PASSWORD", "")
	t.Setenv("DEMO_EMAIL_ALLOWLIST", allow)
}

type emailDeliveryFixture struct{ user, report, notification, delivery, address, title, body string }

func newEmailDeliveryFixture(t *testing.T, ctx context.Context, db *pgxpool.Pool) emailDeliveryFixture {
	t.Helper()
	var f emailDeliveryFixture
	if err := db.QueryRow(ctx, `INSERT INTO users(email,password_hash,full_name,role) VALUES('email-test-'||gen_random_uuid()::text||'@example.invalid','not-a-login-hash','SMTP integration fixture','reporter') RETURNING id,email`).Scan(&f.user, &f.address); err != nil {
		t.Fatal(err)
	}
	// Register cleanup before inserting dependent rows so partial fixture failures are cleaned too.
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, q := range []string{
			`DELETE FROM email_delivery_attempts WHERE delivery_id IN (SELECT d.id FROM email_deliveries d JOIN notifications n ON n.id=d.notification_id WHERE n.recipient_id=$1)`,
			`DELETE FROM email_deliveries WHERE notification_id IN (SELECT id FROM notifications WHERE recipient_id=$1)`,
			`DELETE FROM notifications WHERE recipient_id=$1`,
			`DELETE FROM damage_reports WHERE reporter_id=$1`,
			`DELETE FROM users WHERE id=$1`,
		} {
			if _, err := db.Exec(cleanup, q, f.user); err != nil {
				t.Errorf("email fixture cleanup: %v", err)
			}
		}
	})
	if err := db.QueryRow(ctx, `INSERT INTO damage_reports(reporter_id,location_text,description,urgency,incident_type) VALUES($1,'SMTP test location','SMTP notification authorization fixture','rendah','other') RETURNING id`, f.user).Scan(&f.report); err != nil {
		t.Fatal(err)
	}
	f.title = "Delivery fixture " + f.user
	f.body = "Authorized notification body " + f.report + "\n.Line beginning with a dot survives SMTP.\nSecond line."
	if err := db.QueryRow(ctx, `INSERT INTO notifications(recipient_id,event_key,title,body,entity_type,entity_id) VALUES($1,'smtp-test:'||gen_random_uuid()::text,$2,$3,'report',$4) RETURNING id`, f.user, f.title, f.body, f.report).Scan(&f.notification); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO email_deliveries(notification_id) VALUES($1) RETURNING id`, f.notification).Scan(&f.delivery); err != nil {
		t.Fatal(err)
	}
	var authorized bool
	if err := db.QueryRow(ctx, `SELECT wbl_notification_allowed($1,$2)`, f.user, f.notification).Scan(&authorized); err != nil || !authorized {
		t.Fatalf("fixture must be authorized: authorized=%v err=%v", authorized, err)
	}
	return f
}

type expectedEmailAttempt struct {
	number  int
	outcome string
}

func assertEmailDelivery(t *testing.T, ctx context.Context, db *pgxpool.Pool, f emailDeliveryFixture, status string, attempts int, want []expectedEmailAttempt) {
	t.Helper()
	var got string
	var count int
	var released bool
	if err := db.QueryRow(ctx, `SELECT status,attempts,lease_token IS NULL AND lease_until IS NULL FROM email_deliveries WHERE id=$1`, f.delivery).Scan(&got, &count, &released); err != nil {
		t.Fatal(err)
	}
	if got != status || count != attempts || !released {
		t.Fatalf("delivery status=%s attempts=%d leaseReleased=%v; want %s/%d/released", got, count, released, status, attempts)
	}
	rows, err := db.Query(ctx, `SELECT attempt,outcome,error FROM email_delivery_attempts WHERE delivery_id=$1 ORDER BY attempt`, f.delivery)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var found []expectedEmailAttempt
	for rows.Next() {
		var a expectedEmailAttempt
		var reason *string
		if err := rows.Scan(&a.number, &a.outcome, &reason); err != nil {
			t.Fatal(err)
		}
		found = append(found, a)
		if a.outcome == "sent" && reason != nil {
			t.Errorf("successful attempt retained error %q", *reason)
		}
		if a.outcome != "sent" && (reason == nil || *reason == "") {
			t.Error("unsuccessful attempt lost its reason")
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(found) != fmt.Sprint(want) {
		t.Fatalf("attempt journal=%v, want %v", found, want)
	}
	var last *string
	if err := db.QueryRow(ctx, `SELECT last_error FROM email_deliveries WHERE id=$1`, f.delivery).Scan(&last); err != nil {
		t.Fatal(err)
	}
	if status == "sent" && last != nil {
		t.Errorf("sent delivery retained last_error %q", *last)
	}
	if status != "sent" && (last == nil || *last == "") {
		t.Error("unsuccessful delivery lost last_error")
	}
}

func assertCaughtEmail(t *testing.T, s *deliverySMTPCatcher, f emailDeliveryFixture) {
	t.Helper()
	messages, _, _ := s.snapshot()
	if len(messages) != 1 {
		t.Fatalf("accepted %d SMTP messages, want exactly 1", len(messages))
	}
	got := messages[0]
	if got.from != "<worker-test@example.invalid>" || got.recipient != "<"+f.address+">" {
		t.Errorf("wrong SMTP envelope: from=%q recipient=%q", got.from, got.recipient)
	}
	message, err := mail.ReadMessage(strings.NewReader(string(got.data)))
	if err != nil {
		t.Fatal(err)
	}
	if message.Header.Get("To") != f.address || message.Header.Get("Subject") != f.title || message.Header.Get("From") != "worker-test@example.invalid" {
		t.Errorf("unexpected message headers: %v", message.Header)
	}
	body, err := io.ReadAll(message.Body)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSuffix(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n") != f.body {
		t.Errorf("message body=%q, want %q", body, f.body)
	}
}

func TestEmailDeliveryPostgres(t *testing.T) {
	dsn := os.Getenv("DISPOSAL_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL via DISPOSAL_TEST_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	// SendPending drains a global queue. Lock existing rows so SKIP LOCKED leaves them untouched.
	guard, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer guard.Rollback(context.Background())
	rows, err := guard.Query(ctx, `SELECT id,status='sending' AND attempts>=5 AND lease_until<now() FROM email_deliveries FOR UPDATE NOWAIT`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		var finalExpired bool
		if err := rows.Scan(&id, &finalExpired); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		if finalExpired {
			rows.Close()
			t.Fatal("disposable test database contains an unrelated expired final lease; its global sweep cannot be isolated by SKIP LOCKED")
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	run := func(t *testing.T) {
		t.Helper()
		if err := SendPending(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("authorized_recipient_receives", func(t *testing.T) {
		f := newEmailDeliveryFixture(t, ctx, db)
		s := newDeliverySMTPCatcher(t, 0, false)
		s.configure(t, "  "+strings.ToUpper(f.address)+"  ")
		run(t)
		assertEmailDelivery(t, ctx, db, f, "sent", 1, []expectedEmailAttempt{{1, "sent"}})
		assertCaughtEmail(t, s, f)
	})
	t.Run("outside_allowlist_skipped_without_SMTP", func(t *testing.T) {
		f := newEmailDeliveryFixture(t, ctx, db)
		s := newDeliverySMTPCatcher(t, 0, false)
		s.configure(t, "somebody-else@example.invalid")
		run(t)
		assertEmailDelivery(t, ctx, db, f, "skipped", 1, []expectedEmailAttempt{{1, "skipped"}})
		if messages, connections, rcpts := s.snapshot(); len(messages) != 0 || connections != 0 || rcpts != 0 {
			t.Fatalf("excluded recipient reached SMTP: messages=%d connections=%d rcpts=%d", len(messages), connections, rcpts)
		}
	})
	t.Run("recipient_loses_authorization_before_send", func(t *testing.T) {
		owner := newEmailDeliveryFixture(t, ctx, db)
		f := newEmailDeliveryFixture(t, ctx, db)
		s := newDeliverySMTPCatcher(t, 0, false)
		s.configure(t, f.address)
		// Transfer report ownership after queuing the notification; the former reporter is no longer authorized.
		if _, err := db.Exec(ctx, `UPDATE damage_reports SET reporter_id=$2 WHERE id=$1`, f.report, owner.user); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := db.Exec(context.Background(), `DELETE FROM damage_reports WHERE id=$1`, f.report); err != nil {
				t.Error(err)
			}
		})
		run(t)
		assertEmailDelivery(t, ctx, db, f, "skipped", 1, []expectedEmailAttempt{{1, "skipped"}})
		if _, connections, _ := s.snapshot(); connections != 0 {
			t.Fatalf("revoked recipient reached SMTP: %d connections", connections)
		}
	})
	t.Run("failed_RCPT_retries_then_sends", func(t *testing.T) {
		f := newEmailDeliveryFixture(t, ctx, db)
		s := newDeliverySMTPCatcher(t, 1, false)
		s.configure(t, f.address)
		run(t)
		assertEmailDelivery(t, ctx, db, f, "pending", 1, []expectedEmailAttempt{{1, "pending"}})
		var backoff bool
		var last string
		if err := db.QueryRow(ctx, `SELECT next_attempt_at>now()+interval '1 minute',last_error FROM email_deliveries WHERE id=$1`, f.delivery).Scan(&backoff, &last); err != nil {
			t.Fatal(err)
		}
		if !backoff || !strings.Contains(last, "451") {
			t.Fatalf("RCPT failure lost backoff/reason: backoff=%v error=%q", backoff, last)
		}
		run(t)
		if messages, _, rcpts := s.snapshot(); len(messages) != 0 || rcpts != 1 {
			t.Fatalf("retried before due: messages=%d rcpts=%d", len(messages), rcpts)
		}
		if _, err := db.Exec(ctx, `UPDATE email_deliveries SET next_attempt_at=now()-interval '1 second' WHERE id=$1`, f.delivery); err != nil {
			t.Fatal(err)
		}
		run(t)
		assertEmailDelivery(t, ctx, db, f, "sent", 2, []expectedEmailAttempt{{1, "pending"}, {2, "sent"}})
		assertCaughtEmail(t, s, f)
		if _, _, rcpts := s.snapshot(); rcpts != 2 {
			t.Fatalf("RCPT attempts=%d, want 2", rcpts)
		}
	})
	t.Run("concurrent_claim_has_no_duplicate", func(t *testing.T) {
		f := newEmailDeliveryFixture(t, ctx, db)
		s := newDeliverySMTPCatcher(t, 0, true)
		s.configure(t, f.address)
		first := make(chan error, 1)
		go func() { first <- SendPending(ctx, db) }()
		select {
		case <-s.dataReceived:
		case err := <-first:
			t.Fatalf("first worker ended before DATA: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		var leased bool
		if err := db.QueryRow(ctx, `SELECT status='sending' AND attempts=1 AND lease_token IS NOT NULL AND lease_until>now() FROM email_deliveries WHERE id=$1`, f.delivery).Scan(&leased); err != nil || !leased {
			t.Fatalf("first worker did not hold a live lease: %v %v", leased, err)
		}
		second := make(chan error, 1)
		go func() { second <- SendPending(ctx, db) }()
		// Keep the first SMTP transaction in flight until the competing claimer has finished.
		select {
		case err := <-second:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		if _, connections, rcpts := s.snapshot(); connections != 1 || rcpts != 1 {
			t.Fatalf("competing worker duplicated SMTP: connections=%d rcpts=%d", connections, rcpts)
		}
		s.release()
		select {
		case err := <-first:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		assertEmailDelivery(t, ctx, db, f, "sent", 1, []expectedEmailAttempt{{1, "sent"}})
		assertCaughtEmail(t, s, f)
	})
	t.Run("expired_lease_recovered", func(t *testing.T) {
		f := newEmailDeliveryFixture(t, ctx, db)
		s := newDeliverySMTPCatcher(t, 0, false)
		s.configure(t, f.address)
		if _, err := db.Exec(ctx, `UPDATE email_deliveries SET status='sending',attempts=1,lease_token=gen_random_uuid(),lease_until=now()-interval '1 minute',next_attempt_at=now()+interval '1 day' WHERE id=$1`, f.delivery); err != nil {
			t.Fatal(err)
		}
		run(t)
		assertEmailDelivery(t, ctx, db, f, "sent", 2, []expectedEmailAttempt{{2, "sent"}})
		assertCaughtEmail(t, s, f)
	})
	t.Run("expired_final_lease_fails_without_SMTP", func(t *testing.T) {
		f := newEmailDeliveryFixture(t, ctx, db)
		s := newDeliverySMTPCatcher(t, 0, false)
		s.configure(t, f.address)
		if _, err := db.Exec(ctx, `UPDATE email_deliveries SET status='sending',attempts=5,lease_token=gen_random_uuid(),lease_until=now()-interval '1 minute' WHERE id=$1`, f.delivery); err != nil {
			t.Fatal(err)
		}
		run(t)
		assertEmailDelivery(t, ctx, db, f, "failed", 5, nil)
		if _, connections, _ := s.snapshot(); connections != 0 {
			t.Fatalf("final exhausted lease retried SMTP: %d connections", connections)
		}
	})
}
