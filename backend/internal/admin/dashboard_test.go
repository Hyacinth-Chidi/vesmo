package admin

import (
	"context"
	"testing"
	"time"
)

// seedMoney adds one succeeded payment (net ₦1,000.00) settled at 23:30 UTC on
// 6 Dec, which is 00:30 on 7 Dec in Lagos, and one completed order on 5 Dec
// (cost $1.0000 at ₦1,500/$, 2 credits worth ₦1,000 each).
func seedMoney(t *testing.T, e *env) {
	t.Helper()
	ctx := context.Background()
	var uid, pack int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ('m@x.com') RETURNING id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO packs (name, credits, korapay_kobo) VALUES ('P', 100, 100000) RETURNING id`).Scan(&pack); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO payments (reference, user_id, provider, pack_id, pack_credits, expected_kobo,
		std_credits, std_kobo, status, paid_kobo, provider_fee_kobo, google_fee_kobo, credits_granted, settled_at)
		VALUES ('VSM-m1', $1, 'korapay', $2, 100, 100000, 100, 100000, 'succeeded', 100000, 0, 0, 100, '2026-12-06T23:30:00Z')`,
		uid, pack); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO orders (user_id, product, country, credits, max_cost_usd4, cost_usd4,
		fx_kobo_per_usd, credit_value_kobo, status, idempotency_key, created_at)
		VALUES ($1, 'whatsapp', 'usa', 2, 20000, 10000, 150000, 100000, 'COMPLETED', 'k1', '2026-12-05T10:00:00Z')`, uid); err != nil {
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
			want.CashInKobo = 100000
		case 4: // 5 Dec
			want = Totals{CashOutKobo: 150000, EstProfitKobo: 2*100000 - 150000}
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
	if got != (Totals{CashInKobo: 100000}) {
		t.Fatalf("totals = %+v, want only the payment", got)
	}
	got, _ = MoneyTotals(context.Background(), e.pool, lagosDay(1), lagosDay(6))
	if got != (Totals{CashOutKobo: 150000, EstProfitKobo: 50000}) {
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
