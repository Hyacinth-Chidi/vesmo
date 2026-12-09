package ledger_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/db"
	"vesmo/internal/dbtest"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
)

func i64(v int64) *int64 { return &v }

func newUser(t *testing.T, pool *pgxpool.Pool, email string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO users (email) VALUES ($1) RETURNING id`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// newOrder inserts a bare order row (ledger_entries.order_id references orders).
func newOrder(t *testing.T, pool *pgxpool.Pool, uid int64) *int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO orders (user_id, product, country, credits, max_cost_usd4, fx_kobo_per_usd, credit_value_kobo,
		                     status, idempotency_key)
		 VALUES ($1, 'p', 'c', 1, 1, 1, 1, 'CREATED', gen_random_uuid()::text) RETURNING id`, uid).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return &id
}

// newPayment inserts a bare payment row (ledger_entries.payment_id references payments).
func newPayment(t *testing.T, pool *pgxpool.Pool, uid int64) *int64 {
	t.Helper()
	ctx := context.Background()
	var pack, id int64
	if err := pool.QueryRow(ctx, `INSERT INTO packs (name, credits, korapay_kobo) VALUES ('p', 1, 10000) RETURNING id`).Scan(&pack); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO payments (reference, user_id, provider, pack_id, pack_credits, expected_kobo, std_credits, std_kobo, status)
		 VALUES (gen_random_uuid()::text, $1, 'korapay', $2, 1, 10000, 1, 10000, 'succeeded') RETURNING id`, uid, pack).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return &id
}

func post(t *testing.T, pool *pgxpool.Pool, e ledger.Entry) (money.Credits, error) {
	t.Helper()
	var bal money.Credits
	err := db.WithTx(context.Background(), pool, func(tx pgx.Tx) error {
		var err error
		bal, err = ledger.Post(context.Background(), tx, e)
		return err
	})
	return bal, err
}

func balance(t *testing.T, pool *pgxpool.Pool, uid int64) int64 {
	t.Helper()
	var b int64
	if err := pool.QueryRow(context.Background(), `SELECT balance FROM users WHERE id=$1`, uid).Scan(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPostUpdatesBalance(t *testing.T) {
	pool := dbtest.New(t)
	u := newUser(t, pool, "a@x.com")
	if _, err := post(t, pool, ledger.Entry{UserID: u, Kind: ledger.KindBonus, Amount: 100}); err != nil {
		t.Fatal(err)
	}
	bal, err := post(t, pool, ledger.Entry{UserID: u, Kind: ledger.KindPurchase, Amount: -30, OrderID: newOrder(t, pool, u)})
	if err != nil {
		t.Fatal(err)
	}
	if bal != 70 || balance(t, pool, u) != 70 {
		t.Fatalf("balance = %d", bal)
	}
	h, err := ledger.History(context.Background(), pool, u, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 2 || h[0].Kind != ledger.KindPurchase || h[1].Kind != ledger.KindBonus {
		t.Fatalf("history = %+v", h)
	}
	h2, _ := ledger.History(context.Background(), pool, u, h[0].ID, 10)
	if len(h2) != 1 || h2[0].Kind != ledger.KindBonus {
		t.Fatalf("paged history = %+v", h2)
	}
}

func TestPurchaseInsufficient(t *testing.T) {
	pool := dbtest.New(t)
	u := newUser(t, pool, "a@x.com")
	post(t, pool, ledger.Entry{UserID: u, Kind: ledger.KindBonus, Amount: 10})
	_, err := post(t, pool, ledger.Entry{UserID: u, Kind: ledger.KindPurchase, Amount: -30, OrderID: newOrder(t, pool, u)})
	if !errors.Is(err, ledger.ErrInsufficient) {
		t.Fatalf("err = %v", err)
	}
	if b := balance(t, pool, u); b != 10 {
		t.Fatalf("balance = %d", b)
	}
	h, _ := ledger.History(context.Background(), pool, u, 0, 10)
	if len(h) != 1 {
		t.Fatalf("entries = %d", len(h))
	}
}

func TestReversalMayGoNegative(t *testing.T) {
	pool := dbtest.New(t)
	u := newUser(t, pool, "a@x.com")
	post(t, pool, ledger.Entry{UserID: u, Kind: ledger.KindBonus, Amount: 10})
	bal, err := post(t, pool, ledger.Entry{UserID: u, Kind: ledger.KindReversal, Amount: -30, PaymentID: newPayment(t, pool, u)})
	if err != nil || bal != -20 {
		t.Fatalf("bal=%d err=%v", bal, err)
	}
}

func TestDuplicateRefund(t *testing.T) {
	pool := dbtest.New(t)
	u := newUser(t, pool, "a@x.com")
	e := ledger.Entry{UserID: u, Kind: ledger.KindRefund, Amount: 5, OrderID: newOrder(t, pool, u)}
	if _, err := post(t, pool, e); err != nil {
		t.Fatal(err)
	}
	if _, err := post(t, pool, e); !errors.Is(err, ledger.ErrDuplicate) {
		t.Fatalf("err = %v", err)
	}
	if b := balance(t, pool, u); b != 5 {
		t.Fatalf("balance = %d", b)
	}
}

func TestSignRules(t *testing.T) {
	pool := dbtest.New(t)
	u := newUser(t, pool, "a@x.com")
	cases := []ledger.Entry{
		{UserID: u, Kind: ledger.KindPurchase, Amount: 5, OrderID: i64(1)},
		{UserID: u, Kind: ledger.KindRefund, Amount: -5, OrderID: i64(1)},
		{UserID: u, Kind: ledger.KindAdjustment, Amount: 5, AdminID: i64(1)},
		{UserID: u, Kind: ledger.KindPurchase, Amount: -5},
		{UserID: u, Kind: ledger.KindTopup, Amount: 5},
		{UserID: u, Kind: ledger.KindAdjustment, Amount: 0, AdminID: i64(1), Reason: "x"},
		{UserID: u, Kind: "bogus", Amount: 5},
	}
	for i, e := range cases {
		if _, err := post(t, pool, e); !errors.Is(err, ledger.ErrInvalidEntry) {
			t.Errorf("case %d: err = %v", i, err)
		}
	}
}

func TestUnknownUser(t *testing.T) {
	pool := dbtest.New(t)
	_, err := post(t, pool, ledger.Entry{UserID: 999, Kind: ledger.KindBonus, Amount: 5})
	if err == nil || errors.Is(err, ledger.ErrInsufficient) || errors.Is(err, ledger.ErrDuplicate) {
		t.Fatalf("err = %v", err)
	}
	if !errors.Is(err, ledger.ErrUnknownUser) {
		t.Fatalf("want ErrUnknownUser, got %v", err)
	}
}

func TestVerifyBalances(t *testing.T) {
	pool := dbtest.New(t)
	u := newUser(t, pool, "a@x.com")
	post(t, pool, ledger.Entry{UserID: u, Kind: ledger.KindBonus, Amount: 10})
	newUser(t, pool, "b@x.com")
	mm, err := ledger.VerifyBalances(context.Background(), pool)
	if err != nil || len(mm) != 0 {
		t.Fatalf("mm=%v err=%v", mm, err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE users SET balance = 99 WHERE id=$1`, u); err != nil {
		t.Fatal(err)
	}
	mm, err = ledger.VerifyBalances(context.Background(), pool)
	if err != nil || len(mm) != 1 || mm[0].UserID != u || mm[0].Cached != 99 || mm[0].Sum != 10 {
		t.Fatalf("mm=%v err=%v", mm, err)
	}
}

