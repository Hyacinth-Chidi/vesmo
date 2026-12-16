package httpapi_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
	"vesmo/internal/fivesim"
	"vesmo/internal/httpapi"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
	"vesmo/internal/orders"
	"vesmo/internal/payments"
	"vesmo/internal/secrets"
)

func withPayments(d *httpapi.Deps) {
	d.Payments = &payments.Service{DB: d.DB, Now: time.Now, Log: d.Log}
}

// seedPayment inserts a settled Korapay payment of 500 credits (paid ₦3,000 at
// ₦1,500/$ = $2.0000, fees ₦375 = $0.2500) and credits the customer through
// the ledger.
func (e *adminEnv) seedPayment(t *testing.T, email, extToken string, reported bool) int64 {
	t.Helper()
	ctx := context.Background()
	uid := e.uid(t, email)
	var pid int64
	err := db.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		var pack int64
		if err := tx.QueryRow(ctx, `INSERT INTO packs (name, credits, korapay_kobo) VALUES ('P', 500, 300000) RETURNING id`).Scan(&pack); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO payments (reference, user_id, provider, pack_id, pack_credits, expected_kobo,
			std_credits, std_kobo, status, paid_kobo, provider_fee_kobo, google_fee_kobo, credits_granted, ext_txn_token,
			google_reported_at, settled_at, currency, rate_e4, paid_usd4, fees_usd4)
			VALUES ('VSM'||gen_random_uuid()::text, $1, 'korapay', $2, 500, 300000, 500, 300000, 'succeeded', 300000, 4500, 33000, 500,
			        NULLIF($3, ''), CASE WHEN $4 THEN now() END, now(), 'NGN', 1500000000, 20000, 2500) RETURNING id`, uid, pack, extToken, reported).Scan(&pid); err != nil {
			return err
		}
		_, err := ledger.Post(ctx, tx, ledger.Entry{UserID: uid, Kind: ledger.KindTopup, Amount: 500, PaymentID: &pid})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

func TestAdminReversePayment(t *testing.T) {
	e := setupAdmin(t, withPayments)
	tok := e.login(t)
	e.register(t, "c@x.com", 0)
	pid := e.seedPayment(t, "c@x.com", "", false)
	if r := e.do(t, "POST", "/admin/v1/payments/"+itoa(pid)+"/reverse", tok, map[string]any{"reason": ""}); r.status != 400 {
		t.Fatalf("no reason: %d", r.status)
	}
	r := e.do(t, "POST", "/admin/v1/payments/"+itoa(pid)+"/reverse", tok, map[string]any{"reason": "chargeback"})
	if r.status != 200 || r.body["status"] != "reversed" || e.bal(t, "c@x.com") != 0 {
		t.Fatalf("reverse = %d %v (balance %d)", r.status, r.body, e.bal(t, "c@x.com"))
	}
	if r := e.do(t, "POST", "/admin/v1/payments/"+itoa(pid)+"/reverse", tok, map[string]any{"reason": "again"}); r.status != 200 {
		t.Fatalf("second reverse: %d", r.status)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM ledger_entries WHERE kind='reversal' AND admin_id IS NOT NULL`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("reversals = %d, %v", n, err)
	}
	if e.auditCount(t, "payment.reverse") != 2 {
		t.Fatal("not audited")
	}
	var pending int64
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO payments (reference, user_id, provider, pack_id, pack_credits,
		expected_kobo, std_credits, std_kobo, status) SELECT 'VSMPENDING', user_id, provider, pack_id, 500, 300000, 500, 300000, 'pending'
		FROM payments WHERE id=$1 RETURNING id`, pid).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if r := e.do(t, "POST", "/admin/v1/payments/"+itoa(pending)+"/reverse", tok, map[string]any{"reason": "x"}); r.status != 409 || errCode(r) != "not_reversible" {
		t.Fatalf("pending reverse: %d %v", r.status, r.body)
	}
}

func TestAdminUnreportedFilter(t *testing.T) {
	e := setupAdmin(t, withPayments)
	tok := e.login(t)
	e.register(t, "c@x.com", 0)
	e.seedPayment(t, "c@x.com", "ext-1", true)
	want := e.seedPayment(t, "c@x.com", "ext-2", false)
	e.seedPayment(t, "c@x.com", "", false)
	r := e.do(t, "GET", "/admin/v1/payments?unreported=1", tok, nil)
	list, _ := r.body["payments"].([]any)
	if r.status != 200 || len(list) != 1 || int64(list[0].(map[string]any)["id"].(float64)) != want {
		t.Fatalf("unreported = %d %v", r.status, r.body)
	}
	if all, _ := e.do(t, "GET", "/admin/v1/payments?provider=korapay", tok, nil).body["payments"].([]any); len(all) != 3 {
		t.Fatalf("all = %v", all)
	}
	if d := e.do(t, "GET", "/admin/v1/payments/"+itoa(want), tok, nil); d.status != 200 || d.body["email"] != "c@x.com" {
		t.Fatalf("detail = %d %v", d.status, d.body)
	}
	if d := e.do(t, "POST", "/admin/v1/payments/"+itoa(want)+"/recheck", tok, nil); d.status != 200 || d.body["status"] != "succeeded" {
		t.Fatalf("recheck settled = %d %v", d.status, d.body)
	}
}

func TestDashboardFigures(t *testing.T) {
	e := setupAdmin(t, withPayments)
	tok := e.login(t)
	e.fake.SetProfile(fivesim.Profile{Balance: 12345})
	e.register(t, "c@x.com", 0)
	e.seedPayment(t, "c@x.com", "", false)
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO orders (user_id, product, country, credits, max_cost_usd4, cost_usd4,
		fx_kobo_per_usd, credit_value_kobo, status, idempotency_key)
		VALUES ($1, 'whatsapp', 'usa', 302, 7000, 6000, 150000, 550, 'COMPLETED', 'k1')`, e.uid(t, "c@x.com")); err != nil {
		t.Fatal(err)
	}
	r := e.do(t, "GET", "/admin/v1/dashboard?period=7d", tok, nil)
	if r.status != 200 {
		t.Fatalf("dashboard = %d %v", r.status, r.body)
	}
	// Top-ups $2.0000 − $0.2500. The order (made by the previous release) is
	// 302 credits at ₦5.50 ÷ ₦1,500 = $0.003667, so $1.1074 against a $0.6000
	// cost. 500 credits held at $0.003667 = $1.8335.
	want := map[string]float64{"topups_usd4": 17500, "spend_usd4": 6000, "earnings_usd4": 5074, "balances_usd4": 18335,
		"success_rate_bp": 10000, "credits_held": 500, "fivesim_balance_usd4": 12345, "active_orders": 0, "negative_accounts": 0}
	for k, v := range want {
		if r.body[k] != v {
			t.Errorf("%s = %v, want %v", k, r.body[k], v)
		}
	}
	if top, _ := r.body["top_services"].([]any); len(top) != 1 || top[0].(map[string]any)["product"] != "whatsapp" ||
		top[0].(map[string]any)["earnings_usd4"] != float64(5074) {
		t.Errorf("top_services = %v", r.body["top_services"])
	}
	if r := e.do(t, "GET", "/admin/v1/dashboard?period=bogus", tok, nil); r.status != 400 {
		t.Errorf("bad period: %d", r.status)
	}
}

