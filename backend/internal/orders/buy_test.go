package orders_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/catalog"
	"vesmo/internal/db"
	"vesmo/internal/dbtest"
	"vesmo/internal/fivesim"
	"vesmo/internal/fivesim/fivesimtest"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
	"vesmo/internal/orders"
	"vesmo/internal/secrets"
)

const sample = "../fivesim/testdata/prices_sample.json"

type recAlerter struct {
	mu   sync.Mutex
	keys []string
}

func (a *recAlerter) Alert(_ context.Context, key, _ string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.keys = append(a.keys, key)
	return nil
}

func (a *recAlerter) has(key string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, k := range a.keys {
		if k == key {
			return true
		}
	}
	return false
}

func (a *recAlerter) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.keys)
}

type nopNotifier struct{}

func (nopNotifier) CodeReceived(context.Context, int64, uuid.UUID, string, string) error { return nil }

type env struct {
	pool   *pgxpool.Pool
	svc    *orders.Service
	fake   *fivesimtest.Server
	alerts *recAlerter
	user   int64
	key    string // 5SIM API key; "" means not configured
	nextID atomic.Int64
}

func setup(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	if _, err := pool.Exec(ctx,
		`UPDATE settings SET fx_kobo_per_usd=150000, credit_value_kobo=550, credit_value_usd6=3667, min_price_credits=10`); err != nil {
		t.Fatal(err)
	}
	fake := fivesimtest.NewServer(t)
	fake.ServePricesFile(sample)
	fake.SetCountries([]fivesim.Country{
		{Slug: "nigeria", Name: "Nigeria", ISO: "ng", Prefix: "+234"},
		{Slug: "usa", Name: "USA", ISO: "us", Prefix: "+1"},
		{Slug: "england", Name: "England", ISO: "gb", Prefix: "+44"},
	})
	store := &catalog.Store{DB: pool}
	guest := fivesim.New(fake.URL, func(context.Context) (string, error) { return "", secrets.ErrNotSet }, 100, nil)
	if _, err := store.Refresh(ctx, guest); err != nil {
		t.Fatal(err)
	}
	e := &env{pool: pool, fake: fake, alerts: &recAlerter{}, key: "test-key"}
	client := fivesim.New(fake.URL, func(context.Context) (string, error) {
		if e.key == "" {
			return "", secrets.ErrNotSet
		}
		return e.key, nil
	}, 1000, nil)
	fake.OnBuy(e.okBuy)
	e.svc = &orders.Service{DB: pool, Catalog: store, FiveSim: client, Notify: nopNotifier{},
		Alert: e.alerts, Now: time.Now}
	e.user = e.newUser(t, "a@x.com", 1000)
	return e
}

// okBuy answers a buy with a fresh PENDING order costing $0.60.
func (e *env) okBuy(country, _, product, _ string) (int, string) {
	id := 5000 + e.nextID.Add(1)
	return 200, remoteOrder(id, country, product, 6000)
}

func remoteOrder(id int64, country, product string, price money.USD4) string {
	now := time.Now().UTC()
	return fivesimtest.OrderJSON(fivesim.Order{ID: id, Phone: fmt.Sprintf("+1555%07d", id), Operator: "virtual8",
		Product: product, Country: country, Status: "PENDING", Price: price, CreatedAt: now, Expires: now.Add(15 * time.Minute)})
}

