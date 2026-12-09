package payments

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"vesmo/internal/korapay/korapaytest"
)

func webhook(t *testing.T, event string, data map[string]any) (body, rawData []byte) {
	t.Helper()
	rawData, _ = json.Marshal(data)
	body, _ = json.Marshal(map[string]json.RawMessage{"event": json.RawMessage(`"` + event + `"`), "data": rawData})
	return body, rawData
}

func TestWebhookBadSignatureRejected(t *testing.T) {
	e := newEnv(t)
	p := e.started(t, e.user(t, "a@x.com", true, false))
	body, data := webhook(t, "charge.success", map[string]any{"reference": p.Reference, "status": "success"})
	err := e.svc.HandleKorapayWebhook(context.Background(), body, korapaytest.Sign("wrong-key", data))
	if !errors.Is(err, ErrBadSignature) {
		t.Fatalf("err = %v", err)
	}
	if e.kora.Queries(p.Reference) != 0 {
		t.Fatal("queried Korapay for an unsigned webhook")
	}
}

func TestWebhookTriggersRequery(t *testing.T) {
	e := newEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p := e.started(t, uid)
	e.charge(p, "success", "NGN", "3000")
	body, data := webhook(t, "charge.success", map[string]any{"reference": p.Reference, "status": "success", "amount": 999999, "currency": "NGN"})
	if err := e.svc.HandleKorapayWebhook(context.Background(), body, korapaytest.Sign("sk_test_secret", data)); err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t, uid); b != 500 {
		t.Fatalf("balance = %d (webhook amount must be ignored)", b)
	}
	// A retried webhook changes nothing.
	if err := e.svc.HandleKorapayWebhook(context.Background(), body, korapaytest.Sign("sk_test_secret", data)); err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t, uid); b != 500 {
		t.Fatalf("balance after retry = %d", b)
	}
}

func TestWebhookCompactSignatureAccepted(t *testing.T) {
	e := newEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p := e.started(t, uid)
	e.charge(p, "success", "NGN", "3000")
	compact := []byte(`{"reference":"` + p.Reference + `","status":"success"}`)
	body := []byte(`{"event": "charge.success", "data": {"reference": "` + p.Reference + `",  "status": "success"}}`)
	if err := e.svc.HandleKorapayWebhook(context.Background(), body, korapaytest.Sign("sk_test_secret", compact)); err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t, uid); b != 500 {
		t.Fatalf("balance = %d", b)
	}
}

func TestWebhookUnknownReferenceIgnored(t *testing.T) {
	e := newEnv(t)
	body, data := webhook(t, "charge.success", map[string]any{"reference": "VSMNOPE", "status": "success"})
	if err := e.svc.HandleKorapayWebhook(context.Background(), body, korapaytest.Sign("sk_test_secret", data)); err != nil {
		t.Fatalf("err = %v", err)
	}
	body, data = webhook(t, "transfer.success", map[string]any{"reference": "X"})
	if err := e.svc.HandleKorapayWebhook(context.Background(), body, korapaytest.Sign("sk_test_secret", data)); err != nil {
		t.Fatalf("other event err = %v", err)
	}
}

func TestSweepPendingCreditsMissedWebhook(t *testing.T) {
	e := newEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p := e.started(t, uid)
	if _, err := e.pool.Exec(context.Background(), `UPDATE payments SET created_at = now() - interval '3 minutes' WHERE id=$1`, p.ID); err != nil {
		t.Fatal(err)
	}
	e.charge(p, "success", "NGN", "3000")
	if err := e.svc.SweepPending(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t, uid); b != 500 {
		t.Fatalf("balance = %d", b)
	}
}

func TestSweepPendingExpiresAfter24h(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := e.user(t, "a@x.com", true, false)
	old, fresh := e.started(t, uid), e.started(t, uid)
	if _, err := e.pool.Exec(ctx, `UPDATE payments SET created_at = now() - interval '25 hours' WHERE id=$1`, old.ID); err != nil {
		t.Fatal(err)
	}
	e.charge(old, "processing", "NGN", "0")
	if err := e.svc.SweepPending(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE id=$1 AND status='expired'`, old.ID); n != 1 {
		t.Fatal("old payment not expired")
	}
	if e.kora.Queries(old.Reference) != 1 {
		t.Fatal("expired without a fresh query")
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE id=$1 AND status='pending'`, fresh.ID); n != 1 || e.kora.Queries(fresh.Reference) != 0 {
		t.Fatal("fresh payment touched")
	}
}

func TestSweepPendingLateSuccessNotExpired(t *testing.T) {
	e := newEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p := e.started(t, uid)
	if _, err := e.pool.Exec(context.Background(), `UPDATE payments SET created_at = now() - interval '25 hours' WHERE id=$1`, p.ID); err != nil {
		t.Fatal(err)
	}
	e.charge(p, "success", "NGN", "3000")
	if err := e.svc.SweepPending(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t, uid); b != 500 {
		t.Fatalf("late success not credited: balance %d", b)
	}
}
