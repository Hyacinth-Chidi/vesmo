// Package auth implements accounts: email+password and Google sign-in, short-lived
// access JWTs, rotating refresh tokens and emailed 6-digit codes.
package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"vesmo/internal/db"
	"vesmo/internal/mail"
)

var (
	ErrEmailTaken      = errors.New("auth: email already registered")
	ErrInvalidEmail    = errors.New("auth: invalid email address")
	ErrWeakPassword    = errors.New("auth: password must be 8-72 bytes")
	ErrBadCredentials  = errors.New("auth: bad credentials")
	ErrBlocked         = errors.New("auth: account blocked")
	ErrInvalidToken    = errors.New("auth: invalid token")
	ErrInvalidCode     = errors.New("auth: invalid or expired code")
	ErrTooManyAttempts = errors.New("auth: too many attempts")
)

const (
	defaultBcryptCost = 12
	minPasswordLen    = 8
	maxPasswordBytes  = 72 // bcrypt ignores/rejects anything longer
)

// dummyHash is a cost-12 bcrypt hash compared against when the account does
// not exist or has no password, so response time does not reveal which.
var dummyHash = []byte("$2a$12$uHUUi7o9eDKP6u7vFj20reVHfunvBCIcQgrTLm.1emEf/bLObg.7a")

// Service holds the account logic.
type Service struct {
	DB        *pgxpool.Pool
	Mail      mail.Mailer
	Google    IDTokenVerifier
	JWTSecret []byte // also keys the code HMAC
	Now       func() time.Time
	Log       *slog.Logger // optional

	bcryptCost int // tests lower this; zero means 12
}

func (s *Service) cost() int {
	if s.bcryptCost == 0 {
		return defaultBcryptCost
	}
	return s.bcryptCost
}

func (s *Service) logger() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

func normEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func validEmail(e string) bool {
	at := strings.Index(e, "@")
	return at > 0 && at < len(e)-1 && !strings.ContainsAny(e, " \r\n\t")
}

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

func checkPassword(pw string) error {
	if len(pw) < minPasswordLen || len(pw) > maxPasswordBytes {
		return ErrWeakPassword
	}
	return nil
}

// Register creates an account, signs it in and emails a verification code.
func (s *Service) Register(ctx context.Context, email, password, name string, c Client) (Tokens, error) {
	email = normEmail(email)
	if !validEmail(email) {
		return Tokens{}, ErrInvalidEmail
	}
	if err := checkPassword(password); err != nil {
		return Tokens{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost())
	if err != nil {
		return Tokens{}, fmt.Errorf("auth: hash password: %w", err)
	}
	var tok Tokens
	var id int64
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx,
			`INSERT INTO users (email, password_hash, name) VALUES ($1,$2,$3) RETURNING id`,
			email, string(hash), strings.TrimSpace(name)).Scan(&id); err != nil {
			if isUniqueViolation(err) {
				return ErrEmailTaken
			}
			return fmt.Errorf("auth: create user: %w", err)
		}
		tok, _, err = s.issueTokens(ctx, tx, id, c)
		return err
	})
	if err != nil {
		return Tokens{}, err
	}
	// The account exists either way; a mail failure is recoverable via SendVerifyCode.
	if err := s.sendCode(ctx, id, email, purposeVerify); err != nil {
		s.logger().Error("auth: send verification code", "user_id", id, "err", err)
	}
	return tok, nil
}

// Login signs in with email and password.
func (s *Service) Login(ctx context.Context, email, password string, c Client) (Tokens, error) {
	email = normEmail(email)
	var (
		id      int64
		hash    *string
		blocked *time.Time
	)
	err := s.DB.QueryRow(ctx, `SELECT id, password_hash, blocked_at FROM users WHERE email = $1`, email).Scan(&id, &hash, &blocked)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && hash == nil) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return Tokens{}, ErrBadCredentials
	}
	if err != nil {
		return Tokens{}, fmt.Errorf("auth: load user: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(*hash), []byte(password)) != nil {
		return Tokens{}, ErrBadCredentials
	}
	if blocked != nil {
		return Tokens{}, ErrBlocked
	}
	return s.newSession(ctx, id, c)
}

func (s *Service) newSession(ctx context.Context, userID int64, c Client) (Tokens, error) {
	var tok Tokens
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var err error
		tok, _, err = s.issueTokens(ctx, tx, userID, c)
		return err
	})
	return tok, err
}

