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
	ErrWeakPassword   = errors.New("admin: password must be 8-72 bytes")
	ErrInvalidEmail   = errors.New("admin: invalid email")
	ErrExists         = errors.New("admin: admin already exists")
	ErrNotFound       = errors.New("admin: not found")
	ErrBadLogin       = errors.New("admin: wrong email, password or code")
	ErrCodeRequired   = errors.New("admin: authenticator code required")
	ErrLocked         = errors.New("admin: account temporarily locked")
	ErrInvalidSession = errors.New("admin: invalid session")
	ErrBadCode        = errors.New("admin: wrong authenticator code")
	ErrNoSetup        = errors.New("admin: two-step sign-in was not set up")
	ErrTwoStepOn      = errors.New("admin: two-step sign-in is already on")
	ErrTwoStepOff     = errors.New("admin: two-step sign-in is off")
)

const (
	sessionTTL      = 12 * time.Hour
	maxFailedLogins = 5
	lockFor         = 15 * time.Minute
	minPassword     = 8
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

// matchCode returns the 30-second step a code belongs to (one step either side
// of now), or 0. A step not newer than lastStep is refused: codes work once.
func matchCode(raw []byte, lastStep int64, now time.Time, code string) int64 {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return 0
	}
	cur := now.Unix() / 30
	for st := cur - 1; st <= cur+1; st++ {
		if st > lastStep && hmac.Equal([]byte(TOTPCode(raw, st)), []byte(code)) {
			return st
		}
	}
	return 0
}

// countFailure records a wrong password or code; the 5th in a row locks the
// account for 15 minutes.
func countFailure(ctx context.Context, tx pgx.Tx, id int64, failed int, now time.Time) error {
	failed++
	var until *time.Time
	if failed >= maxFailedLogins {
		t := now.Add(lockFor)
		until, failed = &t, 0
	}
	_, err := tx.Exec(ctx, `UPDATE admins SET failed_logins=$2, locked_until=$3 WHERE id=$1`, id, failed, until)
	return err
}

func isLocked(locked *time.Time, now time.Time) bool { return locked != nil && now.Before(*locked) }

// Create adds an admin with two-step sign-in off.
func (s *Service) Create(ctx context.Context, email, password string) error {
	email = norm(email)
	if at := strings.Index(email, "@"); at < 1 || at == len(email)-1 {
		return ErrInvalidEmail
	}
	if len(password) < minPassword || len(password) > maxPassword {
		return ErrWeakPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost())
	if err != nil {
		return fmt.Errorf("admin: hash: %w", err)
	}
	_, err = s.DB.Exec(ctx, `INSERT INTO admins (email, password_hash) VALUES ($1,$2)`, email, string(hash))
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return ErrExists
	}
	if err != nil {
		return fmt.Errorf("admin: create: %w", err)
	}
	return nil
}

func revokeSessions(ctx context.Context, q db.Querier, adminID int64) error {
	_, err := q.Exec(ctx, `UPDATE admin_sessions SET revoked_at = now() WHERE admin_id = $1 AND revoked_at IS NULL`, adminID)
	return err
}

// ResetTOTP turns two-step sign-in off (lost phone) and signs the admin out
// everywhere. They sign in with the password and can turn it on again.
func (s *Service) ResetTOTP(ctx context.Context, email string) error {
	return db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `UPDATE admins SET totp_nonce=NULL, totp_ct=NULL, totp_pending_nonce=NULL, totp_pending_ct=NULL
			WHERE email=$1 RETURNING id`, norm(email)).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return revokeSessions(ctx, tx, id)
	})
}

// TwoStepOn reports whether the admin signs in with an authenticator code.
func (s *Service) TwoStepOn(ctx context.Context, adminID int64) (bool, error) {
	var on bool
	err := s.DB.QueryRow(ctx, `SELECT totp_ct IS NOT NULL FROM admins WHERE id=$1`, adminID).Scan(&on)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	}
	return on, err
}

