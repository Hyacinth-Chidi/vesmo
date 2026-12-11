package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"vesmo/internal/db"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
)

var (
	// ErrWrongConfirmation: the password (or, for accounts without one, the
	// account email) didn't match.
	ErrWrongConfirmation = errors.New("auth: wrong password or email")
	// ErrActiveOrders: a number is still waiting for a code.
	ErrActiveOrders = errors.New("auth: account has active numbers")
	// ErrAccountDeleted: the account was already deleted.
	ErrAccountDeleted = errors.New("auth: account deleted")
)

// DeleteAccount closes a customer's account, confirmed with their password
// (or their email for accounts that have no password). The user row stays,
// because payments and the ledger reference it, but it is anonymised: email,
// name, password and Google id are erased; sessions, email codes, push tokens
// and received SMS are deleted; a positive balance is written off with a
// forfeit entry. All of it happens in one transaction.
func (s *Service) DeleteAccount(ctx context.Context, userID int64, password, email string) error {
	return db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var (
			hash      *string
			current   string
			balance   int64
			deletedAt *time.Time
		)
		err := tx.QueryRow(ctx, `SELECT password_hash, email, balance, deleted_at FROM users WHERE id=$1 FOR UPDATE`, userID).
			Scan(&hash, &current, &balance, &deletedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAccountDeleted
		}
		if err != nil {
			return fmt.Errorf("auth: load user for deletion: %w", err)
		}
		if deletedAt != nil {
			return ErrAccountDeleted
		}
		if hash != nil {
			if bcrypt.CompareHashAndPassword([]byte(*hash), []byte(password)) != nil {
				return ErrWrongConfirmation
			}
		} else if !strings.EqualFold(strings.TrimSpace(email), current) {
			return ErrWrongConfirmation
		}
		var active bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM orders WHERE user_id=$1 AND status IN ('CREATED','ACTIVE'))`, userID).Scan(&active); err != nil {
			return fmt.Errorf("auth: check active orders: %w", err)
		}
		if active {
			return ErrActiveOrders
		}
		if balance > 0 {
			if _, err := ledger.Post(ctx, tx, ledger.Entry{UserID: userID, Kind: ledger.KindForfeit, Amount: money.Credits(-balance), Reason: "account deleted"}); err != nil {
				return fmt.Errorf("auth: forfeit balance: %w", err)
			}
		}
		steps := []string{
			`UPDATE users SET email = 'deleted-' || public_id || '@deleted.invalid', name = '', password_hash = NULL,
				google_sub = NULL, email_verified_at = NULL, deleted_at = now() WHERE id = $1`,
			`DELETE FROM refresh_tokens WHERE user_id = $1`,
			`DELETE FROM email_codes WHERE user_id = $1`,
			`DELETE FROM push_tokens WHERE user_id = $1`,
			`DELETE FROM order_sms WHERE order_id IN (SELECT id FROM orders WHERE user_id = $1)`,
			`UPDATE orders SET problem_note = NULL WHERE user_id = $1 AND problem_note IS NOT NULL`,
			`DELETE FROM support_messages WHERE thread_id IN (SELECT id FROM support_threads WHERE user_id = $1)`,
			`DELETE FROM support_threads WHERE user_id = $1`,
		}
		for _, q := range steps {
			if _, err := tx.Exec(ctx, q, userID); err != nil {
				return fmt.Errorf("auth: delete account: %w", err)
			}
		}
		s.logger().InfoContext(ctx, "auth: account deleted", "user_id", userID)
		return nil
	})
}
