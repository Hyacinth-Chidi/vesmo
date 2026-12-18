package currency

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/db"
	"vesmo/internal/notify"
)

// StaleAfter is how old a currency's rate may get before the owner is told.
const StaleAfter = 72 * time.Hour

// MaxDailyMoveBP is the largest move from the current rate a feed answer may
// make; anything bigger is treated as a glitch and kept out.
const MaxDailyMoveBP = 2000

// Feed gives the latest rates against USD as decimal strings in major units
// ("1550.12" naira per dollar), keyed by currency code.
type Feed interface {
	Latest(ctx context.Context) (map[string]string, error)
}

// ERAPIFeed reads ExchangeRate-API's open feed
// (https://open.er-api.com/v6/latest/USD), which updates once a day.
type ERAPIFeed struct {
	Client *http.Client
	URL    string
}

// Latest fetches and decodes the feed.
func (f ERAPIFeed) Latest(ctx context.Context) (map[string]string, error) {
	client := f.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("rates feed: %w", err)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("rates feed: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rates feed: status %d", res.StatusCode)
	}
	var body struct {
		Result string                 `json:"result"`
		Rates  map[string]json.Number `json:"rates"`
	}
	dec := json.NewDecoder(res.Body)
	dec.UseNumber()
	if err := dec.Decode(&body); err != nil {
		return nil, fmt.Errorf("rates feed: decode: %w", err)
	}
	if body.Result != "success" {
		return nil, fmt.Errorf("rates feed: result %q", body.Result)
	}
	out := make(map[string]string, len(body.Rates))
	for code, n := range body.Rates {
		out[code] = n.String()
	}
	return out, nil
}

// ParseRateE4 turns a major-unit rate ("129.5" shillings per dollar) into
// minor units per dollar × 10⁴, rounded to the nearest unit.
func ParseRateE4(major string, digits int) (int64, error) {
	r, ok := new(big.Rat).SetString(major)
	if !ok || r.Sign() <= 0 {
		return 0, fmt.Errorf("rate %q: not a positive number", major)
	}
	r.Mul(r, new(big.Rat).SetInt64(pow10(digits)*10_000))
	// Round half up: floor(r + 1/2).
	r.Add(r, big.NewRat(1, 2))
	n := new(big.Int).Quo(r.Num(), r.Denom())
	if !n.IsInt64() || n.Sign() <= 0 {
		return 0, fmt.Errorf("rate %q: out of range", major)
	}
	return n.Int64(), nil
}

// UpdateRates stores the feed's rates. A currency the feed leaves out, a
// zero rate or a move of more than MaxDailyMoveBP keeps the last good rate.
// Afterwards every enabled currency priced from the feed whose rate is older
// than StaleAfter raises an alert; the others close theirs. A feed error is
// returned after that check, so an outage still ends up alerting.
func UpdateRates(ctx context.Context, q db.Querier, f Feed, now time.Time, alert func(key, msg string)) error {
	cs, err := Load(ctx, q)
	if err != nil {
		return err
	}
	rates, feedErr := f.Latest(ctx)
	if feedErr == nil {
		if err := SaveFeedRates(ctx, q, rates, now); err != nil {
			return err
		}
	}
	for code, c := range cs {
		if code == "USD" || feedErr != nil {
			continue
		}
		raw, ok := rates[code]
		if !ok {
			continue
		}
		r, err := ParseRateE4(raw, c.Digits)
		if err != nil {
			continue
		}
		if jumped(c, r) {
			alert("rate-jump:"+code, fmt.Sprintf(
				"The exchange rate for %s moved more than %d%% in a day (to %s per dollar), so Vesmo kept the last good rate. "+
					"If the new rate is real, pin it in Settings → Currencies.", code, MaxDailyMoveBP/100, raw))
			continue
		}
		if _, err := q.Exec(ctx, `UPDATE currencies SET rate_e4 = $2, rate_at = $3, updated_at = now() WHERE code = $1`,
			code, r, now); err != nil {
			return fmt.Errorf("currency: store %s rate: %w", code, err)
		}
		c.RateE4, c.RateAt = r, &now
		cs[code] = c
	}
	if err := SyncNaira(ctx, q); err != nil {
		return err
	}

	for code, c := range cs {
		key := "rate-stale:" + code
		if !c.Stale(now) {
			if err := notify.ResolveKey(ctx, q, key); err != nil {
				return err
			}
			continue
		}
		alert(key, fmt.Sprintf("The %s exchange rate hasn't updated for over %d days. Customers still pay at the last "+
			"good rate. Check it, or pin a rate in Settings → Currencies.", code, int(StaleAfter.Hours())/24))
	}
	if feedErr != nil {
		return feedErr
	}
	return nil
}

// jumped reports whether feed rate r moved more than MaxDailyMoveBP from both
// the last feed rate and the pinned rate. The first feed rate is always taken:
// there is nothing to compare it with, and a pin still sets the prices.
func jumped(c Currency, r int64) bool {
	if c.RateE4 <= 0 || moveBP(c.RateE4, r) <= MaxDailyMoveBP {
		return false
	}
	if p := c.PinnedRateE4; p != nil && *p > 0 && moveBP(*p, r) <= MaxDailyMoveBP {
		return false // the owner pinned a rate the feed now agrees with
	}
	return true
}

func moveBP(from, to int64) int64 {
	d := new(big.Int).Sub(big.NewInt(to), big.NewInt(from))
	d.Abs(d).Mul(d, big.NewInt(10_000))
	return d.Quo(d, big.NewInt(from)).Int64()
}

// RateUpdater runs UpdateRates now and then every Every.
type RateUpdater struct {
	DB    *pgxpool.Pool
	Feed  Feed
	Every time.Duration
	Alert func(ctx context.Context, key, msg string) error
	Now   func() time.Time
	Log   *slog.Logger
}

// Run blocks until ctx ends.
func (u *RateUpdater) Run(ctx context.Context) error {
	tick := func() {
		now := time.Now()
		if u.Now != nil {
			now = u.Now()
		}
		err := UpdateRates(ctx, u.DB, u.Feed, now, func(key, msg string) {
			if err := u.Alert(ctx, key, msg); err != nil {
				u.Log.Error("rates alert failed", "key", key, "err", err)
			}
		})
		if err != nil && !errors.Is(err, context.Canceled) {
			u.Log.Error("exchange rates update failed", "err", err)
			return
		}
		u.Log.Info("exchange rates updated")
	}
	tick()
	t := time.NewTicker(u.Every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			tick()
		}
	}
}
