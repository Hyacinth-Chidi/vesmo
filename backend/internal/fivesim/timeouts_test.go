package fivesim_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"vesmo/internal/fivesim"
)

func newTimeoutClient(url string) *fivesim.Client {
	c := fivesim.New(url, func(context.Context) (string, error) { return testKey, nil }, 1000, nil)
	c.CallTimeout = 50 * time.Millisecond
	c.StreamTimeout = 2 * time.Second
	return c
}

func TestStreamOutlivesShortCallTimeout(t *testing.T) {
	data, err := os.ReadFile("testdata/prices_sample.json")
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		third := len(data) / 3
		for i := 0; i < 3; i++ {
			end := (i + 1) * third
			if i == 2 {
				end = len(data)
			}
			w.Write(data[i*third : end])
			w.(http.Flusher).Flush()
			time.Sleep(100 * time.Millisecond)
		}
	}))
	defer ts.Close()
	n := 0
	if err := newTimeoutClient(ts.URL).PricesStream(context.Background(), func(fivesim.Offer) error { n++; return nil }); err != nil {
		t.Fatal(err)
	}
	if n != 8 {
		t.Errorf("offers = %d, want 8", n)
	}
}

func TestCallTimeoutAppliesToBody(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "20")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		time.Sleep(300 * time.Millisecond)
		w.Write([]byte(`{"balance":1}         `[:20]))
	}))
	defer ts.Close()
	start := time.Now()
	_, err := newTimeoutClient(ts.URL).Profile(context.Background())
	if err == nil {
		t.Fatal("expected deadline error")
	}
	if time.Since(start) > 250*time.Millisecond {
		t.Errorf("took %v, deadline not applied to body", time.Since(start))
	}
}

func TestStreamTimeoutCutsStalledStream(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"a":`))
		w.(http.Flusher).Flush()
		time.Sleep(500 * time.Millisecond)
	}))
	defer ts.Close()
	c := newTimeoutClient(ts.URL)
	c.StreamTimeout = 100 * time.Millisecond
	err := c.PricesStream(context.Background(), func(fivesim.Offer) error { return nil })
	if err == nil {
		t.Fatal("expected error")
	}
}
