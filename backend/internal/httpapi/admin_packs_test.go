package httpapi_test

import (
	"context"
	"strconv"
	"testing"
)

func packBody(name string, credits, usdCents int64) map[string]any {
	return map[string]any{"name": name, "credits": credits, "usd_cents": usdCents, "badge": "", "sort": 0, "active": true}
}

func TestAdminCreatePackShowsFloors(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	// 500 V at $0.003667 nets $1.83 after Korapay's 2% only at $1.88 or more.
	r := e.do(t, "POST", "/admin/v1/packs", tok, packBody("Starter", 500, 150))
	if r.status != 201 {
		t.Fatalf("create = %d %v", r.status, r.body)
	}
	pack, _ := r.body["pack"].(map[string]any)
	prices, _ := pack["prices"].(map[string]any)
	if pack["id"] == nil || pack["usd_cents"] != float64(150) || prices["USD"] != float64(150) {
		t.Fatalf("pack = %v", pack)
	}
	fs, _ := r.body["floors"].([]any)
	var usd map[string]any
	for _, f := range fs {
		if m := f.(map[string]any); m["currency"] == "USD" && m["method"] == "korapay" && m["pack_id"] == pack["id"] {
			usd = m
		}
	}
	if usd == nil || usd["floor_minor"] != float64(188) || usd["below"] != true {
		t.Fatalf("floors = %v", fs)
	}
	if e.auditCount(t, "pack.create") != 1 {
		t.Fatal("not audited")
	}
	l := e.do(t, "GET", "/admin/v1/packs", tok, nil)
	if list, _ := l.body["packs"].([]any); l.status != 200 || len(list) != 1 || l.body["floors"] == nil {
		t.Fatalf("list = %d %v", l.status, l.body)
	}
}

func TestAdminSavePackFixedPrices(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	if _, err := e.pool.Exec(context.Background(), `UPDATE currencies SET rate_e4 = 1_550_000_000 WHERE code = 'NGN'`); err != nil {
		t.Fatal(err)
	}
	b := packBody("Starter", 1000, 400)
	b["fixed"] = map[string]int64{"NGN": 600000}
	r := e.do(t, "POST", "/admin/v1/packs", tok, b)
	pack, _ := r.body["pack"].(map[string]any)
	fixed, _ := pack["fixed"].(map[string]any)
	prices, _ := pack["prices"].(map[string]any)
	if r.status != 201 || fixed["NGN"] != float64(600000) || prices["NGN"] != float64(600000) || prices["USD"] != float64(400) ||
		pack["korapay_kobo"] != float64(600000) {
		t.Fatalf("create = %d %v", r.status, r.body)
	}
	// Clearing the fixed price brings back the converted one.
	delete(b, "fixed")
	r = e.do(t, "PUT", "/admin/v1/packs/"+itoa(int64(pack["id"].(float64))), tok, b)
	pack, _ = r.body["pack"].(map[string]any)
	prices, _ = pack["prices"].(map[string]any)
	if r.status != 200 || len(pack["fixed"].(map[string]any)) != 0 || prices["NGN"] != float64(655000) {
		t.Fatalf("update = %d %v", r.status, r.body)
	}
}

func TestAdminPackValidation(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	bad := []map[string]any{
		packBody("Free", 500, 0),
		packBody("", 500, 300),
		packBody("Zero", 0, 300),
	}
	playOnly := packBody("PlayOnly", 500, 300)
	playOnly["play_product_id"] = "pack_500"
	yen := packBody("Yen", 500, 300)
	yen["fixed"] = map[string]int64{"JPY": 500}
	naira := packBody("Old app", 500, 300)
	naira["korapay_kobo"] = 300000
	bad = append(bad, playOnly, yen, naira)
	for _, b := range bad {
		if r := e.do(t, "POST", "/admin/v1/packs", tok, b); r.status != 400 || errCode(r) != "bad_request" {
			t.Errorf("%v: %d %v", b, r.status, r.body)
		}
	}
	p1 := packBody("A", 500, 300)
	p1["play_product_id"], p1["play_kobo"] = "pack_500", 350000
	if r := e.do(t, "POST", "/admin/v1/packs", tok, p1); r.status != 201 {
		t.Fatalf("play pack: %d %v", r.status, r.body)
	}
	p2 := packBody("B", 600, 360)
	p2["play_product_id"], p2["play_kobo"] = "pack_500", 400000
	if r := e.do(t, "POST", "/admin/v1/packs", tok, p2); r.status != 400 {
		t.Fatalf("duplicate play product: %d %v", r.status, r.body)
	}
}

func TestAdminDeactivatePackHidesFromPublic(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	r := e.do(t, "POST", "/admin/v1/packs", tok, packBody("Starter", 500, 300))
	id := r.body["pack"].(map[string]any)["id"].(float64)
	off := packBody("Starter", 500, 300)
	off["active"] = false
	if r := e.do(t, "PUT", "/admin/v1/packs/"+itoa(int64(id)), tok, off); r.status != 200 {
		t.Fatalf("update = %d %v", r.status, r.body)
	}
	if list, _ := e.do(t, "GET", "/v1/packs", "", nil).body["packs"].([]any); len(list) != 0 {
		t.Fatalf("inactive pack still public: %v", list)
	}
	if r := e.do(t, "PUT", "/admin/v1/packs/99999", tok, off); r.status != 404 {
		t.Fatalf("unknown pack: %d", r.status)
	}
	if e.auditCount(t, "pack.update") != 1 {
		t.Fatal("not audited")
	}
}

func TestAdminReorderPacks(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	// The public list is in naira, so naira needs a rate.
	if _, err := e.pool.Exec(context.Background(), `UPDATE currencies SET pinned_rate_e4=1500000000 WHERE code='NGN'`); err != nil {
		t.Fatal(err)
	}
	a := int64(e.do(t, "POST", "/admin/v1/packs", tok, packBody("A", 500, 300)).body["pack"].(map[string]any)["id"].(float64))
	b := int64(e.do(t, "POST", "/admin/v1/packs", tok, packBody("B", 2000, 1000)).body["pack"].(map[string]any)["id"].(float64))
	if r := e.do(t, "PUT", "/admin/v1/packs/order", tok, map[string]any{"ids": []int64{b, a}}); r.status != 200 {
		t.Fatalf("reorder = %d %v", r.status, r.body)
	}
	list := e.do(t, "GET", "/v1/packs", "", nil).body["packs"].([]any)
	if int64(list[0].(map[string]any)["id"].(float64)) != b {
		t.Fatalf("order = %v", list)
	}
	if r := e.do(t, "PUT", "/admin/v1/packs/order", tok, map[string]any{"ids": []int64{b, 99999}}); r.status != 400 {
		t.Fatalf("unknown id: %d", r.status)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
