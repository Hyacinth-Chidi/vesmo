package orders_test

import (
	"context"
	"testing"
	"time"

	"vesmo/internal/fivesim"
	"vesmo/internal/orders"
)

func (e *env) poller() *orders.Poller {
	return &orders.Poller{Svc: e.svc, Every: time.Hour}
}

// An ACTIVE order that exists only in the database (as after a restart: the
// poller keeps no memory of its own) is picked up and completed.
func TestPollerResumesActiveFromDB(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	exp := time.Now().Add(10 * time.Minute)
	var id int64
	err := e.pool.QueryRow(ctx, `INSERT INTO orders (user_id, product, country, credits, max_cost_usd4,
			fx_kobo_per_usd, credit_value_kobo, status, fivesim_id, phone, expires_at, idempotency_key)
		VALUES ($1, 'whatsapp', 'usa', 302, 8517, 150000, 550, 'ACTIVE', 9001, '+15550009001', $2, 'restart')
		RETURNING id`, e.user, exp).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	e.fake.SetOrder(fivesim.Order{ID: 9001, Status: "RECEIVED", Phone: "+15550009001", Product: "whatsapp",
		Country: "usa", Price: 6000, CreatedAt: t0, Expires: exp, SMS: []fivesim.SMS{sms("code 4242", "4242")}})

	checked, err := e.poller().Tick(ctx)
	if err != nil || checked != 1 {
		t.Fatalf("checked=%d err=%v", checked, err)
	}
	if st, _ := e.status(t, id); st != orders.StatusCompleted {
		t.Fatalf("status %s", st)
	}
}

func TestPollerFinishesAfterExpiry(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	o, fid, _ := e.active(t, "k1")
	if _, err := e.svc.ApplyRemote(ctx, o.ID, remote(fid, "RECEIVED", sms("code 1", "1"))); err != nil {
		t.Fatal(err)
	}
	finishes := 0
	e.fake.OnAction("finish", func(id int64) (int, string) { finishes++; return 400, "order expired" })
	e.svc.Now = func() time.Time { return o.ExpiresAt.Add(time.Minute) }

	if _, err := e.poller().Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if finishes != 1 {
		t.Fatalf("finish calls %d", finishes)
	}
	if n := e.count(t, `SELECT count(*) FROM orders WHERE id=$1 AND finished_at IS NOT NULL`, o.ID); n != 1 {
		t.Fatal("finished_at not set")
	}
	checks := e.fake.Calls("/user/check/")
	if _, err := e.poller().Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if finishes != 1 || e.fake.Calls("/user/check/") != checks {
		t.Fatalf("finished order still polled: finishes=%d checks %d→%d", finishes, checks, e.fake.Calls("/user/check/"))
	}
}

// A COMPLETED order that has not expired keeps being checked so a resent
// code still arrives.
func TestPollerKeepsCheckingCompletedUntilExpiry(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	o, fid, rn := e.active(t, "k1")
	first := sms("code 1", "1")
	if _, err := e.svc.ApplyRemote(ctx, o.ID, remote(fid, "RECEIVED", first)); err != nil {
		t.Fatal(err)
	}
	second := fivesim.SMS{CreatedAt: t0.Add(time.Minute), Sender: "WhatsApp", Text: "code 2", Code: "2"}
	e.fake.SetOrder(fivesim.Order{ID: fid, Status: "RECEIVED", Phone: "+15550000000", Product: "whatsapp",
		Country: "usa", Price: 6000, CreatedAt: t0, Expires: *o.ExpiresAt, SMS: []fivesim.SMS{first, second}})
	if _, err := e.poller().Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if got := rn.got(); len(got) != 2 || got[1].code != "2" {
		t.Fatalf("notifications %+v", got)
	}
}

func TestPollerStopsOnRateLimit(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	for _, k := range []string{"k1", "k2", "k3"} {
		e.active(t, k)
	}
	e.svc.FiveSim.(*fivesim.Client).BackoffMin = time.Millisecond
	e.fake.OnAction("check", func(int64) (int, string) { return 429, "too many requests" })
	checked, err := e.poller().Tick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n := e.fake.Calls("/user/check/"); n != 1 || checked != 1 {
		t.Fatalf("5SIM checks %d, checked %d; want 1", n, checked)
	}
}
