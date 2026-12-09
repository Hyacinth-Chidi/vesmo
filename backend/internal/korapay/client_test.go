package korapay_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"vesmo/internal/korapay"
	"vesmo/internal/korapay/korapaytest"
	"vesmo/internal/secrets"
)

func client(fake *korapaytest.Server) *korapay.Client {
	return &korapay.Client{BaseURL: fake.URL, SecretKey: func(context.Context) (string, error) { return "sk_test_x", nil }}
}

func TestInitializeSendsRequest(t *testing.T) {
	fake := korapaytest.NewServer(t)
	url, err := client(fake).Initialize(context.Background(), korapay.InitRequest{
		Reference: "VSM1", Amount: 300000, CustomerName: "Ada", CustomerEmail: "ada@x.com",
		NotificationURL: "https://api.example/v1/webhooks/korapay", RedirectURL: "https://api.example/return", Narration: "Vesmo credits",
	})
	if err != nil || url != "https://checkout.korapay.com/VSM1" {
		t.Fatalf("Initialize = %q, %v", url, err)
	}
	in := fake.Inits()
	if len(in) != 1 || in[0].Auth != "Bearer sk_test_x" {
		t.Fatalf("inits = %+v", in)
	}
	b := in[0].Body
	if amt, ok := b["amount"].(json.Number); !ok || amt.String() != "3000" {
		t.Fatalf("amount = %#v (want JSON number 3000)", b["amount"])
	}
	cust, _ := b["customer"].(map[string]any)
	if b["currency"] != "NGN" || b["reference"] != "VSM1" || cust["email"] != "ada@x.com" || cust["name"] != "Ada" ||
		b["notification_url"] != "https://api.example/v1/webhooks/korapay" || b["redirect_url"] != "https://api.example/return" {
		t.Fatalf("body = %v", b)
	}
}

func TestInitializeFailure(t *testing.T) {
	fake := korapaytest.NewServer(t)
	fake.FailInit(400)
	_, err := client(fake).Initialize(context.Background(), korapay.InitRequest{Reference: "VSM1", Amount: 10000})
	var apiErr *korapay.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 400 || apiErr.Message != "init failed" {
		t.Fatalf("err = %v", err)
	}
}

func TestQueryParsesAmounts(t *testing.T) {
	fake := korapaytest.NewServer(t)
	fake.SetChargeRaw("VSM1", `{"status":true,"data":{"reference":"VSM1","status":"success","amount":"3000.00","amount_paid":"3300","fee":"45.5","currency":"NGN","payment_reference":"KPY-1"}}`)
	fake.SetChargeRaw("VSM2", `{"status":true,"data":{"reference":"VSM2","status":"processing","amount":3000,"currency":"NGN"}}`)
	c, err := client(fake).Query(context.Background(), "VSM1")
	if err != nil || c.Amount != 300000 || c.AmountPaid != 330000 || c.Fee != 4550 || c.Status != "success" ||
		c.Currency != "NGN" || c.PaymentReference != "KPY-1" || c.Reference != "VSM1" {
		t.Fatalf("Query = %+v, %v", c, err)
	}
	c, err = client(fake).Query(context.Background(), "VSM2")
	if err != nil || c.Amount != 300000 || c.AmountPaid != 300000 || c.Fee != 0 {
		t.Fatalf("Query numeric = %+v, %v", c, err)
	}
}

func TestQueryNotFound(t *testing.T) {
	fake := korapaytest.NewServer(t)
	if _, err := client(fake).Query(context.Background(), "nope"); !errors.Is(err, korapay.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestQueryStatusFalse(t *testing.T) {
	fake := korapaytest.NewServer(t)
	fake.SetChargeRaw("VSM1", `{"status":false,"message":"bad"}`)
	var apiErr *korapay.APIError
	if _, err := client(fake).Query(context.Background(), "VSM1"); !errors.As(err, &apiErr) || apiErr.Message != "bad" {
		t.Fatalf("err = %v", err)
	}
}

func TestQueryGarbageIsTransport(t *testing.T) {
	fake := korapaytest.NewServer(t)
	fake.SetChargeRaw("VSM1", `{"status":true,"data":{"status":"success","amount":"3,000"}}`)
	if _, err := client(fake).Query(context.Background(), "VSM1"); !errors.Is(err, korapay.ErrTransport) {
		t.Fatalf("err = %v", err)
	}
}

func TestNoKey(t *testing.T) {
	fake := korapaytest.NewServer(t)
	c := &korapay.Client{BaseURL: fake.URL, SecretKey: func(context.Context) (string, error) { return "", secrets.ErrNotSet }}
	if _, err := c.Query(context.Background(), "VSM1"); !errors.Is(err, korapay.ErrNotConfigured) {
		t.Fatalf("err = %v", err)
	}
	if _, err := c.Initialize(context.Background(), korapay.InitRequest{Reference: "VSM1", Amount: 10000}); !errors.Is(err, korapay.ErrNotConfigured) {
		t.Fatalf("err = %v", err)
	}
	if fake.Queries("VSM1") != 0 || len(fake.Inits()) != 0 {
		t.Fatal("request made without a key")
	}
}

func TestVerifySignature(t *testing.T) {
	data := []byte(`{"reference":"VSM1","status":"success"}`)
	sig := korapaytest.Sign("sk_test_x", data)
	if !korapay.VerifySignature("sk_test_x", data, sig) {
		t.Fatal("valid signature rejected")
	}
	if korapay.VerifySignature("other", data, sig) || korapay.VerifySignature("sk_test_x", []byte(strings.Replace(string(data), "VSM1", "VSM2", 1)), sig) ||
		korapay.VerifySignature("sk_test_x", data, "") || korapay.VerifySignature("", data, korapaytest.Sign("", data)) {
		t.Fatal("bad signature accepted")
	}
}

func TestInitializeMerchantBearsCost(t *testing.T) {
	fake := korapaytest.NewServer(t)
	if _, err := client(fake).Initialize(context.Background(), korapay.InitRequest{Reference: "VSM1", Amount: 300000}); err != nil {
		t.Fatal(err)
	}
	if v := fake.Inits()[0].Body["merchant_bears_cost"]; v != true {
		t.Fatalf("merchant_bears_cost = %v; the customer must pay exactly the pack price", v)
	}
}
