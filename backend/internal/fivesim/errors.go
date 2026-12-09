package fivesim

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var (
	ErrNoFreePhones     = errors.New("fivesim: no free phones")
	ErrNotEnoughBalance = errors.New("fivesim: not enough user balance")
	ErrNotEnoughRating  = errors.New("fivesim: not enough rating")
	ErrOrderHasSMS      = errors.New("fivesim: order has sms")
	ErrOrderExpired     = errors.New("fivesim: order expired")
	ErrOrderNotFound    = errors.New("fivesim: order not found")
	ErrHostingOrder     = errors.New("fivesim: hosting order")
	ErrServerOffline    = errors.New("fivesim: server offline")
	ErrUnauthorized     = errors.New("fivesim: unauthorized")
	ErrNoAPIKey         = errors.New("fivesim: no API key configured")
	ErrRateLimited      = errors.New("fivesim: rate limited")
	// ErrTransport is the ambiguous class: the request may or may not have been processed.
	ErrTransport = errors.New("fivesim: transport error")
)

// APIError is any other non-2xx response.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string { return fmt.Sprintf("fivesim: HTTP %d: %s", e.Status, e.Body) }

var bodyErrors = map[string]error{
	"no free phones":          ErrNoFreePhones,
	"not enough user balance": ErrNotEnoughBalance,
	"not enough rating":       ErrNotEnoughRating,
	"order has sms":           ErrOrderHasSMS,
	"order expired":           ErrOrderExpired,
	"order not found":         ErrOrderNotFound,
	"hosting order":           ErrHostingOrder,
	"server offline":          ErrServerOffline,
}

// classify maps a non-2xx response to an error. body is the raw response text.
func classify(status int, body string) error {
	switch {
	case status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable:
		return ErrRateLimited
	case status == http.StatusUnauthorized:
		return ErrUnauthorized
	case status == http.StatusNotFound:
		return ErrOrderNotFound
	}
	if err := knownError(body); err != nil {
		return err
	}
	if status >= 500 {
		// gateway/CDN pages and bare 5xx: the origin may have acted.
		return fmt.Errorf("%w: %w", ErrTransport, &APIError{Status: status, Body: body})
	}
	return &APIError{Status: status, Body: body}
}

// knownError returns the sentinel for a known 5SIM error body, or nil.
func knownError(body string) error {
	b := strings.ToLower(strings.TrimSpace(body))
	if err := bodyErrors[b]; err != nil {
		return err
	}
	// Real 5SIM qualifies this one, e.g. "no free phones, max price" when the
	// maxPrice cap refuses a buy (Phase 0, 2026-12-09). Nothing is charged.
	if strings.HasPrefix(b, "no free phones") {
		return ErrNoFreePhones
	}
	return nil
}
