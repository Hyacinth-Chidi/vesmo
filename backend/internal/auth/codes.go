package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
)

const (
	codeTTL         = 15 * time.Minute
	maxCodeAttempts = 5
	maxCodesPerHour = 5
	maxCodesPerDay  = 10 // per user, all purposes, rolling 24 h
	purposeVerify   = "verify"
	purposeReset    = "reset"
)

// codeHash is HMAC-SHA256(secret, purpose:userID:code); a bare hash of a
// 6-digit code could be brute-forced offline from a leaked table.
func (s *Service) codeHash(purpose string, userID int64, code string) []byte {
	m := hmac.New(sha256.New, s.JWTSecret)
	m.Write([]byte(purpose + ":" + strconv.FormatInt(userID, 10) + ":" + code))
	return m.Sum(nil)
}

func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("auth: random code: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// createCode stores a fresh code, retiring older unused ones, and returns it.
// It is rate-limited to maxCodesPerHour per user and purpose and
// maxCodesPerDay per user overall.
func (s *Service) createCode(ctx context.Context, userID int64, purpose string) (string, error) {
	var code string
	var verdict error
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		// Serialise issuance per user so the rate limit cannot be raced.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, userID); err != nil {
			return fmt.Errorf("auth: lock user: %w", err)
		}
		now := s.Now()
		var n int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM email_codes WHERE user_id=$1 AND purpose=$2 AND created_at > $3`,
			userID, purpose, now.Add(-time.Hour)).Scan(&n); err != nil {
			return fmt.Errorf("auth: count codes: %w", err)
		}
		if n >= maxCodesPerHour {
			verdict = ErrTooManyAttempts
			return nil
		}
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM email_codes WHERE user_id=$1 AND created_at > $2`,
			userID, now.Add(-24*time.Hour)).Scan(&n); err != nil {
			return fmt.Errorf("auth: count daily codes: %w", err)
		}
		if n >= maxCodesPerDay {
			verdict = ErrTooManyAttempts
			return nil
		}
		c, err := newCode()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE email_codes SET used_at = $3 WHERE user_id=$1 AND purpose=$2 AND used_at IS NULL`,
			userID, purpose, now); err != nil {
			return fmt.Errorf("auth: retire codes: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO email_codes (user_id, purpose, code_hash, expires_at, created_at) VALUES ($1,$2,$3,$4,$5)`,
			userID, purpose, s.codeHash(purpose, userID, c), now.Add(codeTTL), now); err != nil {
			return fmt.Errorf("auth: store code: %w", err)
		}
		code = c
		return nil
	})
	if err != nil {
		return "", err
	}
	if verdict != nil {
		return "", verdict
	}
	return code, nil
}

func (s *Service) sendCode(ctx context.Context, userID int64, email, purpose string) error {
	code, err := s.createCode(ctx, userID, purpose)
	if err != nil {
		return err
	}
	what := "verification"
	if purpose == purposeReset {
		what = "password reset"
	}
	body := fmt.Sprintf("Your Vesmo %s code is %s. It expires in 15 minutes.", what, code)
	return s.Mail.Send(ctx, email, "Your Vesmo code", body)
}

// useCode checks a code and, if right, marks it used and runs onOK in the same
// transaction. Wrong attempts are counted (and committed) on the newest live code.
func (s *Service) useCode(ctx context.Context, userID int64, purpose, code string, onOK func(pgx.Tx) error) error {
	var verdict error
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var (
			id       int64
			hash     []byte
			attempts int
		)
		err := tx.QueryRow(ctx,
			`SELECT id, code_hash, attempts FROM email_codes
			 WHERE user_id=$1 AND purpose=$2 AND used_at IS NULL AND expires_at > $3
			 ORDER BY id DESC LIMIT 1 FOR UPDATE`,
			userID, purpose, s.Now()).Scan(&id, &hash, &attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			verdict = ErrInvalidCode
			return nil
		}
		if err != nil {
			return fmt.Errorf("auth: load code: %w", err)
		}
		if attempts >= maxCodeAttempts {
			verdict = ErrTooManyAttempts
			return nil
		}
		if !hmac.Equal(hash, s.codeHash(purpose, userID, code)) {
			if _, err := tx.Exec(ctx, `UPDATE email_codes SET attempts = attempts + 1 WHERE id = $1`, id); err != nil {
				return fmt.Errorf("auth: count attempt: %w", err)
			}
			if attempts+1 >= maxCodeAttempts {
				verdict = ErrTooManyAttempts
			} else {
				verdict = ErrInvalidCode
			}
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE email_codes SET used_at = $2 WHERE id = $1`, id, s.Now()); err != nil {
			return fmt.Errorf("auth: use code: %w", err)
		}
		return onOK(tx)
	})
	if err != nil {
		return err
	}
	return verdict
}

// SendVerifyCode emails a fresh verification code.
func (s *Service) SendVerifyCode(ctx context.Context, userID int64) error {
	var email string
	if err := s.DB.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, userID).Scan(&email); err != nil {
		return fmt.Errorf("auth: load user: %w", err)
	}
	return s.sendCode(ctx, userID, email, purposeVerify)
}

// VerifyEmail checks the typed verification code and marks the address verified.
func (s *Service) VerifyEmail(ctx context.Context, userID int64, code string) error {
	return s.useCode(ctx, userID, purposeVerify, code, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE users SET email_verified_at = COALESCE(email_verified_at, $2) WHERE id = $1`, userID, s.Now())
		return err
	})
}
