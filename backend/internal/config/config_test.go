package config

import (
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func valid() map[string]string {
	return map[string]string{
		"DATABASE_URL":            "postgres://x",
		"JWT_SECRET":              strings.Repeat("j", 32),
		"SETTINGS_ENCRYPTION_KEY": "a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U=",
	}
}

func TestDefaults(t *testing.T) {
	c, err := LoadFrom(env(valid()))
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTPAddr != "127.0.0.1:8080" || c.FiveSimBaseURL != "https://5sim.net/v1" || c.FiveSimRPS != 20 ||
		c.CatalogRefresh != 10*time.Minute || c.PollInterval != 4*time.Second || c.RecoverEvery != time.Minute ||
		c.ReconcileEvery != 15*time.Minute || c.BalanceCheckEvery != 5*time.Minute || c.LedgerCheckEvery != 24*time.Hour ||
		c.CurrencyRefresh != 24*time.Hour {
		t.Fatalf("defaults %+v", c)
	}
	if err := c.RequireServe(); err != nil {
		t.Fatal(err)
	}
}

func TestDatabaseURLRequired(t *testing.T) {
	m := valid()
	delete(m, "DATABASE_URL")
	if _, err := LoadFrom(env(m)); err == nil {
		t.Fatal("want error")
	}
}

func TestServeRequiresSecrets(t *testing.T) {
	for _, tc := range []struct{ key, val string }{
		{"JWT_SECRET", ""},
		{"JWT_SECRET", "short"},
		{"SETTINGS_ENCRYPTION_KEY", ""},
	} {
		m := valid()
		m[tc.key] = tc.val
		c, err := LoadFrom(env(m))
		if err != nil {
			t.Fatal(err) // only serve needs them
		}
		if c.RequireServe() == nil {
			t.Fatalf("%s=%q accepted", tc.key, tc.val)
		}
	}
}

func TestRejectsBadValues(t *testing.T) {
	for _, tc := range []struct{ key, val string }{
		{"FIVESIM_RPS", "0"},
		{"FIVESIM_RPS", "-1"},
		{"FIVESIM_RPS", "abc"},
		{"CATALOG_REFRESH", "0s"},
		{"POLL_INTERVAL", "-4s"},
		{"RECONCILE_EVERY", "soon"},
		{"CURRENCY_REFRESH", "0s"},
	} {
		m := valid()
		m[tc.key] = tc.val
		if _, err := LoadFrom(env(m)); err == nil {
			t.Fatalf("%s=%q accepted", tc.key, tc.val)
		}
	}
}

func TestKorapayBaseURL(t *testing.T) {
	c, err := LoadFrom(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil || c.KorapayBaseURL != "https://api.korapay.com" {
		t.Fatalf("default = %q, %v", c.KorapayBaseURL, err)
	}
	c, err = LoadFrom(env(map[string]string{"DATABASE_URL": "postgres://x", "KORAPAY_BASE_URL": "http://127.0.0.1:9"}))
	if err != nil || c.KorapayBaseURL != "http://127.0.0.1:9" {
		t.Fatalf("override = %q, %v", c.KorapayBaseURL, err)
	}
}
