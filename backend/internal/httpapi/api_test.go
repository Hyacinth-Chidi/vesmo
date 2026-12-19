package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/auth"
	"vesmo/internal/catalog"
	"vesmo/internal/db"
	"vesmo/internal/dbtest"
	"vesmo/internal/fivesim"
	"vesmo/internal/fivesim/fivesimtest"
	"vesmo/internal/httpapi"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
	"vesmo/internal/orders"
	"vesmo/internal/ratelimit"
	"vesmo/internal/secrets"
)

const sample = "../fivesim/testdata/prices_sample.json"

type nopMailer struct{}

func (nopMailer) Send(context.Context, string, string, string) error { return nil }

type env struct {
	pool *pgxpool.Pool
	srv  *httptest.Server
	fake *fivesimtest.Server
}

func setup(t *testing.T, mutate ...func(*httpapi.Deps)) *env {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	if _, err := pool.Exec(ctx,
		`UPDATE settings SET fx_kobo_per_usd=150000, credit_value_kobo=550, credit_value_usd6=3667, min_price_credits=10`); err != nil {
		t.Fatal(err)
	}
	fake := fivesimtest.NewServer(t)
	fake.ServePricesFile(sample)
	fake.SetCountries([]fivesim.Country{
		{Slug: "nigeria", Name: "Nigeria", ISO: "ng", Prefix: "+234"},
		{Slug: "usa", Name: "USA", ISO: "us", Prefix: "+1"},
		{Slug: "england", Name: "England", ISO: "gb", Prefix: "+44"},
	})
	var next atomic.Int64
	fake.OnBuy(func(country, _, product, _ string) (int, string) {
		id := 5000 + next.Add(1)
		now := time.Now().UTC()
		return 200, fivesimtest.OrderJSON(fivesim.Order{ID: id, Phone: "+15550001234", Operator: "virtual8",
			Product: product, Country: country, Status: "PENDING", Price: 6000, CreatedAt: now, Expires: now.Add(15 * time.Minute)})
	})
	store := &catalog.Store{DB: pool}
	client := fivesim.New(fake.URL, func(context.Context) (string, error) { return "test-key", nil }, 1000, nil)
	if _, err := store.Refresh(ctx, fivesim.New(fake.URL,
		func(context.Context) (string, error) { return "", secrets.ErrNotSet }, 1000, nil)); err != nil {
		t.Fatal(err)
	}
	deps := httpapi.Deps{
		Catalog: store,
		Auth:    &auth.Service{DB: pool, Mail: nopMailer{}, JWTSecret: []byte(strings.Repeat("s", 32)), Now: time.Now},
		Orders:  &orders.Service{DB: pool, Catalog: store, FiveSim: client, Now: time.Now},
		DB:      pool,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		// Tests sign up many users from one address; TestAuthRoutesRateLimited
		// installs a strict limiter.
		AuthLimiter: ratelimit.New(time.Millisecond, 1000),
	}
	for _, m := range mutate {
		m(&deps)
	}
	srv := httptest.NewServer(httpapi.New(deps))
	t.Cleanup(srv.Close)
	return &env{pool: pool, srv: srv, fake: fake}
}

type resp struct {
	status int
	body   map[string]any
}

func (e *env) do(t *testing.T, method, path, token string, body any) resp {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := resp{status: res.StatusCode, body: map[string]any{}}
	raw, _ := io.ReadAll(res.Body)
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out.body); err != nil {
			t.Fatalf("%s %s: non-JSON body %q", method, path, raw)
		}
	}
	return out
}

