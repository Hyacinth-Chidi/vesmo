package orders_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"vesmo/internal/fivesim"
	"vesmo/internal/fivesim/fivesimtest"
	"vesmo/internal/ledger"
	"vesmo/internal/orders"
)

type note struct{ code, text string }

type recNotifier struct {
	mu    sync.Mutex
	calls []note
}

func (n *recNotifier) CodeReceived(_ context.Context, _ int64, _ uuid.UUID, code, text string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.calls = append(n.calls, note{code, text})
	return nil
}

func (n *recNotifier) got() []note {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]note(nil), n.calls...)
}

// active buys one usa/whatsapp number (302 credits) and returns the ACTIVE
// order plus its 5SIM id. It installs a recording notifier.
func (e *env) active(t *testing.T, key string) (orders.Order, int64, *recNotifier) {
	t.Helper()
	rn := &recNotifier{}
	e.svc.Notify = rn
	o, err := e.buy(key)
	if err != nil {
		t.Fatal(err)
	}
	if o.Status != orders.StatusActive {
		t.Fatalf("status %s", o.Status)
	}
	var fid int64
	if err := e.pool.QueryRow(context.Background(), `SELECT fivesim_id FROM orders WHERE id=$1`, o.ID).Scan(&fid); err != nil {
		t.Fatal(err)
	}
	return o, fid, rn
}

func (e *env) status(t *testing.T, id int64) (string, bool) {
	t.Helper()
	var st string
	var review bool
	if err := e.pool.QueryRow(context.Background(),
		`SELECT status, needs_review FROM orders WHERE id=$1`, id).Scan(&st, &review); err != nil {
		t.Fatal(err)
	}
	return st, review
}

func remote(fid int64, status string, sms ...fivesim.SMS) fivesim.Order {
	return fivesim.Order{ID: fid, Status: status, Phone: "+15550000000", Product: "whatsapp", Country: "usa", SMS: sms}
}

var t0 = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

func sms(text, code string) fivesim.SMS {
	return fivesim.SMS{CreatedAt: t0, Date: t0, Sender: "WhatsApp", Text: text, Code: code}
}

func TestApplyRemoteCodeCompletes(t *testing.T) {
	e := setup(t)
	o, fid, rn := e.active(t, "k1")
	changed, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "RECEIVED", sms("WhatsApp code 093-63", "09363")))
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if st, _ := e.status(t, o.ID); st != orders.StatusCompleted {
		t.Fatalf("status %s", st)
	}
	if n := e.count(t, `SELECT count(*) FROM order_sms WHERE order_id=$1`, o.ID); n != 1 {
		t.Fatalf("sms rows %d", n)
	}
	if got := rn.got(); len(got) != 1 || got[0].code != "09363" {
		t.Fatalf("notifications %+v", got)
	}
	if e.entries(t, e.user, ledger.KindRefund) != 0 || e.balance(t, e.user) != 698 {
		t.Fatal("must stay charged")
	}
}

