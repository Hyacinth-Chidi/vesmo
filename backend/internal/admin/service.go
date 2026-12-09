package admin

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"vesmo/internal/db"
	"vesmo/internal/secrets"
)

var (
	ErrWeakPassword   = errors.New("admin: password must be 12-72 bytes")
	ErrInvalidEmail   = errors.New("admin: invalid email")
	ErrExists         = errors.New("admin: admin already exists")
	ErrNotFound       = errors.New("admin: not found")
	ErrBadLogin       = errors.New("admin: wrong email, password or code")
	ErrLocked         = errors.New("admin: account temporarily locked")
	ErrInvalidSession = errors.New("admin: invalid session")
)

const (
	sessionTTL      = 12 * time.Hour
	maxFailedLogins = 5
	lockFor         = 15 * time.Minute
	minPassword     = 12
	maxPassword     = 72
)

// dummyHash keeps login timing the same for unknown emails.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("vesmo-dummy-password"), bcrypt.MinCost)

// Service manages admin accounts and sessions.
type Service struct {
	DB         *pgxpool.Pool
	Secrets    *secrets.Store // seals the TOTP secrets
	Now        func() time.Time
	BcryptCost int // 0 means 12
}

// Session is a successful login.
type Session struct {
	Token     string
	AdminID   int64
	ExpiresAt time.Time
}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) cost() int {
	if s.BcryptCost == 0 {
		return 12
	}
	return s.BcryptCost
}

func norm(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func aad(email string) string { return "admin_totp:" + email }

func hashToken(tok string) []byte { h := sha256.Sum256([]byte(tok)); return h[:] }

func (s *Service) newTOTP(email string) (nonce, ct []byte, uri string, err error) {
	raw, enc, err := NewTOTPSecret()
	if err != nil {
		return nil, nil, "", err
	}
	nonce, ct, err = s.Secrets.Seal(aad(email), raw)
	if err != nil {
		return nil, nil, "", err
	}
	return nonce, ct, OTPAuthURI(email, enc), nil
}

// Create adds an admin and returns the authenticator enrolment URI (shown once).
func (s *Service) Create(ctx context.Context, email, password string) (string, error) {
	email = norm(email)
	if at := strings.Index(email, "@"); at < 1 || at == len(email)-1 {
		return "", ErrInvalidEmail
	}
	if len(password) < minPassword || len(password) > maxPassword {
		return "", ErrWeakPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost())
	if err != nil {
		return "", fmt.Errorf("admin: hash: %w", err)
	}
	nonce, ct, uri, err := s.newTOTP(email)
	if err != nil {
		return "", err
	}
	_, err = s.DB.Exec(ctx, `INSERT INTO admins (email, password_hash, totp_nonce, totp_ct) VALUES ($1,$2,$3,$4)`,
		email, string(hash), nonce, ct)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return "", ErrExists
	}
	if err != nil {
		return "", fmt.Errorf("admin: create: %w", err)
	}
	return uri, nil
}

func revokeSessions(ctx context.Context, q db.Querier, adminID int64) error {
	_, err := q.Exec(ctx, `UPDATE admin_sessions SET revoked_at = now() WHERE admin_id = $1 AND revoked_at IS NULL`, adminID)
	return err
}

// ResetTOTP issues a new authenticator secret and signs the admin out everywhere.
func (s *Service) ResetTOTP(ctx context.Context, email string) (string, error) {
	email = norm(email)
	nonce, ct, uri, err := s.newTOTP(email)
	if err != nil {
		return "", err
	}
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `UPDATE admins SET totp_nonce=$2, totp_ct=$3, totp_last_step=0 WHERE email=$1 RETURNING id`,
			email, nonce, ct).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return revokeSessions(ctx, tx, id)
	})
	if err != nil {
		return "", err
	}
	return uri, nil
}

// Disable blocks an admin and ends their sessions.
func (s *Service) Disable(ctx context.Context, email string) error {
	return db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `UPDATE admins SET disabled_at = COALESCE(disabled_at, now()) WHERE email=$1 RETURNING id`,
			norm(email)).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return revokeSessions(ctx, tx, id)
	})
}

// Login checks password and TOTP code. Every failure is ErrBadLogin (no hint
// which factor failed); 5 failures lock the account for 15 minutes; a code is
// accepted once (its step must be newer than the last one used).
func (s *Service) Login(ctx context.Context, email, password, code, ip string) (Session, error) {
	email = norm(email)
	code = strings.TrimSpace(code)
	var out Session
	var verdict error
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var (
			id, lastStep int64
			hash         string
			nonce, ct    []byte
			failed       int
			locked       *time.Time
			disabled     *time.Time
		)
		err := tx.QueryRow(ctx, `SELECT id, password_hash, totp_nonce, totp_ct, totp_last_step, failed_logins, locked_until, disabled_at
			FROM admins WHERE email = $1 FOR UPDATE`, email).Scan(&id, &hash, &nonce, &ct, &lastStep, &failed, &locked, &disabled)
		if errors.Is(err, pgx.ErrNoRows) {
			_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
			verdict = ErrBadLogin
			return nil
		}
		if err != nil {
			return fmt.Errorf("admin: load: %w", err)
		}
		now := s.now()
		pwOK := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
		if disabled != nil {
			verdict = ErrBadLogin
			return nil
		}
		if locked != nil && now.Before(*locked) {
			verdict = ErrLocked
			return nil
		}
		var step int64
		if raw, err := s.Secrets.Open(aad(email), nonce, ct); err == nil && len(code) == 6 {
			cur := now.Unix() / 30
			for st := cur - 1; st <= cur+1; st++ {
				if st > lastStep && hmac.Equal([]byte(TOTPCode(raw, st)), []byte(code)) {
					step = st
					break
				}
			}
		}
		if !pwOK || step == 0 {
			failed++
			var until *time.Time
			if failed >= maxFailedLogins {
				t := now.Add(lockFor)
				until, failed = &t, 0
			}
			if _, err := tx.Exec(ctx, `UPDATE admins SET failed_logins=$2, locked_until=$3 WHERE id=$1`, id, failed, until); err != nil {
				return err
			}
			verdict = ErrBadLogin
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE admins SET failed_logins=0, locked_until=NULL, totp_last_step=$2 WHERE id=$1`, id, step); err != nil {
			return err
		}
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		tok := base64.RawURLEncoding.EncodeToString(b)
		exp := now.Add(sessionTTL)
		if _, err := tx.Exec(ctx, `INSERT INTO admin_sessions (admin_id, token_hash, ip, expires_at, created_at) VALUES ($1,$2,$3,$4,$5)`,
			id, hashToken(tok), ip, exp, now); err != nil {
			return fmt.Errorf("admin: session: %w", err)
		}
		out = Session{Token: tok, AdminID: id, ExpiresAt: exp}
		return nil
	})
	if err != nil {
		return Session{}, err
	}
	if verdict != nil {
		return Session{}, verdict
	}
	return out, nil
}

// Authenticate returns the admin id for a live session of an enabled admin.
func (s *Service) Authenticate(ctx context.Context, token string) (int64, error) {
	var id int64
	err := s.DB.QueryRow(ctx, `SELECT s.admin_id FROM admin_sessions s JOIN admins a ON a.id = s.admin_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > $2 AND a.disabled_at IS NULL`,
		hashToken(token), s.now()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrInvalidSession
	}
	if err != nil {
		return 0, fmt.Errorf("admin: authenticate: %w", err)
	}
	return id, nil
}

// Logout ends one session.
func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.DB.Exec(ctx, `UPDATE admin_sessions SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`, hashToken(token))
	return err
}
