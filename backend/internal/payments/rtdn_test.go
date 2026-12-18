package payments

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
	"vesmo/internal/ledger"
)

const rtdnEmail = "rtdn@vesmo-proj.iam.gserviceaccount.com"

type fakePush struct{}

func (fakePush) Verify(_ context.Context, bearer, audience string) (string, error) {
	if bearer != "good" || audience != "https://api.example/v1/webhooks/play" {
		return "", errors.New("bad token")
	}
	return rtdnEmail, nil
}

func rtdnEnv(t *testing.T) (*tenv, *fakePlay) {
	t.Helper()
	e, fp := playEnv(t)
	if _, err := e.pool.Exec(context.Background(), `UPDATE settings SET rtdn_audience='https://api.example/v1/webhooks/play',
		rtdn_service_account=$1, play_package_name='com.vesmo.app'`, rtdnEmail); err != nil {
		t.Fatal(err)
	}
	e.svc.Push = fakePush{}
	return e, fp
}

func rtdnBody(t *testing.T, msgID string, n map[string]any) []byte {
	t.Helper()
	if _, ok := n["packageName"]; !ok {
		n["packageName"] = "com.vesmo.app"
	}
	n["version"] = "1.0"
	data, _ := json.Marshal(n)
	b, _ := json.Marshal(map[string]any{"message": map[string]any{"data": base64.StdEncoding.EncodeToString(data), "messageId": msgID},
		"subscription": "projects/p/subscriptions/s"})
	return b
}

func purchased(token string) map[string]any {
	return map[string]any{"oneTimeProductNotification": map[string]any{"version": "1.0", "notificationType": 1, "purchaseToken": token, "sku": "pack_500"}}
}

func voided(token string) map[string]any {
	return map[string]any{"voidedPurchaseNotification": map[string]any{"purchaseToken": token, "orderId": "GPA.1", "productType": 2, "refundType": 1}}
}

func TestRTDNRejectsBadToken(t *testing.T) {
	e, fp := rtdnEnv(t)
	if err := e.svc.HandleRTDN(context.Background(), "forged", rtdnBody(t, "m1", purchased("tok1"))); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("err = %v", err)
	}
	if fp.gets != 0 {
		t.Fatal("looked up a purchase for a forged notification")
	}
}

func TestRTDNWrongServiceAccount(t *testing.T) {
	e, _ := rtdnEnv(t)
	if _, err := e.pool.Exec(context.Background(), `UPDATE settings SET rtdn_service_account='someone@else.iam.gserviceaccount.com'`); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.HandleRTDN(context.Background(), "good", rtdnBody(t, "m1", purchased("tok1"))); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("err = %v", err)
	}
}

func TestRTDNUnconfigured(t *testing.T) {
	e, _ := playEnv(t)
	e.svc.Push = fakePush{}
	if err := e.svc.HandleRTDN(context.Background(), "good", rtdnBody(t, "m1", purchased("tok1"))); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func TestRTDNPurchasedCreditsUnseenPurchase(t *testing.T) {
	e, fp := rtdnEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0, AccountID: e.publicID(t, uid)})
	if err := e.svc.HandleRTDN(context.Background(), "good", rtdnBody(t, "m1", purchased("tok1"))); err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t, uid); b != 500 {
		t.Fatalf("balance = %d", b)
	}
	if len(fp.consumed) != 1 {
		t.Fatalf("consumed = %v", fp.consumed)
	}
}

func TestRTDNPurchasedSettlesPendingPayment(t *testing.T) {
	e, fp := rtdnEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	fp.set("tok1", PlayPurchase{State: 2, AccountID: e.publicID(t, uid)})
	if _, err := e.svc.SubmitPlay(context.Background(), uid, "pack_500", "tok1"); err != nil {
		t.Fatal(err)
	}
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0}) // no account id: payment row says who
	if err := e.svc.HandleRTDN(context.Background(), "good", rtdnBody(t, "m1", purchased("tok1"))); err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t, uid); b != 500 {
		t.Fatalf("balance = %d", b)
	}
}

func TestRTDNDuplicateMessageIgnored(t *testing.T) {
	e, fp := rtdnEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0, AccountID: e.publicID(t, uid)})
	for i := 0; i < 2; i++ {
		if err := e.svc.HandleRTDN(context.Background(), "good", rtdnBody(t, "m1", purchased("tok1"))); err != nil {
			t.Fatal(err)
		}
	}
	if fp.gets != 1 {
		t.Fatalf("GetPurchase calls = %d", fp.gets)
	}
	if n := e.count(t, `SELECT count(*) FROM ledger_entries WHERE kind='topup'`); n != 1 {
		t.Fatalf("topups = %d", n)
	}
}

