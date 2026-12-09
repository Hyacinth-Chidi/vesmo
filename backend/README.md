# Vesmo backend

One Go binary: the customer API, the background workers (catalogue refresher,
order poller, reconciler) and a few operator commands.

Design: [`docs/superpowers/specs/2026-12-08-vesmo-design.md`](../docs/superpowers/specs/2026-12-08-vesmo-design.md).
5SIM API notes: [`docs/5sim-api-reference.md`](../docs/5sim-api-reference.md).

## Environment

Only what the server needs before it can open the database. **Every external
service credential (5SIM, Korapay, Google, SMTP, …) is an admin-managed secret
stored encrypted in the database**, never an environment variable.

| Variable | Default | Notes |
|---|---|---|
| `DATABASE_URL` | — | required, PostgreSQL ≥ 15 |
| `JWT_SECRET` | — | required for `serve`, at least 32 bytes |
| `SETTINGS_ENCRYPTION_KEY` | — | required for `serve` and `secrets`; base64 of 32 bytes (`vesmo secrets keygen`). Losing it makes stored secrets unreadable. |
| `HTTP_ADDR` | `127.0.0.1:8080` | nginx proxies to this |
| `FIVESIM_BASE_URL` | `https://5sim.net/v1` | |
| `FIVESIM_RPS` | `20` | must be > 0; 5SIM bans at 100/s |
| `CATALOG_REFRESH` | `10m` | |
| `POLL_INTERVAL` | `4s` | |
| `RECOVER_EVERY` | `1m` | settle orders interrupted mid-purchase |
| `RECONCILE_EVERY` | `15m` | compare with 5SIM's recent orders |
| `BALANCE_CHECK_EVERY` | `5m` | 5SIM balance alert |
| `LEDGER_CHECK_EVERY` | `24h` | balances vs ledger |

## Commands

```sh
go build -o bin/vesmo ./cmd/vesmo

vesmo secrets keygen                      # once: value for SETTINGS_ENCRYPTION_KEY
vesmo migrate
vesmo settings set --fx-ngn 1500 --credit-value-ngn 5.50 --markup-percent 30
vesmo settings show
vesmo settings markup whatsapp 40         # per-service markup (or --clear)
vesmo secrets set fivesim-api-key < key.txt   # value from stdin, never a flag
vesmo secrets show                        # masked
vesmo serve
vesmo credits grant --email a@x.com --credits 1000 --reason "test"   # until payments exist
```

Secret names: `fivesim-api-key`, `google-client-ids` (comma-separated),
`smtp-host` (`host` or `host:port`, default port 587), `smtp-user`,
`smtp-pass`, `smtp-from`. Until `smtp-host` is set, emails (verification and
reset codes) are only written to the log — dev only. The admin panel will
replace these commands for day-to-day use.

Nothing is sold until the exchange rate and credit value are set: with
unconfigured settings the catalogue has no listings.

## Tests

Tests need a PostgreSQL database; each test gets its own schema.

```sh
export TEST_DATABASE_URL='postgres://USER:PASS@localhost:5432/vesmo_test?sslmode=disable'
go vet ./... && go test ./...
```

Without `TEST_DATABASE_URL` the database tests are skipped. The 5SIM API is
replaced by a local fake (`internal/fivesim/fivesimtest`); no test calls the
real 5SIM.
