package admin

import (
	"context"
	"encoding/base32"
	"errors"
	"strings"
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
	id   int64
}

const pw = "correct horse battery"

// setup creates owner@x.io (two-step off).
func setup(t *testing.T) *env {
	t.Helper()
	pool := dbtest.New(t)
	sec, err := secrets.New(pool, "a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U=")
	if err != nil {
		t.Fatal(err)
	}
	e := &env{pool: pool, now: time.Date(2026, 12, 9, 12, 0, 10, 0, time.UTC)}
	e.svc = &Service{DB: pool, Secrets: sec, Now: func() time.Time { return e.now }, BcryptCost: bcrypt.MinCost}
	if err := e.svc.Create(context.Background(), "Owner@X.io", pw); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT id FROM admins WHERE email='owner@x.io'`).Scan(&e.id); err != nil {
		t.Fatal(err)
	}
	return e
}

// setupOn is setup with two-step turned on, the clock moved past the
// confirming code's step.
func setupOn(t *testing.T) *env {
	t.Helper()
	e := setup(t)
	e.turnOn(t)
	return e
}

func (e *env) turnOn(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	key, uri, err := e.svc.SetUpTwoStep(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(uri, "secret="+key) {
		t.Fatalf("uri %q does not carry key %q", uri, key)
	}
	e.raw = secretFromKey(t, key)
	if err := e.svc.EnableTwoStep(ctx, e.id, e.code()); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(time.Minute)
}

func secretFromKey(t *testing.T, key string) []byte {
	t.Helper()
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (e *env) code() string { return TOTPCode(e.raw, e.now.Unix()/30) }

func (e *env) failed(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT failed_logins FROM admins WHERE id=$1`, e.id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateRules(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if err := e.svc.Create(ctx, "owner@x.io", pw); !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate: %v", err)
	}
	if err := e.svc.Create(ctx, "b@x.io", "7chars!"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("7 characters: %v", err)
	}
	if err := e.svc.Create(ctx, "c@x.io", "8chars!!"); err != nil {
		t.Fatalf("8 characters refused: %v", err)
	}
	if on, err := e.svc.TwoStepOn(ctx, e.id); err != nil || on {
		t.Fatalf("new admin two-step = %v, %v; want off", on, err)
	}
	if err := e.svc.Create(ctx, "not-an-email", pw); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("email: %v", err)
	}
}

func TestLoginSuccess(t *testing.T) {
	e := setupOn(t)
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
	e := setupOn(t)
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
	e := setupOn(t)
	prev := TOTPCode(e.raw, e.now.Unix()/30-1)
	if _, err := e.svc.Login(context.Background(), "owner@x.io", pw, prev, ""); err != nil {
		t.Fatalf("previous step code refused: %v", err)
	}
}

func TestTOTPReplayRefused(t *testing.T) {
	e := setupOn(t)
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
	e := setupOn(t)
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
	e := setupOn(t)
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
	e := setupOn(t)
	ctx := context.Background()
	s, _ := e.svc.Login(ctx, "owner@x.io", pw, e.code(), "")
	e.now = e.now.Add(12*time.Hour + time.Minute)
	if _, err := e.svc.Authenticate(ctx, s.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expired: %v", err)
	}
}

