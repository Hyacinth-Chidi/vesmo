package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"vesmo/internal/fivesim"
)

func (e *adminEnv) listingCredits(t *testing.T) int64 {
	t.Helper()
	var c int64
	if err := e.pool.QueryRow(context.Background(), `SELECT credits FROM listings WHERE product='whatsapp' AND country='usa'`).Scan(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAdminSettingsGet(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	r := e.do(t, "GET", "/admin/v1/settings", tok, nil)
	if r.status != 200 || r.body["credit_value_usd6"] != float64(3667) || r.body["korapay_fee_bp"] != float64(200) ||
		r.body["configured"] != true || r.body["floors"] == nil {
		t.Fatalf("settings = %d %v", r.status, r.body)
	}
}

func TestAdminSettingsUpdateRebuildsAndAudits(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	before := e.listingCredits(t)
	// A cheaper vCredit makes every number cost more vCredits.
	r := e.do(t, "PUT", "/admin/v1/settings", tok, map[string]any{"credit_value_usd6": 3000, "owner_alert_email": "owner@x.io"})
	if r.status != 200 || r.body["credit_value_usd6"] != float64(3000) || r.body["owner_alert_email"] != "owner@x.io" {
		t.Fatalf("update = %d %v", r.status, r.body)
	}
	if after := e.listingCredits(t); after <= before {
		t.Fatalf("listing not repriced: %d → %d", before, after)
	}
	// The previous release reads the naira value: $0.003 at ₦1,500 = 450 kobo.
	var cvKobo int64
	if err := e.pool.QueryRow(context.Background(), `SELECT credit_value_kobo FROM settings`).Scan(&cvKobo); err != nil || cvKobo != 450 {
		t.Fatalf("credit_value_kobo = %d, %v; want 450", cvKobo, err)
	}
	if e.auditCount(t, "settings.update") != 1 {
		t.Fatal("not audited")
	}
}

func TestAdminNairaPricingSettingsRetired(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	for _, body := range []map[string]any{{"fx_kobo_per_usd": 160000}, {"credit_value_kobo": 600}} {
		if r := e.do(t, "PUT", "/admin/v1/settings", tok, body); r.status != 400 {
			t.Errorf("%v: %d %v", body, r.status, r.body)
		}
	}
	res, err := http.Get(e.srv.URL + "/admin/v1/fx-history")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("fx history = %d; want 404", res.StatusCode)
	}
}

func TestAdminSettingsValidation(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	for _, body := range []map[string]any{
		{"default_markup_bp": -1},
		{"min_price_credits": 0},
		{"public_api_url": "http://evil.example"},
		{"owner_alert_email": "nope"},
		{"korapay_fee_bp": 6000},
		{"max_active_orders": 0},
		{"no_such_field": 1},
	} {
		if r := e.do(t, "PUT", "/admin/v1/settings", tok, body); r.status != 400 || errCode(r) != "bad_request" {
			t.Errorf("%v: %d %v", body, r.status, r.body)
		}
	}
	if r := e.do(t, "PUT", "/admin/v1/settings", tok, map[string]any{"public_api_url": "https://api.vesmo.techfamz.com"}); r.status != 200 {
		t.Fatalf("https url: %d %v", r.status, r.body)
	}
}

func TestAdminCreditValueRaiseWarns(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	e.register(t, "c@x.com", 700)
	r := e.do(t, "PUT", "/admin/v1/settings", tok, map[string]any{"credit_value_usd6": 4000})
	if r.status != 200 || r.body["warning_credits_bought_cheaper"] != float64(700) {
		t.Fatalf("raise = %d %v", r.status, r.body)
	}
}

func TestAdminMarkups(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	before := e.listingCredits(t)
	if r := e.do(t, "PUT", "/admin/v1/markups/whatsapp", tok, map[string]any{"markup_bp": 9000}); r.status != 200 {
		t.Fatalf("set = %d %v", r.status, r.body)
	}
	if after := e.listingCredits(t); after <= before {
		t.Fatalf("markup not applied: %d → %d", before, after)
	}
	r := e.do(t, "GET", "/admin/v1/markups", tok, nil)
	if list, _ := r.body["markups"].([]any); len(list) != 1 {
		t.Fatalf("list = %v", r.body)
	}
	if r := e.do(t, "PUT", "/admin/v1/markups/whatsapp", tok, map[string]any{"markup_bp": -5}); r.status != 400 {
		t.Fatalf("negative: %d", r.status)
	}
	if r := e.do(t, "PUT", "/admin/v1/markups/no-such", tok, map[string]any{"markup_bp": 100}); r.status != 400 {
		t.Fatalf("unknown service: %d", r.status)
	}
	if r := e.do(t, "DELETE", "/admin/v1/markups/whatsapp", tok, nil); r.status != 200 || e.listingCredits(t) != before {
		t.Fatalf("clear: %d, credits %d", r.status, e.listingCredits(t))
	}
	if e.auditCount(t, "markup.set") != 1 || e.auditCount(t, "markup.clear") != 1 {
		t.Fatal("markups not audited")
	}
}

func TestAdminPopular(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	if r := e.do(t, "PUT", "/admin/v1/popular", tok, map[string]any{"services": []string{"telegram", "whatsapp"}}); r.status != 200 {
		t.Fatalf("set = %d %v", r.status, r.body)
	}
	r := e.do(t, "GET", "/v1/catalog/services?popular=1", "", nil)
	list, _ := r.body["services"].([]any)
	if len(list) != 2 || list[0].(map[string]any)["slug"] != "telegram" {
		t.Fatalf("popular = %v", r.body)
	}
	if r := e.do(t, "PUT", "/admin/v1/popular", tok, map[string]any{"services": []string{"telegram", "nope"}}); r.status != 400 {
		t.Fatalf("unknown slug: %d", r.status)
	}
}

func TestAdminSecretSetNeverEchoed(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	r := e.do(t, "PUT", "/admin/v1/secrets/korapay-secret-key", tok, map[string]any{"value": "sk_live_abcdefgh1234"})
	raw, _ := json.Marshal(r.body)
	if r.status != 200 || strings.Contains(string(raw), "sk_live_abcdefgh") {
		t.Fatalf("set = %d %s", r.status, raw)
	}
	r = e.do(t, "GET", "/admin/v1/secrets", tok, nil)
	raw, _ = json.Marshal(r.body)
	if strings.Contains(string(raw), "sk_live_abcdefgh") || !strings.Contains(string(raw), "1234") {
		t.Fatalf("list = %s", raw)
	}
	var found bool
	for _, it := range r.body["secrets"].([]any) {
		m := it.(map[string]any)
		if m["name"] == "korapay-secret-key" {
			found = m["set"] == true && strings.HasSuffix(m["masked"].(string), "1234")
		}
	}
	if !found {
		t.Fatalf("korapay key not listed as set: %s", raw)
	}
	var leaked int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE detail::text LIKE '%sk_live%'`).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("secret in audit log (%d, %v)", leaked, err)
	}
	if e.auditCount(t, "secret.set") != 1 {
		t.Fatal("not audited")
	}
	if r := e.do(t, "PUT", "/admin/v1/secrets/nope", tok, map[string]any{"value": "abcdefghijk"}); r.status != 404 {
		t.Fatalf("unknown name: %d", r.status)
	}
	if r := e.do(t, "PUT", "/admin/v1/secrets/korapay-secret-key", tok, map[string]any{"value": "short"}); r.status != 400 {
		t.Fatalf("short: %d", r.status)
	}
	if r := e.do(t, "DELETE", "/admin/v1/secrets/korapay-secret-key", tok, nil); r.status != 200 || e.auditCount(t, "secret.delete") != 1 {
		t.Fatalf("delete: %d", r.status)
	}
}

func TestAdminSecretServiceAccountValidated(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	r := e.do(t, "PUT", "/admin/v1/secrets/google-play-service-account", tok, map[string]any{"value": `{"type":"authorized_user","client_email":"a@b","private_key":"k"}`})
	if r.status != 400 {
		t.Fatalf("bad service account: %d %v", r.status, r.body)
	}
}

func TestAdminFiveSimTestConnection(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	e.fake.SetProfile(fivesim.Profile{Balance: 12000, Rating: 96})
	r := e.do(t, "POST", "/admin/v1/secrets/fivesim-api-key/test", tok, nil)
	if r.status != 200 || r.body["ok"] != true || r.body["balance_usd4"] != float64(12000) {
		t.Fatalf("test = %d %v", r.status, r.body)
	}
}

func TestWebsiteSettings(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	r := e.do(t, "GET", "/admin/v1/settings", tok, nil)
	if r.body["website_url"] != "https://vesmo.techfamz.com" || r.body["google_web_client_id"] != "" || r.body["korapay_public_key"] != "" {
		t.Fatalf("defaults = %v", r.body)
	}
	for _, c := range []struct {
		key, val string
		want     int
	}{
		{"website_url", "https://vesmo.techfamz.com/wallet", 400}, // no paths
		{"website_url", "ftp://vesmo.techfamz.com", 400},
		{"website_url", "http://localhost:3100", 200},
		{"website_url", "https://vesmo.techfamz.com", 200},
		{"google_web_client_id", "abc", 400},
		{"google_web_client_id", "123-abc.apps.googleusercontent.com", 200},
		{"google_web_client_id", "", 200},
		{"korapay_public_key", "sk_live_abc123", 400}, // a secret key must never be stored here
		{"korapay_public_key", "pk_live", 400},
		{"korapay_public_key", "pk_live_abc123", 200},
		{"korapay_public_key", "pk_test_Abc123", 200},
	} {
		r := e.do(t, "PUT", "/admin/v1/settings", tok, map[string]any{c.key: c.val})
		if r.status != c.want {
			t.Errorf("%s=%q: status %d, want %d (%v)", c.key, c.val, r.status, c.want, r.body)
		}
		if c.want == 200 && r.body[c.key] != c.val {
			t.Errorf("%s=%q: stored %v", c.key, c.val, r.body[c.key])
		}
	}
}

func TestSettingsKorapayInAppIsABoolean(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	if r := e.do(t, "GET", "/admin/v1/settings", tok, nil); r.status != 200 || r.body["korapay_in_app"] != true {
		t.Fatalf("default = %d %v", r.status, r.body["korapay_in_app"])
	}
	if r := e.do(t, "PUT", "/admin/v1/settings", tok, map[string]any{"korapay_in_app": false}); r.status != 200 {
		t.Fatalf("switch off = %d %v", r.status, r.body)
	}
	if r := e.do(t, "GET", "/admin/v1/settings", tok, nil); r.body["korapay_in_app"] != false {
		t.Fatalf("after switching off = %v", r.body["korapay_in_app"])
	}
	for _, v := range []any{"no", nil, 0} {
		r := e.do(t, "PUT", "/admin/v1/settings", tok, map[string]any{"korapay_in_app": v})
		errObj, _ := r.body["error"].(map[string]any)
		msg, _ := errObj["message"].(string)
		if r.status != 400 || msg != "korapay_in_app must be true or false." {
			t.Errorf("%#v: %d %v", v, r.status, r.body)
		}
	}
}