func TestRTDNOtherPackageIgnored(t *testing.T) {
	e, fp := rtdnEnv(t)
	n := purchased("tok1")
	n["packageName"] = "com.other.app"
	if err := e.svc.HandleRTDN(context.Background(), "good", rtdnBody(t, "m1", n)); err != nil {
		t.Fatal(err)
	}
	if fp.gets != 0 {
		t.Fatal("processed another app's notification")
	}
}

func TestRTDNUnlinkedPurchaseFlagged(t *testing.T) {
	e, fp := rtdnEnv(t)
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0})
	if err := e.svc.HandleRTDN(context.Background(), "good", rtdnBody(t, "m1", purchased("tok1"))); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("payments = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM reconcile_items WHERE kind='play-unlinked' AND ref=$1`, playReference("tok1")); n != 1 {
		t.Fatalf("reconcile items = %d", n)
	}
	if !e.alert.has("play-unlinked") {
		t.Fatal("no alert")
	}
}

func TestRTDNCanceledPendingFails(t *testing.T) {
	e, fp := rtdnEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	fp.set("tok1", PlayPurchase{State: 2, AccountID: e.publicID(t, uid)})
	p, _ := e.svc.SubmitPlay(context.Background(), uid, "pack_500", "tok1")
	n := map[string]any{"oneTimeProductNotification": map[string]any{"notificationType": 2, "purchaseToken": "tok1", "sku": "pack_500"}}
	if err := e.svc.HandleRTDN(context.Background(), "good", rtdnBody(t, "m1", n)); err != nil {
		t.Fatal(err)
	}
	if c := e.count(t, `SELECT count(*) FROM payments WHERE id=$1 AND status='failed'`, p.ID); c != 1 {
		t.Fatal("pending payment not failed")
	}
}

func TestVoidedAfterSpendGoesNegative(t *testing.T) {
	e, fp := rtdnEnv(t)
	ctx := context.Background()
	uid := e.user(t, "a@x.com", true, false)
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0, AccountID: e.publicID(t, uid)})
	if _, err := e.svc.SubmitPlay(ctx, uid, "pack_500", "tok1"); err != nil {
		t.Fatal(err)
	}
	spend := func(amount int64) error {
		return db.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
			var order int64
			if err := tx.QueryRow(ctx, `INSERT INTO orders (user_id, product, country, credits, max_cost_usd4, fx_kobo_per_usd,
				credit_value_kobo, status, idempotency_key) VALUES ($1,'p','c',$2,1,1,1,'ACTIVE',gen_random_uuid()::text) RETURNING id`,
				uid, amount).Scan(&order); err != nil {
				return err
			}
			_, err := ledger.Post(ctx, tx, ledger.Entry{UserID: uid, Kind: ledger.KindPurchase, Amount: -1 * creditsOf(amount), OrderID: &order})
			return err
		})
	}
	if err := spend(400); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.HandleRTDN(ctx, "good", rtdnBody(t, "v1", voided("tok1"))); err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t, uid); b != -400 {
		t.Fatalf("balance = %d, want -400", b)
	}
	// A negative balance cannot buy: the ledger refuses any purchase (orders.Buy posts through it).
	if err := spend(1); !errors.Is(err, ledger.ErrInsufficient) {
		t.Fatalf("buy with negative balance: %v", err)
	}
	if err := e.svc.HandleRTDN(ctx, "good", rtdnBody(t, "v2", voided("tok1"))); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM ledger_entries WHERE kind='reversal'`); n != 1 {
		t.Fatalf("reversals = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE status='reversed'`); n != 1 {
		t.Fatal("payment not reversed")
	}
}

func TestPollVoidedReverses(t *testing.T) {
	e, fp := rtdnEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0, AccountID: e.publicID(t, uid)})
	if _, err := e.svc.SubmitPlay(context.Background(), uid, "pack_500", "tok1"); err != nil {
		t.Fatal(err)
	}
	fp.voided = []Voided{{Token: "tok1", OrderID: "GPA.1"}, {Token: "unknown"}}
	if err := e.svc.PollVoided(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t, uid); b != 0 {
		t.Fatalf("balance = %d", b)
	}
	if err := e.svc.PollVoided(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM ledger_entries WHERE kind='reversal'`); n != 1 {
		t.Fatalf("reversals = %d", n)
	}
}

func TestReverseRules(t *testing.T) {
	e := newEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p := e.started(t, uid)
	if err := e.svc.Reverse(context.Background(), p.ID, nil, "test"); !errors.Is(err, ErrNotReversible) {
		t.Fatalf("pending: %v", err)
	}
}
