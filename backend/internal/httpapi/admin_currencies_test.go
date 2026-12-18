package httpapi_test

import (
	"context"
	"testing"
)

func findCurrency(t *testing.T, r resp, code string) map[string]any {
	t.Helper()
	list, _ := r.body["currencies"].([]any)
	for _, x := range list {
		if m := x.(map[string]any); m["code"] == code {
			return m
		}
	}
	t.Fatalf("no %s in %v", code, r.body)
	return nil
}

func TestAdminCurrenciesList(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	if _, err := e.pool.Exec(context.Background(), `UPDATE currencies SET enabled=true, rate_e4=129500000,
		rate_at=now() - interval '4 days' WHERE code='KES'`); err != nil {
		t.Fatal(err)
	}
	r := e.do(t, "GET", "/admin/v1/currencies", tok, nil)
	src, _ := r.body["source"].(map[string]any)
	if r.status != 200 || src["name"] != "ExchangeRate-API" || src["url"] != "https://www.exchangerate-api.com" {
		t.Fatalf("list = %d %v", r.status, r.body)
	}
	if list, _ := r.body["currencies"].([]any); len(list) != 9 {
		t.Fatalf("currencies = %d", len(list))
	}
	kes := findCurrency(t, r, "KES")
	if kes["symbol"] != "KSh" || kes["digits"] != float64(2) || kes["enabled"] != true || kes["rate_e4"] != float64(129500000) ||
		kes["margin_bp"] != float64(500) || kes["step_minor"] != float64(500) || kes["pinned_rate_e4"] != nil || kes["stale"] != true {
		t.Fatalf("KES = %v", kes)
	}
	if usd := findCurrency(t, r, "USD"); usd["stale"] != false || usd["rate_e4"] != float64(1000000) {
		t.Fatalf("USD = %v", usd)
	}
	if r := e.do(t, "GET", "/admin/v1/currencies", "", nil); r.status != 401 {
		t.Fatalf("guest: %d", r.status)
	}
}

func TestAdminEnableCurrencyNeedsRate(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	r := e.do(t, "PUT", "/admin/v1/currencies/GHS", tok, map[string]any{"enabled": true})
	if r.status != 400 || errCode(r) != "no_rate" {
		t.Fatalf("no rate: %d %v", r.status, r.body)
	}
	// A pinned rate is enough.
	r = e.do(t, "PUT", "/admin/v1/currencies/GHS", tok, map[string]any{"enabled": true, "pinned_rate_e4": 119700000})
	if c, _ := r.body["currency"].(map[string]any); r.status != 200 || c["enabled"] != true || c["pinned_rate_e4"] != float64(119700000) {
		t.Fatalf("pinned: %d %v", r.status, r.body)
	}
	if r := e.do(t, "PUT", "/admin/v1/currencies/QQQ", tok, map[string]any{"enabled": true}); r.status != 404 {
		t.Fatalf("unknown: %d", r.status)
	}
}

func TestAdminCurrencyValidation(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	for _, b := range []map[string]any{
		{"margin_bp": -1}, {"margin_bp": 5001}, {"step_minor": 0}, {"min_minor": -5},
		{"pinned_rate_e4": 0}, {"pinned_rate_e4": -10}, {"rate_e4": 5}, {"enabled": "yes"},
	} {
		if r := e.do(t, "PUT", "/admin/v1/currencies/KES", tok, b); r.status != 400 {
			t.Fatalf("%v: %d %v", b, r.status, r.body)
		}
	}
	if r := e.do(t, "PUT", "/admin/v1/currencies/USD", tok, map[string]any{"pinned_rate_e4": 1100000}); r.status != 400 {
		t.Fatalf("pin USD: %d %v", r.status, r.body)
	}
	r := e.do(t, "PUT", "/admin/v1/currencies/KES", tok, map[string]any{"margin_bp": 300, "step_minor": 1000, "min_minor": 20000})
	if c, _ := r.body["currency"].(map[string]any); r.status != 200 || c["margin_bp"] != float64(300) || c["step_minor"] != float64(1000) ||
		c["min_minor"] != float64(20000) || c["enabled"] != false {
		t.Fatalf("update: %d %v", r.status, r.body)
	}
}