func TestAdminDashboardSeries(t *testing.T) {
	e := setupAdmin(t, withPayments)
	tok := e.login(t)
	e.register(t, "c@x.com", 0)
	e.seedPayment(t, "c@x.com", "", false) // settled now: $1.7500 net
	r := e.do(t, "GET", "/admin/v1/dashboard?period=7d", tok, nil)
	series, _ := r.body["series"].(map[string]any)
	points, _ := series["points"].([]any)
	if r.status != 200 || series["bucket"] != "day" || len(points) != 7 {
		t.Fatalf("7d series: %d %v", r.status, r.body["series"])
	}
	if last := points[6].(map[string]any); last["topups_usd4"] != float64(17500) || last["earnings_usd4"] != float64(0) || last["at"] == "" {
		t.Errorf("today's point = %v, want the payment's $1.7500 as a top-up", last)
	}
	prev, ok := r.body["previous"].(map[string]any)
	if !ok || prev["earnings_usd4"] != float64(0) || prev["topups_usd4"] != float64(0) || prev["spend_usd4"] != float64(0) {
		t.Errorf("previous = %v, want three zero totals", r.body["previous"])
	}
	all := e.do(t, "GET", "/admin/v1/dashboard?period=all", tok, nil)
	if v, present := all.body["previous"]; all.status != 200 || !present || v != nil {
		t.Errorf("all: previous = %v (present %v), want null", v, present)
	}
}

