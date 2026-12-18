package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"vesmo/internal/currency"
	"vesmo/internal/payments"
)

// playPrice names the pack's Google Play product; Google shows its price.
type playPrice struct {
	ProductID string `json:"product_id"`
}

type packJSON struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Credits int64  `json:"credits"`
	Badge   string `json:"badge"`
	// PriceMinor is in the response's currency; null for a Google Play pack
	// that has no price in it (Google shows the price).
	PriceMinor *int64 `json:"price_minor"`
	// KorapayKobo is today's naira price, for installed apps that predate
	// currencies; 0 when the pack isn't sold in naira.
	KorapayKobo int64      `json:"korapay_kobo"`
	Play        *playPrice `json:"play"`
}

type currencyJSON struct {
	Code   string `json:"code"`
	Symbol string `json:"symbol"`
	Digits int    `json:"digits"`
}

// packs lists the credit packs on sale (public), priced in the currency of
// ?country= (two letters; missing means NG): the country's own currency when
// it's switched on, else US dollars. With neither, currency is null. Packs
// without a price in that currency are left out, except for the app with
// Google Play (?play=1): it also gets Play packs without a price, and whether
// Korapay is on in the app.
func (a *api) packs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	country := strings.TrimSpace(r.URL.Query().Get("country"))
	if country == "" {
		country = "NG"
	}
	play := r.URL.Query().Get("play") == "1"
	cs, err := currency.Load(ctx, a.DB)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	c, priced := currency.ForCountry(country, cs)
	priced = priced && c.Rate() > 0
	out := []packJSON{}
	if priced || play {
		list, err := payments.ActivePacks(ctx, a.DB)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		ngn, ngnOK := cs["NGN"]
		for _, p := range list {
			j := packJSON{ID: p.ID, Name: p.Name, Credits: int64(p.Credits), Badge: p.Badge}
			if p.PlayProductID != nil {
				j.Play = &playPrice{ProductID: *p.PlayProductID}
			}
			if priced {
				price, err := payments.PackPrice(p, c)
				switch {
				case err == nil:
					j.PriceMinor = &price
				case !errors.Is(err, payments.ErrNoPrice) && !errors.Is(err, currency.ErrNoRate):
					a.fail(w, r, err)
					return
				}
			}
			if j.PriceMinor == nil && !(play && j.Play != nil) {
				continue
			}
			if ngnOK && ngn.Enabled {
				if k, err := payments.PackPrice(p, ngn); err == nil {
					j.KorapayKobo = k
				}
			}
			out = append(out, j)
		}
	}
	body := map[string]any{"currency": nil, "packs": out}
	if priced {
		body["currency"] = currencyJSON{Code: c.Code, Symbol: c.Symbol, Digits: c.Digits}
	}
	if play {
		cfg, err := payments.LoadConfig(ctx, a.DB)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		body["korapay_in_app"] = cfg.KorapayInApp
	}
	writeJSON(w, http.StatusOK, body)
}

type paymentJSON struct {
	PaymentID      string  `json:"payment_id"`
	Reference      string  `json:"reference"`
	Provider       string  `json:"provider"`
	Status         string  `json:"status"`
	CreditsGranted *int64  `json:"credits_granted"`
	CheckoutURL    *string `json:"checkout_url,omitempty"`
	CreatedAt      string  `json:"created_at"`
}

func toPaymentJSON(p payments.Payment) paymentJSON {
	j := paymentJSON{PaymentID: p.PublicID.String(), Reference: p.Reference, Provider: p.Provider, Status: p.Status,
		CreatedAt: p.CreatedAt.UTC().Format(time.RFC3339)}
	if p.CreditsGranted != nil {
		c := int64(*p.CreditsGranted)
		j.CreditsGranted = &c
	}
	if p.CheckoutURL != "" && p.Status == "pending" {
		u := p.CheckoutURL
		j.CheckoutURL = &u
	}
	return j
}

func (a *api) paymentsReady(w http.ResponseWriter) bool {
	if a.Payments == nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Payments are not available right now.", nil)
		return false
	}
	return true
}

