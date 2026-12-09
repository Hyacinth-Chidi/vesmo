package fivesim

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"vesmo/internal/money"
	"vesmo/internal/secrets"
)

// KeyFunc returns the 5SIM API key; called on every /user/* request.
type KeyFunc func(ctx context.Context) (string, error)

const (
	maxBody = 32 << 20
	maxErr  = 512
)

type Client struct {
	BackoffMin, BackoffMax time.Duration
	// UserAgent, when non-empty, is sent as the User-Agent header.
	UserAgent string
	// CallTimeout bounds an ordinary call including its body read (default 30s);
	// StreamTimeout bounds a streamed call (default 5m).
	CallTimeout, StreamTimeout time.Duration

	base    string
	key     KeyFunc
	hc      *http.Client
	mutHC   *http.Client // no connection reuse: see noReuseClient
	limiter *rate.Limiter

	mu        sync.Mutex
	backoff   time.Duration
	coolUntil time.Time
}

func New(baseURL string, key KeyFunc, rps float64, hc *http.Client) *Client {
	if baseURL == "" {
		baseURL = "https://5sim.net/v1"
	}
	if hc == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.ResponseHeaderTimeout = 30 * time.Second
		hc = &http.Client{Transport: tr}
	}
	mutHC := noReuseClient(hc)
	lim := rate.Inf
	if rps > 0 {
		lim = rate.Limit(rps)
	}
	return &Client{
		BackoffMin: 2 * time.Second, BackoffMax: 60 * time.Second,
		CallTimeout: 30 * time.Second, StreamTimeout: 5 * time.Minute,
		base: strings.TrimRight(baseURL, "/"), key: key, hc: hc, mutHC: mutHC,
		limiter: rate.NewLimiter(lim, 5),
	}
}

// noReuseClient returns a client like hc whose transport never reuses
// connections. 5SIM's state-changing calls (buy, cancel, finish, ban) are GETs,
// and Go's transport transparently re-sends a GET when a reused keep-alive
// connection turns out to be dead — which for a buy means paying for two
// numbers. A fresh connection per call removes that retry path. A caller-
// supplied non-*http.Transport RoundTripper cannot be adjusted and is used as is.
func noReuseClient(hc *http.Client) *http.Client {
	var tr *http.Transport
	switch rt := hc.Transport.(type) {
	case nil:
		tr = http.DefaultTransport.(*http.Transport).Clone()
	case *http.Transport:
		tr = rt.Clone()
	default:
		return hc
	}
	tr.DisableKeepAlives = true
	c := *hc
	c.Transport = tr
	return &c
}

