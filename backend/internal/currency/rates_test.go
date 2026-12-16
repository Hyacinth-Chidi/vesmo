package currency

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/dbtest"
)

type fakeFeed struct {
	rates map[string]string
	err   error
}

func (f fakeFeed) Latest(context.Context) (map[string]string, error) { return f.rates, f.err }

type alerts struct {
	raised []string
}

func (a *alerts) alert(key, _ string) { a.raised = append(a.raised, key) }

func (a *alerts) has(key string) bool {
	for _, k := range a.raised {
		if k == key {
			return true
		}
	}
	return false
}

func rate(t *testing.T, pool *pgxpool.Pool, code string) (int64, *time.Time) {
	t.Helper()
	var r int64
	var at *time.Time
	if err := pool.QueryRow(context.Background(), `SELECT rate_e4, rate_at FROM currencies WHERE code = $1`, code).Scan(&r, &at); err != nil {
		t.Fatal(err)
	}
	return r, at
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func TestParseRateE4(t *testing.T) {
	for _, tc := range []struct {
		major  string
		digits int
		want   int64
	}{
		{"1550.12", 2, 1_550_120_000}, {"600", 0, 6_000_000}, {"129.5", 2, 129_500_000},
		{"1550.123456789", 2, 1_550_123_457},
	} {
		got, err := ParseRateE4(tc.major, tc.digits)
		if err != nil || got != tc.want {
			t.Errorf("ParseRateE4(%q, %d) = %d, %v; want %d", tc.major, tc.digits, got, err, tc.want)
		}
	}
	for _, bad := range []string{"0", "-5", "", "abc"} {
		if _, err := ParseRateE4(bad, 2); err == nil {
			t.Errorf("ParseRateE4(%q) accepted", bad)
		}
	}
}

func TestUpdateRatesStoresRates(t *testing.T) {
	pool := dbtest.New(t)
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	feed := fakeFeed{rates: map[string]string{"NGN": "1550", "KES": "129.5", "XOF": "600", "USD": "1"}}
	var a alerts
	if err := UpdateRates(context.Background(), pool, feed, now, a.alert); err != nil {
		t.Fatal(err)
	}
	for code, want := range map[string]int64{"NGN": 1_550_000_000, "KES": 129_500_000, "XOF": 6_000_000} {
		got, at := rate(t, pool, code)
		if got != want || at == nil || !at.Equal(now) {
			t.Errorf("%s = %d at %v; want %d at %v", code, got, at, want, now)
		}
	}
	if got, _ := rate(t, pool, "USD"); got != 1_000_000 {
		t.Errorf("USD = %d; want it untouched", got)
	}
}

func TestUpdateRatesKeepsLastGoodRate(t *testing.T) {
	pool := dbtest.New(t)
	then := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	exec(t, pool, `UPDATE currencies SET rate_e4 = 1_550_000_000, rate_at = $1 WHERE code = 'NGN'`, then)
	exec(t, pool, `UPDATE currencies SET rate_e4 = 129_500_000, rate_at = $1 WHERE code = 'KES'`, then)
	exec(t, pool, `UPDATE currencies SET rate_e4 = 1_200_000, rate_at = $1 WHERE code = 'GHS'`, then)
	exec(t, pool, `UPDATE currencies SET pinned_rate_e4 = NULL`)

	now := then.Add(24 * time.Hour)
	// KES missing, GHS zero, NGN jumps 29%, ZAR fine.
	feed := fakeFeed{rates: map[string]string{"NGN": "2000", "GHS": "0", "ZAR": "18.2"}}
	var a alerts
	if err := UpdateRates(context.Background(), pool, feed, now, a.alert); err != nil {
		t.Fatal(err)
	}
	for code, want := range map[string]int64{"NGN": 1_550_000_000, "KES": 129_500_000, "GHS": 1_200_000} {
		if got, at := rate(t, pool, code); got != want || !at.Equal(then) {
			t.Errorf("%s = %d at %v; want the last good rate %d", code, got, at, want)
		}
	}
	if got, _ := rate(t, pool, "ZAR"); got != 18_200_000 {
		t.Errorf("ZAR = %d; want 18200000", got)
	}
	if !a.has("rate-jump:NGN") {
		t.Errorf("alerts %v; want rate-jump:NGN", a.raised)
	}
}

func TestUpdateRatesJumpChecksAgainstPinnedRate(t *testing.T) {
	pool := dbtest.New(t)
	// The owner pinned the new rate after a devaluation: the feed agrees with
	// the pin, so it's stored even though it's far from the old feed rate.
	exec(t, pool, `UPDATE currencies SET rate_e4 = 1_550_000_000, pinned_rate_e4 = 2_000_000_000 WHERE code = 'NGN'`)
	var a alerts
	if err := UpdateRates(context.Background(), pool, fakeFeed{rates: map[string]string{"NGN": "2010"}}, time.Now(), a.alert); err != nil {
		t.Fatal(err)
	}
	if got, _ := rate(t, pool, "NGN"); got != 2_010_000_000 {
		t.Errorf("NGN = %d; want 2010000000", got)
	}
}

// At switch-over the naira rate is pinned to the old setting and has no feed
// rate yet. A pin far from the market must not make the feed look like a jump
// every day: the feed is checked against its own last rate (or the pin).
func TestUpdateRatesPinFarFromMarketStillTracksTheFeed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup string
	}{
		{"no feed rate yet", `UPDATE currencies SET rate_e4 = 0, rate_at = NULL, pinned_rate_e4 = 1_200_000_000 WHERE code = 'NGN'`},
		{"feed steady, pin far off", `UPDATE currencies SET rate_e4 = 1_540_000_000, pinned_rate_e4 = 1_200_000_000 WHERE code = 'NGN'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := dbtest.New(t)
			exec(t, pool, tc.setup)
			var a alerts
			if err := UpdateRates(context.Background(), pool, fakeFeed{rates: map[string]string{"NGN": "1550"}}, time.Now(), a.alert); err != nil {
				t.Fatal(err)
			}
			if got, _ := rate(t, pool, "NGN"); got != 1_550_000_000 {
				t.Errorf("NGN feed rate = %d; want 1550000000", got)
			}
			if a.has("rate-jump:NGN") {
				t.Error("a steady feed was reported as a jump because of the pin")
			}
		})
	}
}

func TestStaleRateAlerts(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	old := now.Add(-4 * 24 * time.Hour)
	for _, tc := range []struct {
		name  string
		setup string
		stale bool
	}{
		{"enabled and old", `UPDATE currencies SET enabled = true, rate_e4 = 129_500_000, rate_at = $1 WHERE code = 'KES'`, true},
		{"never fetched", `UPDATE currencies SET enabled = true, rate_at = NULL WHERE code = 'KES' AND $1::timestamptz IS NOT NULL`, true},
		{"pinned", `UPDATE currencies SET enabled = true, rate_at = $1, pinned_rate_e4 = 130_000_000 WHERE code = 'KES'`, false},
		{"switched off", `UPDATE currencies SET enabled = false, rate_at = $1 WHERE code = 'KES'`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := dbtest.New(t)
			exec(t, pool, tc.setup, old)
			var a alerts
			// The feed is down, so nothing gets fresher.
			_ = UpdateRates(context.Background(), pool, fakeFeed{err: errors.New("down")}, now, a.alert)
			if a.has("rate-stale:KES") != tc.stale {
				t.Errorf("alerts %v; stale KES alert want %v", a.raised, tc.stale)
			}
		})
	}
}

func TestUpdateRatesReportsFeedError(t *testing.T) {
	pool := dbtest.New(t)
	var a alerts
	if err := UpdateRates(context.Background(), pool, fakeFeed{err: errors.New("down")}, time.Now(), a.alert); err == nil {
		t.Fatal("feed error swallowed")
	}
}

func TestStaleAlertClosesWhenFresh(t *testing.T) {
	pool := dbtest.New(t)
	exec(t, pool, `INSERT INTO alerts (key, message) VALUES ('rate-stale:NGN', 'old')`)
	exec(t, pool, `UPDATE currencies SET pinned_rate_e4 = NULL`)
	var a alerts
	if err := UpdateRates(context.Background(), pool, fakeFeed{rates: map[string]string{"NGN": "1550"}}, time.Now(), a.alert); err != nil {
		t.Fatal(err)
	}
	var open int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM alerts WHERE key = 'rate-stale:NGN' AND resolved_at IS NULL`).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if open != 0 {
		t.Fatal("stale alert still open after a fresh rate")
	}
}

