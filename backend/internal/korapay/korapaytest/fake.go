// Package korapaytest is an in-memory stand-in for Korapay's API.
package korapaytest

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Init is one recorded initialize call.
type Init struct {
	Auth string
	Body map[string]any
}

// Server fakes POST /merchant/api/v1/charges/initialize and
// GET /merchant/api/v1/charges/{reference}.
type Server struct {
	URL string

	mu       sync.Mutex
	inits    []Init
	charges  map[string]string // reference → full response body
	queries  map[string]int
	initFail int // when non-zero, initialize answers this status
}

func NewServer(t *testing.T) *Server {
	s := &Server{charges: map[string]string{}, queries: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	s.mu.Lock()
	defer s.mu.Unlock()
	const prefix = "/merchant/api/v1/charges/"
	switch {
	case r.Method == http.MethodPost && r.URL.Path == prefix+"initialize":
		var body map[string]any
		d := json.NewDecoder(r.Body)
		d.UseNumber()
		_ = d.Decode(&body)
		s.inits = append(s.inits, Init{Auth: r.Header.Get("Authorization"), Body: body})
		if s.initFail != 0 {
			w.WriteHeader(s.initFail)
			_, _ = w.Write([]byte(`{"status":false,"message":"init failed"}`))
			return
		}
		ref, _ := body["reference"].(string)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "message": "Charge created",
			"data": map[string]any{"reference": ref, "checkout_url": "https://checkout.korapay.com/" + ref}})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, prefix):
		ref := strings.TrimPrefix(r.URL.Path, prefix)
		s.queries[ref]++
		body, ok := s.charges[ref]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"status":false,"message":"Charge not found"}`))
			return
		}
		_, _ = w.Write([]byte(body))
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"status":false,"message":"no route"}`))
	}
}

// SetCharge makes a query for ref return {"status":true,"data":data}.
func (s *Server) SetCharge(ref string, data map[string]any) {
	b, _ := json.Marshal(map[string]any{"status": true, "message": "Charge retrieved", "data": data})
	s.SetChargeRaw(ref, string(b))
}

// SetChargeRaw makes a query for ref return body verbatim with status 200.
func (s *Server) SetChargeRaw(ref, body string) {
	s.mu.Lock()
	s.charges[ref] = body
	s.mu.Unlock()
}

// FailInit makes initialize answer status.
func (s *Server) FailInit(status int) {
	s.mu.Lock()
	s.initFail = status
	s.mu.Unlock()
}

// Inits returns the recorded initialize calls.
func (s *Server) Inits() []Init {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Init(nil), s.inits...)
}

// Queries returns how many times ref was queried.
func (s *Server) Queries(ref string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.queries[ref]
}

// Sign returns the webhook signature Korapay would send for data.
func Sign(secret string, data []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(data)
	return hex.EncodeToString(m.Sum(nil))
}