func (e *env) newUser(t *testing.T, email string, credits money.Credits) int64 {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ($1) RETURNING id`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if credits > 0 {
		err := db.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
			_, err := ledger.Post(ctx, tx, ledger.Entry{UserID: id, Kind: ledger.KindBonus, Amount: credits})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func (e *env) buy(key string) (orders.Order, error) {
	return e.svc.Buy(context.Background(), e.user,
		orders.BuyRequest{Product: "whatsapp", Country: "usa", ShownCredits: 302, IdempotencyKey: key})
}

func (e *env) balance(t *testing.T, uid int64) int64 {
	t.Helper()
	var b int64
	if err := e.pool.QueryRow(context.Background(), `SELECT balance FROM users WHERE id=$1`, uid).Scan(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

func (e *env) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) entries(t *testing.T, uid int64, kind ledger.Kind) int {
	return e.count(t, `SELECT count(*) FROM ledger_entries WHERE user_id=$1 AND kind=$2`, uid, string(kind))
}

func (e *env) onlyOrderStatus(t *testing.T) string {
	t.Helper()
	var st string
	if err := e.pool.QueryRow(context.Background(), `SELECT status FROM orders`).Scan(&st); err != nil {
		t.Fatal(err)
	}
	return st
}

func (e *env) ledgerConsistent(t *testing.T) {
	t.Helper()
	mm, err := ledger.VerifyBalances(context.Background(), e.pool)
	if err != nil || len(mm) != 0 {
		t.Fatalf("ledger mismatch %v %v", mm, err)
	}
}

func TestBuyHappyPath(t *testing.T) {
	e := setup(t)
	o, err := e.buy("k1")
	if err != nil {
		t.Fatal(err)
	}
	if o.Status != "ACTIVE" || o.Phone == "" || o.Credits != 302 || o.Product != "whatsapp" || o.Country != "usa" ||
		o.ExpiresAt == nil || o.PublicID == uuid.Nil || o.UserID != e.user {
		t.Fatalf("order %+v", o)
	}
	if b := e.balance(t, e.user); b != 698 {
		t.Fatalf("balance = %d", b)
	}
	if n := e.entries(t, e.user, ledger.KindPurchase); n != 1 {
		t.Fatalf("purchase entries = %d", n)
	}
	var (
		fid, cost, maxCost, fx, cv, cv6 int64
		op                              string
	)
	if err := e.pool.QueryRow(context.Background(),
		`SELECT fivesim_id, cost_usd4, max_cost_usd4, fx_kobo_per_usd, credit_value_kobo, credit_value_usd6, operator
		FROM orders WHERE id=$1`, o.ID).
		Scan(&fid, &cost, &maxCost, &fx, &cv, &cv6, &op); err != nil {
		t.Fatal(err)
	}
	// The naira snapshot is still written for the previous release.
	if fid != 5001 || cost != 6000 || maxCost != 8518 || fx != 150000 || cv != 550 || cv6 != 3667 || op != "virtual8" {
		t.Fatalf("stored fid=%d cost=%d max=%d fx=%d cv=%d cv6=%d op=%s", fid, cost, maxCost, fx, cv, cv6, op)
	}
	if n := e.count(t, `SELECT count(*) FROM ledger_entries WHERE order_id=$1 AND kind='purchase' AND amount=-302`, o.ID); n != 1 {
		t.Fatalf("purchase entry not linked to order")
	}
	if n := e.count(t, `SELECT count(*) FROM order_events WHERE order_id=$1`, o.ID); n != 2 {
		t.Fatalf("events = %d, want CREATED + ACTIVE", n)
	}
	got, err := e.svc.Get(context.Background(), e.user, o.PublicID)
	if err != nil || got.ID != o.ID || got.Status != "ACTIVE" || got.Phone != o.Phone {
		t.Fatalf("get %+v %v", got, err)
	}
	e.ledgerConsistent(t)
}

func TestBuyPassesMaxCost(t *testing.T) {
	e := setup(t)
	var gotOp, gotMax string
	e.fake.OnBuy(func(country, operator, product, maxPrice string) (int, string) {
		gotOp, gotMax = operator, maxPrice
		return e.okBuy(country, operator, product, maxPrice)
	})
	if _, err := e.buy("k1"); err != nil {
		t.Fatal(err)
	}
	if gotOp != "any" || gotMax != "0.8518" {
		t.Fatalf("operator=%q maxPrice=%q", gotOp, gotMax)
	}
}

func TestBuyPriceChanged(t *testing.T) {
	e := setup(t)
	_, err := e.svc.Buy(context.Background(), e.user,
		orders.BuyRequest{Product: "whatsapp", Country: "usa", ShownCredits: 300, IdempotencyKey: "k1"})
	var pc *orders.PriceChangedError
	if !errors.As(err, &pc) || pc.Current != 302 {
		t.Fatalf("err = %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM orders`); n != 0 {
		t.Fatalf("orders = %d", n)
	}
	if b := e.balance(t, e.user); b != 1000 {
		t.Fatalf("balance = %d", b)
	}
	if n := e.fake.Calls("/user/buy"); n != 0 {
		t.Fatalf("5SIM buy calls = %d", n)
	}
}

