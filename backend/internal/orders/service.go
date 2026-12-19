// Package orders runs the order lifecycle: buying a 5SIM number with credits,
// watching it, and settling it (spec §8). Money rule: credits are debited in
// the same transaction that creates the order, and refunded only when 5SIM
// definitely did not sell us a number.
package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/catalog"
	"vesmo/internal/db"
	"vesmo/internal/fivesim"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
	"vesmo/internal/notify"
)

// FiveSim is the part of the 5SIM API orders need; *fivesim.Client satisfies it.
type FiveSim interface {
	BuyActivation(ctx context.Context, country, operator, product string, maxPrice money.USD4) (fivesim.Order, error)
	Check(ctx context.Context, id int64) (fivesim.Order, error)
	Finish(ctx context.Context, id int64) (fivesim.Order, error)
	Cancel(ctx context.Context, id int64) (fivesim.Order, error)
	Ban(ctx context.Context, id int64) (fivesim.Order, error)
	ListOrders(ctx context.Context, limit, offset int) ([]fivesim.Order, error)
	Profile(ctx context.Context) (fivesim.Profile, error)
}

type Service struct {
	DB      *pgxpool.Pool
	Catalog *catalog.Store
	FiveSim FiveSim
	Notify  notify.Notifier
	Alert   notify.Alerter
	Now     func() time.Time
	Log     *slog.Logger // optional; slog.Default() when nil
}

type Order struct {
	ID               int64
	PublicID         uuid.UUID
	UserID           int64
	Product, Country string
	CountryISO       string // two-letter code from the catalogue; "" when unknown
	Status           string
	Credits          money.Credits
	Phone            string
	ExpiresAt        *time.Time
	SMS              []SMS
	NeedsReview      bool
	CreatedAt        time.Time
}

type SMS struct {
	Sender, Text, Code string
	ReceivedAt         time.Time
}

type BuyRequest struct {
	Product, Country string
	ShownCredits     money.Credits // the price the app displayed
	IdempotencyKey   string        // one per customer tap; retries reuse it
}

// PriceChangedError means the listing price differs from the one shown.
type PriceChangedError struct{ Current money.Credits }

func (e *PriceChangedError) Error() string {
	return fmt.Sprintf("orders: price changed to %d credits", e.Current)
}

var (
	ErrTooManyActive = errors.New("orders: too many active orders")
	ErrNotListed     = errors.New("orders: not listed")
	ErrNoNumbers     = errors.New("orders: no numbers available")
	ErrUnavailable   = errors.New("orders: temporarily unavailable")
	ErrBlocked       = errors.New("orders: account blocked")
	ErrNotFound      = errors.New("orders: not found")
	ErrBadRequest    = errors.New("orders: bad request")
)

const (
	// Order statuses.
	StatusCreated   = "CREATED"
	StatusActive    = "ACTIVE"
	StatusCompleted = "COMPLETED"
	StatusRefunded  = "REFUNDED"
	StatusFailed    = "FAILED"

	maxIdempotencyKeyLen = 128
	// settleTimeout bounds the DB work that records a 5SIM outcome. It runs
	// on a context detached from the request: once 5SIM has answered, the
	// answer must be recorded even if the customer has gone away.
	settleTimeout = 15 * time.Second
)

// errSettled means the order was no longer CREATED when we came to record the
// 5SIM outcome (something else settled it first).
var errSettled = errors.New("orders: order already settled")

func (s *Service) log() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}
	return s.Log
}

