package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/admin"
	"vesmo/internal/catalog"
	"vesmo/internal/config"
	"vesmo/internal/db"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
	"vesmo/internal/secrets"
)

// parseFixed parses a decimal like "5.50" or "-12" into an integer scaled by
// 10^decimals, rejecting more fractional digits than that. No floats.
func parseFixed(s string, decimals int) (int64, error) {
	s = strings.TrimSpace(s)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" || (hasDot && frac == "") || len(frac) > decimals || !digits(whole) || !digits(frac) {
		return 0, fmt.Errorf("invalid number %q (at most %d decimals)", s, decimals)
	}
	frac += strings.Repeat("0", decimals-len(frac))
	v, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid number %q", s)
	}
	if neg {
		v = -v
	}
	return v, nil
}

func digits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func settingsCmd(ctx context.Context, pool *pgxpool.Pool, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: vesmo settings show|set|markup")
	}
	switch args[0] {
	case "show":
		s, err := catalog.LoadSettings(ctx, pool)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "exchange rate:      ₦%s per $1\n", fixed(int64(s.FXKoboPerUSD), 2))
		fmt.Fprintf(out, "credit value:       ₦%s per credit\n", fixed(int64(s.CreditValueKobo), 2))
		fmt.Fprintf(out, "default markup:     %s%%\n", fixed(s.DefaultMarkupBP, 2))
		fmt.Fprintf(out, "minimum price:      %d credits\n", s.MinPriceCredits)
		fmt.Fprintf(out, "min success rate:   %s%%\n", fixed(int64(s.MinSuccessRateBP), 2))
		fmt.Fprintf(out, "max active orders:  %d\n", s.MaxActiveOrders)
		fmt.Fprintf(out, "cancel limit/hour:  %d\n", s.CancelLimitPerHour)
		fmt.Fprintf(out, "low 5SIM balance:   $%s\n", money.FormatUSD4(s.LowBalance))
		fmt.Fprintf(out, "configured:         %v\n", s.Configured())
		return nil
	case "set":
		return settingsSet(ctx, pool, args[1:], out)
	case "markup":
		return settingsMarkup(ctx, pool, args[1:], out)
	}
	return fmt.Errorf("unknown settings command %q", args[0])
}

func fixed(v int64, decimals int) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	p := int64(1)
	for i := 0; i < decimals; i++ {
		p *= 10
	}
	return fmt.Sprintf("%s%d.%0*d", sign, v/p, decimals, v%p)
}