func TestBuyNoFreePhonesRefunds(t *testing.T) {
	e := setup(t)
	e.fake.OnBuy(func(_, _, _, _ string) (int, string) { return 400, "no free phones" })
	if _, err := e.buy("k1"); !errors.Is(err, orders.ErrNoNumbers) {
		t.Fatalf("err = %v", err)
	}
	if st := e.onlyOrderStatus(t); st != "FAILED" {
		t.Fatalf("status = %s", st)
	}
	if b := e.balance(t, e.user); b != 1000 {
		t.Fatalf("balance = %d", b)
	}
	if n := e.entries(t, e.user, ledger.KindRefund); n != 1 {
		t.Fatalf("refund entries = %d", n)
	}
	if e.alerts.count() != 0 {
		t.Fatalf("no-free-phones must not alert the owner: %v", e.alerts.keys)
	}
	e.ledgerConsistent(t)
}

func TestBuyOutOfStockNoCharge(t *testing.T) {
	e := setup(t)
	_, err := e.svc.Buy(context.Background(), e.user,
		orders.BuyRequest{Product: "telegram", Country: "england", ShownCredits: 178, IdempotencyKey: "k1"})
	if !errors.Is(err, orders.ErrNoNumbers) {
		t.Fatalf("err = %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM orders`); n != 0 {
		t.Fatalf("orders = %d", n)
	}
	if b := e.balance(t, e.user); b != 1000 {
		t.Fatalf("balance = %d", b)
	}
	if n := e.fake.Calls("/user/buy"); n != 0 {
		t.Fatalf("5SIM buy calls = %d", n)
	}
}

func TestBuyNotListed(t *testing.T) {
	e := setup(t)
	_, err := e.svc.Buy(context.Background(), e.user,
		orders.BuyRequest{Product: "telegram", Country: "usa", ShownCredits: 100, IdempotencyKey: "k1"})
	if !errors.Is(err, orders.ErrNotListed) {
		t.Fatalf("err = %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM orders`); n != 0 || e.fake.Calls("/user/buy") != 0 {
		t.Fatalf("orders = %d", n)
	}
}

// Defence in depth: never buy without a price cap, even if a bad listing slips in.
func TestBuyRefusesListingWithoutMaxCost(t *testing.T) {
	e := setup(t)
	if _, err := e.pool.Exec(context.Background(),
		`UPDATE listings SET max_cost_usd4=0 WHERE product='whatsapp' AND country='usa'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.buy("k1"); !errors.Is(err, orders.ErrNotListed) {
		t.Fatalf("err = %v", err)
	}
	if b := e.balance(t, e.user); b != 1000 || e.fake.Calls("/user/buy") != 0 {
		t.Fatalf("balance = %d calls = %d", b, e.fake.Calls("/user/buy"))
	}
}

func TestBuyOwner5SIMBalanceEmpty(t *testing.T) {
	e := setup(t)
	e.fake.OnBuy(func(_, _, _, _ string) (int, string) { return 400, "not enough user balance" })
	if _, err := e.buy("k1"); !errors.Is(err, orders.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if !e.alerts.has("fivesim-balance") {
		t.Fatalf("alerts = %v", e.alerts.keys)
	}
	if st := e.onlyOrderStatus(t); st != "FAILED" || e.balance(t, e.user) != 1000 {
		t.Fatalf("status = %s balance = %d", st, e.balance(t, e.user))
	}
}

func TestBuyNotEnoughRatingAlerts(t *testing.T) {
	e := setup(t)
	e.fake.OnBuy(func(_, _, _, _ string) (int, string) { return 400, "not enough rating" })
	if _, err := e.buy("k1"); !errors.Is(err, orders.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if !e.alerts.has("fivesim-rating") || e.balance(t, e.user) != 1000 {
		t.Fatalf("alerts = %v balance = %d", e.alerts.keys, e.balance(t, e.user))
	}
}

func TestBuyNoAPIKeyRefundsAndAlerts(t *testing.T) {
	e := setup(t)
	e.key = ""
	if _, err := e.buy("k1"); !errors.Is(err, orders.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if !e.alerts.has("fivesim-key") {
		t.Fatalf("alerts = %v", e.alerts.keys)
	}
	if st := e.onlyOrderStatus(t); st != "FAILED" {
		t.Fatalf("status = %s", st)
	}
	if b := e.balance(t, e.user); b != 1000 || e.entries(t, e.user, ledger.KindRefund) != 1 {
		t.Fatalf("balance = %d", b)
	}
	if n := e.fake.Calls("/user/buy"); n != 0 {
		t.Fatalf("5SIM buy calls = %d", n)
	}
}

func TestBuyUnauthorizedAlertsKey(t *testing.T) {
	e := setup(t)
	e.fake.OnBuy(func(_, _, _, _ string) (int, string) { return 401, "" })
	if _, err := e.buy("k1"); !errors.Is(err, orders.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if !e.alerts.has("fivesim-key") || e.onlyOrderStatus(t) != "FAILED" || e.balance(t, e.user) != 1000 {
		t.Fatalf("alerts = %v", e.alerts.keys)
	}
}

func TestBuyOtherDefiniteErrorRefundsAndAlerts(t *testing.T) {
	e := setup(t)
	e.fake.OnBuy(func(_, _, _, _ string) (int, string) { return 400, "bad country" })
	if _, err := e.buy("k1"); !errors.Is(err, orders.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if e.alerts.count() != 1 || e.onlyOrderStatus(t) != "FAILED" || e.balance(t, e.user) != 1000 {
		t.Fatalf("alerts = %v status = %s", e.alerts.keys, e.onlyOrderStatus(t))
	}
	e.ledgerConsistent(t)
}

func TestBuyTooManyActive(t *testing.T) {
	e := setup(t)
	for i := 1; i <= 3; i++ {
		if _, err := e.buy(fmt.Sprintf("k%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.buy("k4"); !errors.Is(err, orders.ErrTooManyActive) {
		t.Fatalf("err = %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM orders`); n != 3 {
		t.Fatalf("orders = %d", n)
	}
	if b := e.balance(t, e.user); b != 1000-3*302 {
		t.Fatalf("balance = %d", b)
	}
}

// A CREATED order (5SIM call in flight or ambiguous) counts towards the limit.
func TestBuyTooManyActiveCountsCreated(t *testing.T) {
	e := setup(t)
	e.fake.OnBuy(func(_, _, _, _ string) (int, string) { return 502, "" })
	for i := 1; i <= 3; i++ {
		if _, err := e.buy(fmt.Sprintf("k%d", i)); !errors.Is(err, orders.ErrUnavailable) {
			t.Fatal(err)
		}
	}
	if _, err := e.buy("k4"); !errors.Is(err, orders.ErrTooManyActive) {
		t.Fatalf("err = %v", err)
	}
}

func TestBuyIdempotent(t *testing.T) {
	e := setup(t)
	a, err := e.buy("same")
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.buy("same")
	if err != nil {
		t.Fatal(err)
	}
	if a.PublicID != b.PublicID || a.ID != b.ID {
		t.Fatalf("different orders %v %v", a.PublicID, b.PublicID)
	}
	if n := e.entries(t, e.user, ledger.KindPurchase); n != 1 {
		t.Fatalf("purchase entries = %d", n)
	}
	if n := e.fake.Calls("/user/buy"); n != 1 {
		t.Fatalf("5SIM buy calls = %d", n)
	}
	if bal := e.balance(t, e.user); bal != 698 {
		t.Fatalf("balance = %d", bal)
	}
}

// A retry after the debit took the balance to zero must return the order,
// not ErrInsufficient (the key is checked before the ledger).
func TestBuyIdempotentRetryAtZeroBalance(t *testing.T) {
	e := setup(t)
	e.user = e.newUser(t, "b@x.com", 302)
	a, err := e.buy("same")
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.buy("same")
	if err != nil || b.PublicID != a.PublicID {
		t.Fatalf("retry: %+v %v", b, err)
	}
	if e.balance(t, e.user) != 0 || e.fake.Calls("/user/buy") != 1 {
		t.Fatalf("balance = %d calls = %d", e.balance(t, e.user), e.fake.Calls("/user/buy"))
	}
}

func TestBuyIdempotentConcurrent(t *testing.T) {
	e := setup(t)
	const n = 5
	var wg sync.WaitGroup
	start := make(chan struct{})
	got := make([]orders.Order, n)
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			got[i], errs[i] = e.buy("same")
		}()
	}
	close(start)
	wg.Wait()
	for i := range n {
		if errs[i] != nil || got[i].PublicID != got[0].PublicID {
			t.Fatalf("buyer %d: %+v %v", i, got[i], errs[i])
		}
	}
	if e.entries(t, e.user, ledger.KindPurchase) != 1 || e.fake.Calls("/user/buy") != 1 {
		t.Fatalf("purchases = %d calls = %d", e.entries(t, e.user, ledger.KindPurchase), e.fake.Calls("/user/buy"))
	}
}