// Buy charges the customer and buys a number (spec §8.2). A repeated
// IdempotencyKey returns the existing order unchanged, with no new charge and
// no 5SIM call. Errors: ErrBadRequest, ErrBlocked, ErrTooManyActive,
// ErrNotListed, ErrNoNumbers, *PriceChangedError, ledger.ErrInsufficient and
// ErrUnavailable (5SIM failed or its answer was ambiguous).
func (s *Service) Buy(ctx context.Context, userID int64, r BuyRequest) (Order, error) {
	if r.IdempotencyKey == "" || len(r.IdempotencyKey) > maxIdempotencyKeyLen {
		return Order{}, fmt.Errorf("%w: idempotency key must be 1-%d bytes", ErrBadRequest, maxIdempotencyKeyLen)
	}
	o, maxCost, existing, err := s.reserve(ctx, userID, r)
	if err != nil || existing {
		return o, err
	}

	// UNVERIFIED ASSUMPTION (revisit after Phase 0, docs/5sim-api-reference.md):
	// 5SIM enforces maxPrice when operator is "any", so we never pay more than
	// the listing's MaxCost. If Phase 0 shows it does not, buy the cheapest
	// in-stock operator explicitly instead.
	//
	// Credits are already debited, so the purchase must not depend on the
	// customer's connection: a disconnect would otherwise abort the call and
	// leave the order CREATED with credits held until recovery. The 5SIM
	// client still bounds the call with its own per-call deadline.
	ctx = context.WithoutCancel(ctx)
	remote, callErr := s.FiveSim.BuyActivation(ctx, r.Country, "any", r.Product, maxCost)
	if callErr != nil && ambiguous(ctx, callErr) {
		// We cannot know whether 5SIM sold us a number. Never refund here:
		// the order stays CREATED and the reconciler settles it.
		s.log().WarnContext(ctx, "orders: 5SIM buy outcome unknown; order left CREATED for recovery",
			"order", o.ID, "err", callErr)
		return Order{}, fmt.Errorf("%w (5SIM outcome unknown: %v)", ErrUnavailable, callErr)
	}

	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	if callErr != nil {
		return Order{}, s.failBuy(sctx, o, callErr)
	}
	return s.activate(sctx, o, remote)
}

// ambiguous reports whether a BuyActivation error leaves it unknown whether
// 5SIM sold us a number.
func ambiguous(ctx context.Context, err error) bool {
	return errors.Is(err, fivesim.ErrTransport) || errors.Is(err, fivesim.ErrRateLimited) ||
		errors.Is(err, fivesim.ErrServerOffline) ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil
}

