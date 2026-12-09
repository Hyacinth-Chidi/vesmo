// Package korapay talks to Korapay's checkout and charge-query API.
// The secret key is never logged or included in errors.
package korapay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"vesmo/internal/money"
	"vesmo/internal/secrets"
)

var (
	ErrNotConfigured = errors.New("korapay: secret key not configured")
	ErrNotFound      = errors.New("korapay: charge not found")
	// ErrTransport: the request may or may not have reached Korapay, or its
	// answer could not be read. Callers retry later.
	ErrTransport = errors.New("korapay: transport error")
)

// APIError is a definite refusal from Korapay.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("korapay: HTTP %d: %s", e.Status, e.Message) }

// Client calls Korapay. BaseURL is e.g. https://api.korapay.com; test and live
// mode follow the key used.
type Client struct {
	BaseURL   string
	SecretKey func(context.Context) (string, error)
	HTTP      *http.Client // nil: a client with a 20 s timeout
}

var defaultHTTP = &http.Client{Timeout: 20 * time.Second}

// InitRequest starts a hosted checkout in NGN.
type InitRequest struct {
	Reference       string
	Amount          money.Kobo
	CustomerName    string
	CustomerEmail   string
	NotificationURL string
	RedirectURL     string
	Narration       string
}

// Charge is the state of a charge as Korapay reports it.
type Charge struct {
	Reference        string
	Status           string // success, failed, processing, pending, expired, ...
	Currency         string
	PaymentReference string
	Amount           money.Kobo
	AmountPaid       money.Kobo
	Fee              money.Kobo
}

func (c *Client) key(ctx context.Context) (string, error) {
	k, err := c.SecretKey(ctx)
	if errors.Is(err, secrets.ErrNotSet) || (err == nil && k == "") {
		return "", ErrNotConfigured
	}
	if err != nil {
		return "", fmt.Errorf("korapay: read key: %w", err)
	}
	return k, nil
}

type envelope struct {
	Status  bool            `json:"status"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// call sends one request and returns the "data" of a successful envelope.
func (c *Client) call(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	k, err := c.key(ctx)
	if err != nil {
		return nil, err
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("korapay: encode: %w", err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.BaseURL, "/")+path, rd)
	if err != nil {
		return nil, fmt.Errorf("korapay: request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+k)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := c.HTTP
	if hc == nil {
		hc = defaultHTTP
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrTransport, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: read: %v", ErrTransport, err)
	}
	var env envelope
	jerr := json.Unmarshal(raw, &env)
	switch {
	case res.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case res.StatusCode >= 500 || res.StatusCode == http.StatusTooManyRequests:
		return nil, fmt.Errorf("%w: HTTP %d", ErrTransport, res.StatusCode)
	case jerr != nil:
		if res.StatusCode >= 400 {
			return nil, &APIError{Status: res.StatusCode, Message: truncate(string(raw), 200)}
		}
		return nil, fmt.Errorf("%w: decode: %v", ErrTransport, jerr)
	case res.StatusCode >= 400 || !env.Status:
		return nil, &APIError{Status: res.StatusCode, Message: env.Message}
	}
	return env.Data, nil
}

// Initialize creates a hosted checkout and returns its URL.
func (c *Client) Initialize(ctx context.Context, r InitRequest) (string, error) {
	amount := strconv.FormatInt(int64(r.Amount)/100, 10)
	if r.Amount%100 != 0 {
		amount = money.FormatNaira(r.Amount)
	}
	body := map[string]any{
		"amount":           json.Number(amount),
		"currency":         "NGN",
		"reference":        r.Reference,
		"narration":        r.Narration,
		"notification_url": r.NotificationURL,
		"redirect_url":     r.RedirectURL,
		"customer":         map[string]string{"name": r.CustomerName, "email": r.CustomerEmail},
		// The customer pays exactly the pack price; Korapay's fee comes out
		// of the settlement. Otherwise amount_paid could include the fee and
		// be credited as an overpayment.
		"merchant_bears_cost": true,
	}
	data, err := c.call(ctx, http.MethodPost, "/merchant/api/v1/charges/initialize", body)
	if err != nil {
		return "", err
	}
	var d struct {
		CheckoutURL string `json:"checkout_url"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.CheckoutURL == "" {
		return "", fmt.Errorf("%w: no checkout_url in response", ErrTransport)
	}
	return d.CheckoutURL, nil
}

// flexNumber accepts a JSON number or a numeric string.
type flexNumber string

func (f *flexNumber) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*f = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexNumber(s)
		return nil
	}
	*f = flexNumber(b)
	return nil
}

func (f flexNumber) kobo() (money.Kobo, error) {
	if f == "" {
		return 0, nil
	}
	return money.ParseNaira(string(f))
}

// Query returns the current state of the charge with our reference.
func (c *Client) Query(ctx context.Context, reference string) (Charge, error) {
	data, err := c.call(ctx, http.MethodGet, "/merchant/api/v1/charges/"+url.PathEscape(reference), nil)
	if err != nil {
		return Charge{}, err
	}
	var d struct {
		Reference        string     `json:"reference"`
		Status           string     `json:"status"`
		Currency         string     `json:"currency"`
		PaymentReference string     `json:"payment_reference"`
		Amount           flexNumber `json:"amount"`
		AmountPaid       flexNumber `json:"amount_paid"`
		Fee              flexNumber `json:"fee"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return Charge{}, fmt.Errorf("%w: decode charge: %v", ErrTransport, err)
	}
	ch := Charge{Reference: d.Reference, Status: strings.ToLower(d.Status), Currency: strings.ToUpper(d.Currency),
		PaymentReference: d.PaymentReference}
	if ch.Amount, err = d.Amount.kobo(); err != nil {
		return Charge{}, fmt.Errorf("%w: amount %q", ErrTransport, d.Amount)
	}
	if ch.Fee, err = d.Fee.kobo(); err != nil {
		return Charge{}, fmt.Errorf("%w: fee %q", ErrTransport, d.Fee)
	}
	ch.AmountPaid = ch.Amount
	if d.AmountPaid != "" {
		if ch.AmountPaid, err = d.AmountPaid.kobo(); err != nil {
			return Charge{}, fmt.Errorf("%w: amount_paid %q", ErrTransport, d.AmountPaid)
		}
	}
	return ch, nil
}

// VerifySignature checks a webhook signature: hex HMAC-SHA256 of the raw
// "data" JSON, keyed with the secret key.
func VerifySignature(secret string, data []byte, signature string) bool {
	if secret == "" || signature == "" {
		return false
	}
	want, err := hex.DecodeString(strings.TrimSpace(signature))
	if err != nil {
		return false
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(data)
	return hmac.Equal(m.Sum(nil), want)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
