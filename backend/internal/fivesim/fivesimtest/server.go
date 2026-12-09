// Package fivesimtest is an in-process fake 5SIM server for tests.
package fivesimtest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"vesmo/internal/fivesim"
	"vesmo/internal/money"
)

type lastReq struct {
	q url.Values
	h http.Header
}

// Server fakes 5SIM. URL is the client base URL (it already ends in /v1);
// Calls/LastRequest take paths relative to it, e.g. "/user/".
type Server struct {
	URL string

	ts *httptest.Server
	mu sync.Mutex

	profile      fivesim.Profile
	buy          func(country, operator, product, maxPrice string) (int, string)
	orders       map[int64]fivesim.Order
	actions      map[string]func(id int64) (int, string)
	list         []fivesim.Order
	pricesFile   string
	countriesRaw string
	calls        map[string]int
	last         map[string]lastReq
}

func NewServer(t *testing.T) *Server {
	s := &Server{orders: map[int64]fivesim.Order{}, actions: map[string]func(int64) (int, string){},
		calls: map[string]int{}, last: map[string]lastReq{}, countriesRaw: "{}"}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/", s.handle)
	s.ts = httptest.NewServer(mux)
	s.URL = s.ts.URL + "/v1"
	t.Cleanup(s.ts.Close)
	return s
}

// Close stops the server early (it is also closed on test cleanup).
func (s *Server) Close() { s.ts.Close() }

// HangUp, returned as the status from an OnBuy callback, makes the fake close
// the connection without writing any response (an ambiguous network failure).
const HangUp = -1

func (s *Server) SetProfile(p fivesim.Profile) { s.mu.Lock(); s.profile = p; s.mu.Unlock() }
func (s *Server) OnBuy(fn func(country, operator, product, maxPrice string) (int, string)) {
	s.mu.Lock()
	s.buy = fn
	s.mu.Unlock()
}
func (s *Server) SetOrder(o fivesim.Order) { s.mu.Lock(); s.orders[o.ID] = o; s.mu.Unlock() }
func (s *Server) OnAction(action string, fn func(id int64) (int, string)) {
	s.mu.Lock()
	s.actions[action] = fn
	s.mu.Unlock()
}
func (s *Server) SetOrdersList(o []fivesim.Order) { s.mu.Lock(); s.list = o; s.mu.Unlock() }
func (s *Server) ServePricesFile(path string)     { s.mu.Lock(); s.pricesFile = path; s.mu.Unlock() }

// SetCountriesRaw serves the given JSON verbatim from /guest/countries.
func (s *Server) SetCountriesRaw(js string) { s.mu.Lock(); s.countriesRaw = js; s.mu.Unlock() }

func (s *Server) SetCountries(cs []fivesim.Country) {
	m := map[string]any{}
	for _, c := range cs {
		m[c.Slug] = map[string]any{"iso": map[string]int{c.ISO: 1}, "prefix": map[string]int{c.Prefix: 1}, "text_en": c.Name}
	}
	b, _ := json.Marshal(m)
	s.SetCountriesRaw(string(b))
}

// Calls counts requests whose path (relative to /v1) starts with pathPrefix.
func (s *Server) Calls(pathPrefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for p, c := range s.calls {
		if strings.HasPrefix(p, pathPrefix) {
			n += c
		}
	}
	return n
}

// LastRequest returns the query and headers of the latest request whose path starts with pathPrefix.
func (s *Server) LastRequest(pathPrefix string) (url.Values, http.Header) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var best string
	for p := range s.last {
		if strings.HasPrefix(p, pathPrefix) && p > best {
			best = p
		}
	}
	r := s.last[best]
	return r.q, r.h
}

type wireSMS struct {
	CreatedAt string `json:"created_at"`
	Date      string `json:"date"`
	Sender    string `json:"sender"`
	Text      string `json:"text"`
	Code      string `json:"code"`
}