func TestConcurrentPurchasesNeverNegative(t *testing.T) {
	pool := dbtest.New(t)
	u := newUser(t, pool, "a@x.com")
	if _, err := post(t, pool, ledger.Entry{UserID: u, Kind: ledger.KindBonus, Amount: 100}); err != nil {
		t.Fatal(err)
	}
	orderIDs := make([]*int64, 10)
	for i := range orderIDs {
		orderIDs[i] = newOrder(t, pool, u)
	}
	var wg sync.WaitGroup
	errs := make([]error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = post(t, pool, ledger.Entry{UserID: u, Kind: ledger.KindPurchase, Amount: -30, OrderID: orderIDs[i]})
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ledger.ErrInsufficient):
			t.Fatalf("unexpected err %v", err)
		}
	}
	if ok != 3 {
		t.Fatalf("succeeded = %d, want 3", ok)
	}
	if b := balance(t, pool, u); b != 10 {
		t.Fatalf("balance = %d", b)
	}
	mm, err := ledger.VerifyBalances(context.Background(), pool)
	if err != nil || len(mm) != 0 {
		t.Fatalf("mm=%v err=%v", mm, err)
	}
}

func TestCreditsAllowedOnNegativeBalance(t *testing.T) {
	pool := dbtest.New(t)
	u := newUser(t, pool, "a@x.com")
	steps := []struct {
		e    ledger.Entry
		want money.Credits
		err  error
	}{
		{ledger.Entry{UserID: u, Kind: ledger.KindBonus, Amount: 10}, 10, nil},
		{ledger.Entry{UserID: u, Kind: ledger.KindReversal, Amount: -30, PaymentID: newPayment(t, pool, u)}, -20, nil},
		{ledger.Entry{UserID: u, Kind: ledger.KindTopup, Amount: 5, PaymentID: newPayment(t, pool, u)}, -15, nil},
		{ledger.Entry{UserID: u, Kind: ledger.KindRefund, Amount: 5, OrderID: newOrder(t, pool, u)}, -10, nil},
		{ledger.Entry{UserID: u, Kind: ledger.KindPurchase, Amount: -1, OrderID: newOrder(t, pool, u)}, 0, ledger.ErrInsufficient},
		{ledger.Entry{UserID: u, Kind: ledger.KindAdjustment, Amount: -1, AdminID: i64(1), Reason: "x"}, 0, ledger.ErrInsufficient},
	}
	for i, s := range steps {
		bal, err := post(t, pool, s.e)
		if s.err != nil {
			if !errors.Is(err, s.err) {
				t.Fatalf("step %d: err = %v", i, err)
			}
			continue
		}
		if err != nil || bal != s.want {
			t.Fatalf("step %d: bal=%d err=%v", i, bal, err)
		}
	}
	if b := balance(t, pool, u); b != -10 {
		t.Fatalf("balance = %d", b)
	}
	mm, err := ledger.VerifyBalances(context.Background(), pool)
	if err != nil || len(mm) != 0 {
		t.Fatalf("mm=%v err=%v", mm, err)
	}
}
