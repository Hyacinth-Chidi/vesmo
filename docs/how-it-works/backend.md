# The backend

One Go program, `vesmo` (`backend/cmd/vesmo`). `vesmo serve` runs:

- the customer API, `/v1`, for the app and the website;
- the admin API, `/admin/v1`, for the admin panel;
- the background workers that keep orders, payments, prices and alerts
  moving.

The same binary has operator commands: `migrate`, `settings`, `secrets`,
`admin`, `credits`. Setup, environment variables and commands are in
[`backend/README.md`](../../backend/README.md). This page explains how the
inside works. The journeys that cross several packages are in
[flows.md](flows.md).

## Packages

Everything lives under `backend/internal/`. Each package owns one job and its
tables.

| Package | Job |
|---|---|
| `httpapi` | HTTP routes, request and response JSON, auth middleware, rate limits, error mapping. No business rules. |
| `auth` | Customer accounts: register, sign-in, Google sign-in, email codes, access and refresh tokens, password reset, deleting an account |
| `catalog` | 5SIM's price list (services, countries, offers) and the listings built from it; popular apps; the export the website builds from |
| `pricing` | 5SIM dollar cost ⇄ vCredit price, with markup and the credit value |
| `orders` | Buying a number, watching it (poller), ending it, and the reconciler |
| `ledger` | The append-only credit ledger. The only code that changes a balance. |
| `payments` | Packs, Korapay checkouts and webhooks, Google Play purchases, notifications and reports, and the payments worker |
| `currency` | Pack prices in each currency: exchange rates, margins, rounding |
| `fivesim` | 5SIM API client, rate-limited (default 20 requests a second; 5SIM bans at 100) |
| `korapay` | Korapay API client and webhook signature check |
| `playstore` | Google Play Developer API client |
| `notify` | Push notifications (Firebase) to customers, alerts to the owner |
| `mail` | Sending email over SMTP (to the log when SMTP isn't set) |
| `support` | Help conversations between customers and the owner |
| `legal` | Terms, privacy and delete-account pages, edited in the admin panel |
| `logos` | App logos: bundled Simple Icons, or ones the owner uploads |
| `admin` | Admin accounts, sessions, optional two-step sign-in, audit log, dashboard numbers |
| `secrets` | Provider keys, AES-256-GCM encrypted in the database, cached 30 seconds |
| `config` | Environment variables |
| `db` | Connection pool, transaction helper, migrations |
| `money` | Integer money types: `Credits`, `USD4`, and others |
| `ratelimit` | Per-IP token buckets, in memory |
| `dbtest` | Gives each test its own migrated schema in a real PostgreSQL |

**Dependency direction:** `httpapi` calls the services (`auth`, `orders`,
`payments`, …). Services call `ledger`, `pricing` and the provider clients.
Provider clients know nothing about Vesmo. Services take providers as small
interfaces (for example `orders.FiveSim`), which is how tests swap in fakes.

## A request, end to end

1. nginx passes the request to `127.0.0.1:8420` with `X-Real-IP`. That
   header is only trusted from 127.0.0.1.
2. `httpapi.middleware` recovers from panics, limits the body size, and logs
   one line per request: method, path, status and duration. It never logs
   bodies or headers, so codes and tokens never reach the log.
3. Customer routes wrapped in `authed` need `Authorization: Bearer <access
   token>`. The JWT is checked and the customer's ID put in the request
   context. Admin routes check an admin session token instead.
4. The handler decodes JSON, calls one service method, and writes JSON.
5. Errors go through `fail` (`httpapi/server.go`), which maps service errors
   to HTTP answers. Every error has the same shape:

   ```json
   { "error": { "code": "insufficient_credits", "message": "Not enough vCredits.", "balance": 40 } }
   ```

   Clients act on `code`; `message` is safe to show to the customer. Some
   errors carry extra fields (`current_credits` on `price_changed`,
   `balance` on `insufficient_credits`).

## The database

PostgreSQL 15 or newer, hosted on Neon. Migrations are SQL files in
`backend/internal/db/migrations`, run by goose: `vesmo migrate`. The deploy
script runs migrations before it starts the new container.

**Write migrations so the previous release still runs on the new schema**,
because a rollback only swaps the container. For example: add a column with a
default, stop using an old column, and drop it in a later release.

| Tables | What |
|---|---|
| `settings` | One row (`id = 1`) of owner settings: credit value, markups, limits, fee rates, addresses, switches |
| `secrets` | Encrypted provider keys |
| `services`, `countries`, `offers`, `listings`, `service_markups`, `service_logos` | The catalogue |
| `users`, `refresh_tokens`, `email_codes`, `push_tokens` | Customers and their sessions |
| `ledger_entries` | Every credit movement |
| `orders`, `order_sms`, `order_events` | Numbers, the SMS they received, and every status change |
| `reconcile_items` | Things the reconciler found that need the owner |
| `packs`, `pack_prices`, `payments`, `webhook_events` | What's sold, fixed prices, payment attempts, raw webhook log |
| `currencies`, `fx_history`, `fx_feed_rates` | Currencies, their settings and daily rates |
| `admins`, `admin_sessions`, `audit_log`, `alerts` | The admin side |
| `support_threads`, `support_messages` | Help conversations |
| `legal_docs` | Terms, privacy and delete-account text |

## Money rules

These rules are what keep the books right. Every change must keep them.

1. **Every vCredit movement is a ledger row** (`ledger.Post`), written in the
   same transaction as the change that causes it. `users.balance` is only a
   cache of the ledger's sum, updated in that same transaction. A daily check
   compares the two.
2. **Kinds:** `topup`, `bonus`, `purchase`, `refund`, `reversal`,
   `adjustment` (by an admin, with a reason), `forfeit` (balance written off
   when an account is deleted).
3. **Unique indexes make doubles impossible:** one `purchase` and one
   `refund` per order, one `topup` and one `reversal` per payment. Code that
   retries can rely on this.
4. **A balance can't go below zero** through a purchase.
   `ledger.ErrInsufficient` stops it.
5. **Never refund a number on a guess.** A number is refunded only when 5SIM
   definitely didn't sell it, or the order ended without an SMS. When it's
   unclear, the order waits for the reconciler.
6. **Never credit a payment on the client's word or a webhook's body.** The
   backend always asks Korapay or Google itself.
7. **No floats.** See the units in [README.md](README.md#money-units).

## Background workers

Started by `vesmo serve` (`cmd/vesmo/main.go`). Each keeps no state of its
own, so a restart simply carries on.

| Worker | Every | Does |
|---|---|---|
| Catalogue refresher | 10 min (`CATALOG_REFRESH`) | Downloads 5SIM's prices, rebuilds listings |
| Order poller | 4 s (`POLL_INTERVAL`) | Asks 5SIM about open orders, stores SMS, settles them |
| Reconciler: recover | 1 min (`RECOVER_EVERY`) | Settles orders a crash or lost answer left `CREATED` |
| Reconciler: sync | 15 min (`RECONCILE_EVERY`) | Compares with 5SIM's recent orders |
| Reconciler: 5SIM balance | 5 min (`BALANCE_CHECK_EVERY`) | Low-balance alert |
| Reconciler: ledger | 24 h (`LEDGER_CHECK_EVERY`) | Balances against ledger sums |
| Exchange rates | 24 h (`CURRENCY_REFRESH`) | Fetches rates from open.er-api.com |
| Payments: Korapay sweep | 5 min | Re-checks pending Korapay payments |
| Payments: Play consume | 5 min | Marks credited Google Play purchases as used |
| Payments: Play orders | 5 min | Fetches what Google collected for each sale, for reports |
| Payments: Play voided | 6 h | Takes back credits for refunded Google purchases |
| Payments: billing-choice reports | 10 min | Reports Korapay purchases made through Google's billing-choice program. Dormant: the app doesn't use that program, so there is nothing to report. |

A worker that fails logs the error and tries again on its next tick.

## Prices in each currency

`backend/internal/currency`. A pack has **one price in US dollars**. To show
it in another currency:

1. **Pick the currency from the country:** NG→NGN, KE→KES, GH→GHS, ZA→ZAR,
   CI→XOF, CM→XAF, EG→EGP, TZ→TZS. Any other country, or a currency that is
   switched off, pays in USD.
2. **Convert** with that day's rate from open.er-api.com. A rate that moves
   more than 20% in a day is ignored. An enabled rate older than 72 hours
   raises an alert. The owner can **pin** a rate to stop it following the
   daily one.
3. **Add the currency's margin** (5% to start), which covers rate changes
   during the day.
4. **Round up** to the currency's step (for example to the next ₦50), and
   raise to its minimum charge.
5. A pack can instead have a **fixed price** in any currency (`pack_prices`).
   A fixed price always wins.

`GET /v1/packs?country=XX` returns the packs in that country's currency. The
client sends back the price it showed when it starts a payment. If the price
changed in between, the payment is refused instead of charging a different
amount.

Google Play prices don't come from here: they are set in Play Console, and
the app shows Google's own price.

## Settings and secrets

- **Settings** are plain values in the one-row `settings` table, edited in
  the admin panel (`PUT /admin/v1/settings`) or with `vesmo settings`.
  Examples: credit value, markup, cancels per hour, the 5SIM low-balance
  threshold, fee rates, website address, Korapay in the app on or off.
- **Secrets** are provider keys, encrypted with `SETTINGS_ENCRYPTION_KEY`.
  Names: `fivesim-api-key`, `korapay-secret-key`,
  `google-play-service-account`, `firebase-service-account`,
  `google-client-ids`, `smtp-host`, `smtp-user`, `smtp-pass`, `smtp-from`.
  The admin panel only ever shows them masked. They are cached for 30
  seconds, so a change takes effect within half a minute, with no restart.
- **If `SETTINGS_ENCRYPTION_KEY` is lost, every stored secret is
  unreadable** and has to be entered again. It lives only in
  `/var/www/vesmo/backend/.env` on the server.
- Every change to settings, secrets, prices or packs is written to the audit
  log.

## The admin API

`/admin/v1/*`, used only by the admin panel.

- **Sign-in:** email and password (`POST /admin/v1/login`), plus a 6-digit
  code from an authenticator app if that admin turned on two-step sign-in.
  Sessions last 12 hours. Five failed sign-ins lock the account for 15
  minutes.
- **Admin accounts** are created, reset and disabled only on the server,
  with `vesmo admin …`. There is no sign-up page.
- **Audit log:** every action that changes something records who did it,
  what, and when (`GET /admin/v1/audit`).
- The full route list is in `httpapi/admin*.go`, one file per area: money,
  people, settings, currencies, operations.

## Providers

| Provider | Package | Used for | Notes |
|---|---|---|---|
| 5SIM | `fivesim` | Buying numbers, reading SMS, finishing, cancelling, balance | API notes: `docs/5sim-api-reference.md` |
| Korapay | `korapay` | Checkouts, charge checks, webhooks | Test or live mode follows the key, not the URL |
| Google Play | `playstore` | Checking and consuming purchases, refunds, order amounts | Service-account JSON key; purchase notifications arrive by Pub/Sub push |
| Firebase Cloud Messaging | `notify` | "Your code arrived" push | Never sends the code itself |
| SMTP | `mail` | Email codes, owner alerts | Until `smtp-host` is set, emails are written to the log (local development only) |
| open.er-api.com | `currency` | Daily exchange rates | Free, no key |

## Tests

```sh
export TEST_DATABASE_URL='postgres://USER:PASS@localhost:5432/vesmo_test?sslmode=disable'
go vet ./... && go test ./...
```

- Tests use a real PostgreSQL. `dbtest` gives each test its own schema with
  every migration applied. Without `TEST_DATABASE_URL`, database tests are
  skipped.
- 5SIM, Korapay, Google Play, Firebase and SMTP are replaced by in-memory
  fakes. No test calls a real provider.
- CI runs `go vet` and the tests, with PostgreSQL 17, on every push that
  touches `backend/`. Run `gofmt -l .` yourself before committing.

## Adding things

- **A customer endpoint:** add the route in `httpapi/server.go`, a handler in
  the matching `httpapi` file, and the logic in its service package. Return
  errors from the service and map new ones in `fail`. Add a test in the
  service package, and one in `httpapi` for the JSON shape.
- **A table or column:** a new numbered file in `db/migrations`, with both
  `Up` and `Down`. Keep the previous release working (see "The database").
- **A setting:** a column on `settings` with a default, the field in the
  admin settings handler, and a form field in the admin panel's settings
  tab.
- **A provider key:** add its name to `secrets/names.go` and to the admin
  panel's settings tabs (`admin/lib/settingsTabs.ts`).