// SetUpTwoStep starts turning two-step on: a new secret waits until
// EnableTwoStep confirms it. It returns the setup key and the otpauth link.
// Calling it again replaces the waiting secret.
func (s *Service) SetUpTwoStep(ctx context.Context, adminID int64) (key, uri string, err error) {
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var email string
		var on bool
		err := tx.QueryRow(ctx, `SELECT email, totp_ct IS NOT NULL FROM admins WHERE id=$1 FOR UPDATE`, adminID).Scan(&email, &on)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if on {
			return ErrTwoStepOn
		}
		raw, enc, err := NewTOTPSecret()
		if err != nil {
			return err
		}
		nonce, ct, err := s.Secrets.Seal(aad(email), raw)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE admins SET totp_pending_nonce=$2, totp_pending_ct=$3 WHERE id=$1`, adminID, nonce, ct); err != nil {
			return err
		}
		key, uri = enc, OTPAuthURI(email, enc)
		return nil
	})
	if err != nil {
		return "", "", err
	}
	return key, uri, nil
}

// twoStepRow is what EnableTwoStep and DisableTwoStep need, locked FOR UPDATE.
type twoStepRow struct {
	email                  string
	nonce, ct, pNonce, pCT []byte
	lastStep               int64
	failed                 int
	locked                 *time.Time
}

func loadTwoStep(ctx context.Context, tx pgx.Tx, adminID int64) (twoStepRow, error) {
	var r twoStepRow
	err := tx.QueryRow(ctx, `SELECT email, totp_nonce, totp_ct, totp_pending_nonce, totp_pending_ct, totp_last_step, failed_logins, locked_until
		FROM admins WHERE id=$1 FOR UPDATE`, adminID).Scan(&r.email, &r.nonce, &r.ct, &r.pNonce, &r.pCT, &r.lastStep, &r.failed, &r.locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// checkTwoStepCode verifies code against the sealed secret. A wrong code is
// counted like a failed sign-in and reported as ErrBadCode.
func (s *Service) checkTwoStepCode(ctx context.Context, tx pgx.Tx, adminID int64, r twoStepRow, nonce, ct []byte, code string, now time.Time) (int64, error) {
	raw, err := s.Secrets.Open(aad(r.email), nonce, ct)
	if err != nil {
		return 0, fmt.Errorf("admin: open totp secret: %w", err)
	}
	step := matchCode(raw, r.lastStep, now, code)
	if step == 0 {
		if err := countFailure(ctx, tx, adminID, r.failed, now); err != nil {
			return 0, err
		}
		return 0, ErrBadCode
	}
	return step, nil
}

// twoStepChange runs fn in a transaction and still commits when fn returns
// one of the admin's own mistakes (a wrong code is counted, not rolled back).
func (s *Service) twoStepChange(ctx context.Context, fn func(tx pgx.Tx) error) error {
	var verdict error
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		err := fn(tx)
		if errors.Is(err, ErrBadCode) || errors.Is(err, ErrLocked) || errors.Is(err, ErrNoSetup) ||
			errors.Is(err, ErrTwoStepOn) || errors.Is(err, ErrTwoStepOff) {
			verdict = err
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	return verdict
}

// EnableTwoStep turns two-step on once code matches the secret from
// SetUpTwoStep. That code can't be used again to sign in.
func (s *Service) EnableTwoStep(ctx context.Context, adminID int64, code string) error {
	return s.twoStepChange(ctx, func(tx pgx.Tx) error {
		r, err := loadTwoStep(ctx, tx, adminID)
		if err != nil {
			return err
		}
		now := s.now()
		switch {
		case isLocked(r.locked, now):
			return ErrLocked
		case r.ct != nil:
			return ErrTwoStepOn
		case r.pCT == nil:
			return ErrNoSetup
		}
		step, err := s.checkTwoStepCode(ctx, tx, adminID, r, r.pNonce, r.pCT, code, now)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE admins SET totp_nonce=totp_pending_nonce, totp_ct=totp_pending_ct,
			totp_pending_nonce=NULL, totp_pending_ct=NULL, totp_last_step=$2, failed_logins=0, locked_until=NULL WHERE id=$1`, adminID, step)
		return err
	})
}

// DisableTwoStep turns two-step off; it needs a current code.
func (s *Service) DisableTwoStep(ctx context.Context, adminID int64, code string) error {
	return s.twoStepChange(ctx, func(tx pgx.Tx) error {
		r, err := loadTwoStep(ctx, tx, adminID)
		if err != nil {
			return err
		}
		now := s.now()
		switch {
		case isLocked(r.locked, now):
			return ErrLocked
		case r.ct == nil:
			return ErrTwoStepOff
		}
		step, err := s.checkTwoStepCode(ctx, tx, adminID, r, r.nonce, r.ct, code, now)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE admins SET totp_nonce=NULL, totp_ct=NULL, totp_pending_nonce=NULL, totp_pending_ct=NULL,
			totp_last_step=$2, failed_logins=0, locked_until=NULL WHERE id=$1`, adminID, step)
		return err
	})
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

// Login checks the password and, when two-step is on, the authenticator code.
//   - Wrong password or wrong code: ErrBadLogin, counted; 5 in a row lock the
//     account for 15 minutes.
//   - Right password, two-step on, no code: ErrCodeRequired, not counted.
//   - A code is accepted once (its step must be newer than the last one used).
//   - With two-step off, a code sent anyway is ignored.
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
		if isLocked(locked, now) {
			verdict = ErrLocked
			return nil
		}
		if !pwOK {
			verdict = ErrBadLogin
			return countFailure(ctx, tx, id, failed, now)
		}
		step := lastStep
		if ct != nil {
			if code == "" {
				verdict = ErrCodeRequired
				return nil
			}
			raw, err := s.Secrets.Open(aad(email), nonce, ct)
			if err != nil {
				return fmt.Errorf("admin: open totp secret: %w", err)
			}
			if step = matchCode(raw, lastStep, now, code); step == 0 {
				verdict = ErrBadLogin
				return countFailure(ctx, tx, id, failed, now)
			}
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
