package payments

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"vesmo/internal/currency"
)

// ErrPurchaseMismatch means a Play purchase belongs to another account.
var ErrPurchaseMismatch = errors.New("payments: purchase belongs to another account")

func playReference(token string) string {
	h := sha256.Sum256([]byte(token))
	return "PLAY" + strings.ToUpper(hex.EncodeToString(h[:]))[:20]
}

// SubmitPlay verifies a Play purchase with Google and credits the pack once.
// Email verification is not required: Google has already charged the
// customer. A blocked account is refused and the purchase is left unconsumed,
// so Google refunds it automatically.
func (s *Service) SubmitPlay(ctx context.Context, userID int64, productID, token string) (Payment, error) {
	if s.Play == nil {
		return Payment{}, ErrPlayNotConfigured
	}
	var publicID uuid.UUID
	var blocked *time.Time
	if err := s.DB.QueryRow(ctx, `SELECT public_id, blocked_at FROM users WHERE id = $1`, userID).Scan(&publicID, &blocked); err != nil {
		return Payment{}, fmt.Errorf("payments: load user: %w", err)
	}
	if blocked != nil {
		return Payment{}, ErrBlocked
	}
	pack, err := PackByPlayProduct(ctx, s.DB, productID)
	if err != nil {
		return Payment{}, err
	}
	pp, err := s.Play.GetPurchase(ctx, productID, token)
	if err != nil {
		return Payment{}, err
	}
	// The app sets the account ID on every purchase; one without it, or with
	// another customer's, is not credited here.
	if pp.AccountID != publicID.String() {
		return Payment{}, ErrPurchaseMismatch
	}
	return s.playSettle(ctx, userID, pack, token, pp)
}

// playSettle records the purchase for userID (once per token) and applies
// Google's state to it; a purchased state grants exactly the pack's credits.
// The sale is recorded in US dollars at the pack's dollar price, an estimate
// until Google reports what it collected.
func (s *Service) playSettle(ctx context.Context, userID int64, pack Pack, token string, pp PlayPurchase) (Payment, error) {
	if pack.PlayProductID == nil {
		return Payment{}, ErrPackNotFound
	}
	cs, err := currency.Load(ctx, s.DB)
	if err != nil {
		return Payment{}, err
	}
	if _, err := s.DB.Exec(ctx, `
		INSERT INTO payments (reference, user_id, provider, pack_id, pack_credits, expected_kobo, std_credits, std_kobo,
		                      status, play_product_id, play_purchase_token, currency, rate_e4, play_test)
		VALUES ($1, $2, 'play', $3, $4, $5, $4, $5, 'pending', $6, $7, 'USD', NULLIF($8::bigint, 0), $9)
		ON CONFLICT DO NOTHING`, playReference(token), userID, pack.ID, pack.Credits, pack.USDCents, *pack.PlayProductID, token,
		cs["USD"].Rate(), pp.Test); err != nil {
		return Payment{}, fmt.Errorf("payments: insert play payment: %w", err)
	}
	p, err := getPayment(ctx, s.DB, `play_purchase_token = $1`, token)
	if err != nil {
		return Payment{}, err
	}
	if p.UserID != userID {
		return Payment{}, ErrPurchaseMismatch
	}
	// The stored payment is the snapshot: a purchase that was pending settles
	// at the pack's price and credits from when it was bought.
	o := Outcome{Status: "pending", Currency: p.Currency, PaidMinor: p.ExpectedMinor, ProviderRef: pp.OrderID}
	switch pp.State {
	case 0:
		o.Status = "succeeded"
	case 1:
		o.Status = "failed"
	}
	p, err = s.settle(ctx, p.ID, o)
	if err != nil {
		return Payment{}, err
	}
	if p.Status == "succeeded" {
		if err := s.consume(ctx, p.ID, *pack.PlayProductID, token, pp.Consumed); err != nil {
			s.log().WarnContext(ctx, "payments: consume failed; worker will retry", "payment", p.Reference, "err", err)
		}
	}
	return p, nil
}

// consume tells Google the pack was delivered (so it can be bought again) and
// records it. Idempotent.
func (s *Service) consume(ctx context.Context, paymentID int64, productID, token string, already bool) error {
	if !already {
		if err := s.Play.Consume(ctx, productID, token); err != nil {
			return err
		}
	}
	_, err := s.DB.Exec(ctx, `UPDATE payments SET play_consumed_at = now(), updated_at = now()
		WHERE id = $1 AND play_consumed_at IS NULL`, paymentID)
	return err
}

// ConsumePending retries consumption of credited Play purchases.
func (s *Service) ConsumePending(ctx context.Context) error {
	if s.Play == nil {
		return nil
	}
	rows, err := s.DB.Query(ctx, `SELECT id, play_product_id, play_purchase_token FROM payments
		WHERE provider = 'play' AND status = 'succeeded' AND play_consumed_at IS NULL ORDER BY id LIMIT 200`)
	if err != nil {
		return fmt.Errorf("payments: consume list: %w", err)
	}
	type item struct {
		id             int64
		product, token string
	}
	var list []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.product, &it.token); err != nil {
			rows.Close()
			return err
		}
		list = append(list, it)
	}
	rows.Close()
	var failed int
	for _, it := range list {
		if err := s.consume(ctx, it.id, it.product, it.token, false); err != nil {
			failed++
			s.log().WarnContext(ctx, "payments: consume retry failed", "payment", it.id, "err", err)
		}
	}
	if failed > 0 {
		return fmt.Errorf("payments: %d of %d consumes failed", failed, len(list))
	}
	return nil
}

// Recheck asks the provider about a pending payment again (admin action).
// Settled payments are returned unchanged.
func (s *Service) Recheck(ctx context.Context, paymentID int64) (Payment, error) {
	p, err := getPayment(ctx, s.DB, `id = $1`, paymentID)
	if err != nil || p.Status != "pending" {
		return p, err
	}
	if p.Provider == "korapay" {
		return s.verifyKorapay(ctx, p)
	}
	if s.Play == nil {
		return p, ErrPlayNotConfigured
	}
	var product, token string
	if err := s.DB.QueryRow(ctx, `SELECT play_product_id, play_purchase_token FROM payments WHERE id = $1`, p.ID).
		Scan(&product, &token); err != nil {
		return p, fmt.Errorf("payments: recheck: %w", err)
	}
	pp, err := s.Play.GetPurchase(ctx, product, token)
	if err != nil {
		return p, err
	}
	pack, err := PackByID(ctx, s.DB, p.PackID)
	if err != nil {
		return p, err
	}
	return s.playSettle(ctx, p.UserID, pack, token, pp)
}