func TestAdminPinRate(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	ctx := context.Background()
	// Pinning naira also moves the naira figures the previous release reads.
	r := e.do(t, "PUT", "/admin/v1/currencies/NGN", tok, map[string]any{"pinned_rate_e4": 1600000000})
	if c, _ := r.body["currency"].(map[string]any); r.status != 200 || c["pinned_rate_e4"] != float64(1600000000) {
		t.Fatalf("pin: %d %v", r.status, r.body)
	}
	var fx int64
	if err := e.pool.QueryRow(ctx, `SELECT fx_kobo_per_usd FROM settings`).Scan(&fx); err != nil || fx != 160000 {
		t.Fatalf("settings fx = %d, %v", fx, err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE currencies SET rate_e4=1550000000, rate_at=now() WHERE code='NGN'`); err != nil {
		t.Fatal(err)
	}
	r = e.do(t, "PUT", "/admin/v1/currencies/NGN", tok, map[string]any{"pinned_rate_e4": nil})
	if c, _ := r.body["currency"].(map[string]any); r.status != 200 || c["pinned_rate_e4"] != nil {
		t.Fatalf("clear: %d %v", r.status, r.body)
	}
	if err := e.pool.QueryRow(ctx, `SELECT fx_kobo_per_usd FROM settings`).Scan(&fx); err != nil || fx != 155000 {
		t.Fatalf("settings fx after clearing = %d, %v", fx, err)
	}
	// A currency on sale can't lose its only rate.
	e.do(t, "PUT", "/admin/v1/currencies/GHS", tok, map[string]any{"enabled": true, "pinned_rate_e4": 119700000})
	if r := e.do(t, "PUT", "/admin/v1/currencies/GHS", tok, map[string]any{"pinned_rate_e4": nil}); r.status != 400 || errCode(r) != "no_rate" {
		t.Fatalf("unpin without a rate: %d %v", r.status, r.body)
	}
}

func TestAdminCurrencyAudit(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	e.do(t, "PUT", "/admin/v1/currencies/KES", tok, map[string]any{"margin_bp": 400})
	e.do(t, "PUT", "/admin/v1/currencies/KES", tok, map[string]any{"enabled": true}) // refused: no rate
	if n := e.auditCount(t, "currency.update"); n != 1 {
		t.Fatalf("audit rows = %d", n)
	}
	var target string
	if err := e.pool.QueryRow(context.Background(), `SELECT target FROM audit_log WHERE action='currency.update'`).Scan(&target); err != nil || target != "KES" {
		t.Fatalf("target = %q, %v", target, err)
	}
}

func TestAdminPacksShowPricesAndFloors(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	if _, err := e.pool.Exec(context.Background(), `UPDATE currencies SET enabled=true, rate_e4=129500000, rate_at=now() WHERE code='KES'`); err != nil {
		t.Fatal(err)
	}
	e.do(t, "POST", "/admin/v1/packs", tok, packBody("Small", 100, 499))
	r := e.do(t, "GET", "/admin/v1/packs", tok, nil)
	list, _ := r.body["packs"].([]any)
	if r.status != 200 || len(list) != 1 {
		t.Fatalf("packs = %d %v", r.status, r.body)
	}
	p := list[0].(map[string]any)
	prices, _ := p["prices"].(map[string]any)
	if p["usd_cents"] != float64(499) || prices["KES"] != float64(68000) || prices["USD"] != float64(499) {
		t.Fatalf("pack = %v", p)
	}
	floors, _ := r.body["floors"].([]any)
	var kes map[string]any
	for _, x := range floors {
		if f := x.(map[string]any); f["currency"] == "KES" && f["method"] == "korapay" {
			kes = f
		}
	}
	if kes == nil || kes["price_minor"] != float64(68000) || kes["floor_minor"] == nil {
		t.Fatalf("floors = %v", floors)
	}
	if _, ok := r.body["warnings"]; ok {
		t.Fatal("warnings still sent")
	}
}

func TestAdminPaymentsShowCurrency(t *testing.T) {
	e := setupAdmin(t, withPayments)
	tok := e.login(t)
	e.register(t, "c@x.com", 0)
	pid := e.seedPayment(t, "c@x.com", "", false)
	if _, err := e.pool.Exec(context.Background(), `UPDATE payments SET currency='KES', rate_e4=129500000,
		paid_usd4=52509, fees_usd4=6548 WHERE id=$1`, pid); err != nil {
		t.Fatal(err)
	}
	r := e.do(t, "GET", "/admin/v1/payments/"+itoa(pid), tok, nil)
	p := r.body
	if r.status != 200 || p["currency"] != "KES" || p["paid_usd4"] != float64(52509) || p["fees_usd4"] != float64(6548) {
		t.Fatalf("payment = %d %v", r.status, r.body)
	}
	list, _ := e.do(t, "GET", "/admin/v1/payments", tok, nil).body["payments"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["currency"] != "KES" {
		t.Fatalf("list = %v", list)
	}
}

func TestAdminPaymentsShowWhatTheGoogleBuyerPaid(t *testing.T) {
	e := setupAdmin(t, withPayments)
	tok := e.login(t)
	e.register(t, "c@x.com", 0)
	estimate := e.seedPayment(t, "c@x.com", "", false)
	pid := e.seedPayment(t, "c@x.com", "", false)
	if _, err := e.pool.Exec(context.Background(), `UPDATE payments SET play_currency='EUR', play_total_micros=4990000 WHERE id=$1`, pid); err != nil {
		t.Fatal(err)
	}
	r := e.do(t, "GET", "/admin/v1/payments/"+itoa(pid), tok, nil)
	if r.status != 200 || r.body["play_currency"] != "EUR" || r.body["play_total_micros"] != float64(4990000) {
		t.Fatalf("payment = %d %v", r.status, r.body)
	}
	list, _ := e.do(t, "GET", "/admin/v1/payments", tok, nil).body["payments"].([]any)
	byID := map[float64]map[string]any{}
	for _, x := range list {
		m := x.(map[string]any)
		byID[m["id"].(float64)] = m
	}
	if got := byID[float64(pid)]; got["play_currency"] != "EUR" || got["play_total_micros"] != float64(4990000) {
		t.Fatalf("listed = %v", got)
	}
	got := byID[float64(estimate)]
	if v, ok := got["play_currency"]; !ok || v != nil {
		t.Fatalf("a payment without Google's order = %v; want play_currency null", got)
	}
}