func TestBuyConcurrentInsufficient(t *testing.T) {
	e := setup(t)
	e.user = e.newUser(t, "b@x.com", 302)
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = e.buy(fmt.Sprintf("k%d", i))
		}()
	}
	close(start)
	wg.Wait()
	ok, insufficient := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ledger.ErrInsufficient):
			insufficient++
		default:
			t.Fatalf("unexpected err %v", err)
		}
	}
	if ok != 1 || insufficient != 1 {
		t.Fatalf("ok=%d insufficient=%d", ok, insufficient)
	}
	if b := e.balance(t, e.user); b != 0 {
		t.Fatalf("balance = %d", b)
	}
	if n := e.count(t, `SELECT count(*) FROM orders WHERE user_id=$1`, e.user); n != 1 {
		t.Fatalf("orders = %d (failed buy must leave no row)", n)
	}
	e.ledgerConsistent(t)
}

func TestBuyAmbiguousFailureStaysCreated(t *testing.T) {
	e := setup(t)
	e.fake.OnBuy(func(_, _, _, _ string) (int, string) { return fivesimtest.HangUp, "" })
	if _, err := e.buy("k1"); !errors.Is(err, orders.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if st := e.onlyOrderStatus(t); st != "CREATED" {
		t.Fatalf("status = %s", st)
	}
	if n := e.entries(t, e.user, ledger.KindRefund); n != 0 {
		t.Fatalf("refund entries = %d", n)
	}
	if b := e.balance(t, e.user); b != 698 {
		t.Fatalf("balance = %d (debit must stand until recovery)", b)
	}
}

func TestBuyAmbiguousVariantsStayCreated(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"bad gateway", 502, "<html>bad gateway</html>"},
		{"rate limited", 429, ""},
		{"server offline", 400, "server offline"},
		{"unparseable 200", 200, "<html>oops"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t)
			e.fake.OnBuy(func(_, _, _, _ string) (int, string) { return tc.status, tc.body })
			if _, err := e.buy("k1"); !errors.Is(err, orders.ErrUnavailable) {
				t.Fatalf("err = %v", err)
			}
			if st := e.onlyOrderStatus(t); st != "CREATED" || e.entries(t, e.user, ledger.KindRefund) != 0 {
				t.Fatalf("status = %s", st)
			}
		})
	}
}

