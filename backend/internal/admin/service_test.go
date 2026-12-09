package admin

import (
	"context"
	"encoding/base32"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"vesmo/internal/dbtest"
	"vesmo/internal/secrets"
)

type env struct {
	svc  *Service
	pool *pgxpool.Pool
	now  time.Time
	raw  []byte
}

const pw = "correct horse battery"

func setup(t *testing.T) *env {
	t.Helper()
	pool := dbtest.New(t)
	sec, err := secrets.New(pool, "a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U=")
	if err != nil {
		t.Fatal(err)
	}
	e := &env{pool: pool, now: time.Date(2026, 12, 9, 12, 0, 10, 0, time.UTC)}
	e.svc = &Service{DB: pool, Secrets: sec, Now: func() time.Time { return e.now }, BcryptCost: bcrypt.MinCost}
	uri, err := e.svc.Create(context.Background(), "Owner@X.io", pw)
	if err != nil {
		t.Fatal(err)
	}
	e.raw = secretFromURI(t, uri)
	return e
}

func secretFromURI(t *testing.T, uri string) []byte {
	t.Helper()
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(u.Query().Get("secret"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (e *env) code() string { return TOTPCode(e.raw, e.now.Unix()/30) }

func TestCreateRules(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.svc.Create(ctx, "owner@x.io", pw); !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := e.svc.Create(ctx, "b@x.io", "short"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("weak: %v", err)
	}
	if _, err := e.svc.Create(ctx, "not-an-email", pw); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("email: %v", err)
	}
}

func TestLoginSuccess(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	s, err := e.svc.Login(ctx, " OWNER@x.io ", pw, e.code(), "203.0.113.9")
	if err != nil || s.Token == "" || !s.ExpiresAt.Equal(e.now.Add(12*time.Hour)) {
		t.Fatalf("Login = %+v, %v", s, err)
	}
	id, err := e.svc.Authenticate(ctx, s.Token)
	if err != nil || id != s.AdminID {
		t.Fatalf("Authenticate = %d, %v", id, err)
	}
	if err := e.svc.Logout(ctx, s.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Authenticate(ctx, s.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("after logout: %v", err)
	}
}

func TestLoginWrongFactors(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.svc.Login(ctx, "owner@x.io", "wrong password!", e.code(), ""); !errors.Is(err, ErrBadLogin) {
		t.Fatalf("bad password: %v", err)
	}
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, "000000", ""); !errors.Is(err, ErrBadLogin) {
		t.Fatalf("bad code: %v", err)
	}
	if _, err := e.svc.Login(ctx, "nobody@x.io", pw, e.code(), ""); !errors.Is(err, ErrBadLogin) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestLoginAcceptsAdjacentStep(t *testing.T) {
	e := setup(t)
	prev := TOTPCode(e.raw, e.now.Unix()/30-1)
	if _, err := e.svc.Login(context.Background(), "owner@x.io", pw, prev, ""); err != nil {
		t.Fatalf("previous step code refused: %v", err)
	}
}

func TestTOTPReplayRefused(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	c := e.code()
	s, err := e.svc.Login(ctx, "owner@x.io", pw, c, "")
	if err != nil {
		t.Fatal(err)
	}
	_ = e.svc.Logout(ctx, s.Token)
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, c, ""); !errors.Is(err, ErrBadLogin) {
		t.Fatalf("replayed code: %v", err)
	}
	e.now = e.now.Add(30 * time.Second)
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, e.code(), ""); err != nil {
		t.Fatalf("next step: %v", err)
	}
}

func TestLoginLockout(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if _, err := e.svc.Login(ctx, "owner@x.io", pw, "000000", ""); !errors.Is(err, ErrBadLogin) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, e.code(), ""); !errors.Is(err, ErrLocked) {
		t.Fatalf("6th attempt: %v", err)
	}
	e.now = e.now.Add(16 * time.Minute)
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, e.code(), ""); err != nil {
		t.Fatalf("after lock: %v", err)
	}
}

func TestDisabledAdminSessionRejected(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	s, err := e.svc.Login(ctx, "owner@x.io", pw, e.code(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Disable(ctx, "owner@x.io"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Authenticate(ctx, s.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("disabled session: %v", err)
	}
	e.now = e.now.Add(time.Minute)
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, e.code(), ""); !errors.Is(err, ErrBadLogin) {
		t.Fatalf("disabled login: %v", err)
	}
}

func TestSessionExpires(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	s, _ := e.svc.Login(ctx, "owner@x.io", pw, e.code(), "")
	e.now = e.now.Add(12*time.Hour + time.Minute)
	if _, err := e.svc.Authenticate(ctx, s.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expired: %v", err)
	}
}

func TestResetTOTP(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	s, _ := e.svc.Login(ctx, "owner@x.io", pw, e.code(), "")
	uri, err := e.svc.ResetTOTP(ctx, "owner@x.io")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Authenticate(ctx, s.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatal("session survived TOTP reset")
	}
	old := e.code()
	e.raw = secretFromURI(t, uri)
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, old, ""); old != e.code() && !errors.Is(err, ErrBadLogin) {
		t.Fatalf("old secret still works: %v", err)
	}
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, e.code(), ""); err != nil {
		t.Fatalf("new secret: %v", err)
	}
	if _, err := e.svc.ResetTOTP(ctx, "nobody@x.io"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestAudit(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	s, _ := e.svc.Login(ctx, "owner@x.io", pw, e.code(), "")
	if err := Audit(ctx, e.pool, s.AdminID, "settings.update", "settings", map[string]any{"fx": 1}, "203.0.113.9"); err != nil {
		t.Fatal(err)
	}
	if err := Audit(ctx, e.pool, 0, "system", "", nil, ""); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE (admin_id=$1 AND action='settings.update' AND detail->>'fx'='1' AND ip='203.0.113.9')
		OR (admin_id IS NULL AND detail = '{}'::jsonb)`, s.AdminID).Scan(&n); err != nil || n != 2 {
		t.Fatalf("audit rows = %d, %v", n, err)
	}
}
