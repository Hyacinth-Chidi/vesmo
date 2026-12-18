// Package playstore wraps the Google Play Developer API for payments. The
// service-account key and package name are admin-managed settings.
package playstore

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"google.golang.org/api/androidpublisher/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"

	"vesmo/internal/money"
	"vesmo/internal/payments"
	"vesmo/internal/secrets"
)

// Client implements payments.Play.
type Client struct {
	Secrets payments.SecretGetter
	Package func(context.Context) (string, error)

	// Endpoint and HTTP are for tests: a fake server, no authentication.
	Endpoint string
	HTTP     *http.Client

	mu      sync.Mutex
	svc     *androidpublisher.Service
	svcHash [32]byte
}

var _ payments.Play = (*Client)(nil)

const callTimeout = 20 * time.Second

func (c *Client) service(ctx context.Context) (*androidpublisher.Service, string, error) {
	pkg, err := c.Package(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("playstore: package name: %w", err)
	}
	if pkg == "" {
		return nil, "", fmt.Errorf("%w: package name not set", payments.ErrPlayNotConfigured)
	}
	creds, err := c.Secrets.Get(ctx, secrets.PlayServiceAccount)
	if errors.Is(err, secrets.ErrNotSet) {
		return nil, "", fmt.Errorf("%w: service account not set", payments.ErrPlayNotConfigured)
	}
	if err != nil {
		return nil, "", fmt.Errorf("playstore: service account: %w", err)
	}
	h := sha256.Sum256([]byte(creds))
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.svc != nil && c.svcHash == h {
		return c.svc, pkg, nil
	}
	var opts []option.ClientOption
	if c.Endpoint != "" {
		opts = []option.ClientOption{option.WithEndpoint(c.Endpoint), option.WithoutAuthentication()}
		if c.HTTP != nil {
			opts = append(opts, option.WithHTTPClient(c.HTTP))
		}
	} else {
		if err := secrets.ValidateServiceAccount(creds); err != nil {
			return nil, "", fmt.Errorf("%w: %v", payments.ErrPlayNotConfigured, err)
		}
		opts = []option.ClientOption{option.WithAuthCredentialsJSON(option.ServiceAccount, []byte(creds))}
	}
	// Background: the service outlives this request (token refreshes use it).
	svc, err := androidpublisher.NewService(context.Background(), opts...)
	if err != nil {
		return nil, "", fmt.Errorf("playstore: new service: %w", err)
	}
	c.svc, c.svcHash = svc, h
	return svc, pkg, nil
}

func apiCode(err error) int {
	var ge *googleapi.Error
	if errors.As(err, &ge) {
		return ge.Code
	}
	return 0
}

