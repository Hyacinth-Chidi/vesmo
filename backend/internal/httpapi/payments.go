package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"vesmo/internal/payments"
)

type playPrice struct {
	ProductID string `json:"product_id"`
	Kobo      int64  `json:"kobo"`
}

type packJSON struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Credits     int64      `json:"credits"`
	Badge       string     `json:"badge"`
	KorapayKobo int64      `json:"korapay_kobo"`
	Play        *playPrice `json:"play"`
}

func toPackJSON(p payments.Pack) packJSON {
	j := packJSON{ID: p.ID, Name: p.Name, Credits: int64(p.Credits), Badge: p.Badge, KorapayKobo: int64(p.KorapayKobo)}
	if p.PlayProductID != nil && p.PlayKobo != nil {
		j.Play = &playPrice{ProductID: *p.PlayProductID, Kobo: int64(*p.PlayKobo)}
	}
	return j
}

// packs lists the credit packs on sale (public).
func (a *api) packs(w http.ResponseWriter, r *http.Request) {
	list, err := payments.ActivePacks(r.Context(), a.DB)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]packJSON, 0, len(list))
	for _, p := range list {
		out = append(out, toPackJSON(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"packs": out})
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
	var req struct {
		PackID                   int64  `json:"pack_id"`
		ExternalTransactionToken string `json:"external_transaction_token"`
	}
	if !decode(w, r, &req) {
		return
	}
	p, err := a.Payments.StartKorapay(r.Context(), userID(r), req.PackID, "", nil, req.ExternalTransactionToken)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toPaymentJSON(p))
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
