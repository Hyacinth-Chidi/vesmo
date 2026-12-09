package httpapi_test

import (
	"context"
	"testing"
)

func (e *adminEnv) uid(t *testing.T, email string) int64 {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM users WHERE email=$1`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *adminEnv) bal(t *testing.T, email string) int64 {
	t.Helper()
	var b int64
	if err := e.pool.QueryRow(context.Background(), `SELECT balance FROM users WHERE email=$1`, email).Scan(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAdminOrdersListAndRefund(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	cust := e.register(t, "c@x.com", 1000)
	for _, k := range []string{"k1", "k2", "k3"} {
		if r := e.do(t, "POST", "/v1/orders", cust, buyBody(302, k)); r.status != 201 && r.status != 200 {
			t.Fatalf("buy %s: %d %v", k, r.status, r.body)
		}
	}
	var oid int64
	if err := e.pool.QueryRow(context.Background(), `UPDATE orders SET status='COMPLETED', needs_review=true
		WHERE id = (SELECT min(id) FROM orders) RETURNING id`).Scan(&oid); err != nil {
		t.Fatal(err)
	}
	r := e.do(t, "GET", "/admin/v1/orders?review=1", tok, nil)
	if list, _ := r.body["orders"].([]any); r.status != 200 || len(list) != 1 {
		t.Fatalf("review list = %d %v", r.status, r.body)
	}
	if list, _ := e.do(t, "GET", "/admin/v1/orders?q=c@x", tok, nil).body["orders"].([]any); len(list) != 3 {
		t.Fatalf("search = %v", list)
	}
	d := e.do(t, "GET", "/admin/v1/orders/"+itoa(oid), tok, nil)
	if ev, _ := d.body["events"].([]any); d.status != 200 || len(ev) == 0 || d.body["email"] != "c@x.com" {
		t.Fatalf("detail = %d %v", d.status, d.body)
	}
	if r := e.do(t, "POST", "/admin/v1/orders/"+itoa(oid)+"/refund", tok, map[string]any{"reason": ""}); r.status != 400 {
		t.Fatalf("no reason: %d", r.status)
	}
	before := e.bal(t, "c@x.com")
	if r := e.do(t, "POST", "/admin/v1/orders/"+itoa(oid)+"/refund", tok, map[string]any{"reason": "SMS was spam"}); r.status != 200 {
		t.Fatalf("refund: %d %v", r.status, r.body)
	}
	if after := e.bal(t, "c@x.com"); after != before+302 {
		t.Fatalf("balance %d → %d", before, after)
	}
	if r := e.do(t, "POST", "/admin/v1/orders/"+itoa(oid)+"/refund", tok, map[string]any{"reason": "again"}); r.status != 409 {
		t.Fatalf("second refund: %d", r.status)
	}
	if e.auditCount(t, "order.refund") != 1 {
		t.Fatal("refund not audited")
	}
	if r := e.do(t, "GET", "/admin/v1/orders/999999", tok, nil); r.status != 404 {
		t.Fatalf("unknown order: %d", r.status)
	}
}

func TestAdminAdjustAudited(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	e.register(t, "c@x.com", 50)
	id := itoa(e.uid(t, "c@x.com"))
	r := e.do(t, "POST", "/admin/v1/users/"+id+"/adjust", tok, map[string]any{"credits": 100, "reason": "goodwill"})
	if r.status != 200 || r.body["balance"] != float64(150) {
		t.Fatalf("adjust = %d %v", r.status, r.body)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM ledger_entries WHERE kind='adjustment' AND admin_id IS NOT NULL AND reason='goodwill'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("ledger rows = %d, %v", n, err)
	}
	if e.auditCount(t, "user.adjust") != 1 {
		t.Fatal("not audited")
	}
	if r := e.do(t, "POST", "/admin/v1/users/"+id+"/adjust", tok, map[string]any{"credits": 10, "reason": " "}); r.status != 400 {
		t.Fatalf("no reason: %d", r.status)
	}
	if r := e.do(t, "POST", "/admin/v1/users/"+id+"/adjust", tok, map[string]any{"credits": -500, "reason": "x"}); r.status != 409 {
		t.Fatalf("below zero: %d %v", r.status, r.body)
	}
	d := e.do(t, "GET", "/admin/v1/users/"+id, tok, nil)
	if l, _ := d.body["ledger"].([]any); d.status != 200 || len(l) != 2 || d.body["balance"] != float64(150) {
		t.Fatalf("detail = %d %v", d.status, d.body)
	}
	if list, _ := e.do(t, "GET", "/admin/v1/users?q=c@x", tok, nil).body["users"].([]any); len(list) != 1 {
		t.Fatalf("search = %v", list)
	}
}

func TestAdminBlockRevokesSessions(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	reg := e.do(t, "POST", "/v1/auth/register", "", map[string]string{"email": "c@x.com", "password": "password123", "name": "C"})
	access, refresh := reg.body["access_token"].(string), reg.body["refresh_token"].(string)
	id := itoa(e.uid(t, "c@x.com"))
	if r := e.do(t, "POST", "/admin/v1/users/"+id+"/block", tok, nil); r.status != 200 {
		t.Fatalf("block: %d %v", r.status, r.body)
	}
	if r := e.do(t, "POST", "/v1/auth/refresh", "", map[string]string{"refresh_token": refresh}); r.status != 401 && r.status != 403 {
		t.Fatalf("refresh after block: %d", r.status)
	}
	if r := e.do(t, "POST", "/v1/orders", access, buyBody(302, "k1")); r.status != 403 || errCode(r) != "blocked" {
		t.Fatalf("buy after block: %d %v", r.status, r.body)
	}
	if r := e.do(t, "POST", "/admin/v1/users/"+id+"/unblock", tok, nil); r.status != 200 {
		t.Fatalf("unblock: %d", r.status)
	}
	if e.auditCount(t, "user.block") != 1 || e.auditCount(t, "user.unblock") != 1 {
		t.Fatal("not audited")
	}
	if r := e.do(t, "POST", "/admin/v1/users/999999/block", tok, nil); r.status != 404 {
		t.Fatalf("unknown user: %d", r.status)
	}
}