func wire(o fivesim.Order) map[string]any {
	var sms any
	if o.SMS != nil {
		l := make([]wireSMS, 0, len(o.SMS))
		for _, m := range o.SMS {
			l = append(l, wireSMS{ts(m.CreatedAt), ts(m.Date), m.Sender, m.Text, m.Code})
		}
		sms = l
	}
	return map[string]any{"id": o.ID, "phone": o.Phone, "operator": o.Operator, "product": o.Product,
		"price": json.Number(money.FormatUSD4(o.Price)), "status": o.Status, "expires": ts(o.Expires),
		"sms": sms, "created_at": ts(o.CreatedAt), "forwarding": false, "forwarding_number": "", "country": o.Country}
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// OrderJSON renders o in 5SIM's wire format.
func OrderJSON(o fivesim.Order) string { b, _ := json.Marshal(wire(o)); return string(b) }

func reply(w http.ResponseWriter, status int, body string) {
	if status == 0 {
		status = 200
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

// hangUp closes the client connection without a response.
func hangUp(w http.ResponseWriter) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		panic("fivesimtest: response writer cannot hijack")
	}
	conn, _, err := hj.Hijack()
	if err != nil {
		panic("fivesimtest: hijack: " + err.Error())
	}
	_ = conn.Close()
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v1")
	s.mu.Lock()
	s.calls[path]++
	s.last[path] = lastReq{r.URL.Query(), r.Header.Clone()}
	// copy state under lock; callbacks run outside it
	profile, buy, countries, pricesFile := s.profile, s.buy, s.countriesRaw, s.pricesFile
	s.mu.Unlock()

	parts := strings.Split(strings.Trim(path, "/"), "/")
	switch {
	case path == "/guest/countries":
		reply(w, 200, countries)
	case path == "/guest/prices":
		b, err := os.ReadFile(pricesFile)
		if err != nil {
			reply(w, 500, "no prices file")
			return
		}
		reply(w, 200, string(b))
	case path == "/user/profile":
		b, _ := json.Marshal(map[string]any{"balance": json.Number(money.FormatUSD4(profile.Balance)),
			"frozen_balance": json.Number(money.FormatUSD4(profile.FrozenBalance)), "rating": profile.Rating})
		reply(w, 200, string(b))
	case len(parts) == 6 && parts[0] == "user" && parts[1] == "buy" && parts[2] == "activation":
		if buy == nil {
			reply(w, 500, "")
			return
		}
		st, body := buy(parts[3], parts[4], parts[5], r.URL.Query().Get("maxPrice"))
		if st == HangUp {
			hangUp(w)
			return
		}
		reply(w, st, body)
	case path == "/user/orders":
		s.serveList(w, r)
	case len(parts) == 3 && parts[0] == "user":
		s.serveOrderOp(w, parts[1], parts[2])
	default:
		reply(w, 404, "not found")
	}
}

func (s *Server) serveOrderOp(w http.ResponseWriter, verb, idStr string) {
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		reply(w, 400, "bad id")
		return
	}
	s.mu.Lock()
	o, ok := s.orders[id]
	fn := s.actions[verb]
	s.mu.Unlock()
	switch {
	case fn != nil: // an OnAction callback overrides every verb, including check
		st, body := fn(id)
		reply(w, st, body)
	case verb == "check":
		if !ok {
			reply(w, 404, "order not found")
			return
		}
		reply(w, 200, OrderJSON(o))
	default:
		reply(w, 404, "order not found")
	}
}

func (s *Server) serveList(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	all := append([]fivesim.Order(nil), s.list...)
	s.mu.Unlock()
	sort.SliceStable(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	if r.URL.Query().Get("reverse") == "true" {
		for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
			all[i], all[j] = all[j], all[i]
		}
	}
	total := len(all)
	// Note: ordering by id ascending/descending; the test lists are tiny.
	off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if off > len(all) {
		off = len(all)
	}
	all = all[off:]
	if lim, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && lim >= 0 && lim < len(all) {
		all = all[:lim]
	}
	data := make([]map[string]any, 0, len(all))
	for _, o := range all {
		data = append(data, wire(o))
	}
	b, _ := json.Marshal(map[string]any{"Data": data, "ProductNames": []string{}, "Statuses": []string{}, "Total": total})
	reply(w, 200, string(b))
}
