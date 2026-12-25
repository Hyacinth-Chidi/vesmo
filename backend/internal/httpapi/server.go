// Package httpapi is the customer-facing JSON API used by the Vesmo app.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/admin"
	"vesmo/internal/auth"
	"vesmo/internal/catalog"
	"vesmo/internal/ledger"
	"vesmo/internal/legal"
	"vesmo/internal/logos"
	"vesmo/internal/mail"
	"vesmo/internal/orders"
	"vesmo/internal/payments"
	"vesmo/internal/ratelimit"
	"vesmo/internal/secrets"
)

const maxBody = 64 << 10 // 64 KB

// bodyLimit is maxBody, except for the two admin uploads that are larger by
// design: logos (up to logos.MaxUpload) and legal pages (legal.MaxBody of
// text, plus room for JSON escaping).
func bodyLimit(r *http.Request) int64 {
	p := r.URL.Path
	switch {
	case strings.HasPrefix(p, "/admin/v1/services/") && strings.HasSuffix(p, "/logo"):
		return logos.MaxUpload + 1
	case strings.HasPrefix(p, "/admin/v1/legal/"):
		return 2*legal.MaxBody + 4<<10
	}
	return maxBody
}

type Deps struct {
	Catalog *catalog.Store
	Auth    *auth.Service
	Orders  *orders.Service
	// Payments is optional; payment endpoints answer 503 without it.
	Payments *payments.Service
	DB       *pgxpool.Pool
	Log      *slog.Logger
	// Mail sends support emails; nil sends none.
	Mail mail.Mailer

	// Admin and Secrets power the admin API (/admin/v1); optional.
	Admin   *admin.Service
	Secrets *secrets.Store
	// AdminHost, when set, is the only host name that answers /admin/; on any
	// other name (the public API's) those routes don't exist.
	AdminHost string
	// AdminLimiter limits admin sign-in per IP; nil means 5 burst, one per 12 s.
	AdminLimiter *ratelimit.Limiter

	// AuthLimiter limits the guessable /v1/auth/* routes per client IP (not
	// refresh/logout, whose tokens cannot be guessed); nil means a burst of 20,
	// refilled one every 3 seconds. Mobile carriers share IPs, so keep it loose.
	AuthLimiter *ratelimit.Limiter
}

type api struct{ Deps }

// New returns the HTTP handler for the customer API.
func New(d Deps) http.Handler {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.AuthLimiter == nil {
		d.AuthLimiter = ratelimit.New(3*time.Second, 20)
	}
	if d.AdminLimiter == nil {
		d.AdminLimiter = ratelimit.New(12*time.Second, 5)
	}
	a := &api{d}
	lim := a.limitAuth
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET /v1/catalog/services", a.services)
	mux.HandleFunc("GET /v1/catalog/services/{slug}/countries", a.countries)
	mux.HandleFunc("GET /v1/catalog/countries/{slug}/services", a.countryServices)
	mux.HandleFunc("GET /v1/catalog/export", a.catalogExport)
	mux.HandleFunc("GET /v1/web-config", a.webConfig)

	mux.HandleFunc("GET /v1/packs", a.packs)
	mux.HandleFunc("GET /v1/logos/{slug}", a.logo)
	mux.HandleFunc("GET /v1/legal/{doc}", a.legalDoc)
	mux.HandleFunc("POST /v1/payments/korapay", a.authed(a.startKorapay))
	mux.HandleFunc("POST /v1/payments/play", a.authed(a.playPurchase))
	mux.HandleFunc("GET /v1/payments/korapay/return", a.korapayReturn)
	mux.HandleFunc("GET /v1/payments/{id}", a.authed(a.getPayment))
	mux.HandleFunc("POST /v1/payments/{id}/check", a.authed(a.checkPayment))
	mux.HandleFunc("POST /v1/webhooks/korapay", a.korapayWebhook)
	mux.HandleFunc("POST /v1/webhooks/play", a.playWebhook)

	mux.HandleFunc("POST /v1/auth/register", lim(a.register))
	mux.HandleFunc("POST /v1/auth/login", lim(a.login))
	mux.HandleFunc("POST /v1/auth/google", lim(a.google))
	mux.HandleFunc("POST /v1/auth/refresh", a.refresh)
	mux.HandleFunc("POST /v1/auth/logout", a.logout)
	mux.HandleFunc("POST /v1/auth/forgot-password", lim(a.forgotPassword))
	mux.HandleFunc("POST /v1/auth/reset-password", lim(a.resetPassword))
	mux.HandleFunc("POST /v1/auth/verify-email", lim(a.authed(a.verifyEmail)))
	mux.HandleFunc("POST /v1/me/delete", lim(a.authed(a.deleteAccount)))
	mux.HandleFunc("GET /v1/support/threads", a.authed(a.supportThreads))
	mux.HandleFunc("POST /v1/support/threads", a.authed(a.supportCreate))
	mux.HandleFunc("GET /v1/support/threads/{id}", a.authed(a.supportThread))
	mux.HandleFunc("POST /v1/support/threads/{id}/messages", a.authed(a.supportReply))
	mux.HandleFunc("POST /v1/auth/verify-email/resend", lim(a.authed(a.resendVerification)))

	mux.HandleFunc("GET /v1/me", a.authed(a.me))
	mux.HandleFunc("GET /v1/me/ledger", a.authed(a.ledger))
	mux.HandleFunc("POST /v1/me/push-tokens", a.authed(a.pushToken))

	mux.HandleFunc("POST /v1/orders", a.authed(a.buy))
	mux.HandleFunc("GET /v1/orders", a.authed(a.listOrders))
	mux.HandleFunc("GET /v1/orders/{id}", a.authed(a.getOrder))
	mux.HandleFunc("POST /v1/orders/{id}/cancel", a.authed(a.cancelOrder))
	mux.HandleFunc("POST /v1/orders/{id}/used", a.authed(a.usedOrder))
	mux.HandleFunc("POST /v1/orders/{id}/done", a.authed(a.doneOrder))
	mux.HandleFunc("POST /v1/orders/{id}/problem", a.authed(a.problemOrder))

	a.adminRoutes(mux)

	return a.middleware(mux)
}

