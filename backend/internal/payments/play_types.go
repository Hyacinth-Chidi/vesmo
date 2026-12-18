package payments

import (
	"context"
	"errors"
	"time"

	"vesmo/internal/money"
)

// PlayPurchase is Google Play's view of a one-time product purchase.
type PlayPurchase struct {
	OrderID   string
	State     int // 0 purchased, 1 canceled, 2 pending
	Consumed  bool
	AccountID string // obfuscatedExternalAccountId (the app sets the user's public id)
	Test      bool   // a licence-tester purchase; Google charges nothing
}

// PlayOrder is what Google collected for a Play order, in the buyer's
// currency; amounts are micros (millionths of the major unit).
type PlayOrder struct {
	Currency     string
	TotalMicros  int64 // what the buyer paid, tax included
	TaxMicros    int64
	PayoutMicros int64 // your revenue after Google's fee and tax
}

// Voided is a refunded, revoked or charged-back Play purchase.
type Voided struct{ Token, OrderID string }

// Play is the part of the Google Play Developer API payments use.
type Play interface {
	GetPurchase(ctx context.Context, productID, token string) (PlayPurchase, error)
	Consume(ctx context.Context, productID, token string) error
	ReportExternal(ctx context.Context, id string, amount money.Kobo, at time.Time, extToken string) error
	RefundExternal(ctx context.Context, id string, at time.Time) error
	ListVoided(ctx context.Context, since time.Time) ([]Voided, error)
	GetOrder(ctx context.Context, orderID string) (PlayOrder, error)
}

var (
	ErrPlayNotConfigured = errors.New("payments: google play not configured")
	// ErrPurchaseInvalid means Google does not know the purchase token.
	ErrPurchaseInvalid = errors.New("payments: purchase token not recognised by Google Play")
)
