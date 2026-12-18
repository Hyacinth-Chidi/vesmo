package payments

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"vesmo/internal/money"
)

// fakePlay is an in-memory Play.
type fakePlay struct {
	mu         sync.Mutex
	purchases  map[string]PlayPurchase // token → purchase
	gets       int
	consumed   []string
	consumeErr error
	reported   []string // ids
	reportErr  error
	refunded   []string
	voided     []Voided
	orders     map[string]PlayOrder // order id → order
	orderErr   error
	orderGets  int
}

func newFakePlay() *fakePlay {
	return &fakePlay{purchases: map[string]PlayPurchase{}, orders: map[string]PlayOrder{}}
}

func (f *fakePlay) set(token string, p PlayPurchase) {
	f.mu.Lock()
	f.purchases[token] = p
	f.mu.Unlock()
}

func (f *fakePlay) GetPurchase(_ context.Context, _, token string) (PlayPurchase, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets++
	p, ok := f.purchases[token]
	if !ok {
		return PlayPurchase{}, ErrPurchaseInvalid
	}
	return p, nil
}

func (f *fakePlay) Consume(_ context.Context, _, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.consumeErr != nil {
		return f.consumeErr
	}
	f.consumed = append(f.consumed, token)
	return nil
}

func (f *fakePlay) ReportExternal(_ context.Context, id string, _ money.Kobo, _ time.Time, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reportErr != nil {
		return f.reportErr
	}
	f.reported = append(f.reported, id)
	return nil
}

func (f *fakePlay) RefundExternal(_ context.Context, id string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refunded = append(f.refunded, id)
	return nil
}

func (f *fakePlay) GetOrder(_ context.Context, orderID string) (PlayOrder, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.orderGets++
	if f.orderErr != nil {
		return PlayOrder{}, f.orderErr
	}
	o, ok := f.orders[orderID]
	if !ok {
		return PlayOrder{}, errors.New("no such order")
	}
	return o, nil
}

func (f *fakePlay) ListVoided(context.Context, time.Time) ([]Voided, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Voided(nil), f.voided...), nil
}

// playEnv sells the env's pack (500 credits, $3.50) on Play and adds a fake Play.
func playEnv(t *testing.T) (*tenv, *fakePlay) {
	t.Helper()
	e := newEnv(t)
	if _, err := e.pool.Exec(context.Background(),
		`UPDATE packs SET play_product_id='pack_500', usd_cents=350 WHERE id=$1`, e.pack); err != nil {
		t.Fatal(err)
	}
	fp := newFakePlay()
	e.svc.Play = fp
	return e, fp
}

func (e *tenv) publicID(t *testing.T, uid int64) string {
	t.Helper()
	var id string
	if err := e.pool.QueryRow(context.Background(), `SELECT public_id::text FROM users WHERE id=$1`, uid).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSubmitPlayCreditsAndConsumes(t *testing.T) {
	e, fp := playEnv(t)
	uid := e.user(t, "a@x.com", false, false) // Play does not need a verified email
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0, AccountID: e.publicID(t, uid)})
	p, err := e.svc.SubmitPlay(context.Background(), uid, "pack_500", "tok1")
	if err != nil || p.Status != "succeeded" || *p.CreditsGranted != 500 || p.Provider != "play" {
		t.Fatalf("SubmitPlay = %+v, %v", p, err)
	}
	if b := e.balance(t, uid); b != 500 {
		t.Fatalf("balance = %d", b)
	}
	if len(fp.consumed) != 1 || fp.consumed[0] != "tok1" {
		t.Fatalf("consumed = %v", fp.consumed)
	}
	// Play fee 1500 bp of $3.50 = 52 cents.
	if n := e.count(t, `SELECT count(*) FROM payments WHERE id=$1 AND play_consumed_at IS NOT NULL AND paid_kobo=350
		AND google_fee_kobo=52 AND provider_ref='GPA.1' AND reference LIKE 'PLAY%'
		AND currency='USD' AND rate_e4=1000000 AND paid_usd4=35000 AND fees_usd4=5200`, p.ID); n != 1 {
		t.Fatal("play payment not recorded as expected")
	}
}

func TestSubmitPlayIdempotent(t *testing.T) {
	e, fp := playEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0, AccountID: e.publicID(t, uid)})
	a, err := e.svc.SubmitPlay(context.Background(), uid, "pack_500", "tok1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.svc.SubmitPlay(context.Background(), uid, "pack_500", "tok1")
	if err != nil || b.ID != a.ID {
		t.Fatalf("second submit = %+v, %v", b, err)
	}
	if bal := e.balance(t, uid); bal != 500 {
		t.Fatalf("balance = %d", bal)
	}
	if n := e.count(t, `SELECT count(*) FROM ledger_entries WHERE kind='topup'`); n != 1 {
		t.Fatalf("topups = %d", n)
	}
}

