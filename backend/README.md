# Vesmo backend

One Go binary: the customer API (`/v1`), the admin API (`/admin/v1`), the
background workers (catalogue refresher, order poller, reconciler, payments
worker) and a few operator commands.

How it works inside (packages, money rules, workers):
[`docs/how-it-works/backend.md`](../docs/how-it-works/backend.md).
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
| `TRUSTED_PROXIES` | none | networks (`10.0.0.0/8,…`) whose `X-Real-IP` is believed, besides this machine; for a proxy in a container |
| `ADMIN_HOST` | any | the only host name that serves `/admin/` |
| `FIVESIM_BASE_URL` | `https://5sim.net/v1` | |
| `FIVESIM_RPS` | `20` | must be > 0; 5SIM bans at 100/s |
| `KORAPAY_BASE_URL` | `https://api.korapay.com` | test vs live mode follows the key, not the URL |
| `CATALOG_REFRESH` | `10m` | |
| `POLL_INTERVAL` | `4s` | |
| `RECOVER_EVERY` | `1m` | settle orders interrupted mid-purchase |
| `RECONCILE_EVERY` | `15m` | compare with 5SIM's recent orders |
| `BALANCE_CHECK_EVERY` | `5m` | 5SIM balance alert |
| `LEDGER_CHECK_EVERY` | `24h` | balances vs ledger |
| `CURRENCY_REFRESH` | `24h` | exchange rates from open.er-api.com |

## Commands

```sh
go build -o bin/vesmo ./cmd/vesmo

vesmo secrets keygen                      # once: value for SETTINGS_ENCRYPTION_KEY
vesmo migrate
vesmo settings set --credit-value-usd 0.003667 --markup-percent 30
vesmo settings show
vesmo settings markup whatsapp 40         # per-service markup (or --clear)
vesmo secrets set fivesim-api-key < key.txt   # value from stdin, never a flag
vesmo secrets show                        # masked
vesmo serve
vesmo credits grant --email a@x.com --credits 1000 --reason "test"   # testing only
vesmo admin create --email you@example.com < password.txt   # first admin (8+ characters); two-step sign-in off
vesmo admin reset-totp --email you@example.com              # lost phone: two-step off, all sessions signed out
vesmo admin disable --email you@example.com
```

Secret names: `fivesim-api-key`, `korapay-secret-key`,
`google-play-service-account` and `firebase-service-account` (the whole
service-account JSON key file), `google-client-ids` (comma-separated),
`smtp-host` (`host` or `host:port`, default port 587), `smtp-user`,
`smtp-pass`, `smtp-from`. Until `smtp-host` is set, emails (verification and
reset codes, owner alerts) are only written to the log — dev only. Day to day,
set them in the admin panel (`PUT /admin/v1/secrets/{name}`); every change is
audit-logged and takes effect within 30 seconds.

## Admin API

The admin web app lives in [`admin/`](../admin/README.md).

`/admin/v1/*` — sign in with email and password (`POST /admin/v1/login`), then
send `Authorization: Bearer <token>`. Sessions last 12 hours; 5 failed sign-ins
lock the account for 15 minutes.

Two-step sign-in is optional, per admin, and turned on in the panel under
Settings (`POST /admin/v1/me/two-step/setup`, then `…/enable` with a code;
`…/disable` with a current code). When it is on, a sign-in without a code
answers `401 code_required`, and each code works once. nginx must proxy `admin.vesmo.techfamz.com/admin/v1/` to this binary so
the admin panel is same-origin (no CORS), and must set `X-Real-IP` (it is only
trusted from 127.0.0.1).

## Payments setup (owner)

Settings (admin → settings): `public_api_url` (e.g.
`https://api.vesmo.techfamz.com`), `owner_alert_email`, fee rates
(`korapay_fee_bp`, `google_external_fee_bp`, `play_fee_bp` — defaults 2%, 11%,
15% are placeholders: use the real rates), `play_package_name`,
`rtdn_audience`, `rtdn_service_account`.

- **Korapay:** set `korapay-secret-key`; in the Korapay dashboard set the
  webhook URL to `https://api.vesmo.techfamz.com/v1/webhooks/korapay`. Credits
  are granted only after the backend re-queries the charge; a sweeper re-checks
  pending payments every 5 minutes.
- **Google Play** (app only): create one consumable product per pack in Play
  Console and put only its product ID on the pack. The price is set in Play
  Console, and every Play sale is recorded in US dollars. Set
  `google-play-service-account` (Play Console → API access; needs "View
  financial data" and "Manage orders"), and create a Pub/Sub **push**
  subscription with authentication to
  `https://api.vesmo.techfamz.com/v1/webhooks/play`; put its audience and
  service-account email in the settings above.
- **Korapay in the app** (`korapay_in_app`, on by default): off hides Korapay
  in the Android app; the website keeps it.
- **Google's billing-choice program** is not used. The backend still has code
  that would report Korapay purchases started with Google's
  `external_transaction_token`; it stays dormant because the app never sends
  one.
- **Push:** set `firebase-service-account` (Firebase → project settings →
  service accounts). The app doesn't register push tokens yet.
- **Currencies:** admin → Settings → Currencies. Each pack has one US-dollar
  price; the backend converts it with a daily rate from open.er-api.com
  (ExchangeRate-API), adds the currency's margin (5% to start), rounds up to
  its step and raises it to its minimum charge. A pack can also have a fixed
  price in any currency. Countries map to NG→NGN, KE→KES, GH→GHS, ZA→ZAR,
  CI→XOF, CM→XAF, EG→EGP, TZ→TZS; everyone else pays in USD. Only NGN and USD
  start switched on: switch another on after a small live Korapay payment in
  it. A rate that moves more than 20% in a day is ignored, and an enabled,
  unpinned rate older than 72 hours raises an alert. The naira rate starts
  pinned to the old exchange-rate setting, so Nigerian prices don't move at
  switch-over; clear the pin to let it follow the daily rate.
- **Reports** are in US dollars (USD4) with a naira equivalent. Earnings are the
  markup on delivered numbers; top-ups are customers' money, never earnings.

The Android app sets `obfuscatedAccountId` to the customer's `public_id` on
every Play purchase, which is how the backend ties a purchase to one account.
Once it registers FCM tokens with `POST /v1/me/push-tokens`, it should use
the Android notification channel `codes`.

Nothing is sold until the vCredit value is set (admin → Pricing, in dollars):
without it the catalogue has no listings. Packs show only in a currency that
is switched on and has a rate.

## Tests

Tests need a PostgreSQL database; each test gets its own schema.

```sh
export TEST_DATABASE_URL='postgres://USER:PASS@localhost:5432/vesmo_test?sslmode=disable'
go vet ./... && go test ./...
```

Without `TEST_DATABASE_URL` the database tests are skipped. 5SIM, Korapay,
Google Play and Firebase are replaced by local fakes; no test calls a real
provider.
