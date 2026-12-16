package httpapi_test

import (
	"context"
	"strconv"
	"testing"
)

func packBody(name string, credits, kobo int64) map[string]any {
	return map[string]any{"name": name, "credits": credits, "korapay_kobo": kobo, "badge": "", "sort": 0, "active": true}
}

func TestAdminCreatePackWithWarning(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	// The switch-over sets Google's external fee to 0; with 11% back on, this
	// price no longer covers the fees.
	if _, err := e.pool.Exec(context.Background(), `UPDATE settings SET google_external_fee_bp = 1100`); err != nil {
		t.Fatal(err)
	}
	r := e.do(t, "POST", "/admin/v1/packs", tok, packBody("Starter", 500, 300000))
	if r.status != 201 {
		t.Fatalf("create = %d %v", r.status, r.body)
	}
	pack, _ := r.body["pack"].(map[string]any)
	ws, _ := r.body["warnings"].([]any)
	if pack["id"] == nil || len(ws) != 1 || ws[0].(map[string]any)["method"] != "korapay" || ws[0].(map[string]any)["pack_id"] != pack["id"] {
		t.Fatalf("create body = %v", r.body)
	}
	if e.auditCount(t, "pack.create") != 1 {
		t.Fatal("not audited")
	}
	l := e.do(t, "GET", "/admin/v1/packs", tok, nil)
	if list, _ := l.body["packs"].([]any); l.status != 200 || len(list) != 1 {
		t.Fatalf("list = %d %v", l.status, l.body)
	}
}

func TestAdminPackValidation(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	bad := []map[string]any{
		packBody("Odd", 500, 15050),
		packBody("Tiny", 500, 9900),
		packBody("", 500, 300000),
		packBody("Zero", 0, 300000),
	}
	playOnly := packBody("PlayOnly", 500, 300000)
	playOnly["play_product_id"] = "pack_500"
	bad = append(bad, playOnly)
	for _, b := range bad {
		if r := e.do(t, "POST", "/admin/v1/packs", tok, b); r.status != 400 || errCode(r) != "bad_request" {
			t.Errorf("%v: %d %v", b, r.status, r.body)
		}
	}
	p1 := packBody("A", 500, 300000)
	p1["play_product_id"], p1["play_kobo"] = "pack_500", 350000
	if r := e.do(t, "POST", "/admin/v1/packs", tok, p1); r.status != 201 {
		t.Fatalf("play pack: %d %v", r.status, r.body)
	}
	p2 := packBody("B", 600, 360000)
	p2["play_product_id"], p2["play_kobo"] = "pack_500", 400000
	if r := e.do(t, "POST", "/admin/v1/packs", tok, p2); r.status != 400 {
		t.Fatalf("duplicate play product: %d %v", r.status, r.body)
	}
}

func TestAdminDeactivatePackHidesFromPublic(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	r := e.do(t, "POST", "/admin/v1/packs", tok, packBody("Starter", 500, 300000))
	id := r.body["pack"].(map[string]any)["id"].(float64)
	off := packBody("Starter", 500, 300000)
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
	a := int64(e.do(t, "POST", "/admin/v1/packs", tok, packBody("A", 500, 300000)).body["pack"].(map[string]any)["id"].(float64))
	b := int64(e.do(t, "POST", "/admin/v1/packs", tok, packBody("B", 2000, 1000000)).body["pack"].(map[string]any)["id"].(float64))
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
