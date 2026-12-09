package fivesim_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"vesmo/internal/fivesim"
	"vesmo/internal/fivesim/fivesimtest"
	"vesmo/internal/secrets"
)

const testKey = "sk-test-SECRETKEY-123"

func newClient(s *fivesimtest.Server) *fivesim.Client {
	return fivesim.New(s.URL, func(context.Context) (string, error) { return testKey, nil }, 1000, nil)
}

const docsBuy = `{"id":11631253,"phone":"+447350690992","operator":"vodafone","product":"facebook","price":21,"status":"PENDING","expires":"2018-10-13T08:28:38.809469028Z","sms":null,"created_at":"2018-10-13T08:13:38.809469028Z","forwarding":false,"forwarding_number":"","country":"england"}`

func TestBuyParsesOrder(t *testing.T) {
	s := fivesimtest.NewServer(t)
	s.OnBuy(func(country, operator, product, maxPrice string) (int, string) {
		if country != "england" || operator != "vodafone" || product != "facebook" {
			t.Errorf("bad path parts %s %s %s", country, operator, product)
		}
		return 200, docsBuy
	})
	o, err := newClient(s).BuyActivation(context.Background(), "england", "vodafone", "facebook", 0)
	if err != nil {
		t.Fatal(err)
	}
	if o.ID != 11631253 || o.Phone != "+447350690992" || o.Price != 210000 || o.Status != "PENDING" ||
		o.Country != "england" || o.Operator != "vodafone" || o.Product != "facebook" {
		t.Fatalf("bad order %+v", o)
	}
	if o.Expires.Sub(o.CreatedAt) != 15*time.Minute || len(o.SMS) != 0 {
		t.Fatalf("bad times/sms %+v", o)
	}
}

// A buy is a GET, so Go's transport would silently re-send it when a reused
// keep-alive connection turns out to be dead — buying twice for one order.
// State-changing calls must never be re-sent by the transport.
func TestBuyNotResentOnDroppedConnection(t *testing.T) {
	s := fivesimtest.NewServer(t)
	n := 0
	s.OnBuy(func(_, _, _, _ string) (int, string) {
		n++
		if n == 1 {
			return 200, docsBuy
		}
		return fivesimtest.HangUp, ""
	})
	c := newClient(s)
	if _, err := c.BuyActivation(context.Background(), "england", "any", "facebook", 0); err != nil {
		t.Fatal(err)
	}
	_, err := c.BuyActivation(context.Background(), "england", "any", "facebook", 0)
	if !errors.Is(err, fivesim.ErrTransport) {
		t.Fatalf("want ErrTransport, got %v", err)
	}
	if got := s.Calls("/user/buy/"); got != 2 {
		t.Fatalf("5SIM saw %d buy requests for 2 calls; the transport re-sent a purchase", got)
	}
}

func TestBuyPassesMaxPrice(t *testing.T) {
	s := fivesimtest.NewServer(t)
	var got []string
	s.OnBuy(func(_, _, _, maxPrice string) (int, string) { got = append(got, maxPrice); return 200, docsBuy })
	c := newClient(s)
	if _, err := c.BuyActivation(context.Background(), "england", "any", "facebook", 8517); err != nil {
		t.Fatal(err)
	}
	if _, err := c.BuyActivation(context.Background(), "england", "any", "facebook", 0); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "0.8517" || got[1] != "" {
		t.Fatalf("maxPrice values %q", got)
	}
	q, _ := s.LastRequest("/user/buy/")
	if q.Has("maxPrice") {
		t.Fatal("maxPrice=0 must send no param")
	}
}