// mutating reports whether path is a 5SIM call that changes an order or spends money.
func mutating(path string) bool {
	for _, p := range []string{"/user/buy/", "/user/cancel/", "/user/finish/", "/user/ban/", "/user/reuse/"} {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

func (c *Client) waitCooldown(ctx context.Context) error {
	for {
		c.mu.Lock()
		d := time.Until(c.coolUntil)
		c.mu.Unlock()
		if d <= 0 {
			return nil
		}
		t := time.NewTimer(d)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
}

func (c *Client) onRateLimited() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Now().Before(c.coolUntil) {
		return // already cooling; concurrent failures do not escalate
	}
	if c.backoff == 0 {
		c.backoff = c.BackoffMin
	} else {
		c.backoff = min(c.backoff*2, c.BackoffMax)
	}
	c.coolUntil = time.Now().Add(c.backoff)
}

func (c *Client) onSuccess() {
	c.mu.Lock()
	c.backoff = 0
	c.mu.Unlock()
}

func transport(err error) error { return fmt.Errorf("%w: %w", ErrTransport, err) }

// send performs a GET. On 2xx it returns the response with its body unread
// plus the cancel for the per-call deadline (caller must call it after closing
// the body); on any other status it returns the classified error.
func (c *Client) send(ctx context.Context, user bool, path string, q url.Values, timeout time.Duration) (*http.Response, context.CancelFunc, error) {
	var key string
	if user {
		k, err := c.key(ctx)
		if errors.Is(err, secrets.ErrNotSet) || (err == nil && k == "") {
			return nil, nil, ErrNoAPIKey
		}
		if err != nil {
			return nil, nil, fmt.Errorf("fivesim: reading API key: %w", err)
		}
		key = k
	}
	if err := c.waitCooldown(ctx); err != nil {
		return nil, nil, err
	}
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, nil, err
	}
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	// The deadline starts after cool-down/limiter waits and covers the body read.
	ctx, cancel := context.WithTimeout(ctx, timeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("fivesim: building request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	hc := c.hc
	if mutating(path) {
		hc = c.mutHC
	}
	resp, err := hc.Do(req)
	if err != nil {
		cancel()
		return nil, nil, transport(err)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		c.onSuccess()
		return resp, cancel, nil
	}
	defer cancel()
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, nil, transport(err)
	}
	text := string(body)
	if key != "" {
		text = strings.ReplaceAll(text, key, "[redacted]")
	}
	if len(text) > maxErr {
		text = text[:maxErr]
	}
	err = classify(resp.StatusCode, text)
	if errors.Is(err, ErrRateLimited) {
		c.onRateLimited()
	}
	return nil, nil, err
}

// do performs a GET and returns the whole 2xx body.
func (c *Client) do(ctx context.Context, user bool, path string, q url.Values) ([]byte, error) {
	resp, cancel, err := c.send(ctx, user, path, q, c.CallTimeout)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, transport(err)
	}
	return body, nil
}

type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
	once   sync.Once
}

func (b *cancelBody) Close() (err error) {
	b.once.Do(func() { err = b.ReadCloser.Close(); b.cancel() })
	return err
}

// doStream is the guest-only streaming variant of do: the 2xx body is returned
// unread and the caller must close it (Close is idempotent and releases the
// per-call deadline).
func (c *Client) doStream(ctx context.Context, path string, q url.Values) (io.ReadCloser, error) {
	resp, cancel, err := c.send(ctx, false, path, q, c.StreamTimeout)
	if err != nil {
		return nil, err
	}
	return &cancelBody{ReadCloser: resp.Body, cancel: cancel}, nil
}

func decode(body []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("fivesim: decoding response: %w", err)
	}
	return nil
}

func usd(n json.Number) (money.USD4, error) {
	if n == "" {
		return 0, nil
	}
	return money.ParseUSD4(n.String())
}

func (c *Client) Profile(ctx context.Context) (Profile, error) {
	body, err := c.do(ctx, true, "/user/profile", nil)
	if err != nil {
		return Profile{}, err
	}
	var w struct {
		Balance       json.Number `json:"balance"`
		FrozenBalance json.Number `json:"frozen_balance"`
		Rating        json.Number `json:"rating"`
	}
	if err := decode(body, &w); err != nil {
		return Profile{}, err
	}
	var p Profile
	if p.Balance, err = usd(w.Balance); err != nil {
		return Profile{}, fmt.Errorf("fivesim: balance: %w", err)
	}
	if p.FrozenBalance, err = usd(w.FrozenBalance); err != nil {
		return Profile{}, fmt.Errorf("fivesim: frozen_balance: %w", err)
	}
	if w.Rating != "" {
		f, err := w.Rating.Float64()
		if err != nil {
			return Profile{}, fmt.Errorf("fivesim: rating: %w", err)
		}
		p.Rating = int(f)
	}
	return p, nil
}

func firstKey(m map[string]json.RawMessage) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return ""
	}
	return keys[0]
}

