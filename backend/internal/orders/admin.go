package orders

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
	"vesmo/internal/fivesim"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
)

// AdminRefund refunds a COMPLETED order by hand (e.g. the SMS was not the
// customer's code). The ledger's one-refund-per-order rule still applies.
func (s *Service) AdminRefund(ctx context.Context, orderID, adminID int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return fmt.Errorf("%w: a reason is required", ErrBadRequest)
	}
	return db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var userID int64
		var status string
		var credits money.Credits
		err := tx.QueryRow(ctx, `SELECT user_id, status, credits FROM orders WHERE id = $1 FOR UPDATE`, orderID).
			Scan(&userID, &status, &credits)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("orders: admin refund: load: %w", err)
		}
		if status != StatusCompleted {
			return ErrNotActive
		}
		oid, aid := orderID, adminID
		if _, err := ledger.Post(ctx, tx, ledger.Entry{UserID: userID, Kind: ledger.KindRefund, Amount: credits,
			OrderID: &oid, AdminID: &aid, Reason: reason}); err != nil {
			if errors.Is(err, ledger.ErrDuplicate) {
				return ErrNotActive
			}
			return fmt.Errorf("orders: admin refund: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE orders SET status = $2, needs_review = false, updated_at = now() WHERE id = $1`,
			orderID, StatusRefunded); err != nil {
			return fmt.Errorf("orders: admin refund: status: %w", err)
		}
		return addEvent(ctx, tx, orderID, StatusCompleted, StatusRefunded, "admin refund: "+reason)
	})
}

// Recheck asks 5SIM about the order now and applies what it says.
func (s *Service) Recheck(ctx context.Context, orderID int64) (fivesim.Order, bool, error) {
	var fid *int64
	err := s.DB.QueryRow(ctx, `SELECT fivesim_id FROM orders WHERE id = $1`, orderID).Scan(&fid)
	if errors.Is(err, pgx.ErrNoRows) {
		return fivesim.Order{}, false, ErrNotFound
	}
	if err != nil {
		return fivesim.Order{}, false, fmt.Errorf("orders: recheck: %w", err)
	}
	if fid == nil {
		return fivesim.Order{}, false, ErrNotActive
	}
	remote, err := s.FiveSim.Check(ctx, *fid)
	if err != nil {
		return fivesim.Order{}, false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	changed, err := s.ApplyRemote(ctx, orderID, remote)
	return remote, changed, err
}

// ResolveReview takes an order out of the review queue.
func (s *Service) ResolveReview(ctx context.Context, orderID int64) error {
	tag, err := s.DB.Exec(ctx, `UPDATE orders SET needs_review = false, updated_at = now() WHERE id = $1`, orderID)
	if err != nil {
		return fmt.Errorf("orders: resolve review: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
