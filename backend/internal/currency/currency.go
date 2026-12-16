// Package currency prices vCredit packs in the currencies Korapay collects:
// one USD price per pack, a daily exchange rate per currency, a safety
// margin, and rounding to tidy amounts. All money is integer minor units.
package currency

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"vesmo/internal/db"
)

// ErrNoRate means a currency has no exchange rate yet, so nothing can be
// priced in it.
var ErrNoRate = errors.New("currency: no exchange rate")

// Currency is one row of the currencies table.
type Currency struct {
	Code    string
	Symbol  string
	Digits  int
	Enabled bool
	// RateE4 is minor units per 1 USD × 10⁴, from the daily feed.
	RateE4 int64
	RateAt *time.Time
	// PinnedRateE4, when set, overrides the feed.
	PinnedRateE4 *int64
	MarginBP     int64
	StepMinor    int64
	MinMinor     int64
}

// Rate is the rate prices use: the pinned one if set, else the feed's.
func (c Currency) Rate() int64 {
	if c.PinnedRateE4 != nil && *c.PinnedRateE4 > 0 {
		return *c.PinnedRateE4
	}
	return c.RateE4
}

// Stale reports whether c is on sale on a feed rate that is missing or older
// than StaleAfter. Pinned rates and dollars never go stale.
func (c Currency) Stale(now time.Time) bool {
	return c.Code != "USD" && c.Enabled && c.PinnedRateE4 == nil && (c.RateAt == nil || now.Sub(*c.RateAt) > StaleAfter)
}

// Style is how amounts in a currency are written.
type Style struct {
	Symbol string
	Digits int
	// Space puts a space between the symbol and the number ("KSh 650").
	Space bool
}

// Styles covers every currency in the currencies table.
var Styles = map[string]Style{
	"NGN": {"₦", 2, false},
	"KES": {"KSh", 2, true},
	"GHS": {"GH₵", 2, true},
	"ZAR": {"R", 2, true},
	"XOF": {"CFA", 0, true},
	"XAF": {"FCFA", 0, true},
	"EGP": {"E£", 2, true},
	"TZS": {"TSh", 2, true},
	"USD": {"$", 2, false},
}

// CountryCurrency maps a country (ISO 3166 alpha-2) to its currency, only
// where Korapay collects in that country. Every other country pays in USD.
var CountryCurrency = map[string]string{
	"NG": "NGN", "KE": "KES", "GH": "GHS", "ZA": "ZAR",
	"CI": "XOF", "CM": "XAF", "EG": "EGP", "TZ": "TZS",
}

// Load reads every currency, keyed by code.
func Load(ctx context.Context, q db.Querier) (map[string]Currency, error) {
	rows, err := q.Query(ctx, `SELECT code, symbol, digits, enabled, rate_e4, rate_at, pinned_rate_e4,
		margin_bp, step_minor, min_minor FROM currencies`)
	if err != nil {
		return nil, fmt.Errorf("currency: load: %w", err)
	}
	defer rows.Close()
	out := map[string]Currency{}
	for rows.Next() {
		var c Currency
		if err := rows.Scan(&c.Code, &c.Symbol, &c.Digits, &c.Enabled, &c.RateE4, &c.RateAt, &c.PinnedRateE4,
			&c.MarginBP, &c.StepMinor, &c.MinMinor); err != nil {
			return nil, fmt.Errorf("currency: load: %w", err)
		}
		out[c.Code] = c
	}
	return out, rows.Err()
}

// ForCountry picks the currency a customer in country pays in: their own if
// Korapay collects it and it's switched on, else USD if that's on.
func ForCountry(country string, cs map[string]Currency) (Currency, bool) {
	if code, ok := CountryCurrency[strings.ToUpper(country)]; ok {
		if c, ok := cs[code]; ok && c.Enabled {
			return c, true
		}
	}
	if c, ok := cs["USD"]; ok && c.Enabled {
		return c, true
	}
	return Currency{}, false
}

