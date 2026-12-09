package orders

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
	"vesmo/internal/fivesim"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
)

var (
	ErrHasSMS         = errors.New("orders: an SMS has already arrived")
	ErrCancelCooldown = errors.New("orders: too many cancellations, try again later")
	ErrNotActive      = errors.New("orders: not allowed in the order's current state")
)

const (
	// stuckAfter: an ACTIVE order that 5SIM still reports as waiting this long
	// after its expiry is flagged for the owner to review.
	stuckAfter = 10 * time.Minute

	noteCustomerCancel = "customer_cancel"
	noteCustomerBan    = "customer_ban"

	maxSMSText   = 2000
	maxSMSField  = 200
	maxNoteBytes = 1000
)

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// ApplyRemote records what 5SIM reports for an order (spec §8.1, §8.3) and
// reports whether anything changed. Customers are notified of each newly
// stored SMS after the transaction commits.
func (s *Service) ApplyRemote(ctx context.Context, orderID int64, remote fivesim.Order) (bool, error) {
	return s.applyRemote(ctx, orderID, remote, "")
}

// newSMS is a notification to send once the transaction has committed.
type newSMS struct {
	userID   int64
	publicID uuid.UUID
	code     string
	text     string
}

// applyRemote is ApplyRemote with an event note for the refund (customer
// cancel/ban); an empty note means "5sim <STATUS>".
func (s *Service) applyRemote(ctx context.Context, orderID int64, remote fivesim.Order, note string) (bool, error) {
	var changed bool
	var notes []newSMS
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		changed, notes = false, nil
		var (
			userID   int64
			publicID uuid.UUID
			status   string
			credits  int64
			expires  *time.Time
			review   bool
		)
		err := tx.QueryRow(ctx, `SELECT user_id, public_id, status, credits, expires_at, needs_review
			FROM orders WHERE id = $1 FOR UPDATE`, orderID).
			Scan(&userID, &publicID, &status, &credits, &expires, &review)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("orders: apply: lock: %w", err)
		}
		// Terminal orders never change, and a CREATED order is not ours to
		// settle here (recovery adopts it first). COMPLETED only gains SMS.
		if status != StatusActive && status != StatusCompleted {
			return nil
		}

		for _, m := range remote.SMS {
			at := m.CreatedAt
			if at.IsZero() {
				at = m.Date
			}
			if at.IsZero() {
				at = s.now()
			}
			text := truncate(m.Text, maxSMSText)
			tag, err := tx.Exec(ctx, `INSERT INTO order_sms (order_id, sender, text, code, received_at)
				VALUES ($1, $2, $3, NULLIF($4, ''), $5) ON CONFLICT (order_id, received_at, text) DO NOTHING`,
				orderID, truncate(m.Sender, maxSMSField), text, truncate(m.Code, maxSMSField), at.UTC())
			if err != nil {
				return fmt.Errorf("orders: apply: sms: %w", err)
			}
			if tag.RowsAffected() == 1 {
				changed = true
				notes = append(notes, newSMS{userID, publicID, truncate(m.Code, maxSMSField), text})
			}
		}

		if status == StatusCompleted {
			return touch(ctx, tx, orderID)
		}

		// ACTIVE from here.
		switch {
		case len(remote.SMS) > 0:
			return setStatus(ctx, tx, orderID, StatusActive, StatusCompleted, "sms received", false, &changed)
		case remote.Status == "CANCELED" || remote.Status == "TIMEOUT" || remote.Status == "BANNED":
			n := note
			if n == "" {
				n = "5sim " + remote.Status
			}
			if err := setStatus(ctx, tx, orderID, StatusActive, StatusRefunded, n, false, &changed); err != nil {
				return err
			}
			_, err := ledger.Post(ctx, tx, ledger.Entry{UserID: userID, Kind: ledger.KindRefund,
				Amount: money.Credits(credits), OrderID: &orderID})
			return err
		case remote.Status == "FINISHED":
			return setStatus(ctx, tx, orderID, StatusActive, StatusCompleted, "5sim FINISHED without sms", true, &changed)
		case !review && expires != nil && s.now().After(expires.Add(stuckAfter)):
			if _, err := tx.Exec(ctx, `UPDATE orders SET needs_review = true, updated_at = now() WHERE id = $1`, orderID); err != nil {
				return fmt.Errorf("orders: apply: flag stuck: %w", err)
			}
			changed = true
			return nil
		}
		return touch(ctx, tx, orderID)
	})
	if err != nil {
		return false, err
	}
	for _, n := range notes {
		if s.Notify == nil {
			continue
		}
		if nerr := s.Notify.CodeReceived(ctx, n.userID, n.publicID, n.code, n.text); nerr != nil {
			s.log().WarnContext(ctx, "orders: notify failed", "order", orderID, "err", nerr)
		}
	}
	return changed, nil
}

// touch bumps updated_at so the poller rotates through orders fairly.
func touch(ctx context.Context, tx pgx.Tx, orderID int64) error {
	_, err := tx.Exec(ctx, `UPDATE orders SET updated_at = now() WHERE id = $1`, orderID)
	if err != nil {
		return fmt.Errorf("orders: apply: touch: %w", err)
	}
	return nil
}

func setStatus(ctx context.Context, tx pgx.Tx, orderID int64, from, to, note string, review bool, changed *bool) error {
	_, err := tx.Exec(ctx, `UPDATE orders SET status = $2, needs_review = needs_review OR $3, updated_at = now()
		WHERE id = $1`, orderID, to, review)
	if err != nil {
		return fmt.Errorf("orders: apply: status: %w", err)
	}
	*changed = true
	return addEvent(ctx, tx, orderID, from, to, note)
}

