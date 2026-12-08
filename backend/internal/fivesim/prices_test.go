package fivesim_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"vesmo/internal/fivesim"
	"vesmo/internal/fivesim/fivesimtest"
)

func collect(t *testing.T, js string) (map[string]fivesim.Offer, error) {
	t.Helper()
	got := map[string]fivesim.Offer{}
	err := fivesim.DecodePrices(strings.NewReader(js), func(o fivesim.Offer) error {
		got[o.Country+"/"+o.Product+"/"+o.Operator] = o
		return nil
	})
	return got, err
}

func TestDecodePricesSample(t *testing.T) {
	f, err := os.Open("testdata/prices_sample.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got := map[string]fivesim.Offer{}
	n := 0
	if err := fivesim.DecodePrices(f, func(o fivesim.Offer) error {
		n++
		got[o.Country+"/"+o.Product+"/"+o.Operator] = o
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if n != 8 || len(got) != 8 {
		t.Fatalf("offers = %d (%d distinct), want 8", n, len(got))
	}
	u := got["usa/whatsapp/virtual8"]
	if u.Cost != 8500 || u.Count != 26329 || u.RateBP == nil || *u.RateBP != 2292 {
		t.Errorf("usa/whatsapp/virtual8 = %+v", u)
	}
	if got["nigeria/telegram/virtual34"].RateBP != nil {
		t.Error("absent rate must be nil")
	}
	e := got["england/facebook/vodafone"]
	if e.Cost != 210000 || e.RateBP == nil || *e.RateBP != 9999 {
		t.Errorf("england = %+v", e)
	}
	if z := got["nigeria/whatsapp/virtual2"]; z.RateBP == nil || *z.RateBP != 0 {
		t.Errorf("rate 0 = %+v", z)
	}
	if v := got["usa/whatsapp/virtual28"]; *v.RateBP != 636 {
		t.Errorf("virtual28 = %+v", v)
	}
}

func TestDecodePricesStopsOnCallbackError(t *testing.T) {
	boom := errors.New("boom")
	calls := 0
	err := fivesim.DecodePrices(strings.NewReader(`{"a":{"b":{"c":{"cost":1,"count":1},"d":{"cost":1,"count":1}}}}`),
		func(fivesim.Offer) error { calls++; return boom })
	if !errors.Is(err, boom) || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestDecodePricesRateRounding(t *testing.T) {
	got, err := collect(t, `{"a":{"b":{"x":{"cost":1,"count":1,"rate":0.005},"y":{"cost":1,"count":1,"rate":0.0049},"z":{"cost":1,"count":1,"rate":12.345}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]int32{"a/b/x": 1, "a/b/y": 0, "a/b/z": 1235} {
		if o := got[k]; o.RateBP == nil || *o.RateBP != want {
			t.Errorf("%s = %+v want %d", k, o.RateBP, want)
		}
	}
}

func TestDecodePricesIgnoresUnknownFields(t *testing.T) {
	got, err := collect(t, `{"a":{"b":{"x":{"cost":1,"count":2,"rate1":"s","extra":{"k":[1,{"z":null}]},"flag":true,"n":null}}}}`)
	if err != nil || len(got) != 1 || got["a/b/x"].Count != 2 {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestDecodePricesMissingCostErrors(t *testing.T) {
	for _, js := range []string{
		`{"usa":{"whatsapp":{"v1":{"count":1}}}}`,
		`{"usa":{"whatsapp":{"v1":{"cost":"abc","count":1}}}}`,
	} {
		_, err := collect(t, js)
		if err == nil || !strings.Contains(err.Error(), "usa") || !strings.Contains(err.Error(), "whatsapp") || !strings.Contains(err.Error(), "v1") {
			t.Errorf("%s: err = %v", js, err)
		}
	}
}

func TestDecodePricesMalformed(t *testing.T) {
	if _, err := collect(t, `{"a":{"b":{"x":{"cost":1,"count":1}`); err == nil {
		t.Error("truncated JSON must error")
	}
}

func TestPricesStreamEndToEnd(t *testing.T) {
	s := fivesimtest.NewServer(t)
	s.ServePricesFile("testdata/prices_sample.json")
	var keyCalls atomic.Int32
	c := fivesim.New(s.URL, func(context.Context) (string, error) { keyCalls.Add(1); return testKey, nil }, 1000, nil)
	n := 0
	if err := c.PricesStream(context.Background(), func(fivesim.Offer) error { n++; return nil }); err != nil {
		t.Fatal(err)
	}
	if n != 8 {
		t.Errorf("offers = %d, want 8", n)
	}
	if s.Calls("/user/") != 0 || keyCalls.Load() != 0 {
		t.Errorf("user calls=%d key calls=%d", s.Calls("/user/"), keyCalls.Load())
	}
	if s.Calls("/guest/prices") != 1 {
		t.Errorf("prices calls = %d", s.Calls("/guest/prices"))
	}
}
