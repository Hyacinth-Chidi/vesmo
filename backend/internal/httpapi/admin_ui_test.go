package httpapi_test

import "testing"

func TestAdminMe(t *testing.T) {
	e := setupAdmin(t)
	if r := e.do(t, "GET", "/admin/v1/me", "", nil); r.status != 401 {
		t.Fatalf("no token: %d", r.status)
	}
	tok := e.login(t)
	r := e.do(t, "GET", "/admin/v1/me", tok, nil)
	if r.status != 200 || r.body["email"] != "owner@x.io" || r.body["id"] == nil {
		t.Fatalf("me = %d %v", r.status, r.body)
	}
}

func TestAdminServices(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	r := e.do(t, "GET", "/admin/v1/services?q=whats", tok, nil)
	list, _ := r.body["services"].([]any)
	if r.status != 200 || len(list) != 1 {
		t.Fatalf("search = %d %v", r.status, r.body)
	}
	s := list[0].(map[string]any)
	if s["slug"] != "whatsapp" || s["popular_rank"] != float64(1) || s["in_stock"] != true {
		t.Fatalf("service = %v", s)
	}
	all, _ := e.do(t, "GET", "/admin/v1/services", tok, nil).body["services"].([]any)
	pop, _ := e.do(t, "GET", "/admin/v1/services?popular=1", tok, nil).body["services"].([]any)
	if len(pop) == 0 || len(pop) >= len(all) && len(all) > 3 {
		t.Fatalf("popular %d of %d", len(pop), len(all))
	}
	for _, it := range pop {
		if it.(map[string]any)["popular_rank"] == nil {
			t.Fatalf("unranked service in popular list: %v", it)
		}
	}
}

func TestAdminUserLedgerJSON(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	e.register(t, "c@x.com", 0)
	id := itoa(e.uid(t, "c@x.com"))
	e.do(t, "POST", "/admin/v1/users/"+id+"/adjust", tok, map[string]any{"credits": 100, "reason": "goodwill"})
	r := e.do(t, "GET", "/admin/v1/users/"+id, tok, nil)
	l, _ := r.body["ledger"].([]any)
	if len(l) != 1 {
		t.Fatalf("ledger = %v", r.body)
	}
	row := l[0].(map[string]any)
	if row["kind"] != "adjustment" || row["amount"] != float64(100) || row["reason"] != "goodwill" {
		t.Fatalf("ledger row = %v", row)
	}
}
