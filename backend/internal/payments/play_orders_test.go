package payments

import (
	"context"
	"errors"
	"testing"
	"time"

	"vesmo/internal/currency"
)

// creditedPlaySale settles a $3.49 Play sale of pack_330 with order GPA.1.
func creditedPlaySale(t *testing.T, test bool) (*tenv, *fakePlay, Payment) {
	t.Helper()
	e, fp, _ := dollarPlayEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	fp.set("tok1", PlayPurchase{OrderID: "GPA.1", State: 0, AccountID: e.publicID(t, uid), Test: test})
	p, err := e.svc.SubmitPlay(context.Background(), uid, "pack_330", "tok1")
	if err != nil || p.Status != "succeeded" {
		t.Fatalf("SubmitPlay = %+v, %v", p, err)
	}
	return e, fp, p
}

type playOrderRow struct {
	currency           *string
	total, tax, payout *int64
	paidUSD4, feesUSD4 int64
	orderAt            *time.Time
}

func (e *tenv) playOrderRow(t *testing.T, id int64) playOrderRow {
	t.Helper()
	var r playOrderRow
	if err := e.pool.QueryRow(context.Background(), `SELECT play_currency, play_total_micros, play_tax_micros,
		play_payout_micros, paid_usd4, fees_usd4, play_order_at FROM payments WHERE id = $1`, id).
		Scan(&r.currency, &r.total, &r.tax, &r.payout, &r.paidUSD4, &r.feesUSD4, &r.orderAt); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPlaySaleRemembersTestPurchases(t *testing.T) {
	e, _, p := creditedPlaySale(t, true)
	if n := e.count(t, `SELECT count(*) FROM payments WHERE id = $1 AND play_test`, p.ID); n != 1 {
		t.Fatal("play_test not recorded")
	}
}

func TestFetchPlayOrderRecordsWhatGoogleCollected(t *testing.T) {
	e, fp, p := creditedPlaySale(t, false)
	ctx := context.Background()
	if err := currency.SaveFeedRates(ctx, e.pool, map[string]string{"EUR": "0.92"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	fp.orders["GPA.1"] = PlayOrder{Currency: "EUR", TotalMicros: 4_990_000, TaxMicros: 800_000, PayoutMicros: 3_560_000}
	if err := e.svc.FetchPlayOrders(ctx); err != nil {
		t.Fatal(err)
	}
	r := e.playOrderRow(t, p.ID)
	if r.currency == nil || *r.currency != "EUR" || *r.total != 4_990_000 || *r.tax != 800_000 || *r.payout != 3_560_000 {
		t.Fatalf("order = %+v", r)
	}
	// €4.99 at 0.92 = $5.4239; Google kept €1.43 (tax and fee) = $1.5543.
	if r.paidUSD4 != 54239 || r.feesUSD4 != 15543 || r.orderAt == nil {
		t.Fatalf("paid_usd4 %d, fees_usd4 %d, play_order_at %v; want 54239, 15543, set", r.paidUSD4, r.feesUSD4, r.orderAt)
	}
}

func TestFetchPlayOrderTestPurchaseCountsNothing(t *testing.T) {
	e, fp, p := creditedPlaySale(t, true)
	if err := e.svc.FetchPlayOrders(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := e.playOrderRow(t, p.ID); r.paidUSD4 != 0 || r.feesUSD4 != 0 || r.orderAt == nil {
		t.Fatalf("test purchase = %+v; want 0, 0, stamped", r)
	}
	if fp.orderGets != 0 {
		t.Fatalf("GetOrder called %d times for a test purchase", fp.orderGets)
	}
}

func TestFetchPlayOrderRetriesAfterAnError(t *testing.T) {
	e, fp, p := creditedPlaySale(t, false)
	ctx := context.Background()
	fp.orders["GPA.1"] = PlayOrder{Currency: "USD", TotalMicros: 3_490_000, TaxMicros: 0, PayoutMicros: 2_966_500}
	fp.orderErr = errors.New("google down")
	if err := e.svc.FetchPlayOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if r := e.playOrderRow(t, p.ID); r.orderAt != nil || r.currency != nil || r.paidUSD4 != 34900 {
		t.Fatalf("after an error = %+v; want it untouched", r)
	}
	fp.orderErr = nil
	if err := e.svc.FetchPlayOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if r := e.playOrderRow(t, p.ID); r.orderAt == nil || r.currency == nil || r.paidUSD4 != 34900 || r.feesUSD4 != 5235 {
		t.Fatalf("next run = %+v; want filled, 34900 and 5235", r)
	}
}

func TestPlayOrderInUnknownCurrencyGivesUpAfterADay(t *testing.T) {
	e, fp, p := creditedPlaySale(t, false)
	ctx := context.Background()
	fp.orders["GPA.1"] = PlayOrder{Currency: "XAF", TotalMicros: 2_000_000_000, TaxMicros: 0, PayoutMicros: 1_700_000_000}
	if _, err := e.pool.Exec(ctx, `UPDATE payments SET settled_at = now() - interval '1 hour' WHERE id = $1`, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.FetchPlayOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if r := e.playOrderRow(t, p.ID); r.orderAt != nil {
		t.Fatalf("an hour after the sale = %+v; want it left for the next run", r)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE payments SET settled_at = now() - interval '25 hours' WHERE id = $1`, p.ID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := e.svc.FetchPlayOrders(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if r := e.playOrderRow(t, p.ID); r.orderAt == nil || r.currency != nil || r.paidUSD4 != 34900 {
		t.Fatalf("a day after the sale = %+v; want stamped, no currency, still 34900", r)
	}
	if n := e.count(t, `SELECT count(*) FROM reconcile_items WHERE kind = 'play-order-missing' AND ref = $1`, p.Reference); n != 1 {
		t.Fatalf("reconcile items = %d; want 1", n)
	}
}
