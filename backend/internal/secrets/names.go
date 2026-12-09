package secrets

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Stored names of the admin-managed credentials.
const (
	KorapaySecretKey       = "korapay_secret_key"
	PlayServiceAccount     = "google_play_service_account"
	FirebaseServiceAccount = "firebase_service_account"
	GoogleClientIDs        = "google_client_ids"
)

// Names maps the names used by the CLI and the admin API to stored names.
var Names = map[string]string{
	"fivesim-api-key":             FiveSimAPIKey,
	"korapay-secret-key":          KorapaySecretKey,
	"google-play-service-account": PlayServiceAccount,
	"firebase-service-account":    FirebaseServiceAccount,
	"google-client-ids":           GoogleClientIDs,
	"smtp-host":                   "smtp_host",
	"smtp-user":                   "smtp_user",
	"smtp-pass":                   "smtp_pass",
	"smtp-from":                   "smtp_from",
}

// Order is the display order of Names.
var Order = []string{
	"fivesim-api-key", "korapay-secret-key", "google-play-service-account", "firebase-service-account",
	"google-client-ids", "smtp-host", "smtp-user", "smtp-pass", "smtp-from",
}

// IsServiceAccount reports whether the stored name holds a Google service-account JSON.
func IsServiceAccount(stored string) bool {
	return stored == PlayServiceAccount || stored == FirebaseServiceAccount
}

// ErrBadServiceAccount means the value is not a Google service-account key file.
var ErrBadServiceAccount = errors.New("secrets: not a Google service-account JSON key")

// ValidateServiceAccount checks that v is a service-account JSON key before it
// is stored or handed to a Google client library.
func ValidateServiceAccount(v string) error {
	var sa struct {
		Type        string `json:"type"`
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
	}
	if err := json.Unmarshal([]byte(v), &sa); err != nil {
		return fmt.Errorf("%w: invalid JSON", ErrBadServiceAccount)
	}
	switch {
	case sa.Type != "service_account":
		return fmt.Errorf("%w: type must be service_account", ErrBadServiceAccount)
	case sa.ClientEmail == "":
		return fmt.Errorf("%w: client_email missing", ErrBadServiceAccount)
	case sa.PrivateKey == "":
		return fmt.Errorf("%w: private_key missing", ErrBadServiceAccount)
	}
	return nil
}

// Seal encrypts plaintext for storage outside the secrets table (e.g. admin
// TOTP keys). aad binds the ciphertext to its owner.
func (s *Store) Seal(aad string, plaintext []byte) (nonce, ct []byte, err error) {
	nonce = make([]byte, s.aead.NonceSize())
	if _, err := randRead(nonce); err != nil {
		return nil, nil, fmt.Errorf("secrets: nonce: %w", err)
	}
	return nonce, s.aead.Seal(nil, nonce, plaintext, []byte(aad)), nil
}

// Open reverses Seal; a wrong aad or tampered data gives ErrDecrypt.
func (s *Store) Open(aad string, nonce, ct []byte) ([]byte, error) {
	if len(nonce) != s.aead.NonceSize() {
		return nil, ErrDecrypt
	}
	pt, err := s.aead.Open(nil, nonce, ct, []byte(aad))
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}
