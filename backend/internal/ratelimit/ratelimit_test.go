package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestLimiterBurstThenRefuse(t *testing.T) {
	l := New(time.Minute, 3)
	for i := 0; i < 3; i++ {
		if !l.Allow("a") {
			t.Fatalf("call %d refused", i)
		}
	}
	if l.Allow("a") {
		t.Fatal("4th call allowed")
	}
	if !l.Allow("b") {
		t.Fatal("other key refused")
	}
}

func TestLimiterEvictsIdleKeys(t *testing.T) {
	l := New(time.Millisecond, 1)
	now := time.Now()
	l.now = func() time.Time { return now }
	l.Allow("a")
	now = now.Add(11 * time.Minute)
	l.Allow("b") // triggers a sweep
	l.mu.Lock()
	_, ok := l.m["a"]
	l.mu.Unlock()
	if ok {
		t.Fatal("idle key not evicted")
	}
}

func TestClientIPTrustsRealIPOnlyFromLoopback(t *testing.T) {
	cases := []struct{ remote, header, want string }{
		{"127.0.0.1:5000", "203.0.113.9", "203.0.113.9"},
		{"[::1]:5000", "203.0.113.9", "203.0.113.9"},
		{"198.51.100.7:5000", "203.0.113.9", "198.51.100.7"},
		{"127.0.0.1:5000", "junk", "127.0.0.1"},
		{"127.0.0.1:5000", "", "127.0.0.1"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.header != "" {
			r.Header.Set("X-Real-IP", c.header)
		}
		if got := ClientIP(r); got != c.want {
			t.Errorf("ClientIP(%s, %q) = %q, want %q", c.remote, c.header, got, c.want)
		}
	}
}

func TestRealIPTrustsOnlyTheListedProxies(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	cases := []struct{ remote, header, want string }{
		{"10.0.1.7:5000", "203.0.113.9", "203.0.113.9"},
		{"[::ffff:10.0.1.7]:5000", "203.0.113.9", "203.0.113.9"},
		{"10.0.1.7:5000", "2001:db8::5", "2001:db8::5"},
		{"10.0.1.7:5000", "junk", "10.0.1.7"},
		{"10.0.1.7:5000", "", "10.0.1.7"},
		{"198.51.100.7:5000", "203.0.113.9", "198.51.100.7"},
	}
	for _, c := range cases {
		var got string
		h := RealIP(trusted, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = ClientIP(r) }))
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.header != "" {
			r.Header.Set("X-Real-IP", c.header)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
		if got != c.want {
			t.Errorf("RealIP(%s, %q) = %q, want %q", c.remote, c.header, got, c.want)
		}
	}
}