func (c *Client) Countries(ctx context.Context) ([]Country, error) {
	body, err := c.do(ctx, false, "/guest/countries", nil)
	if err != nil {
		return nil, err
	}
	var w map[string]struct {
		ISO    map[string]json.RawMessage `json:"iso"`
		Prefix map[string]json.RawMessage `json:"prefix"`
		TextEn string                     `json:"text_en"`
	}
	if err := decode(body, &w); err != nil {
		return nil, err
	}
	out := make([]Country, 0, len(w))
	for slug, v := range w {
		out = append(out, Country{Slug: slug, Name: v.TextEn, ISO: firstKey(v.ISO), Prefix: firstKey(v.Prefix)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

type wireOrder struct {
	ID        int64       `json:"id"`
	Phone     string      `json:"phone"`
	Operator  string      `json:"operator"`
	Product   string      `json:"product"`
	Country   string      `json:"country"`
	Status    string      `json:"status"`
	Price     json.Number `json:"price"`
	CreatedAt time.Time   `json:"created_at"`
	Expires   time.Time   `json:"expires"`
	SMS       []struct {
		CreatedAt time.Time `json:"created_at"`
		Date      time.Time `json:"date"`
		Sender    string    `json:"sender"`
		Text      string    `json:"text"`
		Code      string    `json:"code"`
	} `json:"sms"`
}

func (w wireOrder) order() (Order, error) {
	price, err := usd(w.Price)
	if err != nil {
		return Order{}, fmt.Errorf("fivesim: order price: %w", err)
	}
	o := Order{ID: w.ID, Phone: w.Phone, Operator: w.Operator, Product: w.Product, Country: w.Country,
		Status: w.Status, Price: price, CreatedAt: w.CreatedAt, Expires: w.Expires}
	for _, s := range w.SMS {
		o.SMS = append(o.SMS, SMS{CreatedAt: s.CreatedAt, Date: s.Date, Sender: s.Sender, Text: s.Text, Code: s.Code})
	}
	return o, nil
}

// orderCall: when mutating, a 2xx means 5SIM acted, so an unparseable body is
// ambiguous (ErrTransport) rather than a definite failure.
func (c *Client) orderCall(ctx context.Context, path string, q url.Values, mutating bool) (Order, error) {
	body, err := c.do(ctx, true, path, q)
	if err != nil {
		return Order{}, err
	}
	if kerr := knownError(string(body)); kerr != nil {
		return Order{}, kerr
	}
	var w wireOrder
	if err := decode(body, &w); err != nil {
		if mutating {
			return Order{}, transport(err)
		}
		return Order{}, err
	}
	o, err := w.order()
	if err != nil && mutating {
		return Order{}, transport(err)
	}
	return o, err
}

// BuyActivation buys a one-time number. maxPrice 0 sends no maxPrice param.
func (c *Client) BuyActivation(ctx context.Context, country, operator, product string, maxPrice money.USD4) (Order, error) {
	var q url.Values
	if maxPrice > 0 {
		q = url.Values{"maxPrice": {money.FormatUSD4(maxPrice)}}
	}
	p := "/user/buy/activation/" + url.PathEscape(country) + "/" + url.PathEscape(operator) + "/" + url.PathEscape(product)
	return c.orderCall(ctx, p, q, true)
}

func (c *Client) action(ctx context.Context, verb string, id int64) (Order, error) {
	return c.orderCall(ctx, "/user/"+verb+"/"+strconv.FormatInt(id, 10), nil, verb != "check")
}

func (c *Client) Check(ctx context.Context, id int64) (Order, error) {
	return c.action(ctx, "check", id)
}
func (c *Client) Finish(ctx context.Context, id int64) (Order, error) {
	return c.action(ctx, "finish", id)
}
func (c *Client) Cancel(ctx context.Context, id int64) (Order, error) {
	return c.action(ctx, "cancel", id)
}
func (c *Client) Ban(ctx context.Context, id int64) (Order, error) { return c.action(ctx, "ban", id) }

func (c *Client) ListOrders(ctx context.Context, limit, offset int) ([]Order, error) {
	q := url.Values{"category": {"activation"}, "limit": {strconv.Itoa(limit)}, "offset": {strconv.Itoa(offset)},
		"order": {"id"}, "reverse": {"true"}}
	body, err := c.do(ctx, true, "/user/orders", q)
	if err != nil {
		return nil, err
	}
	var w struct {
		Data []wireOrder `json:"Data"`
	}
	if err := decode(body, &w); err != nil {
		return nil, err
	}
	out := make([]Order, 0, len(w.Data))
	for _, wo := range w.Data {
		o, err := wo.order()
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}
