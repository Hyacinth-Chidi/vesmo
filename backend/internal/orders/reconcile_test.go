package orders_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"vesmo/internal/fivesim"
	"vesmo/internal/fivesim/fivesimtest"
	"vesmo/internal/ledger"
	"vesmo/internal/orders"
)

func (e *env) reconciler() *orders.Reconciler { return &orders.Reconciler{Svc: e.svc} }

// createdOrder leaves one CREATED order (5SIM hung up mid-buy, outcome
// unknown) and backdates it by age. It returns the order id and created_at.
func (e *env) createdOrder(t *testing.T, key string, age time.Duration) (int64, time.Time) {
	t.Helper()
	ctx := context.Background()
	e.fake.OnBuy(func(_, _, _, _ string) (int, string) { return fivesimtest.HangUp, "" })
	if _, err := e.buy(key); !errors.Is(err, orders.ErrUnavailable) {
		t.Fatalf("buy err = %v", err)
	}
	e.fake.OnBuy(e.okBuy)
	var id int64
	var at time.Time
	err := e.pool.QueryRow(ctx, `UPDATE orders SET created_at = now() - $2::interval
		WHERE idempotency_key = $1 RETURNING id, created_at`, key, age.String()).Scan(&id, &at)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := e.status(t, id); st != orders.StatusCreated {
		t.Fatalf("status %s", st)
	}
	return id, at
}

func listed(id int64, product, country, status string, at time.Time) fivesim.Order {
	return fivesim.Order{ID: id, Phone: "+1555000" + "0000", Operator: "virtual8", Product: product, Country: country,
		Status: status, Price: 6000, CreatedAt: at.UTC(), Expires: at.Add(15 * time.Minute).UTC()}
}

func TestRecoverCreatedAdoptsSingleMatch(t *testing.T) {
	e := setup(t)
	id, at := e.createdOrder(t, "k1", 2*time.Minute)
	e.fake.SetOrdersList([]fivesim.Order{
		listed(7001, "whatsapp", "usa", "RECEIVED", at.Add(20*time.Second)),
		listed(7002, "telegram", "usa", "RECEIVED", at),                    // other product
		listed(7003, "whatsapp", "usa", "RECEIVED", at.Add(-10*time.Minute)), // too old
	})
	if err := e.reconciler().RecoverCreated(context.Background()); err != nil {
		t.Fatal(err)
	}
	var st string
	var fid int64
	if err := e.pool.QueryRow(context.Background(), `SELECT status, fivesim_id FROM orders WHERE id=$1`, id).Scan(&st, &fid); err != nil {
		t.Fatal(err)
	}
	if st != orders.StatusActive || fid != 7001 {
		t.Fatalf("status %s fivesim %d", st, fid)
	}
	if e.entries(t, e.user, ledger.KindRefund) != 0 {
		t.Fatal("adopted order must stay charged")
	}
}