func settingsSet(ctx context.Context, pool *pgxpool.Pool, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("settings set", flag.ContinueOnError)
	fs.SetOutput(out)
	fx := fs.String("fx-ngn", "", "naira per US dollar, e.g. 1500")
	cv := fs.String("credit-value-ngn", "", "naira value of one credit for pricing, e.g. 5.50")
	markup := fs.String("markup-percent", "", "default markup, e.g. 30")
	minCredits := fs.Int64("min-credits", 0, "minimum price in credits (≥ 1)")
	minSuccess := fs.String("min-success-percent", "", "hide offers below this success rate, 0-100")
	maxActive := fs.Int("max-active", 0, "max waiting numbers per customer (≥ 1)")
	cancelLimit := fs.Int("cancel-limit", 0, "customer cancels allowed per hour (≥ 0)")
	lowBalance := fs.String("low-balance-usd", "", "alert when the 5SIM balance is below this, e.g. 5")
	if err := fs.Parse(args); err != nil {
		return err
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if len(set) == 0 {
		return errors.New("nothing to change; see vesmo settings set -h")
	}

	var cols []string
	var vals []any
	add := func(col string, v any) { cols = append(cols, col); vals = append(vals, v) }
	if set["fx-ngn"] {
		v, err := parseFixed(*fx, 2)
		if err != nil || v <= 0 {
			return fmt.Errorf("--fx-ngn must be a positive amount: %v", err)
		}
		add("fx_kobo_per_usd", v)
	}
	if set["credit-value-ngn"] {
		v, err := parseFixed(*cv, 2)
		if err != nil || v <= 0 {
			return fmt.Errorf("--credit-value-ngn must be a positive amount with at most 2 decimals: %v", err)
		}
		add("credit_value_kobo", v)
	}
	if set["markup-percent"] {
		v, err := parseFixed(*markup, 2)
		if err != nil || v < 0 {
			return errors.New("--markup-percent must be 0 or more (a negative markup sells below cost)")
		}
		add("default_markup_bp", v)
	}
	if set["min-credits"] {
		if *minCredits < 1 {
			return errors.New("--min-credits must be at least 1")
		}
		add("min_price_credits", *minCredits)
	}
	if set["min-success-percent"] {
		v, err := parseFixed(*minSuccess, 2)
		if err != nil || v < 0 || v > 10000 {
			return errors.New("--min-success-percent must be between 0 and 100")
		}
		add("min_success_rate_bp", v)
	}
	if set["max-active"] {
		if *maxActive < 1 {
			return errors.New("--max-active must be at least 1")
		}
		add("max_active_orders", *maxActive)
	}
	if set["cancel-limit"] {
		if *cancelLimit < 0 {
			return errors.New("--cancel-limit must be 0 or more")
		}
		add("cancel_limit_per_hour", *cancelLimit)
	}
	if set["low-balance-usd"] {
		v, err := money.ParseUSD4(*lowBalance)
		if err != nil {
			return fmt.Errorf("--low-balance-usd: %v", err)
		}
		add("low_balance_usd4", int64(v))
	}

	q := "UPDATE settings SET updated_at = now()"
	for i, c := range cols {
		q += fmt.Sprintf(", %s = $%d", c, i+1) // column names come from the fixed list above
	}
	if _, err := pool.Exec(ctx, q+" WHERE id = 1", vals...); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	if err := (&catalog.Store{DB: pool}).Rebuild(ctx); err != nil {
		return fmt.Errorf("settings saved, but re-pricing failed: %w", err)
	}
	fmt.Fprintln(out, "settings updated; prices recalculated")
	return nil
}

func settingsMarkup(ctx context.Context, pool *pgxpool.Pool, args []string, out io.Writer) error {
	if len(args) != 2 {
		return errors.New("usage: vesmo settings markup <service> <percent>|--clear")
	}
	service := strings.TrimSpace(args[0])
	if args[1] == "--clear" {
		if _, err := pool.Exec(ctx, `DELETE FROM service_markups WHERE product = $1`, service); err != nil {
			return err
		}
	} else {
		v, err := parseFixed(args[1], 2)
		if err != nil || v < 0 {
			return errors.New("markup must be 0 or more percent")
		}
		if _, err := pool.Exec(ctx, `INSERT INTO service_markups (product, markup_bp) VALUES ($1, $2)
			ON CONFLICT (product) DO UPDATE SET markup_bp = EXCLUDED.markup_bp`, service, v); err != nil {
			return err
		}
	}
	if err := (&catalog.Store{DB: pool}).Rebuild(ctx); err != nil {
		return fmt.Errorf("markup saved, but re-pricing failed: %w", err)
	}
	fmt.Fprintln(out, "markup updated; prices recalculated")
	return nil
}

func creditsCmd(ctx context.Context, pool *pgxpool.Pool, args []string, out io.Writer) error {
	if len(args) == 0 || args[0] != "grant" {
		return errors.New("usage: vesmo credits grant --email E --credits N --reason R")
	}
	fs := flag.NewFlagSet("credits grant", flag.ContinueOnError)
	fs.SetOutput(out)
	email := fs.String("email", "", "customer email")
	n := fs.Int64("credits", 0, "credits to add (> 0)")
	reason := fs.String("reason", "", "why (recorded in the ledger)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *n <= 0 || strings.TrimSpace(*reason) == "" || *email == "" {
		return errors.New("--email, a positive --credits and a --reason are required")
	}
	var userID int64
	err := pool.QueryRow(ctx, `SELECT id FROM users WHERE email = lower(trim($1))`, *email).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("no customer with email %s", *email)
	}
	if err != nil {
		return err
	}
	var bal money.Credits
	err = db.WithTx(ctx, pool, func(tx pgx.Tx) error {
		var err error
		bal, err = ledger.Post(ctx, tx, ledger.Entry{UserID: userID, Kind: ledger.KindBonus,
			Amount: money.Credits(*n), Reason: "cli: " + strings.TrimSpace(*reason)})
		return err
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "granted %d credits; balance now %d\n", *n, bal)
	return nil
}

func secretsCmd(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: vesmo secrets set <name>|show|keygen")
	}
	if cfg.SettingsEncryptionKey == "" {
		return errors.New("SETTINGS_ENCRYPTION_KEY is required (generate one with `vesmo secrets keygen`)")
	}
	store, err := secrets.New(pool, cfg.SettingsEncryptionKey)
	if err != nil {
		return err
	}
	switch args[0] {
	case "set":
		if len(args) != 2 {
			return errors.New("usage: vesmo secrets set <name>   (value is read from stdin)")
		}
		name, ok := secrets.Names[strings.ReplaceAll(args[1], "_", "-")]
		if !ok {
			return fmt.Errorf("unknown secret %q; known: %s", args[1], strings.Join(secrets.Order, ", "))
		}
		raw, err := io.ReadAll(io.LimitReader(in, 64<<10))
		if err != nil {
			return err
		}
		value := strings.TrimSpace(string(raw))
		if secrets.IsServiceAccount(name) {
			if err := secrets.ValidateServiceAccount(value); err != nil {
				return err
			}
		}
		if err := store.Set(ctx, name, value, "cli"); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s saved\n", args[1])
		return nil
	case "show":
		for _, cli := range secrets.Order {
			masked, at, err := store.Masked(ctx, secrets.Names[cli])
			switch {
			case errors.Is(err, secrets.ErrNotSet):
				fmt.Fprintf(out, "%-28s (not set)\n", cli)
			case err != nil:
				return err
			default:
				fmt.Fprintf(out, "%-28s %s  updated %s\n", cli, masked, at.UTC().Format(time.RFC3339))
			}
		}
		return nil
	}
	return fmt.Errorf("unknown secrets command %q", args[0])
}