// GetPurchase reads a one-time product purchase.
func (c *Client) GetPurchase(ctx context.Context, productID, token string) (payments.PlayPurchase, error) {
	svc, pkg, err := c.service(ctx)
	if err != nil {
		return payments.PlayPurchase{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	p, err := svc.Purchases.Products.Get(pkg, productID, token).Context(ctx).Do()
	if err != nil {
		switch apiCode(err) {
		case 400, 404, 410:
			return payments.PlayPurchase{}, fmt.Errorf("%w: %v", payments.ErrPurchaseInvalid, err)
		}
		return payments.PlayPurchase{}, fmt.Errorf("playstore: get purchase: %w", err)
	}
	return payments.PlayPurchase{
		OrderID:   p.OrderId,
		State:     int(p.PurchaseState),
		Consumed:  p.ConsumptionState == 1,
		AccountID: p.ObfuscatedExternalAccountId,
		Test:      p.PurchaseType != nil && *p.PurchaseType == 0,
	}, nil
}

// GetOrder reads what Google collected for a Play order. The service account
// needs Play Console's "View financial data" permission.
func (c *Client) GetOrder(ctx context.Context, orderID string) (payments.PlayOrder, error) {
	svc, pkg, err := c.service(ctx)
	if err != nil {
		return payments.PlayOrder{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	o, err := svc.Orders.Get(pkg, orderID).Context(ctx).Do()
	if err != nil {
		return payments.PlayOrder{}, fmt.Errorf("playstore: get order: %w", err)
	}
	out := payments.PlayOrder{TotalMicros: micros(o.Total), TaxMicros: micros(o.Tax),
		PayoutMicros: micros(o.DeveloperRevenueInBuyerCurrency)}
	if o.Total != nil {
		out.Currency = o.Total.CurrencyCode
	}
	if out.Currency == "" {
		return payments.PlayOrder{}, fmt.Errorf("playstore: order %s has no currency", orderID)
	}
	return out, nil
}

// micros is m in millionths of its major unit; 0 when m is missing.
func micros(m *androidpublisher.Money) int64 {
	if m == nil {
		return 0
	}
	return m.Units*1_000_000 + m.Nanos/1000
}

// Consume marks the purchase consumed so the pack can be bought again.
func (c *Client) Consume(ctx context.Context, productID, token string) error {
	svc, pkg, err := c.service(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := svc.Purchases.Products.Consume(pkg, productID, token).Context(ctx).Do(); err != nil {
		return fmt.Errorf("playstore: consume: %w", err)
	}
	return nil
}

// ReportExternal reports a non-Play (Korapay) purchase made through the
// billing-choice flow. Tax is reported as zero (see plan open item). A report
// Google already has (409) counts as done.
func (c *Client) ReportExternal(ctx context.Context, id string, amount money.Kobo, at time.Time, extToken string) error {
	svc, pkg, err := c.service(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	tx := &androidpublisher.ExternalTransaction{
		OriginalPreTaxAmount: &androidpublisher.Price{Currency: "NGN", PriceMicros: strconv.FormatInt(int64(amount)*10000, 10)},
		OriginalTaxAmount:    &androidpublisher.Price{Currency: "NGN", PriceMicros: "0", ForceSendFields: []string{"PriceMicros"}},
		TransactionTime:      at.UTC().Format(time.RFC3339),
		OneTimeTransaction:   &androidpublisher.OneTimeExternalTransaction{ExternalTransactionToken: extToken},
		UserTaxAddress:       &androidpublisher.ExternalTransactionAddress{RegionCode: "NG"},
	}
	_, err = svc.Externaltransactions.Createexternaltransaction("applications/"+pkg, tx).
		ExternalTransactionId(id).Context(ctx).Do()
	if err != nil && apiCode(err) != http.StatusConflict {
		return fmt.Errorf("playstore: report external transaction: %w", err)
	}
	return nil
}

// RefundExternal reports a full refund of a reported external transaction.
func (c *Client) RefundExternal(ctx context.Context, id string, at time.Time) error {
	svc, pkg, err := c.service(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req := &androidpublisher.RefundExternalTransactionRequest{
		FullRefund: &androidpublisher.FullRefund{},
		RefundTime: at.UTC().Format(time.RFC3339),
	}
	_, err = svc.Externaltransactions.Refundexternaltransaction("applications/"+pkg+"/externalTransactions/"+id, req).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("playstore: refund external transaction: %w", err)
	}
	return nil
}

// ListVoided lists in-app purchases voided since the given time, all pages.
func (c *Client) ListVoided(ctx context.Context, since time.Time) ([]payments.Voided, error) {
	svc, pkg, err := c.service(ctx)
	if err != nil {
		return nil, err
	}
	var out []payments.Voided
	token := ""
	for page := 0; page < 100; page++ {
		cctx, cancel := context.WithTimeout(ctx, callTimeout)
		call := svc.Purchases.Voidedpurchases.List(pkg).StartTime(since.UnixMilli()).Type(0).MaxResults(1000).Context(cctx)
		if token != "" {
			call = call.Token(token)
		}
		res, err := call.Do()
		cancel()
		if err != nil {
			return nil, fmt.Errorf("playstore: list voided: %w", err)
		}
		for _, v := range res.VoidedPurchases {
			out = append(out, payments.Voided{Token: v.PurchaseToken, OrderID: v.OrderId})
		}
		if res.TokenPagination == nil || res.TokenPagination.NextPageToken == "" {
			return out, nil
		}
		token = res.TokenPagination.NextPageToken
	}
	return out, nil
}
