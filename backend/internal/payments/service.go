package payments

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/currency"
	"vesmo/internal/db"
	"vesmo/internal/korapay"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
	"vesmo/internal/notify"
	"vesmo/internal/secrets"
)

var (
	ErrEmailUnverified = errors.New("payments: email not verified")
	ErrBlocked         = errors.New("payments: account blocked")
	ErrNotFound        = errors.New("payments: payment not found")
	ErrUnavailable     = errors.New("payments: temporarily unavailable")
	ErrTooManyStarts   = errors.New("payments: too many payments started, try again later")
	// ErrCurrencyUnavailable: the currency is off, unknown or has no rate.
	ErrCurrencyUnavailable = errors.New("payments: top-ups aren't available in this currency")
	// ErrPriceChanged: the price differs from the one the customer was shown.
	ErrPriceChanged = errors.New("payments: the price changed")
	// ErrKorapayOffInApp means the owner switched Korapay off in the app; the
	// website keeps it.
	ErrKorapayOffInApp = errors.New("payments: korapay is off in the app")
)

// maxStartsPerHour caps Korapay checkouts a customer can open per hour, so a
// loop cannot flood Korapay with charges on the owner's account.
const maxStartsPerHour = 10

// KorapayAPI is the part of korapay.Client payments use.
type KorapayAPI interface {
	Initialize(ctx context.Context, r korapay.InitRequest) (string, error)
	Query(ctx context.Context, reference string) (korapay.Charge, error)
}

// SecretGetter reads an admin-managed credential; *secrets.Store satisfies it.
type SecretGetter interface {
	Get(ctx context.Context, name string) (string, error)
}

// Service runs customer payments. All credit grants go through settle.
type Service struct {
	DB      *pgxpool.Pool
	Korapay KorapayAPI
	Play    Play         // optional until Google Play is configured
	Push    PushVerifier // verifies Play notification pushes
	Secrets SecretGetter
	Alert   notify.Alerter // optional
	Now     func() time.Time
	Log     *slog.Logger // optional
}

// Payment is one attempt to buy a pack.
type Payment struct {
	ID             int64
	PublicID       uuid.UUID
	Reference      string
	UserID         int64
	Provider       string // korapay | play
	Status         string // pending | succeeded | failed | expired | reversed
	PackID         int64
	PackCredits    money.Credits
	Currency       string
	RateE4         int64 // the currency's rate when priced; 0 if the previous release left it out
	ExpectedMinor  int64 // amounts are in Currency's minor unit
	StdCredits     money.Credits
	StdMinor       int64
	PaidMinor      *int64
	CreditsGranted *money.Credits
	CheckoutURL    string
	CreatedAt      time.Time
}

// Outcome is what a provider says happened to a payment.
type Outcome struct {
	Status      string // succeeded | failed | pending
	Currency    string
	PaidMinor   int64 // in Currency's minor unit
	FeeMinor    int64
	ProviderRef string
}

const paymentCols = `id, public_id, reference, user_id, provider, status, pack_id, pack_credits, currency,
	COALESCE(rate_e4, 0), expected_kobo, std_credits, std_kobo, paid_kobo, credits_granted, COALESCE(checkout_url, ''), created_at`

func scanPayment(row pgx.Row) (Payment, error) {
	var p Payment
	err := row.Scan(&p.ID, &p.PublicID, &p.Reference, &p.UserID, &p.Provider, &p.Status, &p.PackID, &p.PackCredits,
		&p.Currency, &p.RateE4, &p.ExpectedMinor, &p.StdCredits, &p.StdMinor, &p.PaidMinor, &p.CreditsGranted,
		&p.CheckoutURL, &p.CreatedAt)
	return p, err
}

func getPayment(ctx context.Context, q db.Querier, where string, args ...any) (Payment, error) {
	p, err := scanPayment(q.QueryRow(ctx, `SELECT `+paymentCols+` FROM payments WHERE `+where, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return Payment{}, ErrNotFound
	}
	if err != nil {
		return Payment{}, fmt.Errorf("payments: get: %w", err)
	}
	return p, nil
}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}
	return s.Log
}