func keygen(out io.Writer) error {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	fmt.Fprintln(out, base64.StdEncoding.EncodeToString(b))
	return nil
}

func adminCmd(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: vesmo admin create|reset-totp|disable --email E")
	}
	fs := flag.NewFlagSet("admin "+args[0], flag.ContinueOnError)
	fs.SetOutput(out)
	email := fs.String("email", "", "admin email")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *email == "" {
		return errors.New("--email is required")
	}
	if cfg.SettingsEncryptionKey == "" {
		return errors.New("SETTINGS_ENCRYPTION_KEY is required")
	}
	sec, err := secrets.New(pool, cfg.SettingsEncryptionKey)
	if err != nil {
		return err
	}
	svc := &admin.Service{DB: pool, Secrets: sec, Now: time.Now}
	enrol := func(uri string) {
		fmt.Fprintln(out, "Add this to your authenticator app (shown once; keep it private):")
		fmt.Fprintln(out, uri)
	}
	switch args[0] {
	case "create":
		raw, err := io.ReadAll(io.LimitReader(in, 4096))
		if err != nil {
			return err
		}
		uri, err := svc.Create(ctx, *email, strings.TrimRight(string(raw), "\r\n"))
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "admin %s created\n", strings.ToLower(strings.TrimSpace(*email)))
		enrol(uri)
		return nil
	case "reset-totp":
		uri, err := svc.ResetTOTP(ctx, *email)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "authenticator secret replaced; all sessions signed out")
		enrol(uri)
		return nil
	case "disable":
		if err := svc.Disable(ctx, *email); err != nil {
			return err
		}
		fmt.Fprintf(out, "admin %s disabled; sessions signed out\n", *email)
		return nil
	}
	return fmt.Errorf("unknown admin command %q", args[0])
}