func TestDashboardFiveSimDown(t *testing.T) {
	e := setupAdmin(t, func(d *httpapi.Deps) {
		d.Orders = &orders.Service{DB: d.DB, Catalog: d.Catalog, Now: time.Now,
			FiveSim: fivesim.New("http://127.0.0.1:1", func(context.Context) (string, error) { return "", secrets.ErrNotSet }, 100, nil)}
	})
	tok := e.login(t)
	r := e.do(t, "GET", "/admin/v1/dashboard", tok, nil)
	if r.status != 200 || r.body["fivesim_balance_usd4"] != nil || r.body["fivesim_error"] == nil || r.body["fivesim_error"] == "" {
		t.Fatalf("dashboard = %d %v", r.status, r.body)
	}
}

func TestAuditLogPaginates(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t) // admin.login is the first audit row
	e.do(t, "PUT", "/admin/v1/popular", tok, map[string]any{"services": []string{"telegram"}})
	e.do(t, "PUT", "/admin/v1/popular", tok, map[string]any{"services": []string{"whatsapp"}})
	r := e.do(t, "GET", "/admin/v1/audit?limit=2", tok, nil)
	list, _ := r.body["entries"].([]any)
	if r.status != 200 || len(list) != 2 || list[0].(map[string]any)["action"] != "popular.set" || list[0].(map[string]any)["admin_email"] != "owner@x.io" {
		t.Fatalf("page 1 = %d %v", r.status, r.body)
	}
	before := int64(list[1].(map[string]any)["id"].(float64))
	r = e.do(t, "GET", "/admin/v1/audit?limit=2&before="+itoa(before), tok, nil)
	if list, _ := r.body["entries"].([]any); len(list) != 1 || list[0].(map[string]any)["action"] != "admin.login" {
		t.Fatalf("page 2 = %v", r.body)
	}
}

func TestAdminReconcileAndAlerts(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	ctx := context.Background()
	var item, alert int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO reconcile_items (kind, ref, detail) VALUES ('payment-review', 'VSM1', 'x') RETURNING id`).Scan(&item); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO alerts (key, message) VALUES ('fivesim-balance', 'low') RETURNING id`).Scan(&alert); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.do(t, "GET", "/admin/v1/reconcile?open=1", tok, nil).body["items"].([]any); len(list) != 1 {
		t.Fatalf("reconcile = %v", list)
	}
	if r := e.do(t, "POST", "/admin/v1/reconcile/"+itoa(item)+"/resolve", tok, nil); r.status != 200 {
		t.Fatalf("resolve item: %d", r.status)
	}
	if list, _ := e.do(t, "GET", "/admin/v1/reconcile?open=1", tok, nil).body["items"].([]any); len(list) != 0 {
		t.Fatalf("still open: %v", list)
	}
	if list, _ := e.do(t, "GET", "/admin/v1/alerts?open=1", tok, nil).body["alerts"].([]any); len(list) != 1 {
		t.Fatalf("alerts = %v", list)
	}
	if r := e.do(t, "POST", "/admin/v1/alerts/"+itoa(alert)+"/resolve", tok, nil); r.status != 200 {
		t.Fatalf("resolve alert: %d", r.status)
	}
	if list, _ := e.do(t, "GET", "/admin/v1/alerts?open=1", tok, nil).body["alerts"].([]any); len(list) != 0 {
		t.Fatalf("alert still open: %v", list)
	}
	if e.auditCount(t, "reconcile.resolve") != 1 || e.auditCount(t, "alert.resolve") != 1 {
		t.Fatal("not audited")
	}
	if r := e.do(t, "POST", "/admin/v1/reconcile/999999/resolve", tok, nil); r.status != 404 {
		t.Fatalf("unknown item: %d", r.status)
	}
	_ = money.Kobo(0)
}