func TestRecoverCreatedFailsWhenNone(t *testing.T) {
	e := setup(t)
	old, _ := e.createdOrder(t, "old", 6*time.Minute)
	young, _ := e.createdOrder(t, "young", 2*time.Minute)
	e.fake.SetOrdersList(nil)
	if err := e.reconciler().RecoverCreated(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.status(t, old); st != orders.StatusFailed {
		t.Fatalf("old status %s", st)
	}
	if st, _ := e.status(t, young); st != orders.StatusCreated {
		t.Fatalf("young order settled too early: %s", st)
	}
	if b := e.balance(t, e.user); b != 1000-302 {
		t.Fatalf("balance %d (old refunded, young still held)", b)
	}
	e.ledgerConsistent(t)
}

func TestRecoverCreatedAmbiguous(t *testing.T) {
	e := setup(t)
	id, at := e.createdOrder(t, "k1", 2*time.Minute)
	e.fake.SetOrdersList([]fivesim.Order{
		listed(7001, "whatsapp", "usa", "RECEIVED", at),
		listed(7002, "whatsapp", "usa", "RECEIVED", at.Add(time.Minute)),
	})
	for i := 0; i < 2; i++ {
		if err := e.reconciler().RecoverCreated(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if st, review := e.status(t, id); st != orders.StatusCreated || !review {
		t.Fatalf("status %s review %v", st, review)
	}
	if n := e.count(t, `SELECT count(*) FROM reconcile_items WHERE kind='created_ambiguous'`); n != 1 {
		t.Fatalf("items %d", n)
	}
}

// A 5SIM order already linked to another local order is not a candidate.
func TestRecoverCreatedIgnoresLinkedOrders(t *testing.T) {
	e := setup(t)
	_, fid, _ := e.active(t, "taken")
	id, at := e.createdOrder(t, "k1", 6*time.Minute)
	e.fake.SetOrdersList([]fivesim.Order{listed(fid, "whatsapp", "usa", "RECEIVED", at)})
	if err := e.reconciler().RecoverCreated(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.status(t, id); st != orders.StatusFailed {
		t.Fatalf("status %s", st)
	}
}

func TestSyncRecentAppliesRemoteStatus(t *testing.T) {
	e := setup(t)
	o, fid, _ := e.active(t, "k1")
	e.fake.SetOrdersList([]fivesim.Order{listed(fid, "whatsapp", "usa", "TIMEOUT", o.CreatedAt)})
	if err := e.reconciler().SyncRecent(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.status(t, o.ID); st != orders.StatusRefunded || e.balance(t, e.user) != 1000 {
		t.Fatalf("status %s balance %d", st, e.balance(t, e.user))
	}
}

func TestSyncRecentRecordsUnknown(t *testing.T) {
	e := setup(t)
	e.fake.SetOrdersList([]fivesim.Order{listed(8888, "google", "england", "RECEIVED", time.Now())})
	for i := 0; i < 2; i++ {
		if err := e.reconciler().SyncRecent(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM reconcile_items WHERE kind='unknown_5sim_order' AND ref='8888'`); n != 1 {
		t.Fatalf("items %d", n)
	}
}

// An unlinked 5SIM order that a recent CREATED order explains is left for
// RecoverCreated, not reported as unknown.
func TestSyncRecentLeavesCreatedCandidates(t *testing.T) {
	e := setup(t)
	_, at := e.createdOrder(t, "k1", 30*time.Second)
	e.fake.SetOrdersList([]fivesim.Order{listed(7001, "whatsapp", "usa", "RECEIVED", at)})
	if err := e.reconciler().SyncRecent(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM reconcile_items`); n != 0 {
		t.Fatalf("items %d", n)
	}
}

func TestCheckBalanceAlerts(t *testing.T) {
	e := setup(t)
	e.fake.SetProfile(fivesim.Profile{Balance: 100, Rating: 96})
	if err := e.reconciler().CheckBalance(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !e.alerts.has("fivesim-low-balance") {
		t.Fatal("no low-balance alert")
	}
	e2 := setup(t)
	e2.fake.SetProfile(fivesim.Profile{Balance: 900000, Rating: 96})
	if err := e2.reconciler().CheckBalance(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e2.alerts.count() != 0 {
		t.Fatal("alert with a healthy balance")
	}
	e3 := setup(t)
	e3.key = ""
	_ = e3.reconciler().CheckBalance(context.Background())
	if !e3.alerts.has("fivesim-key") {
		t.Fatal("no key alert")
	}
}

// A top-up (or a working key) closes the alert by itself: no reminder emails
// for a problem that is gone, and the next drop opens a fresh one.
func TestCheckBalanceClosesAlertsOnceFixed(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	for _, k := range []string{"fivesim-low-balance", "fivesim-key", "other"} {
		if _, err := e.pool.Exec(ctx, `INSERT INTO alerts (key, message) VALUES ($1, 'm')`, k); err != nil {
			t.Fatal(err)
		}
	}
	e.fake.SetProfile(fivesim.Profile{Balance: 900000, Rating: 96})
	if err := e.reconciler().CheckBalance(ctx); err != nil {
		t.Fatal(err)
	}
	open := func(k string) int {
		return e.count(t, `SELECT count(*) FROM alerts WHERE resolved_at IS NULL AND key = '`+k+`'`)
	}
	if open("fivesim-low-balance") != 0 || open("fivesim-key") != 0 {
		t.Fatal("a healthy balance and a working key must close their alerts")
	}
	if open("other") != 1 {
		t.Fatal("unrelated alerts stay open")
	}
}

func TestVerifyLedgerRecordsMismatch(t *testing.T) {
	e := setup(t)
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET balance = 5 WHERE id = $1`, e.user); err != nil {
		t.Fatal(err)
	}
	if err := e.reconciler().VerifyLedger(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM reconcile_items WHERE kind='ledger'`); n != 1 {
		t.Fatalf("items %d", n)
	}
}