// statusWriter records the response status for the access log.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// onAdminHost reports whether the request may use the admin API.
func (a *api) onAdminHost(r *http.Request) bool {
	if a.AdminHost == "" {
		return true
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.EqualFold(host, a.AdminHost)
}

// middleware adds panic recovery, the security headers, the admin host check,
// the body limit and one access-log line per request (method, path, status,
// duration — never bodies or headers).
func (a *api) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		defer func() {
			if p := recover(); p != nil {
				if p == http.ErrAbortHandler {
					panic(p)
				}
				a.Log.ErrorContext(r.Context(), "httpapi: panic", "method", r.Method, "path", r.URL.Path, "panic", p)
				if sw.status == 0 {
					writeError(sw, http.StatusInternalServerError, "internal", "Something went wrong. Please try again.", nil)
				}
			}
			a.Log.InfoContext(r.Context(), "http", "method", r.Method, "path", r.URL.Path,
				"status", sw.status, "duration_ms", time.Since(start).Milliseconds())
		}()
		h := sw.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/admin/") && !a.onAdminHost(r) {
			writeError(sw, http.StatusNotFound, "not_found", "Not found.", nil)
			return
		}
		r.Body = http.MaxBytesReader(sw, r.Body, bodyLimit(r))
		next.ServeHTTP(sw, r)
	})
}

type ctxKey struct{}

// authed requires a valid access token and puts the user id in the context.
func (a *api) authed(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || tok == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Please sign in.", nil)
			return
		}
		claims, err := a.Auth.Authenticate(strings.TrimSpace(tok))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Please sign in again.", nil)
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, claims.UserID)))
	}
}

func userID(r *http.Request) int64 { id, _ := r.Context().Value(ctxKey{}).(int64); return id }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string, extra map[string]any) {
	body := map[string]any{"code": code, "message": message}
	for k, v := range extra {
		body[k] = v
	}
	writeJSON(w, status, map[string]any{"error": body})
}

// decode reads a JSON body into v, answering 400 itself on failure.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "bad_request", "Request too large.", nil)
			return false
		}
		writeError(w, http.StatusBadRequest, "bad_request", "Invalid JSON body.", nil)
		return false
	}
	return true
}