// Once credits are debited, a customer disconnecting (request context
// cancelled) must not abort the 5SIM purchase: it completes and records the
// number, instead of leaving the order CREATED with credits held until the
// reconciler runs.
func TestBuyCompletesWhenCallerDisconnects(t *testing.T) {
	e := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	e.fake.OnBuy(func(country, operator, product, maxPrice string) (int, string) {
		cancel() // the app hangs up while 5SIM is answering
		return e.okBuy(country, operator, product, maxPrice)
	})
	o, err := e.svc.Buy(ctx, e.user,
		orders.BuyRequest{Product: "whatsapp", Country: "usa", ShownCredits: 302, IdempotencyKey: "k1"})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if o.Status != "ACTIVE" || o.Phone == "" {
		t.Fatalf("order = %+v", o)
	}
	if st := e.onlyOrderStatus(t); st != "ACTIVE" || e.entries(t, e.user, ledger.KindRefund) != 0 {
		t.Fatalf("status = %s", st)
	}
}

// If recording the bought number fails, the order stays CREATED for the
// reconciler and is NOT refunded (we did get a number from 5SIM).
func TestBuyRecordFailureDoesNotRefund(t *testing.T) {
	e := setup(t)
	if _, err := e.buy("k1"); err != nil { // takes 5SIM id 5001
		t.Fatal(err)
	}
	e.fake.OnBuy(func(country, _, product, _ string) (int, string) {
		return 200, remoteOrder(5001, country, product, 6000)
	})
	if _, err := e.buy("k2"); err == nil {
		t.Fatal("want error")
	}
	if n := e.count(t, `SELECT count(*) FROM orders WHERE status='CREATED'`); n != 1 {
		t.Fatalf("created orders = %d", n)
	}
	if n := e.entries(t, e.user, ledger.KindRefund); n != 0 {
		t.Fatalf("refund entries = %d", n)
	}
	if b := e.balance(t, e.user); b != 1000-2*302 {
		t.Fatalf("balance = %d", b)
	}
}

