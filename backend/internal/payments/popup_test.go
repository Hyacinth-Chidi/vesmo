package payments

import (
	"context"
	"errors"
	"testing"

	"vesmo/internal/korapay/korapaytest"
)

func (e *tenv) withPublicKey(t *testing.T, key string) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `UPDATE settings SET korapay_public_key=$1`, key); err != nil {
		t.Fatal(err)
	}
}

func (e *tenv) startedPopup(t *testing.T, uid int64) (Payment, *Popup) {
	t.Helper()
	p, pop, err := e.svc.StartKorapay(context.Background(), uid, e.pack, "", nil, "", true)
	if err != nil {
		t.Fatal(err)
	}
	return p, pop
}

func TestStartKorapayPopupSkipsCheckoutLink(t *testing.T) {
	e := newEnv(t)
	e.withPublicKey(t, "pk_test_abc")
	p, pop := e.startedPopup(t, e.user(t, "a@x.com", true, false))
	if n := len(e.kora.Inits()); n != 0 {
		t.Fatalf("pop-up must not create a checkout link, inits = %d", n)
	}
	if p.Status != "pending" || p.CheckoutURL != "" {
		t.Fatalf("payment = %+v", p)
	}
	if pop == nil {
		t.Fatal("no pop-up details")
	}
	if pop.Reference != p.Reference || pop.AmountMinor != p.ExpectedMinor || pop.Currency != p.Currency || pop.Key != "pk_test_abc" {
		t.Errorf("pop-up = %+v, payment = %+v", pop, p)
	}
	if pop.NotificationURL != "https://api.example/v1/webhooks/korapay" {
		t.Errorf("notification url = %q", pop.NotificationURL)
	}
	if pop.CustomerEmail != "a@x.com" || pop.CustomerName != "Ada" {
		t.Errorf("customer = %q %q", pop.CustomerName, pop.CustomerEmail)
	}
}

func TestStartKorapayPopupNeedsPublicKey(t *testing.T) {
	e := newEnv(t)
	_, pop, err := e.svc.StartKorapay(context.Background(), e.user(t, "a@x.com", true, false), e.pack, "", nil, "", true)
	if !errors.Is(err, ErrUnavailable) || pop != nil {
		t.Fatalf("err = %v, pop = %+v", err, pop)
	}
	if n := e.count(t, `SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("payments = %d, want none", n)
	}
}

func TestPopupPaymentSettlesFromWebhook(t *testing.T) {
	e := newEnv(t)
	e.withPublicKey(t, "pk_test_abc")
	uid := e.user(t, "a@x.com", true, false)
	p, _ := e.startedPopup(t, uid)
	e.charge(p, "success", "NGN", "3000")
	body, data := webhook(t, "charge.success", map[string]any{"reference": p.Reference, "status": "success"})
	if err := e.svc.HandleKorapayWebhook(context.Background(), body, korapaytest.Sign("sk_test_secret", data)); err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t, uid); b != 500 {
		t.Fatalf("balance = %d, want 500", b)
	}
}

func TestPopupUnderpaymentGetsFewerCredits(t *testing.T) {
	e := newEnv(t)
	e.withPublicKey(t, "pk_test_abc")
	uid := e.user(t, "a@x.com", true, false)
	p, _ := e.startedPopup(t, uid)
	e.charge(p, "success", "NGN", "1500")
	body, data := webhook(t, "charge.success", map[string]any{"reference": p.Reference, "status": "success", "amount": 3000})
	if err := e.svc.HandleKorapayWebhook(context.Background(), body, korapaytest.Sign("sk_test_secret", data)); err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t, uid); b >= 500 {
		t.Fatalf("balance = %d after paying half, want fewer than the pack's 500", b)
	}
}

func TestKorapayOffInAppRefusesAppCheckout(t *testing.T) {
	e := newEnv(t)
	e.withPublicKey(t, "pk_test_abc")
	if _, err := e.pool.Exec(context.Background(), `UPDATE settings SET korapay_in_app = false`); err != nil {
		t.Fatal(err)
	}
	uid := e.user(t, "a@x.com", true, false)
	if _, _, err := e.svc.StartKorapay(context.Background(), uid, e.pack, "", nil, "", false); !errors.Is(err, ErrKorapayOffInApp) {
		t.Fatalf("app checkout: err = %v; want ErrKorapayOffInApp", err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("payments = %d, want none", n)
	}
	// The website keeps Korapay.
	if p, _ := e.startedPopup(t, uid); p.Status != "pending" {
		t.Fatalf("website checkout = %+v", p)
	}
}