func errCode(r resp) string {
	e, _ := r.body["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

// register signs up a customer, grants credits and returns the access token.
func (e *env) register(t *testing.T, email string, credits money.Credits) string {
	t.Helper()
	r := e.do(t, "POST", "/v1/auth/register", "", map[string]string{"email": email, "password": "password123", "name": "A"})
	if r.status != 201 && r.status != 200 {
		t.Fatalf("register: %d %v", r.status, r.body)
	}
	tok, _ := r.body["access_token"].(string)
	if tok == "" || r.body["refresh_token"] == nil || r.body["access_expires_at"] == nil {
		t.Fatalf("tokens %v", r.body)
	}
	if credits > 0 {
		ctx := context.Background()
		var id int64
		if err := e.pool.QueryRow(ctx, `SELECT id FROM users WHERE email=$1`, email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err := db.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
			_, err := ledger.Post(ctx, tx, ledger.Entry{UserID: id, Kind: ledger.KindBonus, Amount: credits})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	return tok
}

func buyBody(credits int, key string) map[string]any {
	return map[string]any{"service": "whatsapp", "country": "usa", "credits": credits, "idempotency_key": key}
}

func TestGuestCanBrowse(t *testing.T) {
	e := setup(t)
	r := e.do(t, "GET", "/v1/catalog/services?popular=1", "", nil)
	if r.status != 200 {
		t.Fatalf("services %d %v", r.status, r.body)
	}
	if list, _ := r.body["services"].([]any); len(list) == 0 {
		t.Fatalf("no services %v", r.body)
	}
	r = e.do(t, "GET", "/v1/catalog/services/telegram/countries?q=eng", "", nil)
	if r.status != 200 {
		t.Fatalf("countries %d %v", r.status, r.body)
	}
	list, _ := r.body["countries"].([]any)
	if len(list) != 1 {
		t.Fatalf("countries %v", r.body)
	}
	c := list[0].(map[string]any)
	if c["slug"] != "england" || c["in_stock"] != false {
		t.Fatalf("england %v", c)
	}
	if e.do(t, "GET", "/healthz", "", nil).status != 200 {
		t.Fatal("healthz")
	}
}

func TestBuyRequiresAuth(t *testing.T) {
	e := setup(t)
	r := e.do(t, "POST", "/v1/orders", "", buyBody(302, "k1"))
	if r.status != 401 || errCode(r) != "unauthorized" {
		t.Fatalf("%d %v", r.status, r.body)
	}
	r = e.do(t, "POST", "/v1/orders", "not-a-token", buyBody(302, "k1"))
	if r.status != 401 || errCode(r) != "unauthorized" {
		t.Fatalf("bad token: %d %v", r.status, r.body)
	}
}

func TestRegisterBuyFlow(t *testing.T) {
	e := setup(t)
	tok := e.register(t, "a@x.com", 1000)
	r := e.do(t, "POST", "/v1/orders", tok, buyBody(302, "k1"))
	if r.status != 201 {
		t.Fatalf("buy %d %v", r.status, r.body)
	}
	if r.body["status"] != "ACTIVE" || r.body["can_cancel"] != true || r.body["service"] != "whatsapp" {
		t.Fatalf("order %v", r.body)
	}
	if r.body["country_iso"] != "us" {
		t.Fatalf("buy reply country_iso = %v, want us", r.body["country_iso"])
	}
	if sms, ok := r.body["sms"].([]any); !ok || len(sms) != 0 {
		t.Fatalf("sms must be [] %v", r.body["sms"])
	}
	id, _ := r.body["id"].(string)
	me := e.do(t, "GET", "/v1/me", tok, nil)
	if me.status != 200 || me.body["balance"] != float64(698) || me.body["email"] != "a@x.com" {
		t.Fatalf("me %d %v", me.status, me.body)
	}
	got := e.do(t, "GET", "/v1/orders/"+id, tok, nil)
	if got.status != 200 || got.body["id"] != id || got.body["country_iso"] != "us" {
		t.Fatalf("get %d %v", got.status, got.body)
	}
	list := e.do(t, "GET", "/v1/orders?active=1", tok, nil)
	if orders, _ := list.body["orders"].([]any); list.status != 200 || len(orders) != 1 {
		t.Fatalf("list %d %v", list.status, list.body)
	}
	led := e.do(t, "GET", "/v1/me/ledger", tok, nil)
	entries, _ := led.body["entries"].([]any)
	if led.status != 200 || len(entries) != 2 {
		t.Fatalf("ledger %d %v", led.status, led.body)
	}
	if first := entries[0].(map[string]any); first["kind"] != "purchase" || first["order_id"] != id {
		t.Fatalf("newest entry %v", first)
	}
}

func TestPriceChangedShape(t *testing.T) {
	e := setup(t)
	tok := e.register(t, "a@x.com", 1000)
	r := e.do(t, "POST", "/v1/orders", tok, buyBody(300, "k1"))
	if r.status != 409 || errCode(r) != "price_changed" {
		t.Fatalf("%d %v", r.status, r.body)
	}
	if cur := r.body["error"].(map[string]any)["current_credits"]; cur != float64(302) {
		t.Fatalf("current_credits %v", cur)
	}
}

func TestInsufficientShape(t *testing.T) {
	e := setup(t)
	tok := e.register(t, "a@x.com", 100)
	r := e.do(t, "POST", "/v1/orders", tok, buyBody(302, "k1"))
	if r.status != 402 || errCode(r) != "insufficient_credits" {
		t.Fatalf("%d %v", r.status, r.body)
	}
	if bal := r.body["error"].(map[string]any)["balance"]; bal != float64(100) {
		t.Fatalf("balance %v", bal)
	}
}

func TestOtherUsersOrderIsNotFound(t *testing.T) {
	e := setup(t)
	a := e.register(t, "a@x.com", 1000)
	b := e.register(t, "b@x.com", 1000)
	r := e.do(t, "POST", "/v1/orders", a, buyBody(302, "k1"))
	id, _ := r.body["id"].(string)
	for _, path := range []string{"/v1/orders/" + id, "/v1/orders/" + id + "/cancel"} {
		method := "GET"
		if strings.HasSuffix(path, "/cancel") {
			method = "POST"
		}
		got := e.do(t, method, path, b, nil)
		if got.status != 404 || errCode(got) != "not_found" {
			t.Fatalf("%s %s: %d %v", method, path, got.status, got.body)
		}
	}
	if got := e.do(t, "GET", "/v1/orders/not-a-uuid", a, nil); got.status != 404 {
		t.Fatalf("bad id: %d", got.status)
	}
}

// Re-using an idempotency key for a different purchase is a client bug and
// must not silently return the earlier order.
func TestIdempotencyKeyReuseForDifferentPurchase(t *testing.T) {
	e := setup(t)
	tok := e.register(t, "a@x.com", 1000)
	if r := e.do(t, "POST", "/v1/orders", tok, buyBody(302, "k1")); r.status != 201 {
		t.Fatalf("buy %d", r.status)
	}
	same := e.do(t, "POST", "/v1/orders", tok, buyBody(302, "k1"))
	if same.status != 201 && same.status != 200 {
		t.Fatalf("retry %d %v", same.status, same.body)
	}
	other := e.do(t, "POST", "/v1/orders", tok,
		map[string]any{"service": "whatsapp", "country": "nigeria", "credits": 99, "idempotency_key": "k1"})
	if other.status != 409 || errCode(other) != "idempotency_conflict" {
		t.Fatalf("%d %v", other.status, other.body)
	}
}

func TestNewUserLedgerIsEmptyList(t *testing.T) {
	e := setup(t)
	tok := e.register(t, "a@x.com", 0)
	r := e.do(t, "GET", "/v1/me/ledger?limit=-5", tok, nil)
	if list, ok := r.body["entries"].([]any); r.status != 200 || !ok || len(list) != 0 {
		t.Fatalf("%d %v", r.status, r.body)
	}
}

func TestBadJSONIsBadRequest(t *testing.T) {
	e := setup(t)
	req, _ := http.NewRequest("POST", e.srv.URL+"/v1/auth/login", strings.NewReader("{not json"))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 400 {
		t.Fatalf("status %d", res.StatusCode)
	}
}

type unconfiguredGoogle struct{}

func (unconfiguredGoogle) Verify(context.Context, string) (auth.GoogleIdentity, error) {
	return auth.GoogleIdentity{}, auth.ErrGoogleUnavailable
}

func TestGoogleNotConfiguredIsUnavailable(t *testing.T) {
	e := setup(t, func(d *httpapi.Deps) { d.Auth.Google = unconfiguredGoogle{} })
	r := e.do(t, "POST", "/v1/auth/google", "", map[string]string{"id_token": "x"})
	if r.status != 503 || errCode(r) != "unavailable" {
		t.Fatalf("%d %v", r.status, r.body)
	}
}

func TestPanicReturnsInternal(t *testing.T) {
	e := setup(t, func(d *httpapi.Deps) { d.Catalog = nil }) // nil store → handler panics
	r := e.do(t, "GET", "/v1/catalog/services", "", nil)
	if r.status != 500 || errCode(r) != "internal" {
		t.Fatalf("%d %v", r.status, r.body)
	}
	msg := r.body["error"].(map[string]any)["message"].(string)
	if strings.Contains(msg, "nil") || strings.Contains(msg, "goroutine") {
		t.Fatalf("leaked details: %q", msg)
	}
	if e.do(t, "GET", "/healthz", "", nil).status != 200 {
		t.Fatal("server must keep serving after a panic")
	}
}

func TestAuthRoutesRateLimited(t *testing.T) {
	e := setup(t, func(d *httpapi.Deps) { d.AuthLimiter = ratelimit.New(time.Hour, 2) })
	body := map[string]string{"email": "nobody@x.com", "password": "password123"}
	for i := 0; i < 2; i++ {
		if r := e.do(t, "POST", "/v1/auth/login", "", body); r.status == 429 {
			t.Fatalf("call %d rate limited", i)
		}
	}
	r := e.do(t, "POST", "/v1/auth/login", "", body)
	if r.status != 429 || errCode(r) != "rate_limited" {
		t.Fatalf("3rd login = %d %v", r.status, r.body)
	}
	if r := e.do(t, "POST", "/v1/auth/forgot-password", "", map[string]string{"email": "nobody@x.com"}); r.status != 429 {
		t.Fatalf("forgot-password shares the auth limit: got %d", r.status)
	}
	if r := e.do(t, "GET", "/v1/catalog/services", "", nil); r.status != 200 {
		t.Fatalf("catalog limited: %d", r.status)
	}
}

func TestRefreshNotRateLimited(t *testing.T) {
	e := setup(t, func(d *httpapi.Deps) { d.AuthLimiter = ratelimit.New(time.Hour, 1) })
	for i := 0; i < 3; i++ {
		r := e.do(t, "POST", "/v1/auth/refresh", "", map[string]string{"refresh_token": "nope"})
		if r.status == 429 {
			t.Fatalf("refresh %d rate limited", i)
		}
	}
}

func TestPublicPacks(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `INSERT INTO packs (name, credits, korapay_kobo, sort, play_product_id) VALUES
		('Big', 2000, 1000000, 2, 'pack_2000'),
		('Starter', 500, 300000, 1, NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO packs (name, credits, korapay_kobo, active) VALUES ('Old', 100, 100000, false)`); err != nil {
		t.Fatal(err)
	}
	// Priced as the switch-over left them: naira pinned, a fixed naira price each.
	if _, err := e.pool.Exec(ctx, `UPDATE currencies SET pinned_rate_e4=1500000000 WHERE code='NGN';
		INSERT INTO pack_prices (pack_id, currency, fixed_minor) SELECT id, 'NGN', korapay_kobo FROM packs`); err != nil {
		t.Fatal(err)
	}
	r := e.do(t, "GET", "/v1/packs", "", nil)
	list, _ := r.body["packs"].([]any)
	if r.status != 200 || len(list) != 2 {
		t.Fatalf("packs = %d %v", r.status, r.body)
	}
	first := list[0].(map[string]any)
	if first["name"] != "Starter" || first["play"] != nil || first["korapay_kobo"] != float64(300000) {
		t.Fatalf("first = %v", first)
	}
	second := list[1].(map[string]any)
	play, _ := second["play"].(map[string]any)
	if play["product_id"] != "pack_2000" || len(play) != 1 {
		t.Fatalf("second = %v", second)
	}
}
