package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/admin"
	"vesmo/internal/currency"
	"vesmo/internal/db"
	"vesmo/internal/ratelimit"
)

// adminCurrencyRoutes: the currencies customers can pay in.
func (a *api) adminCurrencyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/v1/currencies", a.adminAuthed(a.adminCurrencies))
	mux.HandleFunc("PUT /admin/v1/currencies/{code}", a.adminAuthed(a.adminUpdateCurrency))
}

// rateSource is credited wherever the daily rates are shown, as the free
// feed's terms ask.
var rateSource = map[string]string{"name": "ExchangeRate-API", "url": "https://www.exchangerate-api.com"}

type adminCurrencyJSON struct {
	Code         string     `json:"code"`
	Symbol       string     `json:"symbol"`
	Digits       int        `json:"digits"`
	Enabled      bool       `json:"enabled"`
	RateE4       int64      `json:"rate_e4"` // the feed's; minor units per dollar × 10⁴
	RateAt       *time.Time `json:"rate_at"`
	PinnedRateE4 *int64     `json:"pinned_rate_e4"` // overrides the feed when set
	MarginBP     int64      `json:"margin_bp"`
	StepMinor    int64      `json:"step_minor"`
	MinMinor     int64      `json:"min_minor"`
	Stale        bool       `json:"stale"`
}

func toAdminCurrency(c currency.Currency, now time.Time) adminCurrencyJSON {
	return adminCurrencyJSON{Code: c.Code, Symbol: c.Symbol, Digits: c.Digits, Enabled: c.Enabled, RateE4: c.RateE4,
		RateAt: c.RateAt, PinnedRateE4: c.PinnedRateE4, MarginBP: c.MarginBP, StepMinor: c.StepMinor,
		MinMinor: c.MinMinor, Stale: c.Stale(now)}
}

func (a *api) adminCurrencies(w http.ResponseWriter, r *http.Request) {
	cs, err := currency.Load(r.Context(), a.DB)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	codes := make([]string, 0, len(cs))
	for code := range cs {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	now := time.Now()
	out := make([]adminCurrencyJSON, 0, len(codes))
	for _, code := range codes {
		out = append(out, toAdminCurrency(cs[code], now))
	}
	writeJSON(w, http.StatusOK, map[string]any{"currencies": out, "source": rateSource})
}

var (
	errCurrencyNotFound = errors.New("httpapi: no such currency")
	errCurrencyNoRate   = errors.New("httpapi: currency has no rate")
)

// adminUpdateCurrency changes what the owner controls about one currency.
// Every field is optional; pinned_rate_e4: null clears the pin. A currency
// on sale must keep a rate.
func (a *api) adminUpdateCurrency(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(r.PathValue("code"))
	var in struct {
		Enabled      *bool           `json:"enabled"`
		PinnedRateE4 json.RawMessage `json:"pinned_rate_e4"`
		MarginBP     *int64          `json:"margin_bp"`
		StepMinor    *int64          `json:"step_minor"`
		MinMinor     *int64          `json:"min_minor"`
	}
	if !decodeStrict(w, r, &in) {
		return
	}
	setPin := in.PinnedRateE4 != nil
	var pin *int64
	if setPin && string(in.PinnedRateE4) != "null" {
		var v int64
		if err := json.Unmarshal(in.PinnedRateE4, &v); err != nil || v <= 0 {
			badRequest(w, "A pinned rate must be a positive whole number.")
			return
		}
		pin = &v
	}
	switch {
	case code == "USD" && pin != nil:
		badRequest(w, "The dollar's rate is always 1 and can't be pinned.")
		return
	case in.MarginBP != nil && (*in.MarginBP < 0 || *in.MarginBP > 5000):
		badRequest(w, "The margin must be between 0% and 50%.")
		return
	case in.StepMinor != nil && *in.StepMinor < 1:
		badRequest(w, "The rounding step must be at least 1.")
		return
	case in.MinMinor != nil && *in.MinMinor < 0:
		badRequest(w, "The minimum charge can't be negative.")
		return
	}
	ctx := r.Context()
	var out currency.Currency
	err := db.WithTx(ctx, a.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM currencies WHERE code = $1 FOR UPDATE`, code); err != nil {
			return err
		}
		cs, err := currency.Load(ctx, tx)
		if err != nil {
			return err
		}
		c, ok := cs[code]
		if !ok {
			return errCurrencyNotFound
		}
		if in.Enabled != nil {
			c.Enabled = *in.Enabled
		}
		if setPin {
			c.PinnedRateE4 = pin
		}
		if in.MarginBP != nil {
			c.MarginBP = *in.MarginBP
		}
		if in.StepMinor != nil {
			c.StepMinor = *in.StepMinor
		}
		if in.MinMinor != nil {
			c.MinMinor = *in.MinMinor
		}
		if c.Enabled && c.Rate() <= 0 {
			return errCurrencyNoRate
		}
		if _, err := tx.Exec(ctx, `UPDATE currencies SET enabled=$2, pinned_rate_e4=$3, margin_bp=$4, step_minor=$5,
			min_minor=$6, updated_at=now() WHERE code=$1`, c.Code, c.Enabled, c.PinnedRateE4, c.MarginBP, c.StepMinor,
			c.MinMinor); err != nil {
			return err
		}
		if c.Code == "NGN" { // the previous release still prices from the naira settings
			if err := currency.SyncNaira(ctx, tx); err != nil {
				return err
			}
		}
		out = c
		return admin.Audit(ctx, tx, adminID(r), "currency.update", c.Code, toAdminCurrency(c, time.Now()), ratelimit.ClientIP(r))
	})
	switch {
	case errors.Is(err, errCurrencyNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Not found.", nil)
	case errors.Is(err, errCurrencyNoRate):
		writeError(w, http.StatusBadRequest, "no_rate",
			"This currency has no exchange rate yet. Pin a rate to sell in it now, or wait for the daily update.", nil)
	case err != nil:
		a.fail(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]any{"currency": toAdminCurrency(out, time.Now())})
	}
}
