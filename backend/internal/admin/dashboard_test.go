package admin

import (
	"context"
	"testing"
	"time"
)

// seedUser adds a customer and a pack for payments to point at.
func seedUser(t *testing.T, e *env) (uid, pack int64) {
	t.Helper()
	ctx := context.Background()
	if err := e.pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ('m@x.com') RETURNING id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO packs (name, credits, korapay_kobo) VALUES ('P', 100, 100000) RETURNING id`).Scan(&pack); err != nil {
		t.Fatal(err)
	}
	return uid, pack
}

// pay adds a succeeded payment. usd4 and feesUSD4 are nil for a payment the
// previous release settled, which records neither, nor a rate.
func pay(t *testing.T, e *env, uid, pack int64, ref, cur string, paidMinor, feeMinor int64, usd4, feesUSD4 *int64, at string) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO payments (reference, user_id, provider, pack_id, pack_credits,
		expected_kobo, std_credits, std_kobo, status, paid_kobo, provider_fee_kobo, google_fee_kobo, credits_granted, settled_at,
		currency, paid_usd4, fees_usd4)
		VALUES ($1, $2, 'korapay', $3, 100, $4, 100, $4, 'succeeded', $4, $5, 0, 100, $6, $7, $8, $9)`,
		ref, uid, pack, paidMinor, feeMinor, at, cur, usd4, feesUSD4); err != nil {
		t.Fatal(err)
	}
}

func usd4(v int64) *int64 { return &v }

