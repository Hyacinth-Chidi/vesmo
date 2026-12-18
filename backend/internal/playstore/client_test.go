package playstore_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"vesmo/internal/payments"
	"vesmo/internal/playstore"
	"vesmo/internal/secrets"
)

type mapSecrets map[string]string

func (m mapSecrets) Get(_ context.Context, name string) (string, error) {
	if v, ok := m[name]; ok {
		return v, nil
	}
	return "", secrets.ErrNotSet
}

type hit struct {
	method, path, query string
	body                map[string]any
}

type fake struct {
	mu   sync.Mutex
	hits []hit
	srv  *httptest.Server
	h    func(w http.ResponseWriter, r *http.Request) bool // return true when handled
}

func newFake(t *testing.T) *fake {
	f := &fake{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		f.mu.Lock()
		f.hits = append(f.hits, hit{r.Method, r.URL.Path, r.URL.RawQuery, body})
		h := f.h
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if h != nil && h(w, r) {
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fake) last() hit {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits[len(f.hits)-1]
}

const saJSON = `{"type":"service_account","client_email":"x@y.iam.gserviceaccount.com","private_key":"k"}`

func client(f *fake, sec mapSecrets) *playstore.Client {
	return &playstore.Client{
		Secrets:  sec,
		Package:  func(context.Context) (string, error) { return "com.vesmo.app", nil },
		Endpoint: f.srv.URL + "/",
	}
}

func configured() mapSecrets { return mapSecrets{secrets.PlayServiceAccount: saJSON} }

func TestGetPurchase(t *testing.T) {
	f := newFake(t)
	f.h = func(w http.ResponseWriter, r *http.Request) bool {
		_, _ = w.Write([]byte(`{"purchaseState":0,"consumptionState":0,"orderId":"GPA.1","obfuscatedExternalAccountId":"u-1","purchaseType":0}`))
		return true
	}
	p, err := client(f, configured()).GetPurchase(context.Background(), "pack_500", "tok1")
	if err != nil || p != (payments.PlayPurchase{OrderID: "GPA.1", State: 0, Consumed: false, AccountID: "u-1", Test: true}) {
		t.Fatalf("GetPurchase = %+v, %v", p, err)
	}
	if h := f.last(); h.method != "GET" || h.path != "/androidpublisher/v3/applications/com.vesmo.app/purchases/products/pack_500/tokens/tok1" {
		t.Fatalf("hit = %+v", h)
	}
}

func TestGetPurchaseRealAndConsumed(t *testing.T) {
	f := newFake(t)
	f.h = func(w http.ResponseWriter, r *http.Request) bool {
		_, _ = w.Write([]byte(`{"purchaseState":2,"consumptionState":1,"orderId":"GPA.2"}`))
		return true
	}
	p, err := client(f, configured()).GetPurchase(context.Background(), "pack_500", "tok1")
	if err != nil || p.State != 2 || !p.Consumed || p.Test {
		t.Fatalf("GetPurchase = %+v, %v", p, err)
	}
}

func TestGetPurchaseUnknownToken(t *testing.T) {
	f := newFake(t)
	f.h = func(w http.ResponseWriter, r *http.Request) bool {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"error":{"code":400,"message":"Invalid Value"}}`))
		return true
	}
	if _, err := client(f, configured()).GetPurchase(context.Background(), "pack_500", "bad"); !errors.Is(err, payments.ErrPurchaseInvalid) {
		t.Fatalf("err = %v", err)
	}
}

func TestConsume(t *testing.T) {
	f := newFake(t)
	if err := client(f, configured()).Consume(context.Background(), "pack_500", "tok1"); err != nil {
		t.Fatal(err)
	}
	if h := f.last(); h.method != "POST" || h.path != "/androidpublisher/v3/applications/com.vesmo.app/purchases/products/pack_500/tokens/tok1:consume" {
		t.Fatalf("hit = %+v", h)
	}
}

func TestReportExternal(t *testing.T) {
	f := newFake(t)
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	if err := client(f, configured()).ReportExternal(context.Background(), "VSMABC", 300000, at, "ext-tok"); err != nil {
		t.Fatal(err)
	}
	h := f.last()
	if h.method != "POST" || h.path != "/androidpublisher/v3/applications/com.vesmo.app/externalTransactions" ||
		!strings.Contains(h.query, "externalTransactionId=VSMABC") {
		t.Fatalf("hit = %+v", h)
	}
	pre, _ := h.body["originalPreTaxAmount"].(map[string]any)
	tax, _ := h.body["originalTaxAmount"].(map[string]any)
	addr, _ := h.body["userTaxAddress"].(map[string]any)
	one, _ := h.body["oneTimeTransaction"].(map[string]any)
	if pre["priceMicros"] != "3000000000" || pre["currency"] != "NGN" || tax["priceMicros"] != "0" || tax["currency"] != "NGN" ||
		addr["regionCode"] != "NG" || one["externalTransactionToken"] != "ext-tok" || h.body["transactionTime"] != "2026-12-09T12:00:00Z" {
		t.Fatalf("body = %v", h.body)
	}
}

func TestReportExternalAlreadyReportedIsOK(t *testing.T) {
	f := newFake(t)
	f.h = func(w http.ResponseWriter, r *http.Request) bool {
		w.WriteHeader(409)
		_, _ = w.Write([]byte(`{"error":{"code":409,"message":"already exists","status":"ALREADY_EXISTS"}}`))
		return true
	}
	if err := client(f, configured()).ReportExternal(context.Background(), "VSMABC", 300000, time.Now(), "ext-tok"); err != nil {
		t.Fatalf("err = %v", err)
	}
}

func TestRefundExternal(t *testing.T) {
	f := newFake(t)
	if err := client(f, configured()).RefundExternal(context.Background(), "VSM1", time.Now()); err != nil {
		t.Fatal(err)
	}
	h := f.last()
	if h.method != "POST" || h.path != "/androidpublisher/v3/applications/com.vesmo.app/externalTransactions/VSM1:refund" {
		t.Fatalf("hit = %+v", h)
	}
	if _, ok := h.body["fullRefund"]; !ok || h.body["refundTime"] == nil {
		t.Fatalf("body = %v", h.body)
	}
}

func TestListVoidedPaginates(t *testing.T) {
	f := newFake(t)
	f.h = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Query().Get("token") == "" {
			_, _ = w.Write([]byte(`{"voidedPurchases":[{"purchaseToken":"a","orderId":"GPA.a"},{"purchaseToken":"b"}],"tokenPagination":{"nextPageToken":"p2"}}`))
		} else {
			_, _ = w.Write([]byte(`{"voidedPurchases":[{"purchaseToken":"c"}]}`))
		}
		return true
	}
	v, err := client(f, configured()).ListVoided(context.Background(), time.Now().Add(-time.Hour))
	if err != nil || len(v) != 3 || v[0] != (payments.Voided{Token: "a", OrderID: "GPA.a"}) || v[2].Token != "c" {
		t.Fatalf("ListVoided = %+v, %v", v, err)
	}
	if h := f.last(); !strings.Contains(h.query, "startTime=") || h.path != "/androidpublisher/v3/applications/com.vesmo.app/purchases/voidedpurchases" {
		t.Fatalf("hit = %+v", h)
	}
}

func TestPlayNotConfigured(t *testing.T) {
	f := newFake(t)
	if _, err := client(f, mapSecrets{}).GetPurchase(context.Background(), "p", "t"); !errors.Is(err, payments.ErrPlayNotConfigured) {
		t.Fatalf("no service account: %v", err)
	}
	c := client(f, configured())
	c.Package = func(context.Context) (string, error) { return "", nil }
	if err := c.Consume(context.Background(), "p", "t"); !errors.Is(err, payments.ErrPlayNotConfigured) {
		t.Fatalf("no package: %v", err)
	}
	if len(f.hits) != 0 {
		t.Fatal("request made while unconfigured")
	}
}

func TestGetOrder(t *testing.T) {
	f := newFake(t)
	f.h = func(w http.ResponseWriter, r *http.Request) bool {
		_, _ = w.Write([]byte(`{"orderId":"GPA.1","total":{"currencyCode":"EUR","units":"4","nanos":990000000},
			"tax":{"units":"0","nanos":800000000},"developerRevenueInBuyerCurrency":{"units":"3","nanos":560000000}}`))
		return true
	}
	o, err := client(f, configured()).GetOrder(context.Background(), "GPA.1")
	if err != nil || o != (payments.PlayOrder{Currency: "EUR", TotalMicros: 4_990_000, TaxMicros: 800_000, PayoutMicros: 3_560_000}) {
		t.Fatalf("GetOrder = %+v, %v", o, err)
	}
	if h := f.last(); h.method != "GET" || h.path != "/androidpublisher/v3/applications/com.vesmo.app/orders/GPA.1" {
		t.Fatalf("hit = %+v", h)
	}
}
