package notify

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/dbtest"
)

type capMail struct {
	mu   sync.Mutex
	sent []string // "to|subject"
	err  error
}

func (m *capMail) Send(_ context.Context, to, subject, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.sent = append(m.sent, to+"|"+subject)
	return nil
}

type alertEnv struct {
	pool  *pgxpool.Pool
	a     *DBAlerter
	mail  *capMail
	now   time.Time
	owner string
}

func newAlertEnv(t *testing.T) *alertEnv {
	t.Helper()
	e := &alertEnv{pool: dbtest.New(t), mail: &capMail{}, now: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), owner: "owner@x.com"}
	e.a = &DBAlerter{DB: e.pool, Mail: e.mail,
		OwnerEmail: func(context.Context) (string, error) { return e.owner, nil },
		Now:        func() time.Time { return e.now }}
	return e
}

func (e *alertEnv) row(t *testing.T, key string) (count int, open int) {
	t.Helper()
	if err := e.pool.QueryRow(context.Background(),
		`SELECT COALESCE(sum(count) FILTER (WHERE resolved_at IS NULL), 0), count(*) FILTER (WHERE resolved_at IS NULL)
		   FROM alerts WHERE key=$1`, key).Scan(&count, &open); err != nil {
		t.Fatal(err)
	}
	return
}

func TestAlertRecordsAndEmailsOnce(t *testing.T) {
	e := newAlertEnv(t)
	ctx := context.Background()
	if err := e.a.Alert(ctx, "fivesim-balance", "low"); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(5 * time.Minute)
	if err := e.a.Alert(ctx, "fivesim-balance", "still low"); err != nil {
		t.Fatal(err)
	}
	if c, open := e.row(t, "fivesim-balance"); c != 2 || open != 1 {
		t.Fatalf("count=%d open=%d", c, open)
	}
	if len(e.mail.sent) != 1 || e.mail.sent[0] != "owner@x.com|Vesmo alert: fivesim-balance" {
		t.Fatalf("sent = %v", e.mail.sent)
	}
}

// A persistent fault (a low 5SIM balance, say) emails once, then at most
// once a day while it lasts; the dashboard shows it live in between.
func TestAlertEmailsAtMostOncePerDay(t *testing.T) {
	e := newAlertEnv(t)
	ctx := context.Background()
	start := e.now
	_ = e.a.Alert(ctx, "k", "m")
	for _, after := range []time.Duration{31 * time.Minute, 6 * time.Hour, 23*time.Hour + 59*time.Minute} {
		e.now = start.Add(after)
		_ = e.a.Alert(ctx, "k", "m")
	}
	if len(e.mail.sent) != 1 {
		t.Fatalf("within a day: sent = %v, want 1", e.mail.sent)
	}
	e.now = start.Add(24*time.Hour + time.Minute)
	_ = e.a.Alert(ctx, "k", "m")
	if len(e.mail.sent) != 2 {
		t.Fatalf("after a day: sent = %v, want 2", e.mail.sent)
	}
}

// Resolving an alert that comes straight back must not restart the emails.
func TestResolvingDoesNotRestartTheEmails(t *testing.T) {
	e := newAlertEnv(t)
	ctx := context.Background()
	start := e.now
	_ = e.a.Alert(ctx, "fivesim-low-balance", "low")
	if err := ResolveKey(ctx, e.pool, "fivesim-low-balance"); err != nil {
		t.Fatal(err)
	}
	e.now = start.Add(10 * time.Minute)
	_ = e.a.Alert(ctx, "fivesim-low-balance", "low again")
	if len(e.mail.sent) != 1 {
		t.Fatalf("sent = %v: a reopened alert within a day must not email", e.mail.sent)
	}
	if _, open := e.row(t, "fivesim-low-balance"); open != 1 {
		t.Fatalf("the reopened alert is still shown: open=%d", open)
	}
	e.now = start.Add(24*time.Hour + time.Minute)
	_ = e.a.Alert(ctx, "fivesim-low-balance", "still low")
	if len(e.mail.sent) != 2 {
		t.Fatalf("after a day: sent = %v, want 2", e.mail.sent)
	}
}

func TestResolveKeyClosesOnlyThatKey(t *testing.T) {
	e := newAlertEnv(t)
	ctx := context.Background()
	_ = e.a.Alert(ctx, "a", "m")
	_ = e.a.Alert(ctx, "b", "m")
	if err := ResolveKey(ctx, e.pool, "a"); err != nil {
		t.Fatal(err)
	}
	if _, open := e.row(t, "a"); open != 0 {
		t.Fatalf("a still open")
	}
	if _, open := e.row(t, "b"); open != 1 {
		t.Fatalf("b was closed too")
	}
	if err := ResolveKey(ctx, e.pool, "none"); err != nil {
		t.Fatalf("closing a key with nothing open: %v", err)
	}
}

func TestAlertWithoutOwnerEmailStillRecords(t *testing.T) {
	e := newAlertEnv(t)
	e.owner = ""
	if err := e.a.Alert(context.Background(), "k", "m"); err != nil {
		t.Fatal(err)
	}
	if c, _ := e.row(t, "k"); c != 1 || len(e.mail.sent) != 0 {
		t.Fatalf("count=%d sent=%v", c, e.mail.sent)
	}
}

func TestAlertSendFailureRetriesNextTime(t *testing.T) {
	e := newAlertEnv(t)
	ctx := context.Background()
	e.mail.err = errors.New("smtp down")
	_ = e.a.Alert(ctx, "k", "m")
	e.mail.err = nil
	e.now = e.now.Add(time.Minute)
	_ = e.a.Alert(ctx, "k", "m")
	if len(e.mail.sent) != 1 {
		t.Fatalf("sent = %v (a failed email must be retried)", e.mail.sent)
	}
}

func TestResolvedAlertReopens(t *testing.T) {
	e := newAlertEnv(t)
	ctx := context.Background()
	_ = e.a.Alert(ctx, "k", "m")
	var id int64
	if err := e.pool.QueryRow(ctx, `SELECT id FROM alerts WHERE key='k'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := ResolveAlert(ctx, e.pool, id); err != nil {
		t.Fatal(err)
	}
	_ = e.a.Alert(ctx, "k", "again")
	var total int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM alerts WHERE key='k'`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if _, open := e.row(t, "k"); total != 2 || open != 1 {
		t.Fatalf("total=%d open=%d", total, open)
	}
}
