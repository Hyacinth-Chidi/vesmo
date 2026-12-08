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
	norm := strings.ToLower(strings.TrimSpace(body))
	switch {
	case status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable:
		return ErrRateLimited
	case status == http.StatusUnauthorized:
		return ErrUnauthorized
	case status == http.StatusNotFound:
		return ErrOrderNotFound
	}
	if err, ok := bodyErrors[norm]; ok {
		return err
	}
	if status >= 500 && norm == "" {
		return fmt.Errorf("%w: HTTP %d with empty body", ErrTransport, status)
	}
	return &APIError{Status: status, Body: body}
}