func TestSubmitPlayOtherUserRefused(t *testing.T) {
	e, fp := playEnv(t)
	ctx := context.Background()
	a := e.user(t, "a@x.com", true, false)
	b := e.user(t, "b@x.com", true, false)
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0, AccountID: e.publicID(t, a)})
	if _, err := e.svc.SubmitPlay(ctx, a, "pack_500", "tok1"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SubmitPlay(ctx, b, "pack_500", "tok1"); !errors.Is(err, ErrPurchaseMismatch) {
		t.Fatalf("same token, other user: %v", err)
	}
	fp.set("tok2", PlayPurchase{OrderID: "GPA.2", State: 0, AccountID: e.publicID(t, a)})
	if _, err := e.svc.SubmitPlay(ctx, b, "pack_500", "tok2"); !errors.Is(err, ErrPurchaseMismatch) {
		t.Fatalf("other user's account id: %v", err)
	}
	if bal := e.balance(t, b); bal != 0 {
		t.Fatalf("b balance = %d", bal)
	}
}

func TestSubmitPlayRefusals(t *testing.T) {
	e, fp := playEnv(t)
	ctx := context.Background()
	uid := e.user(t, "a@x.com", true, false)
	if _, err := e.svc.SubmitPlay(ctx, uid, "no_such_pack", "tok1"); !errors.Is(err, ErrPackNotFound) {
		t.Fatalf("unknown product: %v", err)
	}
	if _, err := e.svc.SubmitPlay(ctx, uid, "pack_500", "bogus"); !errors.Is(err, ErrPurchaseInvalid) {
		t.Fatalf("unknown token: %v", err)
	}
	blocked := e.user(t, "b@x.com", true, true)
	fp.set("tok1", PlayPurchase{State: 0})
	if _, err := e.svc.SubmitPlay(ctx, blocked, "pack_500", "tok1"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("blocked: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("payments = %d", n)
	}
}

func TestSubmitPlayPendingThenNoCredit(t *testing.T) {
	e, fp := playEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	acct := e.publicID(t, uid)
	fp.set("tok1", PlayPurchase{State: 2, AccountID: acct})
	p, err := e.svc.SubmitPlay(context.Background(), uid, "pack_500", "tok1")
	if err != nil || p.Status != "pending" {
		t.Fatalf("SubmitPlay = %+v, %v", p, err)
	}
	if n := e.count(t, `SELECT count(*) FROM ledger_entries`); n != 0 || len(fp.consumed) != 0 {
		t.Fatalf("ledger rows %d, consumed %v", n, fp.consumed)
	}
	fp.set("tok1", PlayPurchase{OrderID: "GPA.9", State: 0, AccountID: acct})
	if p, err = e.svc.SubmitPlay(context.Background(), uid, "pack_500", "tok1"); err != nil || p.Status != "succeeded" {
		t.Fatalf("after completion = %+v, %v", p, err)
	}
	fp.set("tok2", PlayPurchase{State: 1, AccountID: acct})
	if p, err = e.svc.SubmitPlay(context.Background(), uid, "pack_500", "tok2"); err != nil || p.Status != "failed" {
		t.Fatalf("canceled = %+v, %v", p, err)
	}
}

func TestConsumeRetry(t *testing.T) {
	e, fp := playEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0, AccountID: e.publicID(t, uid)})
	fp.consumeErr = errors.New("google down")
	p, err := e.svc.SubmitPlay(context.Background(), uid, "pack_500", "tok1")
	if err != nil || p.Status != "succeeded" {
		t.Fatalf("SubmitPlay = %+v, %v", p, err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE play_consumed_at IS NULL`); n != 1 {
		t.Fatal("marked consumed despite error")
	}
	fp.consumeErr = nil
	if err := e.svc.ConsumePending(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE play_consumed_at IS NOT NULL`); n != 1 || len(fp.consumed) != 1 {
		t.Fatalf("not consumed by retry (%v)", fp.consumed)
	}
}

func creditsOf(n int64) money.Credits { return money.Credits(n) }

func TestRecheckPayment(t *testing.T) {
	e, fp := playEnv(t)
	ctx := context.Background()
	uid := e.user(t, "a@x.com", true, false)
	k := e.started(t, uid)
	e.charge(k, "success", "NGN", "3000")
	got, err := e.svc.Recheck(ctx, k.ID)
	if err != nil || got.Status != "succeeded" {
		t.Fatalf("korapay recheck = %+v, %v", got, err)
	}
	fp.set("tok1", PlayPurchase{State: 2, AccountID: e.publicID(t, uid)})
	p, _ := e.svc.SubmitPlay(ctx, uid, "pack_500", "tok1")
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0})
	if got, err = e.svc.Recheck(ctx, p.ID); err != nil || got.Status != "succeeded" {
		t.Fatalf("play recheck = %+v, %v", got, err)
	}
	if got, err = e.svc.Recheck(ctx, p.ID); err != nil || got.Status != "succeeded" {
		t.Fatalf("settled recheck = %+v, %v", got, err)
	}
	if _, err := e.svc.Recheck(ctx, 999999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	if b := e.balance(t, uid); b != 1000 {
		t.Fatalf("balance = %d", b)
	}
}