// seedMoney adds one succeeded payment ($1.0000 net) settled at 23:30 UTC on
// 6 Dec, which is 00:30 on 7 Dec in Lagos, and one completed order on 5 Dec
// (cost $1.0000; 2 credits worth $1 each, so $1.0000 earned).
func seedMoney(t *testing.T, e *env) {
	t.Helper()
	uid, pack := seedUser(t, e)
	pay(t, e, uid, pack, "VSM-m1", "NGN", 150000, 0, usd4(10000), usd4(0), "2026-12-06T23:30:00Z")
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO orders (user_id, product, country, credits, max_cost_usd4, cost_usd4,
		fx_kobo_per_usd, credit_value_kobo, credit_value_usd6, status, idempotency_key, created_at)
		VALUES ($1, 'whatsapp', 'usa', 2, 20000, 10000, 150000, 150000, 1000000, 'COMPLETED', 'k1', '2026-12-05T10:00:00Z')`, uid); err != nil {
		t.Fatal(err)
	}
}

func lagosDay(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, WAT) }

func TestMoneySeriesBucketsByLagosDay(t *testing.T) {
	e := setup(t)
	seedMoney(t, e)
	s, err := MoneySeries(context.Background(), e.pool, lagosDay(1), lagosDay(7), "day")
	if err != nil {
		t.Fatal(err)
	}
	if s.Bucket != "day" || len(s.Points) != 7 {
		t.Fatalf("series = %s with %d points, want day with 7", s.Bucket, len(s.Points))
	}
	for i, p := range s.Points {
		if !p.At.Equal(lagosDay(1 + i)) {
			t.Errorf("point %d at %v, want %v", i, p.At, lagosDay(1+i))
		}
		want := Totals{}
		switch i {
		case 6: // 7 Dec in Lagos
			want.TopupsUSD4 = 10000
		case 4: // 5 Dec
			want = Totals{EarningsUSD4: 10000, SpendUSD4: 10000}
		}
		if p.Totals != want {
			t.Errorf("point %d (%s) = %+v, want %+v", i, p.At.Format("2 Jan"), p.Totals, want)
		}
	}
}

func TestMoneySeriesMonthsStayOnTheFirst(t *testing.T) {
	e := setup(t)
	start := time.Date(2026, 10, 1, 0, 0, 0, 0, WAT)
	s, err := MoneySeries(context.Background(), e.pool, start, time.Date(2026, 12, 1, 0, 0, 0, 0, WAT), "month")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Points) != 3 {
		t.Fatalf("%d points, want 3", len(s.Points))
	}
	for i, p := range s.Points {
		if want := time.Date(2026, time.Month(10+i), 1, 0, 0, 0, 0, WAT); !p.At.Equal(want) {
			t.Errorf("point %d at %v, want %v", i, p.At.In(WAT), want)
		}
	}
}

func TestMoneySeriesRefusesUnknownBucket(t *testing.T) {
	e := setup(t)
	if _, err := MoneySeries(context.Background(), e.pool, lagosDay(1), lagosDay(2), "fortnight"); err == nil {
		t.Fatal("unknown bucket accepted")
	}
}

func TestMoneyTotalsWindow(t *testing.T) {
	e := setup(t)
	seedMoney(t, e)
	got, err := MoneyTotals(context.Background(), e.pool, lagosDay(6), lagosDay(8))
	if err != nil {
		t.Fatal(err)
	}
	if got != (Totals{TopupsUSD4: 10000}) {
		t.Fatalf("totals = %+v, want only the payment", got)
	}
	got, _ = MoneyTotals(context.Background(), e.pool, lagosDay(1), lagosDay(6))
	if got != (Totals{EarningsUSD4: 10000, SpendUSD4: 10000}) {
		t.Fatalf("earlier window = %+v, want only the order", got)
	}
}

func TestFirstMoneyActivity(t *testing.T) {
	e := setup(t)
	if _, ok, err := FirstMoneyActivity(context.Background(), e.pool); err != nil || ok {
		t.Fatalf("empty database: ok=%v err=%v", ok, err)
	}
	seedMoney(t, e)
	first, ok, err := FirstMoneyActivity(context.Background(), e.pool)
	if err != nil || !ok || !first.Equal(time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("first = %v ok=%v err=%v, want the order's time", first, ok, err)
	}
}

func TestDashboardTopUpsAreNotEarnings(t *testing.T) {
	e := setup(t)
	uid, pack := seedUser(t, e)
	pay(t, e, uid, pack, "VSM-1", "NGN", 150000, 0, usd4(10000), usd4(0), "2026-12-06T10:00:00Z")
	d, err := GetDashboard(context.Background(), e.pool, lagosDay(1))
	if err != nil {
		t.Fatal(err)
	}
	if d.EarningsUSD4 != 0 || d.TopupsUSD4 != 10000 || d.SpendUSD4 != 0 {
		t.Fatalf("dashboard = %+v; a top-up is customers' money, not earnings", d)
	}
}

func TestDashboardSumsCurrenciesInUSD(t *testing.T) {
	e := setup(t)
	uid, pack := seedUser(t, e)
	// ₦7,887 at ₦1,500 = $5.2580; KSh 647.50 at 129.50 = $5.0000.
	pay(t, e, uid, pack, "VSM-n", "NGN", 788700, 0, usd4(52580), usd4(0), "2026-12-06T10:00:00Z")
	pay(t, e, uid, pack, "VSM-k", "KES", 64750, 0, usd4(50000), usd4(0), "2026-12-06T11:00:00Z")
	d, err := GetDashboard(context.Background(), e.pool, lagosDay(1))
	if err != nil {
		t.Fatal(err)
	}
	if d.TopupsUSD4 != 102580 {
		t.Fatalf("top-ups = %d, want 102580", d.TopupsUSD4)
	}
	// Fees come off.
	if _, err := e.pool.Exec(context.Background(), `UPDATE payments SET fees_usd4 = 2580 WHERE reference = 'VSM-n'`); err != nil {
		t.Fatal(err)
	}
	if d, _ = GetDashboard(context.Background(), e.pool, lagosDay(1)); d.TopupsUSD4 != 100000 {
		t.Fatalf("top-ups after fees = %d, want 100000", d.TopupsUSD4)
	}
}

func TestDashboardOldNairaOrdersConvert(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE currencies SET pinned_rate_e4 = 1500000000 WHERE code = 'NGN'`); err != nil {
		t.Fatal(err)
	}
	uid, pack := seedUser(t, e)
	// The previous release records neither a rate nor dollar values: ₦1,500
	// paid with a ₦15 fee at today's ₦1,500 is $1.0000 less $0.0100.
	pay(t, e, uid, pack, "VSM-old", "NGN", 150000, 1500, nil, nil, "2026-12-06T10:00:00Z")
	// Nor the vCredit's dollar value: ₦1,000 at ₦1,500/$ is $0.666667, so 2
	// credits are $1.3333 against a $1.0000 cost.
	if _, err := e.pool.Exec(ctx, `INSERT INTO orders (user_id, product, country, credits, max_cost_usd4, cost_usd4,
		fx_kobo_per_usd, credit_value_kobo, status, idempotency_key, created_at)
		VALUES ($1, 'whatsapp', 'usa', 2, 20000, 10000, 150000, 100000, 'COMPLETED', 'k-old', '2026-12-05T10:00:00Z')`, uid); err != nil {
		t.Fatal(err)
	}
	d, err := GetDashboard(ctx, e.pool, lagosDay(1))
	if err != nil {
		t.Fatal(err)
	}
	if d.TopupsUSD4 != 9900 || d.EarningsUSD4 != 3333 || d.SpendUSD4 != 10000 {
		t.Fatalf("dashboard = %+v", d)
	}
	if len(d.TopServices) != 1 || d.TopServices[0].EarningsUSD4 != 3333 || d.TopServices[0].Orders != 1 {
		t.Fatalf("top services = %+v", d.TopServices)
	}
}

func TestDashboardBalancesInUSD(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE settings SET credit_value_usd6 = 3667;
		UPDATE currencies SET pinned_rate_e4 = 1600000000 WHERE code = 'NGN';
		INSERT INTO users (email, balance) VALUES ('a@x.com', 300), ('b@x.com', -50)`); err != nil {
		t.Fatal(err)
	}
	d, err := GetDashboard(ctx, e.pool, lagosDay(1))
	if err != nil {
		t.Fatal(err)
	}
	// 300 credits at $0.003667 = $1.1001; the negative balance isn't owed.
	if d.CreditsHeld != 300 || d.BalancesUSD4 != 11001 || d.NGNRateE4 != 1600000000 {
		t.Fatalf("dashboard = %+v", d)
	}
}
