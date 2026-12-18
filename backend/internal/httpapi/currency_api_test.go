package httpapi_test

import (
	"context"
	"testing"
)

// priceKES switches KES on at KSh 129.50 per dollar, pins naira at ₦1,500
// and adds a $4.99 pack of 100 credits. Its prices: KSh 680 (499 × 129.5 ×
// 1.05 = 678.5, up to the KSh 5 step), ₦7,900 (₦7,859.25 up to the ₦50 step)
// and $4.99 (no margin on dollars).
func priceKES(t *testing.T, e *env) int64 {
	t.Helper()
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE currencies SET enabled=true, rate_e4=129500000, rate_at=now() WHERE code='KES'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE currencies SET pinned_rate_e4=1500000000 WHERE code='NGN'`); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO packs (name, credits, korapay_kobo, usd_cents)
		VALUES ('Small', 100, 10000, 499) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func onlyPack(t *testing.T, r resp) map[string]any {
	t.Helper()
	list, _ := r.body["packs"].([]any)
	if r.status != 200 || len(list) != 1 {
		t.Fatalf("packs = %d %v", r.status, r.body)
	}
	return list[0].(map[string]any)
}

func TestPacksForKenya(t *testing.T) {
	e := setup(t)
	priceKES(t, e)
	for _, country := range []string{"KE", "ke"} {
		r := e.do(t, "GET", "/v1/packs?country="+country, "", nil)
		cur, _ := r.body["currency"].(map[string]any)
		if cur["code"] != "KES" || cur["symbol"] != "KSh" || cur["digits"] != float64(2) {
			t.Fatalf("%s currency = %v", country, r.body["currency"])
		}
		p := onlyPack(t, r)
		// korapay_kobo stays the live naira price for installed apps.
		if p["price_minor"] != float64(68000) || p["korapay_kobo"] != float64(790000) || p["credits"] != float64(100) {
			t.Fatalf("%s pack = %v", country, p)
		}
	}
}

func TestPacksForFranceIsUSD(t *testing.T) {
	e := setup(t)
	priceKES(t, e)
	r := e.do(t, "GET", "/v1/packs?country=FR", "", nil)
	cur, _ := r.body["currency"].(map[string]any)
	if cur["code"] != "USD" || cur["symbol"] != "$" || cur["digits"] != float64(2) {
		t.Fatalf("currency = %v", r.body["currency"])
	}
	if p := onlyPack(t, r); p["price_minor"] != float64(499) {
		t.Fatalf("pack = %v", p)
	}
}

func TestPacksWithoutCountryIsNaira(t *testing.T) {
	e := setup(t)
	priceKES(t, e)
	r := e.do(t, "GET", "/v1/packs", "", nil)
	cur, _ := r.body["currency"].(map[string]any)
	if cur["code"] != "NGN" || cur["symbol"] != "₦" {
		t.Fatalf("currency = %v", r.body["currency"])
	}
	if p := onlyPack(t, r); p["price_minor"] != float64(790000) || p["korapay_kobo"] != float64(790000) {
		t.Fatalf("pack = %v", p)
	}
}

func TestPacksNoCurrency(t *testing.T) {
	e := setup(t)
	priceKES(t, e)
	if _, err := e.pool.Exec(context.Background(), `UPDATE currencies SET enabled=false WHERE code='USD'`); err != nil {
		t.Fatal(err)
	}
	r := e.do(t, "GET", "/v1/packs?country=FR", "", nil)
	list, ok := r.body["packs"].([]any)
	if r.status != 200 || r.body["currency"] != nil || !ok || len(list) != 0 {
		t.Fatalf("packs = %d %v", r.status, r.body)
	}
}

func TestPacksHideThoseWithoutAPriceInTheCurrency(t *testing.T) {
	e := setup(t)
	priceKES(t, e)
	// Priced in naira only, as the switch-over left older packs.
	var old int64
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO packs (name, credits, korapay_kobo) VALUES ('Old', 500, 300000) RETURNING id`).Scan(&old); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO pack_prices (pack_id, currency, fixed_minor) VALUES ($1, 'NGN', 300000)`, old); err != nil {
		t.Fatal(err)
	}
	if p := onlyPack(t, e.do(t, "GET", "/v1/packs?country=KE", "", nil)); p["name"] != "Small" {
		t.Fatalf("pack = %v", p)
	}
	if list, _ := e.do(t, "GET", "/v1/packs?country=NG", "", nil).body["packs"].([]any); len(list) != 2 {
		t.Fatalf("naira packs = %v", list)
	}
}

func TestStartTopUpPriceChanged409(t *testing.T) {
	e := setupPayments(t)
	tok := e.register(t, "a@x.com", 0)
	e.verify(t, "a@x.com")
	r := e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack, "currency": "NGN", "amount_minor": 290000})
	if r.status != 409 || errCode(r) != "price_changed" || r.body["error"].(map[string]any)["message"] != "Prices just updated." {
		t.Fatalf("stale price: %d %v", r.status, r.body)
	}
	r = e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack, "currency": "KES", "amount_minor": 68000})
	if r.status != 422 || errCode(r) != "currency_unavailable" ||
		r.body["error"].(map[string]any)["message"] != "Top-ups aren't available in your country yet." {
		t.Fatalf("currency off: %d %v", r.status, r.body)
	}
	if len(e.kora.Inits()) != 0 {
		t.Fatal("Korapay was called")
	}
	r = e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack, "currency": "NGN", "amount_minor": 300000})
	if r.status != 201 || r.body["status"] != "pending" {
		t.Fatalf("shown price: %d %v", r.status, r.body)
	}
}

func TestStartTopUpOldAppBody(t *testing.T) {
	e := setupPayments(t)
	tok := e.register(t, "a@x.com", 0)
	e.verify(t, "a@x.com")
	r := e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack, "external_transaction_token": "ext-1"})
	if r.status != 201 {
		t.Fatalf("start: %d %v", r.status, r.body)
	}
	in := e.kora.Inits()
	if len(in) != 1 || in[0].Body["currency"] != "NGN" || in[0].Body["amount"].(interface{ String() string }).String() != "3000" {
		t.Fatalf("init = %+v", in)
	}
}

func TestLedgerTopUpShowsAmountPaid(t *testing.T) {
	e := setupPayments(t)
	small := priceKES(t, e.env)
	tok := e.register(t, "a@x.com", 0)
	e.verify(t, "a@x.com")
	r := e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": small, "currency": "KES", "amount_minor": 68000})
	if r.status != 201 {
		t.Fatalf("start: %d %v", r.status, r.body)
	}
	id, ref := r.body["payment_id"].(string), r.body["reference"].(string)
	e.kora.SetCharge(ref, map[string]any{"reference": ref, "status": "success", "amount": "680", "currency": "KES"})
	if r := e.do(t, "POST", "/v1/payments/"+id+"/check", tok, nil); r.status != 200 || r.body["credits_granted"] != float64(100) {
		t.Fatalf("check: %d %v", r.status, r.body)
	}
	// A bonus entry is not a top-up and carries no amount.
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO ledger_entries (user_id, kind, amount, reason)
		SELECT id, 'bonus', 5, 'welcome' FROM users WHERE email='a@x.com'`); err != nil {
		t.Fatal(err)
	}
	entries, _ := e.do(t, "GET", "/v1/me/ledger", tok, nil).body["entries"].([]any)
	var topup, bonus map[string]any
	for _, x := range entries {
		m := x.(map[string]any)
		switch m["kind"] {
		case "topup":
			topup = m
		case "bonus":
			bonus = m
		}
	}
	paid, _ := topup["paid"].(map[string]any)
	if paid["minor"] != float64(68000) || paid["currency"] != "KES" {
		t.Fatalf("topup = %v", topup)
	}
	if v, ok := bonus["paid"]; !ok || v != nil {
		t.Fatalf("bonus = %v", bonus)
	}
}