// reserve is transaction 1: checks, the CREATED order row and the debit. When
// the idempotency key was already used it returns that order with existing=true.
func (s *Service) reserve(ctx context.Context, userID int64, r BuyRequest) (o Order, maxCost money.USD4, existing bool, err error) {
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		// The user row lock serialises one customer's buys, so the key,
		// active-count and balance checks below cannot race.
		var blocked *time.Time
		err := tx.QueryRow(ctx, `SELECT blocked_at FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&blocked)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("orders: %w: %d", ledger.ErrUnknownUser, userID)
		}
		if err != nil {
			return fmt.Errorf("orders: lock user: %w", err)
		}
		if blocked != nil {
			return ErrBlocked
		}

		// Checked before ledger.Post: on a retry at zero balance Post would
		// report ErrInsufficient rather than a duplicate.
		prev, err := getOrder(ctx, tx, `user_id = $1 AND idempotency_key = $2`, userID, r.IdempotencyKey)
		if err == nil {
			o, existing = prev, true
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}

		st, err := catalog.LoadSettings(ctx, tx)
		if err != nil {
			return err
		}
		var open int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM orders WHERE user_id = $1 AND status IN ('CREATED','ACTIVE')`, userID).Scan(&open); err != nil {
			return fmt.Errorf("orders: count active: %w", err)
		}
		if open >= st.MaxActiveOrders {
			return ErrTooManyActive
		}

		l, err := catalog.LoadListing(ctx, tx, r.Product, r.Country)
		if errors.Is(err, catalog.ErrNotListed) {
			return ErrNotListed
		}
		if err != nil {
			return err
		}
		if !l.InStock {
			return ErrNoNumbers
		}
		if l.MaxCost <= 0 {
			// Defence in depth: never buy without a price cap.
			s.log().ErrorContext(ctx, "orders: listing has no max cost; refusing to buy",
				"product", r.Product, "country", r.Country)
			return ErrNotListed
		}
		if l.Credits != r.ShownCredits {
			return &PriceChangedError{Current: l.Credits}
		}

		o = Order{UserID: userID, Product: r.Product, Country: r.Country, Status: StatusCreated,
			Credits: l.Credits, SMS: []SMS{}}
		if err := tx.QueryRow(ctx, `
			INSERT INTO orders (user_id, product, country, credits, max_cost_usd4, credit_value_usd6,
			                    fx_kobo_per_usd, credit_value_kobo, status, idempotency_key)
			SELECT $1, $2, $3, $4, $5, $6, s.fx_kobo_per_usd, s.credit_value_kobo, 'CREATED', $7
			FROM settings s WHERE s.id = 1
			RETURNING id, public_id, created_at, `+countryISOCol,
			userID, r.Product, r.Country, int64(l.Credits), int64(l.MaxCost), st.CreditValueUSD6,
			r.IdempotencyKey).Scan(&o.ID, &o.PublicID, &o.CreatedAt, &o.CountryISO); err != nil {
			return fmt.Errorf("orders: insert: %w", err)
		}
		if err := addEvent(ctx, tx, o.ID, "", StatusCreated, ""); err != nil {
			return err
		}
		maxCost = l.MaxCost
		_, err = ledger.Post(ctx, tx, ledger.Entry{UserID: userID, Kind: ledger.KindPurchase,
			Amount: -l.Credits, OrderID: &o.ID})
		return err
	})
	if err != nil {
		return Order{}, 0, false, err
	}
	return o, maxCost, existing, nil
}

// activate is transaction 2 after a successful buy. If it cannot record the
// number, the order stays CREATED (charged, NOT refunded) so the reconciler
// can adopt the 5SIM order.
func (s *Service) activate(ctx context.Context, o Order, remote fivesim.Order) (Order, error) {
	if remote.ID <= 0 {
		// A 2xx without an order id: 5SIM acted but we cannot tell on what.
		s.log().ErrorContext(ctx, "orders: 5SIM buy returned no order id; order left CREATED for recovery", "order", o.ID)
		return Order{}, fmt.Errorf("%w (5SIM returned no order id)", ErrUnavailable)
	}
	var cost *int64
	if remote.Price > 0 {
		c := int64(remote.Price)
		cost = &c
	} else {
		s.log().WarnContext(ctx, "orders: 5SIM order has no price; cost_usd4 left NULL",
			"order", o.ID, "fivesim_id", remote.ID)
	}
	var expires *time.Time
	if !remote.Expires.IsZero() {
		e := remote.Expires
		expires = &e
	}

	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE orders SET status = 'ACTIVE', fivesim_id = $2, phone = $3, operator = $4,
			       cost_usd4 = $5, expires_at = $6, updated_at = now()
			 WHERE id = $1 AND status = 'CREATED'`,
			o.ID, remote.ID, remote.Phone, remote.Operator, cost, expires)
		if err != nil {
			return fmt.Errorf("orders: activate: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return errSettled
		}
		return addEvent(ctx, tx, o.ID, StatusCreated, StatusActive, fmt.Sprintf("5sim order %d", remote.ID))
	})
	if err != nil {
		s.log().ErrorContext(ctx, "orders: bought 5SIM number not recorded; order left CREATED for the reconciler",
			"order", o.ID, "fivesim_id", remote.ID, "err", err)
		s.alert(ctx, "order-record", fmt.Sprintf("order %d: could not record 5SIM order %d: %v", o.ID, remote.ID, err))
		return Order{}, fmt.Errorf("%w (recording 5SIM order %d: %w)", ErrUnavailable, remote.ID, err)
	}
	o.Status, o.Phone, o.ExpiresAt = StatusActive, remote.Phone, expires
	return o, nil
}

// failBuy is transaction 2 after a definite 5SIM failure: FAILED + refund.
func (s *Service) failBuy(ctx context.Context, o Order, callErr error) error {
	if key, msg := alertFor(callErr); key != "" {
		s.alert(ctx, key, msg)
	}
	err := s.markFailed(ctx, o, truncate(callErr.Error(), 500))
	if err != nil {
		// Still CREATED and charged; the reconciler fails and refunds it.
		s.log().ErrorContext(ctx, "orders: refund after failed buy not recorded; order left CREATED for recovery",
			"order", o.ID, "buy_err", callErr, "err", err)
		s.alert(ctx, "order-record", fmt.Sprintf("order %d: could not record failed buy: %v", o.ID, err))
		return fmt.Errorf("%w (5SIM: %v; recording refund: %w)", ErrUnavailable, callErr, err)
	}
	if errors.Is(callErr, fivesim.ErrNoFreePhones) {
		return ErrNoNumbers
	}
	return fmt.Errorf("%w (5SIM: %v)", ErrUnavailable, callErr)
}

// markFailed moves a CREATED order to FAILED and refunds it in one
// transaction. It returns errSettled when the order was no longer CREATED.
func (s *Service) markFailed(ctx context.Context, o Order, note string) error {
	return db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE orders SET status = 'FAILED', updated_at = now() WHERE id = $1 AND status = 'CREATED'`, o.ID)
		if err != nil {
			return fmt.Errorf("orders: fail: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return errSettled
		}
		if err := addEvent(ctx, tx, o.ID, StatusCreated, StatusFailed, note); err != nil {
			return err
		}
		_, err = ledger.Post(ctx, tx, ledger.Entry{UserID: o.UserID, Kind: ledger.KindRefund,
			Amount: o.Credits, OrderID: &o.ID})
		return err
	})
}

