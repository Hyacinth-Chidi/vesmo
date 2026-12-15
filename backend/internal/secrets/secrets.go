// Package secrets stores provider API keys in the database, AES-256-GCM encrypted.
// Values are never logged or included in errors.
package secrets

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// FiveSimAPIKey is the secret name of the 5SIM API key.
const FiveSimAPIKey = "fivesim_api_key"

var randRead = rand.Read

const cacheTTL = 30 * time.Second

// minLen is the shortest value accepted for API keys: shorter is a paste
// mistake. Other values (SMTP user or host, say) only must not be empty.
var minLen = map[string]int{FiveSimAPIKey: 8, KorapaySecretKey: 8}

var (
	ErrNotSet           = errors.New("secrets: not set")
	ErrBadEncryptionKey = errors.New("secrets: encryption key must be base64 of exactly 32 bytes")
	ErrDecrypt          = errors.New("secrets: decrypt failed")
	ErrValueTooShort    = errors.New("secrets: value too short (min 8 characters)")
)

type cacheEntry struct {
	value   string
	expires time.Time
}

// Store reads and writes encrypted secrets.
type Store struct {
	db   *pgxpool.Pool
	aead cipher.AEAD
	now  func() time.Time

	mu    sync.Mutex
	cache map[string]cacheEntry
}

// New builds a Store; encryptionKeyB64 must be std-base64 of exactly 32 bytes.
func New(db *pgxpool.Pool, encryptionKeyB64 string) (*Store, error) {
	key, err := base64.StdEncoding.DecodeString(encryptionKeyB64)
	if err != nil || len(key) != 32 {
		return nil, ErrBadEncryptionKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrBadEncryptionKey
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, ErrBadEncryptionKey
	}
	return &Store{db: db, aead: aead, now: time.Now, cache: map[string]cacheEntry{}}, nil
}

// Set encrypts and stores value under name, replacing any previous value.
func (s *Store) Set(ctx context.Context, name, value, updatedBy string) error {
	if value == "" {
		return errors.New("secrets: empty value")
	}
	if minLen[name] > 0 && utf8.RuneCountInString(value) < minLen[name] {
		return ErrValueTooShort
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("secrets: nonce: %w", err)
	}
	ct := s.aead.Seal(nil, nonce, []byte(value), []byte(name))
	r := []rune(value)
	if len(r) > 4 {
		r = r[len(r)-4:]
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO secrets (name, nonce, ciphertext, last4, updated_at, updated_by)
		VALUES ($1, $2, $3, $4, now(), $5)
		ON CONFLICT (name) DO UPDATE SET nonce = EXCLUDED.nonce, ciphertext = EXCLUDED.ciphertext,
		  last4 = EXCLUDED.last4, updated_at = now(), updated_by = EXCLUDED.updated_by`,
		name, nonce, ct, string(r), updatedBy)
	if err != nil {
		return fmt.Errorf("secrets: set %s: %w", name, err)
	}
	s.invalidate(name)
	return nil
}

// Get returns the decrypted value, cached for 30 seconds.
func (s *Store) Get(ctx context.Context, name string) (string, error) {
	s.mu.Lock()
	if e, ok := s.cache[name]; ok && s.now().Before(e.expires) {
		s.mu.Unlock()
		return e.value, nil
	}
	s.mu.Unlock()

	var nonce, ct []byte
	err := s.db.QueryRow(ctx, `SELECT nonce, ciphertext FROM secrets WHERE name = $1`, name).Scan(&nonce, &ct)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotSet
	}
	if err != nil {
		return "", fmt.Errorf("secrets: get %s: %w", name, err)
	}
	if len(nonce) != s.aead.NonceSize() {
		return "", ErrDecrypt
	}
	pt, err := s.aead.Open(nil, nonce, ct, []byte(name))
	if err != nil {
		return "", ErrDecrypt
	}
	v := string(pt)
	s.mu.Lock()
	s.cache[name] = cacheEntry{value: v, expires: s.now().Add(cacheTTL)}
	s.mu.Unlock()
	return v, nil
}

// Masked returns "••••"+last4 and the update time without decrypting.
func (s *Store) Masked(ctx context.Context, name string) (string, time.Time, error) {
	var last4 string
	var at time.Time
	err := s.db.QueryRow(ctx, `SELECT last4, updated_at FROM secrets WHERE name = $1`, name).Scan(&last4, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, ErrNotSet
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("secrets: masked %s: %w", name, err)
	}
	return "••••" + last4, at, nil
}

// Delete removes a secret (no error if absent).
func (s *Store) Delete(ctx context.Context, name string) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM secrets WHERE name = $1`, name); err != nil {
		return fmt.Errorf("secrets: delete %s: %w", name, err)
	}
	s.invalidate(name)
	return nil
}

func (s *Store) invalidate(name string) {
	s.mu.Lock()
	delete(s.cache, name)
	s.mu.Unlock()
}
