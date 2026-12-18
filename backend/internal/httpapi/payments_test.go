package httpapi_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"vesmo/internal/httpapi"
	"vesmo/internal/korapay"
	"vesmo/internal/korapay/korapaytest"
	"vesmo/internal/money"
	"vesmo/internal/payments"
	"vesmo/internal/secrets"
)

type mapSecrets map[string]string

func (m mapSecrets) Get(_ context.Context, name string) (string, error) {
	if v, ok := m[name]; ok {
		return v, nil
	}
	return "", secrets.ErrNotSet
}

type payEnv struct {
	*env
	kora *korapaytest.Server
	sec  mapSecrets
	pack int64
}

func setupPayments(t *testing.T, play ...payments.Play) *payEnv {
	t.Helper()
	kora := korapaytest.NewServer(t)
	sec := mapSecrets{secrets.KorapaySecretKey: "sk_test_secret"}
	e := setup(t, func(d *httpapi.Deps) {
		d.Payments = &payments.Service{DB: d.DB, Secrets: sec, Now: time.Now, Log: d.Log,
			Korapay: &korapay.Client{BaseURL: kora.URL, SecretKey: func(ctx context.Context) (string, error) {
				return sec.Get(ctx, secrets.KorapaySecretKey)
			}}}
		if len(play) > 0 {
			d.Payments.Play = play[0]
		}
	})
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE settings SET public_api_url='https://api.example'`); err != nil {
		t.Fatal(err)
	}
	// Naira at ₦1,500 per dollar, and a pack priced the way the switch-over
	// left existing packs: a fixed naira price.
	if _, err := e.pool.Exec(ctx, `UPDATE currencies SET pinned_rate_e4=1500000000 WHERE code='NGN'`); err != nil {
		t.Fatal(err)
	}
	var pack int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO packs (name, credits, korapay_kobo) VALUES ('Starter', 500, 300000) RETURNING id`).Scan(&pack); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO pack_prices (pack_id, currency, fixed_minor) VALUES ($1, 'NGN', 300000)`, pack); err != nil {
		t.Fatal(err)
	}
	return &payEnv{env: e, kora: kora, sec: sec, pack: pack}
}

func (e *payEnv) verify(t *testing.T, email string) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET email_verified_at=now() WHERE email=$1`, email); err != nil {
		t.Fatal(err)
	}
}

func TestPaymentEndpoints(t *testing.T) {
	e := setupPayments(t)
	tok := e.register(t, "a@x.com", 0)
	r := e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack})
	if r.status != 403 || errCode(r) != "email_unverified" {
		t.Fatalf("unverified: %d %v", r.status, r.body)
	}
	e.verify(t, "a@x.com")
	r = e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack, "external_transaction_token": "ext-1"})
	if r.status != 201 || r.body["status"] != "pending" || !strings.HasPrefix(r.body["checkout_url"].(string), "https://checkout.korapay.com/VSM") {
		t.Fatalf("start: %d %v", r.status, r.body)
	}
	id, ref := r.body["payment_id"].(string), r.body["reference"].(string)
	if r := e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": 99999}); r.status != 404 || errCode(r) != "not_found" {
		t.Fatalf("unknown pack: %d %v", r.status, r.body)
	}
	if r := e.do(t, "POST", "/v1/payments/korapay", "", map[string]any{"pack_id": e.pack}); r.status != 401 {
		t.Fatalf("guest: %d", r.status)
	}

	e.kora.SetCharge(ref, map[string]any{"reference": ref, "status": "success", "amount": "3000", "currency": "NGN"})
	r = e.do(t, "POST", "/v1/payments/"+id+"/check", tok, nil)
	if r.status != 200 || r.body["status"] != "succeeded" || r.body["credits_granted"] != float64(500) || r.body["provider"] != "korapay" {
		t.Fatalf("check: %d %v", r.status, r.body)
	}
	if r := e.do(t, "GET", "/v1/payments/"+id, tok, nil); r.status != 200 || r.body["status"] != "succeeded" {
		t.Fatalf("get: %d %v", r.status, r.body)
	}
	other := e.register(t, "b@x.com", 0)
	if r := e.do(t, "GET", "/v1/payments/"+id, other, nil); r.status != 404 {
		t.Fatalf("other user's payment: %d", r.status)
	}
	if r := e.do(t, "GET", "/v1/payments/not-a-uuid", tok, nil); r.status != 404 {
		t.Fatalf("bad id: %d", r.status)
	}

	delete(e.sec, secrets.KorapaySecretKey)
	if r := e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack}); r.status != 503 || errCode(r) != "unavailable" {
		t.Fatalf("no key: %d %v", r.status, r.body)
	}
}