// dollarPlayEnv adds a 330 V pack sold on Google Play as "pack_330", priced at
// $3.49. The naira Play price the previous release left on it must be ignored.
func dollarPlayEnv(t *testing.T) (*tenv, *fakePlay, int64) {
	t.Helper()
	e := newEnv(t)
	ctx := context.Background()
	id := insertPack(t, e.pool, "Pro", 330, 500000, true)
	if _, err := e.pool.Exec(ctx, `UPDATE packs SET usd_cents=349, play_product_id='pack_330', play_kobo=650000 WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE settings SET play_fee_bp=1500`); err != nil {
		t.Fatal(err)
	}
	fp := newFakePlay()
	e.svc.Play = fp
	return e, fp, id
}

// playRow is what a payment recorded: currency, rate, expected, paid, Google's
// fee, and the dollar values of the payment and the fees.
func (e *tenv) playRow(t *testing.T, id int64) string {
	t.Helper()
	var cur string
	var rate, expected, paid, fee, paidUSD4, feesUSD4 int64
	if err := e.pool.QueryRow(context.Background(), `SELECT currency, rate_e4, expected_kobo, paid_kobo, google_fee_kobo,
		paid_usd4, fees_usd4 FROM payments WHERE id=$1`, id).Scan(&cur, &rate, &expected, &paid, &fee, &paidUSD4, &feesUSD4); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s rate %d expected %d paid %d fee %d paid_usd4 %d fees_usd4 %d", cur, rate, expected, paid, fee, paidUSD4, feesUSD4)
}

func TestPlaySaleRecordedInDollars(t *testing.T) {
	e, fp, _ := dollarPlayEnv(t)
	uid := e.user(t, "a@x.com", false, false)
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0, AccountID: e.publicID(t, uid)})
	p, err := e.svc.SubmitPlay(context.Background(), uid, "pack_330", "tok1")
	if err != nil || p.Status != "succeeded" || *p.CreditsGranted != 330 {
		t.Fatalf("SubmitPlay = %+v, %v", p, err)
	}
	if b := e.balance(t, uid); b != 330 {
		t.Fatalf("balance = %d; want 330", b)
	}
	// Google keeps 15% of $3.49: 52 cents.
	if got, want := e.playRow(t, p.ID), "USD rate 1000000 expected 349 paid 349 fee 52 paid_usd4 34900 fees_usd4 5200"; got != want {
		t.Fatalf("recorded %q\nwant     %q", got, want)
	}
}

func TestPendingPlayPurchaseKeepsItsPackSnapshot(t *testing.T) {
	e, fp, pack := dollarPlayEnv(t)
	ctx := context.Background()
	uid := e.user(t, "a@x.com", true, false)
	acct := e.publicID(t, uid)
	fp.set("tok1", PlayPurchase{State: 2, AccountID: acct})
	p, err := e.svc.SubmitPlay(ctx, uid, "pack_330", "tok1")
	if err != nil || p.Status != "pending" {
		t.Fatalf("SubmitPlay = %+v, %v", p, err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE packs SET usd_cents=499, credits=500 WHERE id=$1`, pack); err != nil {
		t.Fatal(err)
	}
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0, AccountID: acct})
	p, err = e.svc.SubmitPlay(ctx, uid, "pack_330", "tok1")
	if err != nil || p.Status != "succeeded" || *p.CreditsGranted != 330 || *p.PaidMinor != 349 {
		t.Fatalf("after the pack changed = %+v, %v; want 330 credits for 349", p, err)
	}
}

func TestSubmitPlayNeedsTheAccountID(t *testing.T) {
	e, fp, _ := dollarPlayEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0})
	if _, err := e.svc.SubmitPlay(context.Background(), uid, "pack_330", "tok1"); !errors.Is(err, ErrPurchaseMismatch) {
		t.Fatalf("no account id: err = %v; want ErrPurchaseMismatch", err)
	}
	payments := e.count(t, `SELECT count(*) FROM payments`)
	if b := e.balance(t, uid); b != 0 || payments != 0 || len(fp.consumed) != 0 {
		t.Fatalf("balance %d, payments %d, consumed %v; want nothing", b, payments, fp.consumed)
	}
}
