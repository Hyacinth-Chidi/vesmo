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

// envNGNRate is ₦1,500 per dollar, in kobo per dollar × 10⁴.
const envNGNRate int64 = 1_500_000_000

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
	if _, err := pool.Exec(ctx, `UPDATE currencies SET pinned_rate_e4=$1 WHERE code='NGN'`, envNGNRate); err != nil {
		t.Fatal(err)
	}
	e := &tenv{pool: pool, kora: korapaytest.NewServer(t), sec: mapSecrets{secrets.KorapaySecretKey: "sk_test_secret"}, alert: &recAlerter{}}
	// Starter is priced the way the switch-over left existing packs: a fixed
	// naira price and no dollar price.
	e.pack = insertPack(t, pool, "Starter", 500, 300000, true)
	if _, err := pool.Exec(ctx, `INSERT INTO pack_prices (pack_id, currency, fixed_minor) VALUES ($1, 'NGN', 300000)`, e.pack); err != nil {
		t.Fatal(err)
	}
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
	p, _, err := e.svc.StartKorapay(context.Background(), uid, e.pack, "", nil, "ext-tok-1", false)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != "pending" || p.Provider != "korapay" || !regexp.MustCompile(`^VSM[0-9A-F]{20}$`).MatchString(p.Reference) ||
		p.CheckoutURL != "https://checkout.korapay.com/"+p.Reference || p.ExpectedMinor != 300000 || p.Currency != "NGN" || p.PackCredits != 500 {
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
	if _, _, err := e.svc.StartKorapay(ctx, e.user(t, "u@x.com", false, false), e.pack, "", nil, "", false); !errors.Is(err, ErrEmailUnverified) {
		t.Fatalf("unverified: %v", err)
	}
	if _, _, err := e.svc.StartKorapay(ctx, e.user(t, "b@x.com", true, true), e.pack, "", nil, "", false); !errors.Is(err, ErrBlocked) {
		t.Fatalf("blocked: %v", err)
	}
	ok := e.user(t, "ok@x.com", true, false)
	off := insertPack(t, e.pool, "Off", 100, 100000, false)
	if _, _, err := e.svc.StartKorapay(ctx, ok, off, "", nil, "", false); !errors.Is(err, ErrPackNotFound) {
		t.Fatalf("inactive pack: %v", err)
	}
	delete(e.sec, secrets.KorapaySecretKey)
	if _, _, err := e.svc.StartKorapay(ctx, ok, e.pack, "", nil, "", false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no key: %v", err)
	}
	e.sec[secrets.KorapaySecretKey] = "sk_test_secret"
	if _, err := e.pool.Exec(ctx, `UPDATE settings SET public_api_url=''`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.StartKorapay(ctx, ok, e.pack, "", nil, "", false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no public url: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("payments inserted on refusal: %d", n)
	}
}

func TestStartKorapayInitFailureMarksFailed(t *testing.T) {
	e := newEnv(t)
	e.kora.FailInit(400)
	_, _, err := e.svc.StartKorapay(context.Background(), e.user(t, "a@x.com", true, false), e.pack, "", nil, "", false)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE status='failed' AND note <> ''`); n != 1 {
		t.Fatalf("failed rows = %d", n)
	}
}

func (e *tenv) started(t *testing.T, uid int64) Payment {
	t.Helper()
	p, _, err := e.svc.StartKorapay(context.Background(), uid, e.pack, "", nil, "", false)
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
	o := Outcome{Status: "succeeded", Currency: "NGN", PaidMinor: 300000, FeeMinor: 4500, ProviderRef: "KPY-1"}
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
		AND google_fee_kobo=33000 AND provider_ref='KPY-1' AND settled_at IS NOT NULL
		AND paid_usd4=20000 AND fees_usd4=2500`, p.ID); n != 1 {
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
	if got, err := e.svc.settle(ctx, over.ID, Outcome{Status: "succeeded", Currency: "NGN", PaidMinor: 330000}); err != nil || *got.CreditsGranted != 550 {
		t.Fatalf("overpay = %+v, %v", got, err)
	}
	under := e.started(t, uid)
	if got, err := e.svc.settle(ctx, under.ID, Outcome{Status: "succeeded", Currency: "NGN", PaidMinor: 150000}); err != nil || *got.CreditsGranted != 250 {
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
	got, err := e.svc.settle(context.Background(), p.ID, Outcome{Status: "succeeded", Currency: "USD", PaidMinor: 300000})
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
		if _, _, err := e.svc.StartKorapay(ctx, uid, e.pack, "", nil, "", false); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}
	if _, _, err := e.svc.StartKorapay(ctx, uid, e.pack, "", nil, "", false); !errors.Is(err, ErrTooManyStarts) {
		t.Fatalf("over the limit: %v", err)
	}
	if n := len(e.kora.Inits()); n != maxStartsPerHour {
		t.Fatalf("Korapay called %d times", n)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE payments SET created_at = now() - interval '61 minutes'`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.StartKorapay(ctx, uid, e.pack, "", nil, "", false); err != nil {
		t.Fatalf("after an hour: %v", err)
	}
}

// kesPack switches KES on at KSh 129.50 per dollar and adds a $4.99 pack of
// 100 credits. Its KES price: 499 × 129.5 × 1.05 = KSh 678.5, rounded up to
// the KSh 5 step = KSh 680 (68000 cents). It is the smallest pack sold in KES.
func (e *tenv) kesPack(t *testing.T) int64 {
	t.Helper()
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE currencies SET enabled=true, rate_e4=129500000, rate_at=now() WHERE code='KES'`); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO packs (name, credits, korapay_kobo, usd_cents, active)
		VALUES ('Small', 100, 10000, 499, true) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *tenv) startedKES(t *testing.T, uid int64) Payment {
	t.Helper()
	small := e.kesPack(t)
	p, _, err := e.svc.StartKorapay(context.Background(), uid, small, "KES", nil, "", false)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStartKorapayChargesLocalCurrency(t *testing.T) {
	e := newEnv(t)
	small := e.kesPack(t)
	uid := e.user(t, "a@x.com", true, false)
	shown := int64(68000)
	p, _, err := e.svc.StartKorapay(context.Background(), uid, small, "KES", &shown, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if p.Currency != "KES" || p.ExpectedMinor != 68000 || p.StdMinor != 68000 || p.StdCredits != 100 || p.RateE4 != 129500000 {
		t.Fatalf("payment = %+v", p)
	}
	b := e.kora.Inits()[0].Body
	if b["currency"] != "KES" || b["amount"].(interface{ String() string }).String() != "680" {
		t.Fatalf("init body = %v", b)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE id=$1 AND currency='KES' AND rate_e4=129500000
		AND expected_kobo=68000 AND std_kobo=68000 AND std_credits=100`, p.ID); n != 1 {
		t.Fatal("stored payment lacks its currency or rate")
	}
}

func TestStartKorapayPriceChanged(t *testing.T) {
	e := newEnv(t)
	small := e.kesPack(t)
	uid := e.user(t, "a@x.com", true, false)
	shown := int64(67999)
	if _, _, err := e.svc.StartKorapay(context.Background(), uid, small, "KES", &shown, "", false); !errors.Is(err, ErrPriceChanged) {
		t.Fatalf("err = %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("payments = %d", n)
	}
	if n := len(e.kora.Inits()); n != 0 {
		t.Fatalf("Korapay called %d times", n)
	}
}

func TestStartKorapayCurrencyOff(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := e.user(t, "a@x.com", true, false)
	// GHS switched on but never given a rate.
	if _, err := e.pool.Exec(ctx, `UPDATE currencies SET enabled=true WHERE code='GHS'`); err != nil {
		t.Fatal(err)
	}
	for _, cur := range []string{"KES", "QQQ", "GHS"} { // off, unknown, no rate
		if _, _, err := e.svc.StartKorapay(ctx, uid, e.pack, cur, nil, "", false); !errors.Is(err, ErrCurrencyUnavailable) {
			t.Fatalf("%s: %v", cur, err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("payments = %d", n)
	}
}

func TestStartKorapayPackNotSoldInCurrency(t *testing.T) {
	e := newEnv(t)
	e.kesPack(t)
	// Starter has a naira price only, so it isn't for sale in KES.
	if _, _, err := e.svc.StartKorapay(context.Background(), e.user(t, "a@x.com", true, false), e.pack, "KES", nil, "", false); !errors.Is(err, ErrPackNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestStartKorapayWithoutCurrencyIsNaira(t *testing.T) {
	e := newEnv(t)
	p, _, err := e.svc.StartKorapay(context.Background(), e.user(t, "a@x.com", true, false), e.pack, "", nil, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if p.Currency != "NGN" || p.ExpectedMinor != 300000 || p.RateE4 != envNGNRate {
		t.Fatalf("payment = %+v", p)
	}
	b := e.kora.Inits()[0].Body
	if b["currency"] != "NGN" || b["amount"].(interface{ String() string }).String() != "3000" {
		t.Fatalf("init body = %v", b)
	}
}

func TestSettleOtherCurrencyGoesToReview(t *testing.T) {
	e := newEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p := e.startedKES(t, uid)
	got, err := e.svc.settle(context.Background(), p.ID, Outcome{Status: "succeeded", Currency: "NGN", PaidMinor: 68000, FeeMinor: 1000})
	if err != nil || got.Status != "succeeded" || got.CreditsGranted == nil || *got.CreditsGranted != 0 {
		t.Fatalf("settle = %+v, %v", got, err)
	}
	if b := e.balance(t, uid); b != 0 {
		t.Fatalf("balance = %d", b)
	}
	if n := e.count(t, `SELECT count(*) FROM reconcile_items WHERE kind='payment-review' AND ref=$1 AND detail LIKE '%₦680%KSh 680%'`, p.Reference); n != 1 {
		t.Fatalf("reconcile items = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE id=$1 AND paid_kobo=0 AND paid_usd4=0 AND fees_usd4=0`, p.ID); n != 1 {
		t.Fatal("a payment in the wrong currency was valued")
	}
	if !e.alert.has("payment-review:") {
		t.Fatal("no alert")
	}
}

func TestSettleRecordsUSDValues(t *testing.T) {
	e := newEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p := e.startedKES(t, uid)
	got, err := e.svc.settle(context.Background(), p.ID, Outcome{Status: "succeeded", Currency: "KES", PaidMinor: 68000, FeeMinor: 1000})
	if err != nil || *got.CreditsGranted != 100 || got.PaidMinor == nil || *got.PaidMinor != 68000 {
		t.Fatalf("settle = %+v, %v", got, err)
	}
	// KSh 680 at 129.50 = $5.2509; fees KSh 10 + Google's 11% (KSh 74.80) = $0.6548.
	if n := e.count(t, `SELECT count(*) FROM payments WHERE id=$1 AND paid_kobo=68000 AND provider_fee_kobo=1000
		AND google_fee_kobo=7480 AND paid_usd4=52509 AND fees_usd4=6548`, p.ID); n != 1 {
		t.Fatal("dollar values not recorded")
	}
}

func TestUnderpaymentUsesSameCurrencyRate(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := e.user(t, "a@x.com", true, false)
	under := e.startedKES(t, uid)
	// Half the KSh 680 price buys half the pack at KES's own standard rate.
	if got, err := e.svc.settle(ctx, under.ID, Outcome{Status: "succeeded", Currency: "KES", PaidMinor: 34000}); err != nil || *got.CreditsGranted != 50 {
		t.Fatalf("underpay = %+v, %v", got, err)
	}
	over, _, err := e.svc.StartKorapay(ctx, uid, under.PackID, "KES", nil, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.settle(ctx, over.ID, Outcome{Status: "succeeded", Currency: "KES", PaidMinor: 74800}); err != nil || *got.CreditsGranted != 110 {
		t.Fatalf("overpay = %+v, %v", got, err)
	}
}

func TestSettleFillsRateMissingFromOlderRelease(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	p := e.started(t, e.user(t, "a@x.com", true, false))
	// The previous release inserts payments without a rate.
	if _, err := e.pool.Exec(ctx, `UPDATE payments SET rate_e4=NULL WHERE id=$1`, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.settle(ctx, p.ID, Outcome{Status: "succeeded", Currency: "NGN", PaidMinor: 300000}); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE id=$1 AND rate_e4=$2 AND paid_usd4=20000`, p.ID, envNGNRate); n != 1 {
		t.Fatal("rate not filled in at settlement")
	}
}