func TestBuyZeroPriceStoresNullCost(t *testing.T) {
	e := setup(t)
	e.fake.OnBuy(func(country, _, product, _ string) (int, string) { return 200, remoteOrder(77, country, product, 0) })
	o, err := e.buy("k1")
	if err != nil || o.Status != "ACTIVE" {
		t.Fatalf("%+v %v", o, err)
	}
	if n := e.count(t, `SELECT count(*) FROM orders WHERE id=$1 AND cost_usd4 IS NULL`, o.ID); n != 1 {
		t.Fatal("cost_usd4 should be NULL when 5SIM reports no price")
	}
}

func TestBuyBlockedUser(t *testing.T) {
	e := setup(t)
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET blocked_at=now() WHERE id=$1`, e.user); err != nil {
		t.Fatal(err)
	}
	if _, err := e.buy("k1"); !errors.Is(err, orders.ErrBlocked) {
		t.Fatalf("err = %v", err)
	}
	if e.balance(t, e.user) != 1000 || e.fake.Calls("/user/buy") != 0 {
		t.Fatal("blocked user charged or 5SIM called")
	}
}

func TestBuyRejectsEmptyIdempotencyKey(t *testing.T) {
	e := setup(t)
	if _, err := e.buy(""); !errors.Is(err, orders.ErrBadRequest) {
		t.Fatalf("err = %v", err)
	}
	if e.count(t, `SELECT count(*) FROM orders`) != 0 {
		t.Fatal("order created")
	}
}

func TestGetOtherUserNotFound(t *testing.T) {
	e := setup(t)
	o, err := e.buy("k1")
	if err != nil {
		t.Fatal(err)
	}
	other := e.newUser(t, "c@x.com", 0)
	if _, err := e.svc.Get(context.Background(), other, o.PublicID); !errors.Is(err, orders.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if _, err := e.svc.Get(context.Background(), e.user, uuid.New()); !errors.Is(err, orders.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestListPagesAndFilters(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var ids []int64
	for i := 1; i <= 3; i++ {
		o, err := e.buy(fmt.Sprintf("k%d", i))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, o.ID)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE orders SET status='COMPLETED' WHERE id=$1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	all, err := e.svc.List(ctx, e.user, false, 0, 10)
	if err != nil || len(all) != 3 || all[0].ID != ids[2] || all[2].ID != ids[0] {
		t.Fatalf("all %+v %v", all, err)
	}
	if all[0].SMS == nil {
		t.Fatal("SMS should be an empty slice, not nil")
	}
	active, err := e.svc.List(ctx, e.user, true, 0, 10)
	if err != nil || len(active) != 2 {
		t.Fatalf("active %+v %v", active, err)
	}
	page, err := e.svc.List(ctx, e.user, false, ids[2], 1)
	if err != nil || len(page) != 1 || page[0].ID != ids[1] {
		t.Fatalf("page %+v %v", page, err)
	}
	other := e.newUser(t, "c@x.com", 0)
	none, err := e.svc.List(ctx, other, false, 0, 10)
	if err != nil || len(none) != 0 || none == nil {
		t.Fatalf("other user %+v %v", none, err)
	}
}

// Every order reply carries the country's two-letter code from the
// catalogue, so the app can draw its flag: the buy reply, a retried buy, one
// order and the list.
func TestOrdersCarryCountryISO(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	o, err := e.buy("k1")
	if err != nil {
		t.Fatal(err)
	}
	if o.CountryISO != "us" {
		t.Fatalf("buy reply CountryISO = %q, want us", o.CountryISO)
	}
	again, err := e.buy("k1")
	if err != nil || again.ID != o.ID || again.CountryISO != "us" {
		t.Fatalf("retried buy %+v %v", again, err)
	}
	got, err := e.svc.Get(ctx, e.user, o.PublicID)
	if err != nil || got.CountryISO != "us" {
		t.Fatalf("get CountryISO = %q, %v", got.CountryISO, err)
	}
	list, err := e.svc.List(ctx, e.user, false, 0, 10)
	if err != nil || len(list) != 1 || list[0].CountryISO != "us" {
		t.Fatalf("list %+v %v", list, err)
	}
}

// A country missing from the catalogue gives no code rather than an error.
func TestOrderCountryISOEmptyForUnknownCountry(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	o, err := e.buy("k1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE orders SET country = 'atlantis' WHERE id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.Get(ctx, e.user, o.PublicID)
	if err != nil || got.CountryISO != "" {
		t.Fatalf("get CountryISO = %q, %v; want empty", got.CountryISO, err)
	}
}