// GoogleSignIn signs in (creating or linking an account as needed) with a Google ID token.
func (s *Service) GoogleSignIn(ctx context.Context, idToken string, c Client) (Tokens, error) {
	gid, err := s.Google.Verify(ctx, idToken)
	if errors.Is(err, ErrGoogleUnavailable) {
		return Tokens{}, ErrGoogleUnavailable
	}
	if err != nil || gid.Sub == "" {
		return Tokens{}, ErrInvalidToken
	}
	email := normEmail(gid.Email)
	var tok Tokens
	var verdict error
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var (
			id       int64
			blocked  *time.Time
			verified *time.Time
			sub      *string
		)
		err := tx.QueryRow(ctx, `SELECT id, blocked_at FROM users WHERE google_sub = $1 FOR UPDATE`, gid.Sub).Scan(&id, &blocked)
		switch {
		case err == nil:
			// existing Google user
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("auth: load google user: %w", err)
		default:
			if !gid.EmailVerified || !validEmail(email) {
				verdict = ErrBadCredentials
				return nil
			}
			err = tx.QueryRow(ctx,
				`SELECT id, blocked_at, email_verified_at, google_sub FROM users WHERE email = $1 FOR UPDATE`,
				email).Scan(&id, &blocked, &verified, &sub)
			switch {
			case err == nil:
				if sub != nil {
					verdict = ErrBadCredentials // already linked to a different Google account
					return nil
				}
				if blocked != nil {
					verdict = ErrBlocked
					return nil
				}
				if _, err := tx.Exec(ctx,
					`UPDATE users SET google_sub = $2, email_verified_at = COALESCE(email_verified_at, $3) WHERE id = $1`,
					id, gid.Sub, s.Now()); err != nil {
					return fmt.Errorf("auth: link google: %w", err)
				}
				if verified == nil {
					// Pre-hijack defence: the password on a never-verified account may
					// belong to someone other than the Google account's owner.
					if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = NULL WHERE id = $1`, id); err != nil {
						return fmt.Errorf("auth: clear unverified password: %w", err)
					}
					if err := s.revokeAll(ctx, tx, id); err != nil {
						return err
					}
				}
			case errors.Is(err, pgx.ErrNoRows):
				if err := tx.QueryRow(ctx,
					`INSERT INTO users (email, google_sub, name, email_verified_at) VALUES ($1,$2,$3,$4) RETURNING id`,
					email, gid.Sub, strings.TrimSpace(gid.Name), s.Now()).Scan(&id); err != nil {
					if isUniqueViolation(err) {
						return ErrEmailTaken // lost a race with a concurrent sign-up
					}
					return fmt.Errorf("auth: create google user: %w", err)
				}
				blocked = nil
			default:
				return fmt.Errorf("auth: load user by email: %w", err)
			}
		}
		if blocked != nil {
			verdict = ErrBlocked
			return nil
		}
		tok, _, err = s.issueTokens(ctx, tx, id, c)
		return err
	})
	if err != nil {
		return Tokens{}, err
	}
	if verdict != nil {
		return Tokens{}, verdict
	}
	return tok, nil
}

// ForgotPassword emails a reset code if the account exists. It never reveals
// whether it does: the result is always nil.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	email = normEmail(email)
	var id int64
	err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		s.logger().Error("auth: forgot password lookup", "err", err)
		return nil
	}
	if err := s.sendCode(ctx, id, email, purposeReset); err != nil && !errors.Is(err, ErrTooManyAttempts) {
		s.logger().Error("auth: send reset code", "user_id", id, "err", err)
	}
	return nil
}

// ResetPassword sets a new password given the emailed code, and revokes all sessions.
func (s *Service) ResetPassword(ctx context.Context, email, code, newPassword string) error {
	if err := checkPassword(newPassword); err != nil {
		return err
	}
	var id int64
	err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, normEmail(email)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidCode
	}
	if err != nil {
		return fmt.Errorf("auth: load user: %w", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), s.cost())
	if err != nil {
		return fmt.Errorf("auth: hash password: %w", err)
	}
	return s.useCode(ctx, id, purposeReset, code, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`UPDATE users SET password_hash = $2, email_verified_at = COALESCE(email_verified_at, $3) WHERE id = $1`,
			id, string(hash), s.Now()); err != nil {
			return fmt.Errorf("auth: set password: %w", err)
		}
		return s.revokeAll(ctx, tx, id)
	})
}
