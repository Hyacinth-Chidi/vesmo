package payments

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/api/idtoken"

	"vesmo/internal/db"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
)

// ErrNotReversible means the payment never granted credits that could be taken back.
var ErrNotReversible = errors.New("payments: payment cannot be reversed")

// PushVerifier checks the OIDC token Pub/Sub attaches to push requests and
// returns the verified service-account email.
type PushVerifier interface {
	Verify(ctx context.Context, bearer, audience string) (email string, err error)
}

// IDTokenVerifier verifies Pub/Sub push tokens against Google's keys.
type IDTokenVerifier struct{}

func (IDTokenVerifier) Verify(ctx context.Context, bearer, audience string) (string, error) {
	p, err := idtoken.Validate(ctx, bearer, audience)
	if err != nil {
		return "", err
	}
	email, _ := p.Claims["email"].(string)
	if v, _ := p.Claims["email_verified"].(bool); !v || email == "" {
		return "", errors.New("payments: push token email not verified")
	}
	return email, nil
}

type rtdn struct {
	PackageName                string `json:"packageName"`
	OneTimeProductNotification *struct {
		NotificationType int    `json:"notificationType"`
		PurchaseToken    string `json:"purchaseToken"`
		SKU              string `json:"sku"`
	} `json:"oneTimeProductNotification"`
	VoidedPurchaseNotification *struct {
		PurchaseToken string `json:"purchaseToken"`
		OrderID       string `json:"orderId"`
	} `json:"voidedPurchaseNotification"`
}