func TestKorapayReturnPage(t *testing.T) {
	e := setupPayments(t)
	res, err := http.Get(e.srv.URL + "/v1/payments/korapay/return?reference=VSM1")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") || !strings.Contains(string(b), "return to Vesmo") {
		t.Fatalf("return page: %d %q", res.StatusCode, b)
	}
}

func TestKorapayWebhookRoute(t *testing.T) {
	e := setupPayments(t)
	tok := e.register(t, "a@x.com", 0)
	e.verify(t, "a@x.com")
	r := e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack})
	ref := r.body["reference"].(string)
	e.kora.SetCharge(ref, map[string]any{"reference": ref, "status": "success", "amount": "3000", "currency": "NGN"})
	data := []byte(`{"reference":"` + ref + `","status":"success"}`)
	body := `{"event":"charge.success","data":` + string(data) + `}`
	post := func(header, sig string) int {
		req, _ := http.NewRequest("POST", e.srv.URL+"/v1/webhooks/korapay", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if header != "" {
			req.Header.Set(header, sig)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if s := post("", ""); s != 401 {
		t.Fatalf("unsigned = %d", s)
	}
	if s := post("x-korapay-signature", korapaytest.Sign("wrong", data)); s != 401 {
		t.Fatalf("wrong signature = %d", s)
	}
	if s := post("Kora-Signature", korapaytest.Sign("sk_test_secret", data)); s != 200 {
		t.Fatalf("Kora-Signature = %d", s)
	}
	if s := post("x-korapay-signature", korapaytest.Sign("sk_test_secret", data)); s != 200 {
		t.Fatalf("x-korapay-signature = %d", s)
	}
	var bal int64
	if err := e.pool.QueryRow(context.Background(), `SELECT balance FROM users WHERE email='a@x.com'`).Scan(&bal); err != nil || bal != 500 {
		t.Fatalf("balance = %d, %v", bal, err)
	}
}

type stubPlay struct{ p *payments.PlayPurchase }

func (s stubPlay) GetPurchase(_ context.Context, _, token string) (payments.PlayPurchase, error) {
	if token != "tok1" {
		return payments.PlayPurchase{}, payments.ErrPurchaseInvalid
	}
	return *s.p, nil
}
func (stubPlay) Consume(context.Context, string, string) error { return nil }
func (stubPlay) ReportExternal(context.Context, string, money.Kobo, time.Time, string) error {
	return nil
}
func (stubPlay) RefundExternal(context.Context, string, time.Time) error { return nil }
func (stubPlay) GetOrder(context.Context, string) (payments.PlayOrder, error) {
	return payments.PlayOrder{}, errors.New("no orders")
}
func (stubPlay) ListVoided(context.Context, time.Time) ([]payments.Voided, error) {
	return nil, nil
}

func TestPlayPurchaseEndpoint(t *testing.T) {
	e := setupPayments(t)
	if _, err := e.pool.Exec(context.Background(), `UPDATE packs SET play_product_id='pack_500', usd_cents=350 WHERE id=$1`, e.pack); err != nil {
		t.Fatal(err)
	}
	tok := e.register(t, "a@x.com", 0)
	r := e.do(t, "POST", "/v1/payments/play", tok, map[string]any{"product_id": "pack_500", "purchase_token": "tok1"})
	if r.status != 503 || errCode(r) != "unavailable" {
		t.Fatalf("no Play configured: %d %v", r.status, r.body)
	}

	purchase := &payments.PlayPurchase{OrderID: "GPA.1", State: 0}
	e = setupPayments(t, stubPlay{purchase})
	if _, err := e.pool.Exec(context.Background(), `UPDATE packs SET play_product_id='pack_500', usd_cents=350 WHERE id=$1`, e.pack); err != nil {
		t.Fatal(err)
	}
	tok = e.register(t, "a@x.com", 0)
	if err := e.pool.QueryRow(context.Background(), `SELECT public_id::text FROM users WHERE email='a@x.com'`).
		Scan(&purchase.AccountID); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"product_id": "pack_500", "purchase_token": "tok1"}
	r = e.do(t, "POST", "/v1/payments/play", tok, body)
	if r.status != 200 || r.body["status"] != "succeeded" || r.body["credits_granted"] != float64(500) || r.body["balance"] != float64(500) {
		t.Fatalf("play purchase: %d %v", r.status, r.body)
	}
	other := e.register(t, "b@x.com", 0)
	if r := e.do(t, "POST", "/v1/payments/play", other, body); r.status != 403 || errCode(r) != "purchase_mismatch" {
		t.Fatalf("other user: %d %v", r.status, r.body)
	}
	if r := e.do(t, "POST", "/v1/payments/play", tok, map[string]any{"product_id": "pack_500", "purchase_token": "nope"}); r.status != 400 || errCode(r) != "purchase_invalid" {
		t.Fatalf("bad token: %d %v", r.status, r.body)
	}
	if r := e.do(t, "POST", "/v1/payments/play", tok, map[string]any{"product_id": "nope", "purchase_token": "tok1"}); r.status != 404 {
		t.Fatalf("unknown product: %d %v", r.status, r.body)
	}
}

func TestPlayWebhookRoute(t *testing.T) {
	e := setupPayments(t)
	post := func(auth string) int {
		req, _ := http.NewRequest("POST", e.srv.URL+"/v1/webhooks/play", strings.NewReader(`{"message":{"data":"e30=","messageId":"m1"}}`))
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if s := post(""); s != 401 {
		t.Fatalf("no bearer = %d", s)
	}
	if s := post("Bearer tok"); s != 503 {
		t.Fatalf("unconfigured = %d", s)
	}
}

func TestKorapayStartCheckoutField(t *testing.T) {
	e := setupPayments(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE settings SET korapay_public_key='pk_test_abc'`); err != nil {
		t.Fatal(err)
	}
	tok := e.register(t, "a@x.com", 0)
	e.verify(t, "a@x.com")

	r := e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack, "checkout": "https://evil.example"})
	if r.status != 400 || errCode(r) != "bad_request" {
		t.Fatalf("unknown checkout: %d %v", r.status, r.body)
	}
	var rows int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM payments`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 || len(e.kora.Inits()) != 0 {
		t.Fatalf("unknown checkout made %d payments and %d inits", rows, len(e.kora.Inits()))
	}

	r = e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack, "checkout": "popup"})
	if r.status != 201 {
		t.Fatalf("popup: %d %v", r.status, r.body)
	}
	pop, _ := r.body["popup"].(map[string]any)
	if pop == nil || pop["key"] != "pk_test_abc" || pop["reference"] != r.body["reference"] ||
		pop["amount_minor"] != float64(300000) || pop["currency"] != "NGN" ||
		pop["notification_url"] != "https://api.example/v1/webhooks/korapay" {
		t.Fatalf("popup body = %v", r.body)
	}
	if cust, _ := pop["customer"].(map[string]any); cust == nil || cust["email"] != "a@x.com" {
		t.Fatalf("popup customer = %v", pop["customer"])
	}
	if _, ok := r.body["checkout_url"]; ok {
		t.Fatalf("popup must not send checkout_url: %v", r.body)
	}
	if len(e.kora.Inits()) != 0 {
		t.Fatal("popup created a checkout link")
	}

	r = e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack, "checkout": ""})
	if r.status != 201 || r.body["checkout_url"] == nil || r.body["popup"] != nil {
		t.Fatalf("redirect: %d %v", r.status, r.body)
	}
}

func TestKorapayOffInAppAnswers403(t *testing.T) {
	e := setupPayments(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE settings SET korapay_in_app = false, korapay_public_key = 'pk_test_abc'`); err != nil {
		t.Fatal(err)
	}
	tok := e.register(t, "a@x.com", 0)
	e.verify(t, "a@x.com")
	r := e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack})
	errObj, _ := r.body["error"].(map[string]any)
	msg, _ := errObj["message"].(string)
	if r.status != 403 || errCode(r) != "korapay_off" || msg != "Korapay isn't available in the app right now." {
		t.Fatalf("app checkout = %d %v", r.status, r.body)
	}
	if r := e.do(t, "POST", "/v1/payments/korapay", tok, map[string]any{"pack_id": e.pack, "checkout": "popup"}); r.status != 201 && r.status != 200 {
		t.Fatalf("website checkout = %d %v", r.status, r.body)
	}
}
