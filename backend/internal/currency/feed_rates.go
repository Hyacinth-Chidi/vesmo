package currency

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
)

var codeRe = regexp.MustCompile(`^[A-Z]{3}$`)

// SaveFeedRates keeps the feed's rate for every currency, so a Google Play
// sale in any currency can be valued in dollars. Rates that aren't a
// positive number, and codes that aren't three capital letters, are skipped.
// There is no daily-move guard: these rates only value payouts in reports.
func SaveFeedRates(ctx context.Context, q db.Querier, rates map[string]string, now time.Time) error {
	codes := make([]string, 0, len(rates))
	perUSD := make([]int64, 0, len(rates))
	for code, raw := range rates {
		if !codeRe.MatchString(code) {
			continue
		}
		r, err := ParseRateE4(raw, 2) // two decimals × 10⁴ = per USD × 10⁶
		if err != nil {
			continue
		}
		codes = append(codes, code)
		perUSD = append(perUSD, r)
	}
	if len(codes) == 0 {
		return nil
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO fx_feed_rates (code, per_usd_e6, at)
		SELECT code, per_usd_e6, $3 FROM unnest($1::text[], $2::bigint[]) AS t(code, per_usd_e6)
		ON CONFLICT (code) DO UPDATE SET per_usd_e6 = EXCLUDED.per_usd_e6, at = EXCLUDED.at`, codes, perUSD, now); err != nil {
		return fmt.Errorf("currency: save feed rates: %w", err)
	}
	return nil
}

// MicrosToUSD4 values an amount in millionths of a currency's major unit
// (Google's micros) in ten-thousandths of a dollar, at the feed's latest
// rate, rounded half up. ErrNoRate if the feed never gave that currency.
func MicrosToUSD4(ctx context.Context, q db.Querier, code string, micros int64) (int64, error) {
	if code == "USD" {
		return micros / 100, nil
	}
	var perUSD int64
	err := q.QueryRow(ctx, `SELECT per_usd_e6 FROM fx_feed_rates WHERE code = $1`, code).Scan(&perUSD)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoRate
	}
	if err != nil {
		return 0, fmt.Errorf("currency: feed rate %s: %w", code, err)
	}
	// floor((micros × 10⁴ × 2 + per) ÷ (2 × per)) rounds half up.
	n := new(big.Int).Mul(big.NewInt(micros), big.NewInt(20_000))
	n.Add(n, big.NewInt(perUSD))
	d := big.NewInt(2 * perUSD)
	n.Div(n, d)
	if !n.IsInt64() {
		return 0, fmt.Errorf("currency: %d %s micros: out of range", micros, code)
	}
	return n.Int64(), nil
}