// Price converts a USD price to c: rate plus margin, rounded up to c's step,
// never below c's minimum.
func Price(usdCents int64, c Currency) (int64, error) {
	rate := c.Rate()
	if rate <= 0 {
		return 0, ErrNoRate
	}
	// usdCents × rate × (10000 + margin) / (100 cents × 10⁴ scale × 10⁴ bp)
	n := new(big.Int).Mul(big.NewInt(usdCents), big.NewInt(rate))
	n.Mul(n, big.NewInt(10000+c.MarginBP))
	minor := ceilDiv(n, big.NewInt(10_000_000_000))
	if step := c.StepMinor; step > 1 {
		minor = (minor + step - 1) / step * step
	}
	return max(minor, c.MinMinor), nil
}

// ToUSD4 converts minor units at rateE4 to ten-thousandths of a dollar,
// rounding down. A missing rate gives 0.
func ToUSD4(minor, rateE4 int64) int64 {
	if rateE4 <= 0 {
		return 0
	}
	n := new(big.Int).Mul(big.NewInt(minor), big.NewInt(100_000_000))
	return n.Quo(n, big.NewInt(rateE4)).Int64()
}

// FromUSDCents converts US cents to minor units at rateE4, rounding up and
// without the margin.
func FromUSDCents(cents, rateE4 int64) int64 {
	n := new(big.Int).Mul(big.NewInt(cents), big.NewInt(rateE4))
	return ceilDiv(n, big.NewInt(1_000_000))
}

// FormatMajor writes minor units as the major-unit amount Korapay takes:
// "8150", "4.99", "10.50", "3150".
func FormatMajor(minor int64, digits int) string {
	if digits == 0 {
		return fmt.Sprintf("%d", minor)
	}
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	unit := pow10(digits)
	whole, frac := minor/unit, minor%unit
	if frac == 0 {
		return fmt.Sprintf("%s%d", sign, whole)
	}
	return fmt.Sprintf("%s%d.%0*d", sign, whole, digits, frac)
}

// Format writes an amount for people: "₦8,150", "KSh 650", "CFA 3,150",
// "$4.99". Whole amounts drop their decimals.
func Format(minor int64, code string) string {
	st, ok := Styles[code]
	if !ok {
		st = Style{Symbol: code, Digits: 2, Space: true}
	}
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	unit := pow10(st.Digits)
	s := group(minor / unit)
	if frac := minor % unit; frac != 0 {
		s += fmt.Sprintf(".%0*d", st.Digits, frac)
	}
	sep := ""
	if st.Space {
		sep = " "
	}
	return sign + st.Symbol + sep + s
}

func group(n int64) string {
	s := fmt.Sprintf("%d", n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func pow10(d int) int64 {
	u := int64(1)
	for range d {
		u *= 10
	}
	return u
}

func ceilDiv(n, d *big.Int) int64 {
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	if r.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q.Int64()
}

// SyncNaira keeps the settings' naira columns in step with NGN's rate and the
// dollar vCredit value. The previous release and older apps still read them,
// and priced that way they come out the same as the dollar prices.
func SyncNaira(ctx context.Context, q db.Querier) error {
	if _, err := q.Exec(ctx, `
		UPDATE settings s SET fx_kobo_per_usd = n.fx
		FROM (SELECT COALESCE(pinned_rate_e4, NULLIF(rate_e4, 0)) / 10000 AS fx FROM currencies WHERE code = 'NGN') n
		WHERE s.id = 1 AND n.fx > 0`); err != nil {
		return fmt.Errorf("currency: sync naira rate: %w", err)
	}
	if _, err := q.Exec(ctx, `
		UPDATE settings SET credit_value_kobo = GREATEST(1, round(credit_value_usd6::numeric * fx_kobo_per_usd / 1000000))
		WHERE id = 1 AND credit_value_usd6 > 0 AND fx_kobo_per_usd > 0`); err != nil {
		return fmt.Errorf("currency: sync naira credit value: %w", err)
	}
	return nil
}
