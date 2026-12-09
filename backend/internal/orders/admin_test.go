package orders_test

import (
	"context"
	"errors"
	"testing"

	"vesmo/internal/fivesim"
	"vesmo/internal/ledger"
	"vesmo/internal/orders"
)

func (e *env) adminRow(t *testing.T) int64 {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO admins (email, password_hash, totp_nonce, totp_ct)
		VALUES ('owner@x.io', 'x', '\x00', '\x00') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) completed(t *testing.T, key string) orders.Order {
	t.Helper()
	o, fid, _ := e.active(t, key)
	if _, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "RECEIVED", sms("spam text", ""))); err != nil {
		t.Fatal(err)
	}
	return o
}

func TestAdminRefundCompletedOrder(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	adm := e.adminRow(t)
	o := e.completed(t, "k1")
	if err := e.svc.ReportProblem(ctx, e.user, o.PublicID, "not my code"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.AdminRefund(ctx, o.ID, adm, "SMS was spam"); err != nil {
		t.Fatal(err)
	}
	if st, review := e.status(t, o.ID); st != orders.StatusRefunded || review {
		t.Fatalf("status %s review %v", st, review)
	}
	if b := e.balance(t, e.user); b != 1000 {
		t.Fatalf("balance = %d", b)
	}
	if err := e.svc.AdminRefund(ctx, o.ID, adm, "again"); !errors.Is(err, orders.ErrNotActive) {
		t.Fatalf("second refund: %v", err)
	}
	if n := e.entries(t, e.user, ledger.KindRefund); n != 1 {
		t.Fatalf("refunds = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM order_events WHERE order_id=$1 AND note LIKE 'admin refund: SMS was spam'`, o.ID); n != 1 {
		t.Fatal("no event")
	}
	e.ledgerConsistent(t)
}

func TestAdminRefundRules(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	adm := e.adminRow(t)
	o := e.completed(t, "k1")
	if err := e.svc.AdminRefund(ctx, o.ID, adm, "  "); !errors.Is(err, orders.ErrBadRequest) {
		t.Fatalf("empty reason: %v", err)
	}
	a, _, _ := e.active(t, "k2")
	if err := e.svc.AdminRefund(ctx, a.ID, adm, "x"); !errors.Is(err, orders.ErrNotActive) {
		t.Fatalf("active order: %v", err)
	}
	if err := e.svc.AdminRefund(ctx, 999999, adm, "x"); !errors.Is(err, orders.ErrNotFound) {
		t.Fatalf("unknown order: %v", err)
	}
}

func TestAdminRecheckAndResolve(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	o, fid, _ := e.active(t, "k1")
	e.fake.SetOrder(fivesim.Order{ID: fid, Status: "RECEIVED", Phone: "+15550000000", Product: "whatsapp", Country: "usa",
		SMS: []fivesim.SMS{sms("code 1234", "1234")}})
	ro, changed, err := e.svc.Recheck(ctx, o.ID)
	if err != nil || !changed || ro.ID != fid {
		t.Fatalf("Recheck = %+v %v %v", ro, changed, err)
	}
	if st, _ := e.status(t, o.ID); st != orders.StatusCompleted {
		t.Fatalf("status %s", st)
	}
	if err := e.svc.ReportProblem(ctx, e.user, o.PublicID, "wrong"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ResolveReview(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	if _, review := e.status(t, o.ID); review {
		t.Fatal("still in review")
	}
	if err := e.svc.ResolveReview(ctx, 999999); !errors.Is(err, orders.ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
}