func (s *Service) alert(ctx context.Context, key, msg string) {
	if s.Alert == nil {
		s.log().ErrorContext(ctx, "payments: alert", "key", key, "message", msg)
		return
	}
	if err := s.Alert.Alert(ctx, key, msg); err != nil {
		s.log().ErrorContext(ctx, "payments: alert failed", "key", key, "err", err)
	}
}

func newReference(prefix string) (string, error) {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("payments: reference: %w", err)
	}
	return prefix + strings.ToUpper(hex.EncodeToString(b)), nil
}

// Popup holds what the website needs to open Korapay's checkout pop-up.
type Popup struct {
	Key, Reference, Currency, NotificationURL, CustomerName, CustomerEmail string
	AmountMinor                                                            int64
}

// StartKorapay creates a pending Korapay payment for a pack in currency cur
// ("" means NGN, for apps that predate currencies) and returns it with its
// checkout URL. shownMinor, when set, is the price the customer saw; any other
// price is refused with ErrPriceChanged. extTxnToken is Google's
// billing-choice token for this purchase, reported once the payment succeeds.
// With popup, no checkout URL is made: the returned Popup carries what the
// website needs to open Korapay's own pop-up instead.
func (s *Service) StartKorapay(ctx context.Context, userID, packID int64, cur string, shownMinor *int64, extTxnToken string, popup bool) (Payment, *Popup, error) {
	var email, name string
	var verified, blocked *time.Time
	err := s.DB.QueryRow(ctx, `SELECT email, name, email_verified_at, blocked_at FROM users WHERE id = $1`, userID).
		Scan(&email, &name, &verified, &blocked)
	if err != nil {
		return Payment{}, nil, fmt.Errorf("payments: load user: %w", err)
	}
	switch {
	case blocked != nil:
		return Payment{}, nil, ErrBlocked
	case verified == nil:
		return Payment{}, nil, ErrEmailUnverified
	}
	cfg, err := LoadConfig(ctx, s.DB)
	if err != nil {
		return Payment{}, nil, err
	}
	if !popup && !cfg.KorapayInApp {
		return Payment{}, nil, ErrKorapayOffInApp
	}
	pack, err := PackByID(ctx, s.DB, packID)
	if err != nil {
		return Payment{}, nil, err
	}
	if !pack.Active {
		return Payment{}, nil, ErrPackNotFound
	}
	cur = strings.ToUpper(strings.TrimSpace(cur))
	if cur == "" {
		cur = "NGN"
	}
	cs, err := currency.Load(ctx, s.DB)
	if err != nil {
		return Payment{}, nil, err
	}
	c, ok := cs[cur]
	if !ok || !c.Enabled || c.Rate() <= 0 {
		return Payment{}, nil, ErrCurrencyUnavailable
	}
	price, err := PackPrice(pack, c)
	if errors.Is(err, ErrNoPrice) {
		return Payment{}, nil, ErrPackNotFound // not for sale in this currency
	}
	if err != nil {
		return Payment{}, nil, err
	}
	if shownMinor != nil && *shownMinor != price {
		return Payment{}, nil, ErrPriceChanged
	}
	if cfg.PublicAPIURL == "" {
		s.alert(ctx, "payments-unconfigured", "Korapay payments need the public API URL in admin settings.")
		return Payment{}, nil, fmt.Errorf("%w: public API URL not set", ErrUnavailable)
	}
	if popup && cfg.KorapayPublicKey == "" {
		s.alert(ctx, "payments-unconfigured", "Website payments need the Korapay public key in admin settings.")
		return Payment{}, nil, fmt.Errorf("%w: korapay public key not set", ErrUnavailable)
	}
	if _, err := s.Secrets.Get(ctx, secrets.KorapaySecretKey); err != nil {
		s.alert(ctx, "payments-unconfigured", "Korapay payments need the Korapay secret key in admin settings.")
		return Payment{}, nil, fmt.Errorf("%w: korapay key: %v", ErrUnavailable, err)
	}
	var recent int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM payments WHERE user_id = $1 AND provider = 'korapay'
		AND created_at > now() - interval '1 hour'`, userID).Scan(&recent); err != nil {
		return Payment{}, nil, fmt.Errorf("payments: count starts: %w", err)
	}
	if recent >= maxStartsPerHour {
		return Payment{}, nil, ErrTooManyStarts
	}
	stdC, stdM, err := StandardRate(ctx, s.DB, c)
	if err != nil {
		return Payment{}, nil, err
	}
	ref, err := newReference("VSM")
	if err != nil {
		return Payment{}, nil, err
	}
	p, err := scanPayment(s.DB.QueryRow(ctx, `
		INSERT INTO payments (reference, user_id, provider, pack_id, pack_credits, expected_kobo, std_credits, std_kobo,
		                      status, ext_txn_token, currency, rate_e4)
		VALUES ($1, $2, 'korapay', $3, $4, $5, $6, $7, 'pending', NULLIF($8, ''), $9, $10)
		RETURNING `+paymentCols, ref, userID, pack.ID, pack.Credits, price, stdC, stdM, extTxnToken, c.Code, c.Rate()))
	if err != nil {
		return Payment{}, nil, fmt.Errorf("payments: insert: %w", err)
	}
	if name == "" {
		name = "Vesmo customer"
	}
	base := strings.TrimRight(cfg.PublicAPIURL, "/")
	if popup {
		// The website opens Korapay's own pop-up with these details, so no
		// checkout link is made. Credits still come only from what Korapay
		// reports when we query the charge.
		return p, &Popup{Key: cfg.KorapayPublicKey, Reference: ref, AmountMinor: price, Currency: c.Code,
			CustomerName: name, CustomerEmail: email, NotificationURL: base + "/v1/webhooks/korapay"}, nil
	}
	url, err := s.Korapay.Initialize(ctx, korapay.InitRequest{
		Reference: ref, AmountMinor: price, Currency: c.Code, CustomerName: name, CustomerEmail: email,
		NotificationURL: base + "/v1/webhooks/korapay", RedirectURL: base + "/v1/payments/korapay/return",
		Narration: "Vesmo credits",
	})
	if err != nil {
		if _, uerr := s.DB.Exec(ctx, `UPDATE payments SET status='failed', note=$2, updated_at=now() WHERE id=$1`,
			p.ID, truncate("initialize: "+err.Error(), 300)); uerr != nil {
			s.log().ErrorContext(ctx, "payments: mark init failure", "payment", p.ID, "err", uerr)
		}
		s.alert(ctx, "korapay-init", "Korapay checkout could not be created: "+truncate(err.Error(), 200))
		return Payment{}, nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if _, err := s.DB.Exec(ctx, `UPDATE payments SET checkout_url=$2, updated_at=now() WHERE id=$1`, p.ID, url); err != nil {
		return Payment{}, nil, fmt.Errorf("payments: store checkout url: %w", err)
	}
	p.CheckoutURL = url
	return p, nil, nil
}

// settle applies a provider outcome to a pending payment. It is the only
// place credits are granted for money, and it acts at most once per payment:
// the row lock serialises callers and only a pending payment changes.
func (s *Service) settle(ctx context.Context, paymentID int64, o Outcome) (Payment, error) {
	var out Payment
	var review string
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		p, err := getPayment(ctx, tx, `id = $1 FOR UPDATE`, paymentID)
		if err != nil {
			return err
		}
		out = p
		if p.Status != "pending" {
			return nil
		}
		switch o.Status {
		case "pending":
			_, err := tx.Exec(ctx, `UPDATE payments SET updated_at = now() WHERE id = $1`, p.ID)
			return err
		case "failed":
			if _, err := tx.Exec(ctx, `UPDATE payments SET status='failed', provider_ref=NULLIF($2,''), updated_at=now()
				WHERE id=$1`, p.ID, o.ProviderRef); err != nil {
				return fmt.Errorf("payments: mark failed: %w", err)
			}
			out.Status = "failed"
			return nil
		case "succeeded":
		default:
			return fmt.Errorf("payments: unknown outcome %q", o.Status)
		}
		cfg, err := LoadConfig(ctx, tx)
		if err != nil {
			return err
		}
		rate := p.RateE4
		if rate <= 0 { // priced by the previous release
			cs, err := currency.Load(ctx, tx)
			if err != nil {
				return err
			}
			rate = cs[p.Currency].Rate()
		}
		var credits money.Credits
		paid, providerFee, googleFee := o.PaidMinor, o.FeeMinor, int64(0)
		if o.Currency != p.Currency {
			review = fmt.Sprintf("paid %s, expected %s; no credits granted",
				currency.Format(o.PaidMinor, o.Currency), currency.Format(p.ExpectedMinor, p.Currency))
			paid, providerFee = 0, 0
		} else {
			credits = CreditsFor(paid, p.ExpectedMinor, p.PackCredits, p.StdCredits, p.StdMinor)
			feeBP := cfg.GoogleExternalFeeBP
			if p.Provider == "play" {
				feeBP = cfg.PlayFeeBP
			}
			googleFee = paid * feeBP / 10000
			if credits == 0 {
				review = fmt.Sprintf("paid %s, too little for any credits", currency.Format(paid, p.Currency))
			}
		}
		if credits > 0 {
			pid := p.ID
			if _, err := ledger.Post(ctx, tx, ledger.Entry{UserID: p.UserID, Kind: ledger.KindTopup, Amount: credits, PaymentID: &pid}); err != nil {
				return fmt.Errorf("payments: credit: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE payments SET status='succeeded', paid_kobo=$2, provider_fee_kobo=$3, google_fee_kobo=$4,
			       credits_granted=$5, provider_ref=NULLIF($6,''), settled_at=now(), updated_at=now(),
			       rate_e4=COALESCE(rate_e4, NULLIF($7::bigint, 0)), paid_usd4=$8, fees_usd4=$9
			 WHERE id=$1`, p.ID, paid, providerFee, googleFee, credits, o.ProviderRef, rate,
			currency.ToUSD4(paid, rate), currency.ToUSD4(providerFee+googleFee, rate)); err != nil {
			return fmt.Errorf("payments: mark succeeded: %w", err)
		}
		if review != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO reconcile_items (kind, ref, detail) VALUES ('payment-review', $1, $2)
				ON CONFLICT (kind, ref) DO NOTHING`, p.Reference, review); err != nil {
				return fmt.Errorf("payments: reconcile item: %w", err)
			}
		}
		out.Status, out.PaidMinor, out.CreditsGranted = "succeeded", &paid, &credits
		return nil
	})
	if err != nil {
		return Payment{}, err
	}
	if review != "" {
		s.alert(ctx, "payment-review:"+out.Reference, "Payment "+out.Reference+" needs review: "+review)
	}
	return out, nil
}

// verifyKorapay asks Korapay for the charge and settles what it reports. The
// webhook body is never trusted. A charge Korapay does not know yet stays
// pending. Errors are transient (retry later).
func (s *Service) verifyKorapay(ctx context.Context, p Payment) (Payment, error) {
	ch, err := s.Korapay.Query(ctx, p.Reference)
	if errors.Is(err, korapay.ErrNotFound) {
		return p, nil
	}
	if err != nil {
		return p, fmt.Errorf("payments: query %s: %w", p.Reference, err)
	}
	o := Outcome{Status: "pending", Currency: ch.Currency, PaidMinor: ch.PaidMinor, FeeMinor: ch.FeeMinor, ProviderRef: ch.PaymentReference}
	switch ch.Status {
	case "success":
		o.Status = "succeeded"
	case "failed", "expired", "cancelled", "canceled":
		o.Status = "failed"
	}
	return s.settle(ctx, p.ID, o)
}

// Get returns one of the user's payments.
func (s *Service) Get(ctx context.Context, userID int64, publicID uuid.UUID) (Payment, error) {
	return getPayment(ctx, s.DB, `public_id = $1 AND user_id = $2`, publicID, userID)
}

// Check re-asks Korapay about the user's pending payment and returns its
// current state. A Korapay hiccup is logged and the stored state returned.
func (s *Service) Check(ctx context.Context, userID int64, publicID uuid.UUID) (Payment, error) {
	p, err := s.Get(ctx, userID, publicID)
	if err != nil || p.Status != "pending" || p.Provider != "korapay" {
		return p, err
	}
	np, err := s.verifyKorapay(ctx, p)
	if err != nil {
		s.log().WarnContext(ctx, "payments: check failed", "payment", p.Reference, "err", err)
		return p, nil
	}
	return np, nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
