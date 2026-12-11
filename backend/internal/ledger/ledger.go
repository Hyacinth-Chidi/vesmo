// Package ledger is the append-only credit ledger. Every credit movement is a
// row; users.balance is a cache updated in the same transaction.
package ledger

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"vesmo/internal/db"
	"vesmo/internal/money"
)

type Kind string

const (
	KindTopup      Kind = "topup"
	KindBonus      Kind = "bonus"
	KindPurchase   Kind = "purchase"
	KindRefund     Kind = "refund"
	KindReversal   Kind = "reversal"
	KindAdjustment Kind = "adjustment"
	// KindForfeit writes off a positive balance when the customer deletes their account.
	KindForfeit Kind = "forfeit"
)

type Entry struct {
	ID        int64         `json:"id"`
	UserID    int64         `json:"user_id"`
	Kind      Kind          `json:"kind"`
	Amount    money.Credits `json:"amount"`
	OrderID   *int64        `json:"order_id"`
	PaymentID *int64        `json:"payment_id"`
	AdminID   *int64        `json:"admin_id"`
	Reason    string        `json:"reason"`
	CreatedAt time.Time     `json:"created_at"`
}

var (
	ErrInsufficient = errors.New("ledger: insufficient credits")
	ErrDuplicate    = errors.New("ledger: duplicate entry")
	ErrInvalidEntry = errors.New("ledger: invalid entry")
	ErrUnknownUser  = errors.New("ledger: unknown user")
)

func validate(e Entry) error {
	bad := func(msg string) error { return fmt.Errorf("%w: %s", ErrInvalidEntry, msg) }
	switch e.Kind {
	case KindPurchase, KindReversal, KindForfeit:
		if e.Amount >= 0 {
			return bad(string(e.Kind) + " must be negative")
		}
	case KindTopup, KindBonus, KindRefund:
		if e.Amount <= 0 {
			return bad(string(e.Kind) + " must be positive")
		}
	case KindAdjustment:
		if e.Amount == 0 {
			return bad("adjustment must be non-zero")
		}
	default:
		return bad("unknown kind " + string(e.Kind))
	}
	switch e.Kind {
	case KindPurchase, KindRefund:
		if e.OrderID == nil {
			return bad(string(e.Kind) + " needs order id")
		}
	case KindTopup, KindReversal:
		if e.PaymentID == nil {
			return bad(string(e.Kind) + " needs payment id")
		}
	case KindAdjustment:
		if e.AdminID == nil || e.Reason == "" {
			return bad("adjustment needs admin id and reason")
		}
	case KindForfeit:
		if e.Reason == "" {
			return bad("forfeit needs a reason")
		}
	}
	return nil
}

// Post appends e and updates the user's balance atomically inside the caller's
// transaction, returning the new balance. The balance update is a single
// row-locked UPDATE, so concurrent posts for one user serialise. Rule: entries
// that add credits (amount > 0) always succeed, even on a negative balance; an
// entry that removes credits and leaves the balance below zero gives
// ErrInsufficient, except a reversal, which may cross zero.
//
// On any error (ErrInsufficient, ErrDuplicate, ErrUnknownUser, or other) the
// caller MUST roll back the transaction: after a failed statement Postgres
// aborts the tx, and Post never tries to continue it.
func Post(ctx context.Context, tx pgx.Tx, e Entry) (money.Credits, error) {
	if err := validate(e); err != nil {
		return 0, err
	}
	// Update first: it takes the user row lock, then the insert follows.
	var bal money.Credits
	err := tx.QueryRow(ctx,
		`UPDATE users SET balance = balance + $1
		  WHERE id = $2 AND ($1 > 0 OR balance + $1 >= 0 OR $3)
		  RETURNING balance`,
		int64(e.Amount), e.UserID, e.Kind == KindReversal).Scan(&bal)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if qerr := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, e.UserID).Scan(&exists); qerr != nil {
			return 0, fmt.Errorf("ledger: check user: %w", qerr)
		}
		if !exists {
			return 0, fmt.Errorf("%w: %d", ErrUnknownUser, e.UserID)
		}
		return 0, ErrInsufficient
	}
	if err != nil {
		return 0, fmt.Errorf("ledger: update balance: %w", err)
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO ledger_entries (user_id, kind, amount, order_id, payment_id, admin_id, reason)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		e.UserID, string(e.Kind), int64(e.Amount), e.OrderID, e.PaymentID, e.AdminID, e.Reason)
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return 0, ErrDuplicate
		}
		return 0, fmt.Errorf("ledger: insert entry: %w", err)
	}
	return bal, nil
}

// History returns entries newest first. beforeID 0 means from the latest.
func History(ctx context.Context, q db.Querier, userID, beforeID int64, limit int) ([]Entry, error) {
	rows, err := q.Query(ctx,
		`SELECT id, user_id, kind, amount, order_id, payment_id, admin_id, reason, created_at
		   FROM ledger_entries
		  WHERE user_id = $1 AND ($2 = 0 OR id < $2)
		  ORDER BY id DESC LIMIT $3`, userID, beforeID, limit)
	if err != nil {
		return nil, fmt.Errorf("ledger: history: %w", err)
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		var kind string
		if err := rows.Scan(&e.ID, &e.UserID, &kind, &e.Amount, &e.OrderID, &e.PaymentID, &e.AdminID, &e.Reason, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("ledger: history scan: %w", err)
		}
		e.Kind = Kind(kind)
		out = append(out, e)
	}
	return out, rows.Err()
}

type Mismatch struct {
	UserID      int64
	Cached, Sum money.Credits
}

// VerifyBalances reports users whose cached balance differs from the ledger sum.
func VerifyBalances(ctx context.Context, q db.Querier) ([]Mismatch, error) {
	rows, err := q.Query(ctx,
		`SELECT u.id, u.balance, COALESCE(SUM(l.amount), 0)::bigint
		   FROM users u LEFT JOIN ledger_entries l ON l.user_id = u.id
		  GROUP BY u.id, u.balance
		 HAVING u.balance <> COALESCE(SUM(l.amount), 0)
		  ORDER BY u.id`)
	if err != nil {
		return nil, fmt.Errorf("ledger: verify: %w", err)
	}
	defer rows.Close()
	var out []Mismatch
	for rows.Next() {
		var m Mismatch
		if err := rows.Scan(&m.UserID, &m.Cached, &m.Sum); err != nil {
			return nil, fmt.Errorf("ledger: verify scan: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