func TestErrorMapping(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"nofree", 400, "no free phones", fivesim.ErrNoFreePhones},
		{"nofree newline case", 400, "No free phones\n", fivesim.ErrNoFreePhones},
		{"balance", 400, "not enough user balance", fivesim.ErrNotEnoughBalance},
		{"rating", 400, "not enough rating", fivesim.ErrNotEnoughRating},
		{"hassms", 400, "order has sms", fivesim.ErrOrderHasSMS},
		{"expired", 400, "order expired", fivesim.ErrOrderExpired},
		{"notfound body", 400, "order not found", fivesim.ErrOrderNotFound},
		{"notfound 404", 404, "", fivesim.ErrOrderNotFound},
		{"hosting", 400, "hosting order", fivesim.ErrHostingOrder},
		{"offline", 400, "server offline", fivesim.ErrServerOffline},
		{"401", 401, "", fivesim.ErrUnauthorized},
		{"429", 429, "", fivesim.ErrRateLimited},
		{"503", 503, "busy", fivesim.ErrRateLimited},
		{"502 html", 502, "<html>bad gateway</html>", fivesim.ErrTransport},
		{"504 empty", 504, "", fivesim.ErrTransport},
		{"524 origin timeout", 524, "origin timeout", fivesim.ErrTransport},
		{"500 text", 500, "Internal Server Error", fivesim.ErrTransport},
		{"500 empty", 500, "", fivesim.ErrTransport},
		{"502 empty", 502, "  \n", fivesim.ErrTransport},
		{"500 known body", 500, "no free phones", fivesim.ErrNoFreePhones},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := fivesimtest.NewServer(t)
			s.OnBuy(func(_, _, _, _ string) (int, string) { return tc.status, tc.body })
			c := newClient(s)
			c.BackoffMin = time.Millisecond
			_, err := c.BuyActivation(context.Background(), "c", "o", "p", 0)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v want %v", err, tc.want)
			}
		})
	}

	t.Run("other is APIError", func(t *testing.T) {
		s := fivesimtest.NewServer(t)
		s.OnBuy(func(_, _, _, _ string) (int, string) { return 400, "select country" })
		_, err := newClient(s).BuyActivation(context.Background(), "c", "o", "p", 0)
		var ae *fivesim.APIError
		if !errors.As(err, &ae) || ae.Status != 400 || ae.Body != "select country" {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("action errors", func(t *testing.T) {
		s := fivesimtest.NewServer(t)
		s.OnAction("cancel", func(int64) (int, string) { return 400, "order has sms" })
		_, err := newClient(s).Cancel(context.Background(), 5)
		if !errors.Is(err, fivesim.ErrOrderHasSMS) {
			t.Fatal(err)
		}
	})
}

func TestRateLimitedCooldown(t *testing.T) {
	s := fivesimtest.NewServer(t)
	var n atomic.Int32
	s.OnBuy(func(_, _, _, _ string) (int, string) {
		if n.Add(1) == 1 {
			return 429, ""
		}
		return 200, docsBuy
	})
	c := newClient(s)
	c.BackoffMin = 50 * time.Millisecond
	c.BackoffMax = time.Second
	_, err := c.BuyActivation(context.Background(), "c", "o", "p", 0)
	if !errors.Is(err, fivesim.ErrRateLimited) {
		t.Fatal(err)
	}
	t0 := time.Now()
	if _, err := c.BuyActivation(context.Background(), "c", "o", "p", 0); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(t0); d < 40*time.Millisecond {
		t.Fatalf("second call only waited %v", d)
	}
}

func TestCooldownRespectsContext(t *testing.T) {
	s := fivesimtest.NewServer(t)
	s.OnBuy(func(_, _, _, _ string) (int, string) { return 429, "" })
	c := newClient(s)
	c.BackoffMin = time.Hour
	c.BackoffMax = time.Hour
	_, _ = c.BuyActivation(context.Background(), "c", "o", "p", 0)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	t0 := time.Now()
	_, err := c.Profile(ctx)
	if err == nil || time.Since(t0) > time.Second {
		t.Fatalf("expected prompt ctx error, got %v after %v", err, time.Since(t0))
	}
}

func TestTransportErrorIsAmbiguous(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	c := fivesim.New("http://"+ln.Addr().String(), func(context.Context) (string, error) { return testKey, nil }, 1000, nil)
	_, err = c.Profile(context.Background())
	if !errors.Is(err, fivesim.ErrTransport) {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(err.Error(), testKey) {
		t.Fatal("key leaked")
	}
}

func TestAPIKeyNotInErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{{400, "weird " + testKey}, {400, "no free phones"}, {401, ""}, {429, ""}, {500, ""}, {418, "teapot"}} {
		s := fivesimtest.NewServer(t)
		s.OnBuy(func(_, _, _, _ string) (int, string) { return tc.status, tc.body })
		c := newClient(s)
		c.BackoffMin = time.Millisecond
		_, err := c.BuyActivation(context.Background(), "c", "o", "p", 0)
		if err == nil || strings.Contains(err.Error(), testKey) {
			t.Fatalf("status %d: err %v", tc.status, err)
		}
		var ae *fivesim.APIError
		if errors.As(err, &ae) && strings.Contains(ae.Body, testKey) {
			t.Fatal("key in APIError.Body")
		}
	}
	// closed server: transport error text
	s := fivesimtest.NewServer(t)
	url := s.URL
	s.Close()
	_, err := fivesim.New(url, func(context.Context) (string, error) { return testKey, nil }, 1000, nil).Profile(context.Background())
	if err == nil || strings.Contains(err.Error(), testKey) {
		t.Fatalf("transport err %v", err)
	}
}

func TestNoAPIKey(t *testing.T) {
	s := fivesimtest.NewServer(t)
	s.SetCountries([]fivesim.Country{{Slug: "england", Name: "England", ISO: "gb", Prefix: "+44"}})
	for _, kf := range []fivesim.KeyFunc{
		func(context.Context) (string, error) { return "", secrets.ErrNotSet },
		func(context.Context) (string, error) { return "", nil },
	} {
		c := fivesim.New(s.URL, kf, 1000, nil)
		if _, err := c.Profile(context.Background()); !errors.Is(err, fivesim.ErrNoAPIKey) {
			t.Fatalf("got %v", err)
		}
		cs, err := c.Countries(context.Background())
		if err != nil || len(cs) != 1 || cs[0] != (fivesim.Country{Slug: "england", Name: "England", ISO: "gb", Prefix: "+44"}) {
			t.Fatalf("countries %v %v", cs, err)
		}
	}
	if n := s.Calls("/user/"); n != 0 {
		t.Fatalf("saw %d /user/ calls", n)
	}
}

func TestKeyReadPerCall(t *testing.T) {
	s := fivesimtest.NewServer(t)
	key := "key-one"
	c := fivesim.New(s.URL, func(context.Context) (string, error) { return key, nil }, 1000, nil)
	if _, err := c.Profile(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, h := s.LastRequest("/user/profile")
	if h.Get("Authorization") != "Bearer key-one" {
		t.Fatalf("auth %q", h.Get("Authorization"))
	}
	key = "key-two"
	if _, err := c.Profile(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, h = s.LastRequest("/user/profile")
	if h.Get("Authorization") != "Bearer key-two" {
		t.Fatalf("auth %q", h.Get("Authorization"))
	}
}

func TestUserAgent(t *testing.T) {
	s := fivesimtest.NewServer(t)
	c := newClient(s)
	c.UserAgent = "vesmo-test/1"
	if _, err := c.Countries(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Profile(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/guest/countries", "/user/profile"} {
		if _, h := s.LastRequest(p); h.Get("User-Agent") != "vesmo-test/1" {
			t.Fatalf("%s UA %q", p, h.Get("User-Agent"))
		}
	}
	c.UserAgent = ""
	_, _ = c.Profile(context.Background())
	if _, h := s.LastRequest("/user/profile"); !strings.HasPrefix(h.Get("User-Agent"), "Go-http-client") {
		t.Fatalf("default UA %q", h.Get("User-Agent"))
	}
}

func TestProfileAndCountriesAndOrders(t *testing.T) {
	s := fivesimtest.NewServer(t)
	s.SetProfile(fivesim.Profile{Balance: 12_3456, FrozenBalance: 5000, Rating: 96})
	c := newClient(s)
	p, err := c.Profile(context.Background())
	if err != nil || p.Balance != 123456 || p.FrozenBalance != 5000 || p.Rating != 96 {
		t.Fatalf("%+v %v", p, err)
	}

	// raw 5SIM countries shape with extra keys and several prefixes
	s.SetCountriesRaw(`{"afghanistan":{"iso":{"af":1},"prefix":{"+93":1},"text_en":"Afghanistan","virtual21":{"activation":1}},
	 "usa":{"iso":{"us":1,"ca":1},"prefix":{"+1":1},"text_en":"USA"}}`)
	cs, err := c.Countries(context.Background())
	if err != nil || len(cs) != 2 {
		t.Fatalf("%v %v", cs, err)
	}
	if cs[0] != (fivesim.Country{Slug: "afghanistan", Name: "Afghanistan", ISO: "af", Prefix: "+93"}) ||
		cs[1] != (fivesim.Country{Slug: "usa", Name: "USA", ISO: "ca", Prefix: "+1"}) {
		t.Fatalf("%+v", cs)
	}

	now := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	o := fivesim.Order{ID: 7, Phone: "+1", Operator: "virtual8", Product: "tg", Country: "usa", Status: "RECEIVED",
		Price: 8517, CreatedAt: now, Expires: now.Add(15 * time.Minute),
		SMS: []fivesim.SMS{{CreatedAt: now, Date: now, Sender: "TG", Text: "code 123", Code: "123"}}}
	s.SetOrder(o)
	got, err := c.Check(context.Background(), 7)
	if err != nil || got.Price != 8517 || len(got.SMS) != 1 || got.SMS[0].Code != "123" || !got.CreatedAt.Equal(now) {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := c.Check(context.Background(), 99); !errors.Is(err, fivesim.ErrOrderNotFound) {
		t.Fatal(err)
	}
	s.OnAction("finish", func(id int64) (int, string) { return 200, fivesimtest.OrderJSON(o) })
	if _, err := c.Finish(context.Background(), 7); err != nil {
		t.Fatal(err)
	}

	o2 := o
	o2.ID = 8
	s.SetOrdersList([]fivesim.Order{o, o2})
	l, err := c.ListOrders(context.Background(), 1, 1)
	if err != nil || len(l) != 1 || l[0].ID != 7 {
		t.Fatalf("%+v %v", l, err)
	}
	q, _ := s.LastRequest("/user/orders")
	if q.Get("category") != "activation" || q.Get("limit") != "1" || q.Get("offset") != "1" || q.Get("order") != "id" || q.Get("reverse") != "true" {
		t.Fatalf("query %v", q)
	}
}

func buy200(t *testing.T, body string) error {
	s := fivesimtest.NewServer(t)
	s.OnBuy(func(_, _, _, _ string) (int, string) { return 200, body })
	_, err := newClient(s).BuyActivation(context.Background(), "c", "o", "p", 0)
	return err
}

func TestBuy2xxMalformedPriceIsAmbiguous(t *testing.T) {
	err := buy200(t, strings.Replace(docsBuy, `"price":21`, `"price":98.71000000000001`, 1))
	if !errors.Is(err, fivesim.ErrTransport) {
		t.Fatal(err)
	}
}

func TestBuy2xxNonJSONIsAmbiguous(t *testing.T) {
	if err := buy200(t, "<html>oops"); !errors.Is(err, fivesim.ErrTransport) {
		t.Fatal(err)
	}
}

func TestBuy2xxKnownErrorBody(t *testing.T) {
	if err := buy200(t, "no free phones"); !errors.Is(err, fivesim.ErrNoFreePhones) {
		t.Fatal(err)
	}
}

// Real 5SIM (Phase 0, 2026-12-09): a buy refused by maxPrice answers
// 200 "no free phones, max price" and charges nothing — a definite answer.
func TestBuy2xxNoFreePhonesMaxPrice(t *testing.T) {
	if err := buy200(t, "no free phones, max price"); !errors.Is(err, fivesim.ErrNoFreePhones) {
		t.Fatal(err)
	}
}

func TestCancel2xxGarbageIsAmbiguous(t *testing.T) {
	s := fivesimtest.NewServer(t)
	s.OnAction("cancel", func(int64) (int, string) { return 200, "garbage" })
	if _, err := newClient(s).Cancel(context.Background(), 1); !errors.Is(err, fivesim.ErrTransport) {
		t.Fatal(err)
	}
}

func TestUnknown5xxIsAmbiguousKeepsAPIError(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"502 html", 502, "<html>bad gateway</html>"},
		{"504 empty", 504, ""},
		{"524 origin timeout", 524, "origin timeout"},
		{"500 text", 500, "Internal Server Error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fivesimtest.NewServer(t)
			s.OnBuy(func(_, _, _, _ string) (int, string) { return tc.status, tc.body })
			_, err := newClient(s).BuyActivation(context.Background(), "c", "o", "p", 0)
			if !errors.Is(err, fivesim.ErrTransport) {
				t.Fatalf("got %v", err)
			}
			var ae *fivesim.APIError
			if !errors.As(err, &ae) || ae.Status != tc.status {
				t.Fatalf("APIError not recoverable: %v", err)
			}
			if tc.body != "" && ae.Body != tc.body {
				t.Fatalf("body %q", ae.Body)
			}
		})
	}
}

func TestCheck2xxGarbageIsPlainError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("garbage")) }))
	defer ts.Close()
	c := fivesim.New(ts.URL, func(context.Context) (string, error) { return testKey, nil }, 1000, nil)
	_, err := c.Check(context.Background(), 1)
	if err == nil || errors.Is(err, fivesim.ErrTransport) {
		t.Fatalf("Check must return a plain non-ambiguous error, got %v", err)
	}
}