func TestERAPIFeed(t *testing.T) {
	body := `{"result":"success","rates":{"USD":1,"NGN":1550.12,"KES":129.5}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	got, err := ERAPIFeed{URL: srv.URL}.Latest(context.Background())
	if err != nil || got["NGN"] != "1550.12" || got["KES"] != "129.5" {
		t.Fatalf("Latest = %v, %v", got, err)
	}

	body = `{"result":"error","error-type":"unknown"}`
	if _, err := (ERAPIFeed{URL: srv.URL}).Latest(context.Background()); err == nil {
		t.Fatal("error result accepted")
	}
}

func TestSyncNaira(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	read := func() (fx, cv int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT fx_kobo_per_usd, credit_value_kobo FROM settings`).Scan(&fx, &cv); err != nil {
			t.Fatal(err)
		}
		return fx, cv
	}
	// No naira rate yet: the stored one stays, the credit value follows it.
	exec(t, pool, `UPDATE settings SET fx_kobo_per_usd = 150000, credit_value_kobo = 550, credit_value_usd6 = 3000`)
	exec(t, pool, `UPDATE currencies SET pinned_rate_e4 = NULL, rate_e4 = 0 WHERE code = 'NGN'`)
	if err := SyncNaira(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if fx, cv := read(); fx != 150000 || cv != 450 {
		t.Fatalf("fx %d cv %d; want 150000 450", fx, cv)
	}
	// With a naira rate, both follow it.
	exec(t, pool, `UPDATE currencies SET pinned_rate_e4 = 1_550_000_000 WHERE code = 'NGN'`)
	if err := SyncNaira(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if fx, cv := read(); fx != 155000 || cv != 465 {
		t.Fatalf("fx %d cv %d; want 155000 465", fx, cv)
	}
}

func TestUpdateRatesSyncsNairaSettings(t *testing.T) {
	pool := dbtest.New(t)
	exec(t, pool, `UPDATE settings SET fx_kobo_per_usd = 150000, credit_value_usd6 = 3000`)
	exec(t, pool, `UPDATE currencies SET pinned_rate_e4 = NULL WHERE code = 'NGN'`)
	var a alerts
	if err := UpdateRates(context.Background(), pool, fakeFeed{rates: map[string]string{"NGN": "1550"}}, time.Now(), a.alert); err != nil {
		t.Fatal(err)
	}
	var fx int64
	if err := pool.QueryRow(context.Background(), `SELECT fx_kobo_per_usd FROM settings`).Scan(&fx); err != nil || fx != 155000 {
		t.Fatalf("fx = %d, %v; want 155000", fx, err)
	}
}
