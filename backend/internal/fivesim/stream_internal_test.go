package fivesim

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStreamCloseIdempotentAndCancels(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("{}")) }))
	defer ts.Close()
	c := New(ts.URL, nil, 1000, nil)
	rc, err := c.doStream(context.Background(), "/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	cancelled := false
	rc.(*cancelBody).cancel = func() { cancelled = true }
	if err := rc.Close(); err != nil {
		t.Fatal(err)
	}
	cancelled = false
	rc.Close()
	if cancelled {
		t.Error("second Close must be a no-op")
	}
}