// fail maps a service error to its API error response.
func (a *api) fail(w http.ResponseWriter, r *http.Request, err error) {
	var pc *orders.PriceChangedError
	switch {
	case errors.As(err, &pc):
		writeError(w, http.StatusConflict, "price_changed", "The price has changed.",
			map[string]any{"current_credits": pc.Current})
	case errors.Is(err, ledger.ErrInsufficient):
		var bal int64
		_ = a.DB.QueryRow(r.Context(), `SELECT balance FROM users WHERE id = $1`, userID(r)).Scan(&bal)
		writeError(w, http.StatusPaymentRequired, "insufficient_credits", "Not enough vCredits.",
			map[string]any{"balance": bal})
	case errors.Is(err, auth.ErrEmailTaken):
		writeError(w, http.StatusConflict, "email_taken", "That email is already registered.", nil)
	case errors.Is(err, auth.ErrInvalidEmail):
		writeError(w, http.StatusBadRequest, "bad_request", "Enter a valid email address.", nil)
	case errors.Is(err, auth.ErrWeakPassword):
		writeError(w, http.StatusBadRequest, "weak_password", "Password must be 8 to 72 characters.", nil)
	case errors.Is(err, auth.ErrBadCredentials):
		writeError(w, http.StatusUnauthorized, "bad_credentials", "Wrong email or password.", nil)
	case errors.Is(err, auth.ErrGoogleUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Google sign-in is not available right now.", nil)
	case errors.Is(err, auth.ErrInvalidToken):
		writeError(w, http.StatusUnauthorized, "unauthorized", "Please sign in again.", nil)
	case errors.Is(err, auth.ErrInvalidCode):
		writeError(w, http.StatusBadRequest, "invalid_code", "That code is wrong or has expired.", nil)
	case errors.Is(err, auth.ErrTooManyAttempts):
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "Too many attempts. Try again later.", nil)
	case errors.Is(err, auth.ErrBlocked), errors.Is(err, orders.ErrBlocked):
		writeError(w, http.StatusForbidden, "blocked", "This account is blocked.", nil)
	case errors.Is(err, orders.ErrTooManyActive):
		writeError(w, http.StatusConflict, "too_many_active", "Finish or cancel a number first.", nil)
	case errors.Is(err, orders.ErrNotListed):
		writeError(w, http.StatusNotFound, "not_listed", "That service isn't available for this country.", nil)
	case errors.Is(err, orders.ErrNoNumbers):
		writeError(w, http.StatusConflict, "no_numbers", "No numbers available right now. Try another country.", nil)
	case errors.Is(err, orders.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Temporarily unavailable. Please try again shortly.", nil)
	case errors.Is(err, orders.ErrHasSMS):
		writeError(w, http.StatusConflict, "has_sms", "An SMS has already arrived for this number.", nil)
	case errors.Is(err, orders.ErrCancelCooldown):
		writeError(w, http.StatusTooManyRequests, "cancel_cooldown", "Too many cancellations. Try again later.", nil)
	case errors.Is(err, orders.ErrNotActive):
		writeError(w, http.StatusConflict, "not_active", "That isn't possible for this order now.", nil)
	case errors.Is(err, orders.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Not found.", nil)
	case errors.Is(err, payments.ErrEmailUnverified):
		writeError(w, http.StatusForbidden, "email_unverified", "Verify your email address before buying vCredits.", nil)
	case errors.Is(err, payments.ErrBlocked):
		writeError(w, http.StatusForbidden, "blocked", "This account is blocked.", nil)
	case errors.Is(err, payments.ErrNotFound), errors.Is(err, payments.ErrPackNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Not found.", nil)
	case errors.Is(err, payments.ErrPriceChanged):
		writeError(w, http.StatusConflict, "price_changed", "Prices just updated.", nil)
	case errors.Is(err, payments.ErrCurrencyUnavailable):
		writeError(w, http.StatusUnprocessableEntity, "currency_unavailable", "Top-ups aren't available in your country yet.", nil)
	case errors.Is(err, payments.ErrTooManyStarts):
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "Too many payments started. Try again later.", nil)
	case errors.Is(err, payments.ErrKorapayOffInApp):
		// Older apps show this as a toast, so it must not mention Google Play.
		writeError(w, http.StatusForbidden, "korapay_off", "Korapay isn't available in the app right now.", nil)
	case errors.Is(err, payments.ErrPurchaseMismatch):
		writeError(w, http.StatusForbidden, "purchase_mismatch", "This purchase belongs to another account.", nil)
	case errors.Is(err, payments.ErrPurchaseInvalid):
		writeError(w, http.StatusBadRequest, "purchase_invalid", "Google Play does not recognise this purchase.", nil)
	case errors.Is(err, payments.ErrUnavailable), errors.Is(err, payments.ErrPlayNotConfigured):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Payments are temporarily unavailable. Please try again shortly.", nil)
	case errors.Is(err, orders.ErrBadRequest):
		writeError(w, http.StatusBadRequest, "bad_request", "Invalid request.", nil)
	default:
		a.Log.ErrorContext(r.Context(), "httpapi: internal error", "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong. Please try again.", nil)
	}
}