func TestApplyRemoteDedupesSMS(t *testing.T) {
	e := setup(t)
	o, fid, rn := e.active(t, "k1")
	r := remote(fid, "RECEIVED", sms("code 09363", "09363"))
	for i := 0; i < 3; i++ {
		if _, err := e.svc.ApplyRemote(context.Background(), o.ID, r); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM order_sms WHERE order_id=$1`, o.ID); n != 1 {
		t.Fatalf("sms rows %d", n)
	}
	if got := rn.got(); len(got) != 1 {
		t.Fatalf("notifications %d", len(got))
	}
}

func TestApplyRemoteSecondSMSOnCompletedOrder(t *testing.T) {
	e := setup(t)
	o, fid, rn := e.active(t, "k1")
	first := sms("code 111111", "111111")
	if _, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "RECEIVED", first)); err != nil {
		t.Fatal(err)
	}
	second := fivesim.SMS{CreatedAt: t0.Add(time.Minute), Date: t0.Add(time.Minute), Sender: "WhatsApp", Text: "code 222222", Code: "222222"}
	changed, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "RECEIVED", first, second))
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if got := rn.got(); len(got) != 2 || got[1].code != "222222" {
		t.Fatalf("notifications %+v", got)
	}
	if st, _ := e.status(t, o.ID); st != orders.StatusCompleted {
		t.Fatalf("status %s", st)
	}
}

func TestApplyRemoteSMSWithoutCode(t *testing.T) {
	e := setup(t)
	o, fid, rn := e.active(t, "k1")
	if _, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "RECEIVED", sms("hello", ""))); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.status(t, o.ID); st != orders.StatusCompleted {
		t.Fatalf("status %s", st)
	}
	if got := rn.got(); len(got) != 1 || got[0].code != "" || got[0].text != "hello" {
		t.Fatalf("notifications %+v", got)
	}
}

func TestApplyRemoteTimeoutRefunds(t *testing.T) {
	e := setup(t)
	o, fid, _ := e.active(t, "k1")
	for i := 0; i < 2; i++ {
		if _, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "TIMEOUT")); err != nil {
			t.Fatal(err)
		}
	}
	if st, _ := e.status(t, o.ID); st != orders.StatusRefunded {
		t.Fatalf("status %s", st)
	}
	if e.balance(t, e.user) != 1000 || e.entries(t, e.user, ledger.KindRefund) != 1 {
		t.Fatalf("balance %d refunds %d", e.balance(t, e.user), e.entries(t, e.user, ledger.KindRefund))
	}
	e.ledgerConsistent(t)
}

func TestApplyRemoteBannedRefunds(t *testing.T) {
	e := setup(t)
	o, fid, _ := e.active(t, "k1")
	if _, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "BANNED")); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.status(t, o.ID); st != orders.StatusRefunded || e.balance(t, e.user) != 1000 {
		t.Fatalf("status %s balance %d", st, e.balance(t, e.user))
	}
}

func TestApplyRemoteTerminalNeverChanges(t *testing.T) {
	e := setup(t)
	o, fid, rn := e.active(t, "k1")
	if _, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "CANCELED")); err != nil {
		t.Fatal(err)
	}
	changed, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "RECEIVED", sms("late 12345", "12345")))
	if err != nil || changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if st, _ := e.status(t, o.ID); st != orders.StatusRefunded || len(rn.got()) != 0 {
		t.Fatalf("status %s notes %d", st, len(rn.got()))
	}
}

func TestApplyRemoteFinishedNoSMSFlagsReview(t *testing.T) {
	e := setup(t)
	o, fid, _ := e.active(t, "k1")
	if _, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "FINISHED")); err != nil {
		t.Fatal(err)
	}
	if st, review := e.status(t, o.ID); st != orders.StatusCompleted || !review {
		t.Fatalf("status %s review %v", st, review)
	}
	if e.entries(t, e.user, ledger.KindRefund) != 0 {
		t.Fatal("no automatic refund")
	}
}

func TestApplyRemoteStuckFlagsReview(t *testing.T) {
	e := setup(t)
	o, fid, _ := e.active(t, "k1")
	e.svc.Now = func() time.Time { return o.ExpiresAt.Add(11 * time.Minute) }
	changed, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "RECEIVED"))
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if st, review := e.status(t, o.ID); st != orders.StatusActive || !review {
		t.Fatalf("status %s review %v", st, review)
	}
	// Not yet stuck: no flag.
	e2 := setup(t)
	o2, fid2, _ := e2.active(t, "k1")
	e2.svc.Now = func() time.Time { return o2.ExpiresAt.Add(9 * time.Minute) }
	if _, err := e2.svc.ApplyRemote(context.Background(), o2.ID, remote(fid2, "RECEIVED")); err != nil {
		t.Fatal(err)
	}
	if _, review := e2.status(t, o2.ID); review {
		t.Fatal("flagged too early")
	}
}

func (e *env) onCancel(status string) {
	e.fake.OnAction("cancel", func(id int64) (int, string) {
		now := time.Now().UTC()
		return 200, fivesimtest.OrderJSON(fivesim.Order{ID: id, Status: status, Phone: "+15550000000",
			Product: "whatsapp", Country: "usa", Price: 6000, CreatedAt: now, Expires: now.Add(15 * time.Minute)})
	})
}

func TestCancelRefunds(t *testing.T) {
	e := setup(t)
	o, _, _ := e.active(t, "k1")
	e.onCancel("CANCELED")
	got, err := e.svc.Cancel(context.Background(), e.user, o.PublicID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != orders.StatusRefunded || e.balance(t, e.user) != 1000 {
		t.Fatalf("status %s balance %d", got.Status, e.balance(t, e.user))
	}
	if n := e.count(t, `SELECT count(*) FROM order_events WHERE order_id=$1 AND note='customer_cancel'`, o.ID); n != 1 {
		t.Fatalf("customer_cancel events %d", n)
	}
	// Cancelling again is refused and never refunds twice.
	if _, err := e.svc.Cancel(context.Background(), e.user, o.PublicID); !errors.Is(err, orders.ErrNotActive) {
		t.Fatalf("second cancel err = %v", err)
	}
	if e.entries(t, e.user, ledger.KindRefund) != 1 {
		t.Fatal("double refund")
	}
	e.ledgerConsistent(t)
}

func TestCancelWithSMSRefused(t *testing.T) {
	e := setup(t)
	o, fid, _ := e.active(t, "k1")
	// The SMS is already known locally.
	if _, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "RECEIVED", sms("code 1", "1"))); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Cancel(context.Background(), e.user, o.PublicID); !errors.Is(err, orders.ErrHasSMS) {
		t.Fatalf("err = %v", err)
	}
	if e.fake.Calls("/user/cancel/") != 0 {
		t.Fatal("must not call 5SIM")
	}
}

func TestCancelSMSArrivedMeanwhile(t *testing.T) {
	e := setup(t)
	o, fid, rn := e.active(t, "k1")
	e.fake.OnAction("cancel", func(int64) (int, string) { return 400, "order has sms" })
	e.fake.SetOrder(fivesim.Order{ID: fid, Status: "RECEIVED", Phone: "+15550000000", Product: "whatsapp",
		Country: "usa", Price: 6000, CreatedAt: t0, Expires: t0.Add(15 * time.Minute), SMS: []fivesim.SMS{sms("code 777", "777")}})
	if _, err := e.svc.Cancel(context.Background(), e.user, o.PublicID); !errors.Is(err, orders.ErrHasSMS) {
		t.Fatalf("err = %v", err)
	}
	if st, _ := e.status(t, o.ID); st != orders.StatusCompleted || len(rn.got()) != 1 {
		t.Fatalf("status %s notes %d", st, len(rn.got()))
	}
}

func TestCancelCooldown(t *testing.T) {
	e := setup(t)
	e.onCancel("CANCELED")
	for i := 1; i <= 5; i++ {
		o, _, _ := e.active(t, "k"+string(rune('0'+i)))
		if _, err := e.svc.Cancel(context.Background(), e.user, o.PublicID); err != nil {
			t.Fatalf("cancel %d: %v", i, err)
		}
	}
	o, _, _ := e.active(t, "k6")
	if _, err := e.svc.Cancel(context.Background(), e.user, o.PublicID); !errors.Is(err, orders.ErrCancelCooldown) {
		t.Fatalf("6th cancel err = %v", err)
	}
	if st, _ := e.status(t, o.ID); st != orders.StatusActive {
		t.Fatalf("status %s", st)
	}
}

func TestReportUsedBansAndRefunds(t *testing.T) {
	e := setup(t)
	o, _, _ := e.active(t, "k1")
	e.fake.OnAction("ban", func(id int64) (int, string) {
		return 200, fivesimtest.OrderJSON(fivesim.Order{ID: id, Status: "BANNED", Phone: "+15550000000",
			Product: "whatsapp", Country: "usa", Price: 6000, CreatedAt: t0, Expires: t0.Add(15 * time.Minute)})
	})
	got, err := e.svc.ReportUsed(context.Background(), e.user, o.PublicID)
	if err != nil || got.Status != orders.StatusRefunded || e.balance(t, e.user) != 1000 {
		t.Fatalf("err %v status %s balance %d", err, got.Status, e.balance(t, e.user))
	}
	if n := e.count(t, `SELECT count(*) FROM order_events WHERE order_id=$1 AND note='customer_ban'`, o.ID); n != 1 {
		t.Fatalf("customer_ban events %d", n)
	}
}

func TestDoneFinishesCompleted(t *testing.T) {
	e := setup(t)
	o, fid, _ := e.active(t, "k1")
	if _, err := e.svc.Done(context.Background(), e.user, o.PublicID); !errors.Is(err, orders.ErrNotActive) {
		t.Fatalf("done on ACTIVE err = %v", err)
	}
	if _, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "RECEIVED", sms("code 1", "1"))); err != nil {
		t.Fatal(err)
	}
	e.fake.OnAction("finish", func(id int64) (int, string) {
		return 200, fivesimtest.OrderJSON(fivesim.Order{ID: id, Status: "FINISHED", Phone: "+15550000000",
			Product: "whatsapp", Country: "usa", Price: 6000, CreatedAt: t0, Expires: t0.Add(15 * time.Minute)})
	})
	if _, err := e.svc.Done(context.Background(), e.user, o.PublicID); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM orders WHERE id=$1 AND finished_at IS NOT NULL`, o.ID); n != 1 {
		t.Fatal("finished_at not set")
	}
}

func TestReportProblemOnlyCompleted(t *testing.T) {
	e := setup(t)
	o, fid, _ := e.active(t, "k1")
	if err := e.svc.ReportProblem(context.Background(), e.user, o.PublicID, "wrong code"); !errors.Is(err, orders.ErrNotActive) {
		t.Fatalf("on ACTIVE err = %v", err)
	}
	if _, err := e.svc.ApplyRemote(context.Background(), o.ID, remote(fid, "RECEIVED", sms("spam", ""))); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ReportProblem(context.Background(), e.user, o.PublicID, "not my code"); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM orders WHERE id=$1 AND needs_review AND problem_note='not my code'`, o.ID); n != 1 {
		t.Fatal("not flagged for review")
	}
	other := e.newUser(t, "b@x.com", 0)
	if err := e.svc.ReportProblem(context.Background(), other, o.PublicID, "x"); !errors.Is(err, orders.ErrNotFound) {
		t.Fatalf("other user err = %v", err)
	}
}
