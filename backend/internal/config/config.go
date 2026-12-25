// Package config loads process configuration from the environment.
//
// Only what the server needs before it can open the database lives here.
// Every external service credential (5SIM, Korapay, Google, SMTP, ...) is an
// admin-managed secret in the database, never an environment variable.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL           string
	HTTPAddr              string
	FiveSimBaseURL        string
	FiveSimRPS            float64
	KorapayBaseURL        string
	JWTSecret             string
	SettingsEncryptionKey string

	// TrustedProxies are the networks whose X-Real-IP is believed, besides
	// this machine itself: the reverse proxy's, when it runs in a container.
	TrustedProxies []netip.Prefix
	// AdminHost, when set, is the only host name that serves /admin/.
	AdminHost string

	CatalogRefresh    time.Duration
	PollInterval      time.Duration
	RecoverEvery      time.Duration
	ReconcileEvery    time.Duration
	BalanceCheckEvery time.Duration
	LedgerCheckEvery  time.Duration
	CurrencyRefresh   time.Duration
}

// DefaultHTTPAddr is where `serve` listens when HTTP_ADDR is not set.
const DefaultHTTPAddr = "127.0.0.1:8080"

const minJWTSecret = 32

// Load reads the process environment.
func Load() (Config, error) { return LoadFrom(os.Getenv) }

// LoadFrom reads configuration through getenv. DATABASE_URL is always
// required; RequireServe checks what `serve` additionally needs.
func LoadFrom(getenv func(string) string) (Config, error) {
	c := Config{
		DatabaseURL:           getenv("DATABASE_URL"),
		HTTPAddr:              or(getenv("HTTP_ADDR"), DefaultHTTPAddr),
		FiveSimBaseURL:        or(getenv("FIVESIM_BASE_URL"), "https://5sim.net/v1"),
		KorapayBaseURL:        or(getenv("KORAPAY_BASE_URL"), "https://api.korapay.com"),
		JWTSecret:             getenv("JWT_SECRET"),
		SettingsEncryptionKey: getenv("SETTINGS_ENCRYPTION_KEY"),
		AdminHost:             getenv("ADMIN_HOST"),
	}
	if c.DatabaseURL == "" {
		return Config{}, errors.New("config: DATABASE_URL is required")
	}
	rps, err := strconv.ParseFloat(or(getenv("FIVESIM_RPS"), "20"), 64)
	if err != nil || rps <= 0 {
		return Config{}, fmt.Errorf("config: FIVESIM_RPS must be a positive number (rate limiting cannot be disabled)")
	}
	c.FiveSimRPS = rps
	if list := getenv("TRUSTED_PROXIES"); list != "" {
		for _, s := range strings.Split(list, ",") {
			p, err := netip.ParsePrefix(strings.TrimSpace(s))
			if err != nil {
				return Config{}, fmt.Errorf("config: TRUSTED_PROXIES must be networks like 10.0.0.0/8, separated by commas: %w", err)
			}
			c.TrustedProxies = append(c.TrustedProxies, p)
		}
	}
	for _, d := range []struct {
		env, def string
		dst      *time.Duration
	}{
		{"CATALOG_REFRESH", "10m", &c.CatalogRefresh},
		{"POLL_INTERVAL", "4s", &c.PollInterval},
		{"RECOVER_EVERY", "1m", &c.RecoverEvery},
		{"RECONCILE_EVERY", "15m", &c.ReconcileEvery},
		{"BALANCE_CHECK_EVERY", "5m", &c.BalanceCheckEvery},
		{"LEDGER_CHECK_EVERY", "24h", &c.LedgerCheckEvery},
		{"CURRENCY_REFRESH", "24h", &c.CurrencyRefresh},
	} {
		v, err := time.ParseDuration(or(getenv(d.env), d.def))
		if err != nil || v <= 0 {
			return Config{}, fmt.Errorf("config: %s must be a positive duration like %q", d.env, d.def)
		}
		*d.dst = v
	}
	return c, nil
}

// RequireServe checks the settings `serve` needs on top of DATABASE_URL.
func (c Config) RequireServe() error {
	if len(c.JWTSecret) < minJWTSecret {
		return fmt.Errorf("config: JWT_SECRET must be at least %d bytes", minJWTSecret)
	}
	if c.SettingsEncryptionKey == "" {
		return errors.New("config: SETTINGS_ENCRYPTION_KEY is required (generate one with `vesmo secrets keygen`)")
	}
	return nil
}

func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