// actionTarget loads a customer's order plus its 5SIM id.
func (s *Service) actionTarget(ctx context.Context, userID int64, publicID uuid.UUID) (Order, int64, error) {
	o, err := s.Get(ctx, userID, publicID)
	if err != nil {
		return Order{}, 0, err
	}
	var fid *int64
	if err := s.DB.QueryRow(ctx, `SELECT fivesim_id FROM orders WHERE id = $1`, o.ID).Scan(&fid); err != nil {
		return Order{}, 0, fmt.Errorf("orders: 5sim id: %w", err)
	}
	if fid == nil {
		return o, 0, nil
	}
	return o, *fid, nil
}

// Cancel cancels an ACTIVE order that has no SMS yet and refunds it.
func (s *Service) Cancel(ctx context.Context, userID int64, publicID uuid.UUID) (Order, error) {
	o, fid, err := s.actionTarget(ctx, userID, publicID)
	if err != nil {
		return Order{}, err
	}
	if len(o.SMS) > 0 {
		return Order{}, ErrHasSMS
	}
	if o.Status != StatusActive || fid == 0 {
		return Order{}, ErrNotActive
	}
	settings, err := s.cancelLimit(ctx)
	if err != nil {
		return Order{}, err
	}
	var recent int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM order_events ev JOIN orders o ON o.id = ev.order_id
		WHERE o.user_id = $1 AND ev.note = $2 AND ev.at > now() - interval '1 hour'`,
		userID, noteCustomerCancel).Scan(&recent); err != nil {
		return Order{}, fmt.Errorf("orders: cancel count: %w", err)
	}
	if settings > 0 && recent >= settings {
		return Order{}, ErrCancelCooldown
	}
	return s.customerAction(ctx, userID, publicID, o.ID, fid, s.FiveSim.Cancel, noteCustomerCancel)
}

// ReportUsed tells 5SIM the number was already used on the service (ban) and refunds.
func (s *Service) ReportUsed(ctx context.Context, userID int64, publicID uuid.UUID) (Order, error) {
	o, fid, err := s.actionTarget(ctx, userID, publicID)
	if err != nil {
		return Order{}, err
	}
	if len(o.SMS) > 0 {
		return Order{}, ErrHasSMS
	}
	if o.Status != StatusActive || fid == 0 {
		return Order{}, ErrNotActive
	}
	return s.customerAction(ctx, userID, publicID, o.ID, fid, s.FiveSim.Ban, noteCustomerBan)
}

func (s *Service) customerAction(ctx context.Context, userID int64, publicID uuid.UUID, orderID, fid int64,
	call func(context.Context, int64) (fivesim.Order, error), note string) (Order, error) {
	remote, err := call(ctx, fid)
	if errors.Is(err, fivesim.ErrOrderHasSMS) {
		if cur, cerr := s.FiveSim.Check(ctx, fid); cerr == nil {
			if _, aerr := s.applyRemote(ctx, orderID, cur, ""); aerr != nil {
				s.log().WarnContext(ctx, "orders: apply after has-sms failed", "order", orderID, "err", aerr)
			}
		}
		return Order{}, ErrHasSMS
	}
	if err != nil {
		// The poller and reconciler settle whatever 5SIM did.
		return Order{}, fmt.Errorf("%w (5SIM: %v)", ErrUnavailable, err)
	}
	if _, err := s.applyRemote(ctx, orderID, remote, note); err != nil {
		return Order{}, err
	}
	return s.Get(ctx, userID, publicID)
}

// Done finishes a COMPLETED order at 5SIM.
func (s *Service) Done(ctx context.Context, userID int64, publicID uuid.UUID) (Order, error) {
	o, fid, err := s.actionTarget(ctx, userID, publicID)
	if err != nil {
		return Order{}, err
	}
	if o.Status != StatusCompleted || fid == 0 {
		return Order{}, ErrNotActive
	}
	if err := s.finish(ctx, o.ID, fid); err != nil {
		return Order{}, err
	}
	return s.Get(ctx, userID, publicID)
}

// finish calls 5SIM finish and records finished_at. An order 5SIM no longer
// knows or has expired counts as finished.
func (s *Service) finish(ctx context.Context, orderID, fid int64) error {
	_, err := s.FiveSim.Finish(ctx, fid)
	if err != nil && !errors.Is(err, fivesim.ErrOrderExpired) && !errors.Is(err, fivesim.ErrOrderNotFound) {
		return fmt.Errorf("%w (5SIM: %v)", ErrUnavailable, err)
	}
	if _, err := s.DB.Exec(ctx, `UPDATE orders SET finished_at = $2, updated_at = now()
		WHERE id = $1 AND finished_at IS NULL`, orderID, s.now().UTC()); err != nil {
		return fmt.Errorf("orders: finished_at: %w", err)
	}
	return nil
}

// ReportProblem flags a COMPLETED order for the owner's review queue.
func (s *Service) ReportProblem(ctx context.Context, userID int64, publicID uuid.UUID, note string) error {
	o, err := s.Get(ctx, userID, publicID)
	if err != nil {
		return err
	}
	if o.Status != StatusCompleted {
		return ErrNotActive
	}
	_, err = s.DB.Exec(ctx, `UPDATE orders SET needs_review = true, problem_note = $2, updated_at = now()
		WHERE id = $1`, o.ID, truncate(note, maxNoteBytes))
	if err != nil {
		return fmt.Errorf("orders: report problem: %w", err)
	}
	return nil
}

func (s *Service) cancelLimit(ctx context.Context) (int, error) {
	var n int
	if err := s.DB.QueryRow(ctx, `SELECT cancel_limit_per_hour FROM settings WHERE id = 1`).Scan(&n); err != nil {
		return 0, fmt.Errorf("orders: settings: %w", err)
	}
	return n, nil
}
