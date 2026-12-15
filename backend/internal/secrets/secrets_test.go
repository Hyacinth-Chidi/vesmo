package secrets

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/dbtest"
)

func newKey(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b)
}

func newStore(t *testing.T) (*Store, *pgxpool.Pool, string) {
	t.Helper()
	pool := dbtest.New(t)
	key := newKey(t, 32)
	s, err := New(pool, key)
	if err != nil {
		t.Fatal(err)
	}
	return s, pool, key
}

func TestSetGetRoundTrip(t *testing.T) {
	s, _, _ := newStore(t)
	ctx := context.Background()
	if err := s.Set(ctx, FiveSimAPIKey, "abcdef123456", "admin"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, FiveSimAPIKey)
	if err != nil || got != "abcdef123456" {
		t.Fatalf("got %q, %v", got, err)
	}
	if err := s.Set(ctx, FiveSimAPIKey, "", "admin"); err == nil {
		t.Fatal("empty value should be rejected")
	}
}

func TestCiphertextHasNoPlaintext(t *testing.T) {
	s, pool, _ := newStore(t)
	ctx := context.Background()
	v := "super-secret-value-xyz"
	if err := s.Set(ctx, "k", v, "admin"); err != nil {
		t.Fatal(err)
	}
	var ct []byte
	if err := pool.QueryRow(ctx, `SELECT ciphertext FROM secrets WHERE name='k'`).Scan(&ct); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ct, []byte(v)) {
		t.Fatal("ciphertext contains plaintext")
	}
}

func TestWrongKeyCannotDecrypt(t *testing.T) {
	s, pool, _ := newStore(t)
	ctx := context.Background()
	if err := s.Set(ctx, "k", "value1234", "admin"); err != nil {
		t.Fatal(err)
	}
	s2, err := New(pool, newKey(t, 32))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s2.Get(ctx, "k"); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("want ErrDecrypt, got %v", err)
	}
}

func TestCiphertextBoundToName(t *testing.T) {
	s, pool, key := newStore(t)
	ctx := context.Background()
	if err := s.Set(ctx, "a", "value-a-1234", "admin"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(ctx, "b", "value-b-5678", "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE secrets SET nonce=a.nonce, ciphertext=a.ciphertext FROM secrets a WHERE a.name='a' AND secrets.name='b'`); err != nil {
		t.Fatal(err)
	}
	s2, err := New(pool, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s2.Get(ctx, "b"); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("want ErrDecrypt, got %v", err)
	}
}

func TestGetNotSet(t *testing.T) {
	s, _, _ := newStore(t)
	if _, err := s.Get(context.Background(), "nope"); !errors.Is(err, ErrNotSet) {
		t.Fatalf("want ErrNotSet, got %v", err)
	}
}

func TestMasked(t *testing.T) {
	s, _, _ := newStore(t)
	ctx := context.Background()
	if err := s.Set(ctx, "k", "abcdef123456", "admin"); err != nil {
		t.Fatal(err)
	}
	m, at, err := s.Masked(ctx, "k")
	if err != nil || m != "••••3456" || at.IsZero() {
		t.Fatalf("got %q %v %v", m, at, err)
	}
	if _, _, err := s.Masked(ctx, "nope"); !errors.Is(err, ErrNotSet) {
		t.Fatalf("want ErrNotSet, got %v", err)
	}
}

func TestBadEncryptionKey(t *testing.T) {
	pool := dbtest.New(t)
	if _, err := New(pool, newKey(t, 16)); !errors.Is(err, ErrBadEncryptionKey) {
		t.Fatalf("want ErrBadEncryptionKey, got %v", err)
	}
	if _, err := New(pool, "!!notbase64"); !errors.Is(err, ErrBadEncryptionKey) {
		t.Fatalf("want ErrBadEncryptionKey, got %v", err)
	}
}

func TestSetInvalidatesCache(t *testing.T) {
	s, _, _ := newStore(t)
	ctx := context.Background()
	if err := s.Set(ctx, "k", "first-value", "admin"); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Get(ctx, "k"); err != nil || v != "first-value" {
		t.Fatalf("got %q, %v", v, err)
	}
	if err := s.Set(ctx, "k", "second-value", "admin"); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Get(ctx, "k"); err != nil || v != "second-value" {
		t.Fatalf("got %q, %v", v, err)
	}
	if err := s.Delete(ctx, "k"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "k"); !errors.Is(err, ErrNotSet) {
		t.Fatalf("want ErrNotSet after delete, got %v", err)
	}
}

func TestCacheServesThenExpires(t *testing.T) {
	_, pool, key := newStore(t)
	ctx := context.Background()
	s1, err := New(pool, key)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := New(pool, key)
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Now()
	s1.now = func() time.Time { return clock }
	if err := s2.Set(ctx, "k", "value-one", "admin"); err != nil {
		t.Fatal(err)
	}
	if v, err := s1.Get(ctx, "k"); err != nil || v != "value-one" {
		t.Fatalf("got %q, %v", v, err)
	}
	if err := s2.Set(ctx, "k", "value-two", "admin"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s1.Get(ctx, "k"); v != "value-one" {
		t.Fatalf("cache should serve old value, got %q", v)
	}
	clock = clock.Add(29 * time.Second)
	if v, _ := s1.Get(ctx, "k"); v != "value-one" {
		t.Fatalf("before TTL should still be cached, got %q", v)
	}
	clock = clock.Add(2 * time.Second)
	if v, err := s1.Get(ctx, "k"); err != nil || v != "value-two" {
		t.Fatalf("after TTL want value-two, got %q, %v", v, err)
	}
}

func TestSetRejectsShortAPIKeys(t *testing.T) {
	s, pool, _ := newStore(t)
	ctx := context.Background()
	for _, name := range []string{FiveSimAPIKey, KorapaySecretKey} {
		if err := s.Set(ctx, name, "1234567", "admin"); !errors.Is(err, ErrValueTooShort) {
			t.Fatalf("%s: want ErrValueTooShort, got %v", name, err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM secrets`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("nothing should be stored, n=%d err=%v", n, err)
	}
	if err := s.Set(ctx, FiveSimAPIKey, "12345678", "admin"); err != nil {
		t.Fatal(err)
	}
	if m, _, err := s.Masked(ctx, FiveSimAPIKey); err != nil || m != "••••5678" {
		t.Fatalf("got %q, %v", m, err)
	}
}

// SMTP settings and the like are often short ("ada", "smtp.x.io"): only
// API keys have a minimum length.
func TestSetAcceptsShortOtherValues(t *testing.T) {
	s, _, _ := newStore(t)
	ctx := context.Background()
	for name, v := range map[string]string{"smtp_user": "ada", "smtp_host": "mx.io", "smtp_pass": "pw1", "k": "x"} {
		if err := s.Set(ctx, name, v, "admin"); err != nil {
			t.Fatalf("%s=%q refused: %v", name, v, err)
		}
		if got, err := s.Get(ctx, name); err != nil || got != v {
			t.Fatalf("%s read back %q, %v", name, got, err)
		}
	}
	if err := s.Set(ctx, "smtp_user", "", "admin"); err == nil {
		t.Fatal("empty value accepted")
	}
}