func TestPacksForTheAppIncludePlayOnlyPacks(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE currencies SET enabled=false WHERE code='USD'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO packs (name, credits, korapay_kobo, usd_cents, play_product_id)
		VALUES ('Pro', 330, 10000, 349, 'pack_330'), ('Korapay only', 100, 10000, 99, NULL)`); err != nil {
		t.Fatal(err)
	}
	r := e.do(t, "GET", "/v1/packs?country=FR&play=1", "", nil)
	if r.body["currency"] != nil || r.body["korapay_in_app"] != true {
		t.Fatalf("currency = %v, korapay_in_app = %v; want null and true", r.body["currency"], r.body["korapay_in_app"])
	}
	p := onlyPack(t, r)
	play, _ := p["play"].(map[string]any)
	if v, ok := p["price_minor"]; !ok || v != nil || play["product_id"] != "pack_330" {
		t.Fatalf("pack = %v; want a null price and product pack_330", p)
	}
	r = e.do(t, "GET", "/v1/packs?country=FR", "", nil)
	list, ok := r.body["packs"].([]any)
	if r.status != 200 || r.body["currency"] != nil || !ok || len(list) != 0 {
		t.Fatalf("without play=1: %d %v", r.status, r.body)
	}
}

func TestPacksForTheAppSayWhetherKorapayIsOn(t *testing.T) {
	e := setup(t)
	priceKES(t, e)
	if r := e.do(t, "GET", "/v1/packs?country=KE&play=1", "", nil); r.body["korapay_in_app"] != true {
		t.Fatalf("default: %v", r.body)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE settings SET korapay_in_app=false`); err != nil {
		t.Fatal(err)
	}
	if r := e.do(t, "GET", "/v1/packs?country=KE&play=1", "", nil); r.body["korapay_in_app"] != false {
		t.Fatalf("switched off: %v", r.body)
	}
	if _, ok := e.do(t, "GET", "/v1/packs?country=KE", "", nil).body["korapay_in_app"]; ok {
		t.Fatal("without play=1 the key must be absent")
	}
}