// HandleRTDN processes one Google Play real-time developer notification
// pushed by Pub/Sub. Errors other than ErrBadSignature/ErrUnavailable are
// transient: answer 5xx so Pub/Sub redelivers.
func (s *Service) HandleRTDN(ctx context.Context, bearer string, body []byte) error {
	cfg, err := LoadConfig(ctx, s.DB)
	if err != nil {
		return err
	}
	if cfg.RTDNAudience == "" || cfg.RTDNServiceAccount == "" || s.Push == nil {
		return fmt.Errorf("%w: play notifications not configured", ErrUnavailable)
	}
	email, err := s.Push.Verify(ctx, bearer, cfg.RTDNAudience)
	if err != nil || !strings.EqualFold(email, cfg.RTDNServiceAccount) {
		return ErrBadSignature
	}
	var push struct {
		Message struct {
			Data       string `json:"data"`
			MessageID  string `json:"messageId"`
			MessageID2 string `json:"message_id"`
		} `json:"message"`
	}
	if err := json.Unmarshal(body, &push); err != nil {
		return nil // malformed: acknowledge so it is not redelivered forever
	}
	msgID := push.Message.MessageID
	if msgID == "" {
		msgID = push.Message.MessageID2
	}
	if msgID != "" {
		var seen bool
		if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM webhook_events WHERE provider='play' AND event_id=$1)`, msgID).Scan(&seen); err != nil {
			return fmt.Errorf("payments: dedupe: %w", err)
		}
		if seen {
			return nil
		}
	}
	if err := s.processRTDN(ctx, cfg, push.Message.Data); err != nil {
		return err
	}
	if msgID != "" {
		if _, err := s.DB.Exec(ctx, `INSERT INTO webhook_events (provider, event_id) VALUES ('play', $1) ON CONFLICT DO NOTHING`, msgID); err != nil {
			return fmt.Errorf("payments: record event: %w", err)
		}
	}
	return nil
}

func (s *Service) processRTDN(ctx context.Context, cfg Config, data string) error {
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil
	}
	var n rtdn
	if err := json.Unmarshal(raw, &n); err != nil || n.PackageName != cfg.PlayPackage {
		return nil
	}
	switch {
	case n.OneTimeProductNotification != nil:
		o := n.OneTimeProductNotification
		switch o.NotificationType {
		case 1:
			return s.rtdnPurchased(ctx, o.SKU, o.PurchaseToken)
		case 2:
			p, err := getPayment(ctx, s.DB, `play_purchase_token = $1`, o.PurchaseToken)
			if errors.Is(err, ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			if p.Status == "pending" {
				_, err = s.settle(ctx, p.ID, Outcome{Status: "failed"})
			}
			return err
		}
	case n.VoidedPurchaseNotification != nil:
		return s.voidToken(ctx, n.VoidedPurchaseNotification.PurchaseToken)
	}
	return nil
}

func (s *Service) rtdnPurchased(ctx context.Context, sku, token string) error {
	if s.Play == nil {
		return ErrPlayNotConfigured
	}
	p, err := getPayment(ctx, s.DB, `play_purchase_token = $1`, token)
	switch {
	case err == nil:
		if p.Status != "pending" {
			return nil
		}
		pp, err := s.Play.GetPurchase(ctx, sku, token)
		if err != nil {
			return err
		}
		pack, err := PackByID(ctx, s.DB, p.PackID)
		if err != nil {
			return err
		}
		_, err = s.playSettle(ctx, p.UserID, pack, token, pp)
		return err
	case !errors.Is(err, ErrNotFound):
		return err
	}
	// A purchase the app never reported: find the customer from the account
	// id the app set on the purchase.
	pp, err := s.Play.GetPurchase(ctx, sku, token)
	if errors.Is(err, ErrPurchaseInvalid) {
		return nil
	}
	if err != nil {
		return err
	}
	var userID int64
	uid, perr := uuid.Parse(pp.AccountID)
	if perr == nil {
		err = s.DB.QueryRow(ctx, `SELECT id FROM users WHERE public_id = $1`, uid).Scan(&userID)
	}
	if perr != nil || errors.Is(err, pgx.ErrNoRows) {
		ref := playReference(token)
		if _, err := s.DB.Exec(ctx, `INSERT INTO reconcile_items (kind, ref, detail) VALUES ('play-unlinked', $1, $2)
			ON CONFLICT (kind, ref) DO NOTHING`, ref, fmt.Sprintf("Play purchase %s of %s has no Vesmo account", pp.OrderID, sku)); err != nil {
			return fmt.Errorf("payments: reconcile item: %w", err)
		}
		s.alert(ctx, "play-unlinked:"+ref, "A Google Play purchase ("+pp.OrderID+") could not be matched to a customer.")
		return nil
	}
	if err != nil {
		return fmt.Errorf("payments: find user: %w", err)
	}
	pack, err := PackByPlayProduct(ctx, s.DB, sku)
	if errors.Is(err, ErrPackNotFound) {
		s.alert(ctx, "play-unknown-product:"+sku, "A Google Play purchase is for an unknown product "+sku+".")
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.playSettle(ctx, userID, pack, token, pp)
	return err
}

func (s *Service) voidToken(ctx context.Context, token string) error {
	p, err := getPayment(ctx, s.DB, `play_purchase_token = $1`, token)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if p.Status != "succeeded" {
		return nil
	}
	if err := s.Reverse(ctx, p.ID, nil, "Google Play refund/void"); err != nil && !errors.Is(err, ErrNotReversible) {
		return err
	}
	return nil
}

// Reverse takes back the credits a succeeded payment granted (refund, void or
// chargeback). The balance may go negative. Reversing twice is a no-op.
func (s *Service) Reverse(ctx context.Context, paymentID int64, adminID *int64, reason string) error {
	return db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		p, err := getPayment(ctx, tx, `id = $1 FOR UPDATE`, paymentID)
		if err != nil {
			return err
		}
		switch p.Status {
		case "reversed":
			return nil
		case "succeeded":
		default:
			return ErrNotReversible
		}
		if p.CreditsGranted != nil && *p.CreditsGranted > 0 {
			pid := p.ID
			if _, err := ledger.Post(ctx, tx, ledger.Entry{UserID: p.UserID, Kind: ledger.KindReversal,
				Amount: -money.Credits(*p.CreditsGranted), PaymentID: &pid, AdminID: adminID, Reason: reason}); err != nil {
				return fmt.Errorf("payments: reversal: %w", err)
			}
		}
		_, err = tx.Exec(ctx, `UPDATE payments SET status='reversed', note=$2, updated_at=now() WHERE id=$1`, p.ID, truncate(reason, 300))
		return err
	})
}

// PollVoided is the pull-side safety net for missed void notifications.
func (s *Service) PollVoided(ctx context.Context) error {
	if s.Play == nil {
		return nil
	}
	list, err := s.Play.ListVoided(ctx, s.now().Add(-30*24*time.Hour))
	if errors.Is(err, ErrPlayNotConfigured) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, v := range list {
		if err := s.voidToken(ctx, v.Token); err != nil {
			return err
		}
	}
	return nil
}
