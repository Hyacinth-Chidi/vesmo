package currency

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/dbtest"
)

func feedRate(t *testing.T, pool *pgxpool.Pool, code string) (int64, bool) {
	t.Helper()
	var r int64
	err := pool.QueryRow(context.Background(), `SELECT per_usd_e6 FROM fx_feed_rates WHERE code = $1`, code).Scan(&r)
	if err != nil {
		return 0, false
	}
	return r, true
}

func TestSaveFeedRatesKeepsEveryCurrency(t *testing.T) {
	pool := dbtest.New(t)
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	rates := map[string]string{"EUR": "0.92", "JPY": "155.3", "XYZ": "abc", "BAD": "0"}
	if err := SaveFeedRates(context.Background(), pool, rates, now); err != nil {
		t.Fatal(err)
	}
	for code, want := range map[string]int64{"EUR": 920_000, "JPY": 155_300_000} {
		if got, ok := feedRate(t, pool, code); !ok || got != want {
			t.Errorf("%s = %d (saved %v); want %d", code, got, ok, want)
		}
	}
	for _, code := range []string{"XYZ", "BAD"} {
		if _, ok := feedRate(t, pool, code); ok {
			t.Errorf("%s saved; a rate that isn't a positive number must be skipped", code)
		}
	}
}

func TestMicrosToUSD4(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	if err := SaveFeedRates(ctx, pool, map[string]string{"EUR": "0.92", "NGN": "1386.33"}, now); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		code   string
		micros int64
		want   int64
	}{
		{"EUR", 4_990_000, 54239},     // €4.99 at 0.92 = $5.4239
		{"NGN", 8_200_000_000, 59149}, // ₦8,200 at 1,386.33 = $5.9149
		{"USD", 3_490_000, 34900},
	} {
		if got, err := MicrosToUSD4(ctx, pool, tc.code, tc.micros); err != nil || got != tc.want {
			t.Errorf("%s %d = %d, %v; want %d", tc.code, tc.micros, got, err, tc.want)
		}
	}
	if _, err := MicrosToUSD4(ctx, pool, "XAF", 1_000_000); !errors.Is(err, ErrNoRate) {
		t.Errorf("XAF without a feed rate: err = %v; want ErrNoRate", err)
	}
}

func TestUpdateRatesSavesTheWholeFeed(t *testing.T) {
	pool := dbtest.New(t)
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	feed := fakeFeed{rates: map[string]string{"EUR": "0.92", "NGN": "1550"}}
	var a alerts
	if err := UpdateRates(context.Background(), pool, feed, now, a.alert); err != nil {
		t.Fatal(err)
	}
	for code, want := range map[string]int64{"EUR": 920_000, "NGN": 1_550_000_000} {
		if got, ok := feedRate(t, pool, code); !ok || got != want {
			t.Errorf("feed %s = %d (saved %v); want %d", code, got, ok, want)
		}
	}
	if got, at := rate(t, pool, "NGN"); got != 1_550_000_000 || at == nil || !at.Equal(now) {
		t.Errorf("NGN currency rate = %d at %v; want 1550000000 at %v", got, at, now)
	}
}