func TestResetTOTPTurnsOff(t *testing.T) {
	e := setupOn(t)
	ctx := context.Background()
	s, err := e.svc.Login(ctx, "owner@x.io", pw, e.code(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ResetTOTP(ctx, "owner@x.io"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Authenticate(ctx, s.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatal("session survived TOTP reset")
	}
	if on, _ := e.svc.TwoStepOn(ctx, e.id); on {
		t.Fatal("two-step still on after reset")
	}
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, "", ""); err != nil {
		t.Fatalf("password-only sign-in after reset: %v", err)
	}
	if err := e.svc.ResetTOTP(ctx, "nobody@x.io"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestLoginWithoutTwoStep(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	s, err := e.svc.Login(ctx, "owner@x.io", pw, "", "203.0.113.9")
	if err != nil || s.Token == "" {
		t.Fatalf("Login = %+v, %v", s, err)
	}
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, "123456", ""); err != nil {
		t.Fatalf("a stray code must be ignored when two-step is off: %v", err)
	}
	if _, err := e.svc.Login(ctx, "owner@x.io", "wrong password!", "", ""); !errors.Is(err, ErrBadLogin) {
		t.Fatalf("bad password: %v", err)
	}
}

func TestLoginCodeRequired(t *testing.T) {
	e := setupOn(t)
	ctx := context.Background()
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, "", ""); !errors.Is(err, ErrCodeRequired) {
		t.Fatalf("no code: %v", err)
	}
	if n := e.failed(t); n != 0 {
		t.Fatalf("a correct password without a code counted as a failure (%d)", n)
	}
	if _, err := e.svc.Login(ctx, "owner@x.io", "wrong password!", "", ""); !errors.Is(err, ErrBadLogin) {
		t.Fatalf("wrong password, no code: %v", err)
	}
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, e.code(), ""); err != nil {
		t.Fatalf("with code: %v", err)
	}
}

func TestTurnOnTwoStep(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	key, _, err := e.svc.SetUpTwoStep(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	if on, _ := e.svc.TwoStepOn(ctx, e.id); on {
		t.Fatal("on before confirming")
	}
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, "", ""); err != nil {
		t.Fatalf("an unconfirmed setup must not ask for a code: %v", err)
	}
	e.raw = secretFromKey(t, key)
	if err := e.svc.EnableTwoStep(ctx, e.id, "000000"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("wrong code: %v", err)
	}
	c := e.code()
	if err := e.svc.EnableTwoStep(ctx, e.id, c); err != nil {
		t.Fatalf("right code: %v", err)
	}
	if on, _ := e.svc.TwoStepOn(ctx, e.id); !on {
		t.Fatal("not on after confirming")
	}
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, c, ""); !errors.Is(err, ErrBadLogin) {
		t.Fatalf("the confirming code signed in again: %v", err)
	}
	e.now = e.now.Add(30 * time.Second)
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, e.code(), ""); err != nil {
		t.Fatalf("next code: %v", err)
	}
}

func TestEnableWithoutSetup(t *testing.T) {
	e := setup(t)
	if err := e.svc.EnableTwoStep(context.Background(), e.id, "123456"); !errors.Is(err, ErrNoSetup) {
		t.Fatalf("enable without setup: %v", err)
	}
}

func TestSetUpTwice(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	first, _, err := e.svc.SetUpTwoStep(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := e.svc.SetUpTwoStep(ctx, e.id)
	if err != nil || second == first {
		t.Fatalf("a second setup must start over with a new key: %v", err)
	}
	e.raw = secretFromKey(t, first)
	if err := e.svc.EnableTwoStep(ctx, e.id, e.code()); !errors.Is(err, ErrBadCode) {
		t.Fatalf("the replaced key still works: %v", err)
	}
	e.turnOn(t)
	if _, _, err := e.svc.SetUpTwoStep(ctx, e.id); !errors.Is(err, ErrTwoStepOn) {
		t.Fatalf("setup while on: %v", err)
	}
}

func TestTurnOffTwoStep(t *testing.T) {
	e := setupOn(t)
	ctx := context.Background()
	if err := e.svc.DisableTwoStep(ctx, e.id, "000000"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("wrong code: %v", err)
	}
	if err := e.svc.DisableTwoStep(ctx, e.id, e.code()); err != nil {
		t.Fatalf("right code: %v", err)
	}
	if on, _ := e.svc.TwoStepOn(ctx, e.id); on {
		t.Fatal("still on")
	}
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, "", ""); err != nil {
		t.Fatalf("password-only sign-in: %v", err)
	}
	if err := e.svc.DisableTwoStep(ctx, e.id, e.code()); !errors.Is(err, ErrTwoStepOff) {
		t.Fatalf("turn off twice: %v", err)
	}
}

func TestTwoStepCodeGuessesLock(t *testing.T) {
	e := setupOn(t)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if err := e.svc.DisableTwoStep(ctx, e.id, "000000"); !errors.Is(err, ErrBadCode) {
			t.Fatalf("guess %d: %v", i, err)
		}
	}
	if err := e.svc.DisableTwoStep(ctx, e.id, e.code()); !errors.Is(err, ErrLocked) {
		t.Fatalf("6th try: %v", err)
	}
	if _, err := e.svc.Login(ctx, "owner@x.io", pw, e.code(), ""); !errors.Is(err, ErrLocked) {
		t.Fatalf("sign-in while locked: %v", err)
	}
}

func TestAudit(t *testing.T) {
	e := setupOn(t)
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