// alertFor picks the owner alert for a definite buy failure ("" = none).
func alertFor(err error) (key, msg string) {
	switch {
	case errors.Is(err, fivesim.ErrNoFreePhones):
		return "", ""
	case errors.Is(err, fivesim.ErrNotEnoughBalance):
		return "fivesim-balance", "5SIM account balance is too low to buy numbers; top it up"
	case errors.Is(err, fivesim.ErrNotEnoughRating):
		return "fivesim-rating", "5SIM account rating is too low to buy numbers"
	case errors.Is(err, fivesim.ErrNoAPIKey):
		return "fivesim-key", "5SIM API key is not configured; buying is down"
	case errors.Is(err, fivesim.ErrUnauthorized):
		return "fivesim-key", "5SIM rejected the API key; buying is down"
	default:
		return "fivesim-buy-error", "5SIM buy failed: " + truncate(err.Error(), 300)
	}
}

func (s *Service) alert(ctx context.Context, key, msg string) {
	if s.Alert == nil {
		s.log().ErrorContext(ctx, "orders: alert (no alerter configured)", "key", key, "message", msg)
		return
	}
	if err := s.Alert.Alert(ctx, key, msg); err != nil {
		s.log().ErrorContext(ctx, "orders: alert failed", "key", key, "message", msg, "err", err)
	}
}

func addEvent(ctx context.Context, tx pgx.Tx, orderID int64, from, to, note string) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO order_events (order_id, from_status, to_status, note) VALUES ($1, NULLIF($2, ''), $3, $4)`,
		orderID, from, to, note)
	if err != nil {
		return fmt.Errorf("orders: event: %w", err)
	}
	return nil
}

// truncate makes s safe for a Postgres text column (valid UTF-8, no NUL) and
// cuts it to at most n bytes without splitting a character. 5SIM error bodies
// end up here, and a rejected note must not abort a refund.
func truncate(s string, n int) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}
