// Command vesmo is the Vesmo backend: one binary for the API server, its
// background workers and a few operator commands.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/admin"
	"vesmo/internal/auth"
	"vesmo/internal/catalog"
	"vesmo/internal/config"
	"vesmo/internal/currency"
	"vesmo/internal/db"
	"vesmo/internal/fivesim"
	"vesmo/internal/httpapi"
	"vesmo/internal/korapay"
	"vesmo/internal/mail"
	"vesmo/internal/notify"
	"vesmo/internal/orders"
	"vesmo/internal/payments"
	"vesmo/internal/playstore"
	"vesmo/internal/secrets"
)

const usage = `usage: vesmo <command>

  serve                         run the API server and background workers
  migrate                       apply database migrations
  settings show                 print pricing settings
  settings set [flags]          change pricing settings (see: vesmo settings set -h)
  settings markup <service> <percent>|--clear
  credits grant --email E --credits N --reason R   (testing until payments exist)
  secrets set <name>            read a value from stdin and store it encrypted
                                names: fivesim-api-key, korapay-secret-key,
                                       google-play-service-account, firebase-service-account,
                                       google-client-ids, smtp-host, smtp-user, smtp-pass, smtp-from
  secrets show                  masked values and update times
  secrets keygen                print a new SETTINGS_ENCRYPTION_KEY
  admin create --email E        create an admin (password on stdin); prints the
                                authenticator enrolment link once
  admin reset-totp --email E    replace an admin's authenticator secret
  admin disable --email E       disable an admin and end their sessions
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "vesmo:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stdout, usage)
		return errors.New("no command given")
	}
	if len(args) >= 2 && args[0] == "secrets" && args[1] == "keygen" {
		return keygen(stdout)
	}
	cfg, err := config.LoadFrom(getenv)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	switch args[0] {
	case "serve":
		return serve(ctx, cfg, pool, log, stdout)
	case "migrate":
		if err := db.Migrate(ctx, pool); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "migrations applied")
		return nil
	case "settings":
		return settingsCmd(ctx, pool, args[1:], stdout)
	case "credits":
		return creditsCmd(ctx, pool, args[1:], stdout)
	case "secrets":
		return secretsCmd(ctx, cfg, pool, args[1:], stdin, stdout)
	case "admin":
		if err := db.Migrate(ctx, pool); err != nil {
			return err
		}
		return adminCmd(ctx, cfg, pool, args[1:], stdin, stdout)
	default:
		fmt.Fprint(stdout, usage)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func serve(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, log *slog.Logger, stdout io.Writer) error {
	if err := cfg.RequireServe(); err != nil {
		return err
	}
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	sec, err := secrets.New(pool, cfg.SettingsEncryptionKey)
	if err != nil {
		return err
	}

	// The User-Agent 5SIM should see is still awaiting the owner's/5SIM's
	// confirmation, so the client keeps Go's default for now.
	client := fivesim.New(cfg.FiveSimBaseURL, func(ctx context.Context) (string, error) {
		return sec.Get(ctx, secrets.FiveSimAPIKey)
	}, cfg.FiveSimRPS, nil)
	store := &catalog.Store{DB: pool}
	mailer := mail.SettingsMailer{Get: sec.Get, IsNotSet: isNotSet, Fallback: mail.LogMailer{Log: log}}
	alerter := &notify.DBAlerter{DB: pool, Mail: mailer, Log: log, OwnerEmail: func(ctx context.Context) (string, error) {
		c, err := payments.LoadConfig(ctx, pool)
		return c.OwnerAlertEmail, err
	}}
	pusher := &notify.FCMNotifier{DB: pool, Log: log, Creds: func(ctx context.Context) (string, error) {
		return sec.Get(ctx, secrets.FirebaseServiceAccount)
	}}
	osvc := &orders.Service{DB: pool, Catalog: store, FiveSim: client, Notify: pusher,
		Alert: alerter, Now: time.Now, Log: log}
	asvc := &auth.Service{
		DB:        pool,
		Mail:      mailer,
		Google:    auth.GoogleIDTokenVerifier{AudiencesFunc: googleClientIDs(sec)},
		JWTSecret: []byte(cfg.JWTSecret),
		Now:       time.Now,
		Log:       log,
	}
	psvc := &payments.Service{
		DB: pool,
		Korapay: &korapay.Client{BaseURL: cfg.KorapayBaseURL, SecretKey: func(ctx context.Context) (string, error) {
			return sec.Get(ctx, secrets.KorapaySecretKey)
		}},
		Play: &playstore.Client{Secrets: sec, Package: func(ctx context.Context) (string, error) {
			c, err := payments.LoadConfig(ctx, pool)
			return c.PlayPackage, err
		}},
		Push:    payments.IDTokenVerifier{},
		Secrets: sec,
		Alert:   alerter,
		Now:     time.Now,
		Log:     log,
	}
	adm := &admin.Service{DB: pool, Secrets: sec, Now: time.Now}
	handler := httpapi.New(httpapi.Deps{Catalog: store, Auth: asvc, Orders: osvc, Payments: psvc, DB: pool, Log: log,
		Admin: adm, Secrets: sec, Mail: mailer})

	ln, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "listening on http://%s\n", ln.Addr())
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second}

	wctx, stopWorkers := context.WithCancel(ctx)
	defer stopWorkers()
	var wg sync.WaitGroup
	start := func(name string, fn func(context.Context) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fn(wctx); err != nil && wctx.Err() == nil {
				log.Error("worker stopped", "worker", name, "err", err)
			}
		}()
	}
	start("catalog refresher", (&catalog.Refresher{Store: store, Src: client, Every: cfg.CatalogRefresh, Log: log}).Run)
	start("order poller", (&orders.Poller{Svc: osvc, Every: cfg.PollInterval, Log: log}).Run)
	start("exchange rates", (&currency.RateUpdater{DB: pool, Feed: currency.ERAPIFeed{URL: "https://open.er-api.com/v6/latest/USD"},
		Every: cfg.CurrencyRefresh, Alert: alerter.Alert, Log: log}).Run)
	start("payments worker", (&payments.Worker{Svc: psvc, Log: log}).Run)
	recon := &orders.Reconciler{Svc: osvc, Log: log}
	start("reconciler", func(ctx context.Context) error {
		return recon.Run(ctx, cfg.RecoverEvery, cfg.ReconcileEvery, cfg.BalanceCheckEvery, cfg.LedgerCheckEvery)
	})

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()
	var result error
	select {
	case <-ctx.Done():
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			result = err
		}
	}
	shutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		log.Error("http shutdown", "err", err)
	}
	stopWorkers()
	wg.Wait()
	pusher.Wait()
	return result
}

func isNotSet(err error) bool { return errors.Is(err, secrets.ErrNotSet) }

// googleClientIDs reads the admin-managed Google OAuth client IDs per call.
func googleClientIDs(sec *secrets.Store) func(context.Context) ([]string, error) {
	return func(ctx context.Context) ([]string, error) {
		v, err := sec.Get(ctx, secrets.GoogleClientIDs)
		if errors.Is(err, secrets.ErrNotSet) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		var ids []string
		for _, id := range strings.Split(v, ",") {
			if id = strings.TrimSpace(id); id != "" {
				ids = append(ids, id)
			}
		}
		return ids, nil
	}
}