// startKorapay begins a Korapay checkout for a pack.
func (a *api) startKorapay(w http.ResponseWriter, r *http.Request) {
	if !a.paymentsReady(w) {
		return
	}
	// currency and amount_minor come from GET /v1/packs; apps that predate
	// currencies send neither and pay in naira.
	var req struct {
		PackID                   int64  `json:"pack_id"`
		Currency                 string `json:"currency"`
		AmountMinor              *int64 `json:"amount_minor"`
		ExternalTransactionToken string `json:"external_transaction_token"`
		// Checkout is "popup" on the website (Korapay's own pop-up) and
		// empty or "redirect" in the app (a checkout page).
		Checkout string `json:"checkout"`
	}
	if !decode(w, r, &req) {
		return
	}
	var popup bool
	switch req.Checkout {
	case "", "redirect":
	case "popup":
		popup = true
	default:
		badRequest(w, "Unknown checkout.")
		return
	}
	p, pop, err := a.Payments.StartKorapay(r.Context(), userID(r), req.PackID, req.Currency, req.AmountMinor, req.ExternalTransactionToken, popup)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if pop == nil {
		writeJSON(w, http.StatusCreated, toPaymentJSON(p))
		return
	}
	type customer struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	type popupJSON struct {
		Key             string   `json:"key"`
		Reference       string   `json:"reference"`
		AmountMinor     int64    `json:"amount_minor"`
		Currency        string   `json:"currency"`
		Customer        customer `json:"customer"`
		NotificationURL string   `json:"notification_url"`
	}
	writeJSON(w, http.StatusCreated, struct {
		paymentJSON
		Popup popupJSON `json:"popup"`
	}{toPaymentJSON(p), popupJSON{pop.Key, pop.Reference, pop.AmountMinor, pop.Currency,
		customer{pop.CustomerName, pop.CustomerEmail}, pop.NotificationURL}})
}

func (a *api) paymentAction(w http.ResponseWriter, r *http.Request,
	fn func(ctx context.Context, userID int64, id uuid.UUID) (payments.Payment, error)) {
	if !a.paymentsReady(w) {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "Not found.", nil)
		return
	}
	p, err := fn(r.Context(), userID(r), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toPaymentJSON(p))
}

func (a *api) getPayment(w http.ResponseWriter, r *http.Request) {
	a.paymentAction(w, r, a.Payments.Get)
}

func (a *api) checkPayment(w http.ResponseWriter, r *http.Request) {
	a.paymentAction(w, r, a.Payments.Check)
}

const korapayReturnPage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Vesmo</title>
<style>body{font-family:system-ui,sans-serif;margin:0;display:flex;min-height:100vh;align-items:center;justify-content:center;background:#f6f7f9;color:#1d2430}
main{max-width:22rem;padding:2rem;text-align:center}</style></head>
<body><main><h1>Payment received</h1><p>You can return to Vesmo. Your credits appear as soon as the payment is confirmed.</p></main></body></html>`

// korapayReturn is where Korapay's checkout sends the customer afterwards. It
// changes nothing; the app checks the payment itself.
func (a *api) korapayReturn(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(korapayReturnPage))
}

// korapayWebhook receives Korapay's signed charge notifications.
func (a *api) korapayWebhook(w http.ResponseWriter, r *http.Request) {
	if !a.paymentsReady(w) {
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "bad_request", "Request too large.", nil)
		return
	}
	sig := r.Header.Get("x-korapay-signature")
	if sig == "" {
		sig = r.Header.Get("Kora-Signature")
	}
	switch err := a.Payments.HandleKorapayWebhook(r.Context(), body, sig); {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case errors.Is(err, payments.ErrBadSignature):
		writeError(w, http.StatusUnauthorized, "bad_signature", "Invalid signature.", nil)
	case errors.Is(err, payments.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Not configured.", nil)
	default:
		a.Log.ErrorContext(r.Context(), "httpapi: korapay webhook", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Try again.", nil)
	}
}

// playPurchase verifies a Google Play purchase and credits its pack.
func (a *api) playPurchase(w http.ResponseWriter, r *http.Request) {
	if !a.paymentsReady(w) {
		return
	}
	var req struct {
		ProductID     string `json:"product_id"`
		PurchaseToken string `json:"purchase_token"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.ProductID == "" || req.PurchaseToken == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "product_id and purchase_token are required.", nil)
		return
	}
	p, err := a.Payments.SubmitPlay(r.Context(), userID(r), req.ProductID, req.PurchaseToken)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var bal int64
	if err := a.DB.QueryRow(r.Context(), `SELECT balance FROM users WHERE id = $1`, userID(r)).Scan(&bal); err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		paymentJSON
		Balance int64 `json:"balance"`
	}{toPaymentJSON(p), bal})
}

// playWebhook receives Google Play real-time notifications via Pub/Sub push.
func (a *api) playWebhook(w http.ResponseWriter, r *http.Request) {
	bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || strings.TrimSpace(bearer) == "" {
		writeError(w, http.StatusUnauthorized, "bad_signature", "Missing token.", nil)
		return
	}
	if !a.paymentsReady(w) {
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "bad_request", "Request too large.", nil)
		return
	}
	switch err := a.Payments.HandleRTDN(r.Context(), strings.TrimSpace(bearer), body); {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case errors.Is(err, payments.ErrBadSignature):
		writeError(w, http.StatusUnauthorized, "bad_signature", "Invalid token.", nil)
	case errors.Is(err, payments.ErrUnavailable), errors.Is(err, payments.ErrPlayNotConfigured):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Not configured.", nil)
	default:
		a.Log.ErrorContext(r.Context(), "httpapi: play webhook", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Try again.", nil)
	}
}
