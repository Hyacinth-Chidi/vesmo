package payments

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/dbtest"
	"vesmo/internal/korapay"
	"vesmo/internal/korapay/korapaytest"
	"vesmo/internal/money"
	"vesmo/internal/secrets"
)

// mapSecrets is an in-memory SecretGetter.
type mapSecrets map[string]string

func (m mapSecrets) Get(_ context.Context, name string) (string, error) {
	v, ok := m[name]
	if !ok {
		return "", secrets.ErrNotSet
	}
	return v, nil
}

// recAlerter records alert keys.
type recAlerter struct {
	mu   sync.Mutex
	keys []string
}

func (a *recAlerter) Alert(_ context.Context, key, _ string) error {
	a.mu.Lock()
	a.keys = append(a.keys, key)
	a.mu.Unlock()
	return nil
}

func (a *recAlerter) has(prefix string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, k := range a.keys {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

type tenv struct {
	pool  *pgxpool.Pool
	svc   *Service
	kora  *korapaytest.Server
	sec   mapSecrets
	alert *recAlerter
	pack  int64
}

func newEnv(t *testing.T) *tenv {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE settings SET public_api_url='https://api.example', credit_value_kobo=550, google_external_fee_bp=1100`); err != nil {
		t.Fatal(err)
	}
	e := &tenv{pool: pool, kora: korapaytest.NewServer(t), sec: mapSecrets{secrets.KorapaySecretKey: "sk_test_secret"}, alert: &recAlerter{}}
	e.pack = insertPack(t, pool, "Starter", 500, 300000, true)
	e.svc = &Service{
		DB:      pool,
		Korapay: &korapay.Client{BaseURL: e.kora.URL, SecretKey: func(ctx context.Context) (string, error) { return e.sec.Get(ctx, secrets.KorapaySecretKey) }},
		Secrets: e.sec,
		Alert:   e.alert,
		Now:     time.Now,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	return e
}

func (e *tenv) user(t *testing.T, email string, verified, blocked bool) int64 {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO users (email, name, email_verified_at, blocked_at)
		 VALUES ($1, 'Ada', CASE WHEN $2 THEN now() END, CASE WHEN $3 THEN now() END) RETURNING id`,
		email, verified, blocked).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *tenv) balance(t *testing.T, uid int64) int64 {
	t.Helper()
	var b int64
	if err := e.pool.QueryRow(context.Background(), `SELECT balance FROM users WHERE id=$1`, uid).Scan(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

func (e *tenv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// paid makes Korapay report the payment's charge with the given outcome.
func (e *tenv) charge(p Payment, status, currency string, paid string) {
	e.kora.SetCharge(p.Reference, map[string]any{"reference": p.Reference, "status": status, "amount": "3000",
		"amount_paid": paid, "fee": "45", "currency": currency, "payment_reference": "KPY-" + p.Reference})
}

func TestStartKorapayCreatesPendingAndCheckout(t *testing.T) {
	e := newEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p, err := e.svc.StartKorapay(context.Background(), uid, e.pack, "ext-tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != "pending" || p.Provider != "korapay" || !regexp.MustCompile(`^VSM[0-9A-F]{20}$`).MatchString(p.Reference) ||
		p.CheckoutURL != "https://checkout.korapay.com/"+p.Reference || p.ExpectedKobo != 300000 || p.PackCredits != 500 {
		t.Fatalf("payment = %+v", p)
	}
	in := e.kora.Inits()
	if len(in) != 1 || in[0].Body["notification_url"] != "https://api.example/v1/webhooks/korapay" ||
		in[0].Body["redirect_url"] != "https://api.example/v1/payments/korapay/return" || in[0].Body["amount"].(interface{ String() string }).String() != "3000" {
		t.Fatalf("init = %+v", in)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE ext_txn_token='ext-tok-1' AND std_credits=500 AND std_kobo=300000`); n != 1 {
		t.Fatalf("stored payment rows = %d", n)
	}
}

func TestStartKorapayRefusals(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.svc.StartKorapay(ctx, e.user(t, "u@x.com", false, false), e.pack, ""); !errors.Is(err, ErrEmailUnverified) {
		t.Fatalf("unverified: %v", err)
	}
	if _, err := e.svc.StartKorapay(ctx, e.user(t, "b@x.com", true, true), e.pack, ""); !errors.Is(err, ErrBlocked) {
		t.Fatalf("blocked: %v", err)
	}
	ok := e.user(t, "ok@x.com", true, false)
	off := insertPack(t, e.pool, "Off", 100, 100000, false)
	if _, err := e.svc.StartKorapay(ctx, ok, off, ""); !errors.Is(err, ErrPackNotFound) {
		t.Fatalf("inactive pack: %v", err)
	}
	delete(e.sec, secrets.KorapaySecretKey)
	if _, err := e.svc.StartKorapay(ctx, ok, e.pack, ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no key: %v", err)
	}
	e.sec[secrets.KorapaySecretKey] = "sk_test_secret"
	if _, err := e.pool.Exec(ctx, `UPDATE settings SET public_api_url=''`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartKorapay(ctx, ok, e.pack, ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no public url: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("payments inserted on refusal: %d", n)
	}
}

func TestStartKorapayInitFailureMarksFailed(t *testing.T) {
	e := newEnv(t)
	e.kora.FailInit(400)
	_, err := e.svc.StartKorapay(context.Background(), e.user(t, "a@x.com", true, false), e.pack, "")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE status='failed' AND note <> ''`); n != 1 {
		t.Fatalf("failed rows = %d", n)
	}
}

func (e *tenv) started(t *testing.T, uid int64) Payment {
	t.Helper()
	p, err := e.svc.StartKorapay(context.Background(), uid, e.pack, "")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSettleSuccessCreditsOnce(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := e.user(t, "a@x.com", true, false)
	p := e.started(t, uid)
	o := Outcome{Status: "succeeded", Currency: "NGN", Paid: 300000, ProviderFee: 4500, ProviderRef: "KPY-1"}
	got, err := e.svc.settle(ctx, p.ID, o)
	if err != nil || got.Status != "succeeded" || got.CreditsGranted == nil || *got.CreditsGranted != 500 {
		t.Fatalf("settle = %+v, %v", got, err)
	}
	if _, err := e.svc.settle(ctx, p.ID, o); err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t, uid); b != 500 {
		t.Fatalf("balance = %d", b)
	}
	if n := e.count(t, `SELECT count(*) FROM ledger_entries WHERE kind='topup' AND payment_id=$1`, p.ID); n != 1 {
		t.Fatalf("topups = %d", n)
	}
	// Google's fee on a Korapay purchase: 300000 × 1100 bp = 33000.
	if n := e.count(t, `SELECT count(*) FROM payments WHERE id=$1 AND paid_kobo=300000 AND provider_fee_kobo=4500
		AND google_fee_kobo=33000 AND provider_ref='KPY-1' AND settled_at IS NOT NULL`, p.ID); n != 1 {
		t.Fatal("payment amounts not recorded")
	}
}

func TestSettleConcurrentVerifiesCreditOnce(t *testing.T) {
	e := newEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p := e.started(t, uid)
	e.charge(p, "success", "NGN", "3000")
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.svc.Check(context.Background(), uid, p.PublicID); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := e.count(t, `SELECT count(*) FROM ledger_entries WHERE kind='topup' AND payment_id=$1`, p.ID); n != 1 {
		t.Fatalf("topups = %d", n)
	}
	if b := e.balance(t, uid); b != 500 {
		t.Fatalf("balance = %d", b)
	}
}

func TestSettleOverAndUnderpay(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := e.user(t, "a@x.com", true, false)
	over := e.started(t, uid)
	if got, err := e.svc.settle(ctx, over.ID, Outcome{Status: "succeeded", Currency: "NGN", Paid: 330000}); err != nil || *got.CreditsGranted != 550 {
		t.Fatalf("overpay = %+v, %v", got, err)
	}
	under := e.started(t, uid)
	if got, err := e.svc.settle(ctx, under.ID, Outcome{Status: "succeeded", Currency: "NGN", Paid: 150000}); err != nil || *got.CreditsGranted != 250 {
		t.Fatalf("underpay = %+v, %v", got, err)
	}
	if b := e.balance(t, uid); b != 800 {
		t.Fatalf("balance = %d", b)
	}
}

func TestSettleWrongCurrencyNoCredit(t *testing.T) {
	e := newEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p := e.started(t, uid)
	got, err := e.svc.settle(context.Background(), p.ID, Outcome{Status: "succeeded", Currency: "USD", Paid: 300000})
	if err != nil || got.Status != "succeeded" || got.CreditsGranted == nil || *got.CreditsGranted != 0 {
		t.Fatalf("settle = %+v, %v", got, err)
	}
	if b := e.balance(t, uid); b != 0 {
		t.Fatalf("balance = %d", b)
	}
	if n := e.count(t, `SELECT count(*) FROM reconcile_items WHERE kind='payment-review' AND ref=$1`, p.Reference); n != 1 {
		t.Fatalf("reconcile items = %d", n)
	}
	if !e.alert.has("payment-review:") {
		t.Fatal("no alert")
	}
}

func TestCheckFailedCharge(t *testing.T) {
	e := newEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p := e.started(t, uid)
	e.charge(p, "failed", "NGN", "0")
	got, err := e.svc.Check(context.Background(), uid, p.PublicID)
	if err != nil || got.Status != "failed" {
		t.Fatalf("Check = %+v, %v", got, err)
	}
	if n := e.count(t, `SELECT count(*) FROM ledger_entries`); n != 0 {
		t.Fatalf("ledger rows = %d", n)
	}
}

func TestCheckProcessingStaysPending(t *testing.T) {
	e := newEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p := e.started(t, uid)
	got, err := e.svc.Check(context.Background(), uid, p.PublicID) // Korapay has no charge yet (404)
	if err != nil || got.Status != "pending" {
		t.Fatalf("Check = %+v, %v", got, err)
	}
	e.charge(p, "processing", "NGN", "0")
	if got, err = e.svc.Check(context.Background(), uid, p.PublicID); err != nil || got.Status != "pending" {
		t.Fatalf("Check processing = %+v, %v", got, err)
	}
}

func TestGetOtherUsersPaymentNotFound(t *testing.T) {
	e := newEnv(t)
	a := e.user(t, "a@x.com", true, false)
	b := e.user(t, "b@x.com", true, false)
	p := e.started(t, a)
	if _, err := e.svc.Get(context.Background(), b, p.PublicID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if _, err := e.svc.Check(context.Background(), b, p.PublicID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("check err = %v", err)
	}
	if got, err := e.svc.Get(context.Background(), a, p.PublicID); err != nil || got.ID != p.ID {
		t.Fatalf("own = %+v, %v", got, err)
	}
	_ = money.Kobo(0)
}

func TestStartKorapayLimitedPerHour(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := e.user(t, "a@x.com", true, false)
	for i := 0; i < maxStartsPerHour; i++ {
		if _, err := e.svc.StartKorapay(ctx, uid, e.pack, ""); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}
	if _, err := e.svc.StartKorapay(ctx, uid, e.pack, ""); !errors.Is(err, ErrTooManyStarts) {
		t.Fatalf("over the limit: %v", err)
	}
	if n := len(e.kora.Inits()); n != maxStartsPerHour {
		t.Fatalf("Korapay called %d times", n)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE payments SET created_at = now() - interval '61 minutes'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartKorapay(ctx, uid, e.pack, ""); err != nil {
		t.Fatalf("after an hour: %v", err)
	}
}
