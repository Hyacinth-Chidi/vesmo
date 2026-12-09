# Vesmo Plan 1B: payments, admin API, push and alerts — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. **Owner's rule for this project: execute natively (superpowers:executing-plans), no subagents.**

**Goal:** Customers can buy credit packs with Korapay or Google Play and get credits exactly once; the owner can run the business through an authenticated, two-factor, audit-logged admin API; customers get a push notification when their code arrives; the owner gets real alerts.

**Architecture:** Everything stays inside the existing single Go binary (`backend/`). New packages: `korapay` and `playstore` (thin provider clients), `payments` (packs, the one crediting path, webhooks, background worker), `admin` (admin accounts, TOTP, sessions, audit), `ratelimit`. Push and alerts extend `notify`. Admin HTTP handlers live in `httpapi` next to the customer API, under `/admin/v1/`. All provider credentials are admin-managed encrypted secrets; non-secret provider settings are columns on the `settings` row.

**Tech Stack:** Go 1.27.4, PostgreSQL 18 (pgx v5, goose migrations), `google.golang.org/api` v0.317.0 (already a dependency: `androidpublisher/v3`, `fcm/v1`, `idtoken`, `option`), `golang.org/x/time/rate`, `golang.org/x/crypto/bcrypt`. No new modules.

**Spec:** `docs/superpowers/specs/2026-12-08-vesmo-design.md` (§7 pricing/fees, §9 ledger, §10 payments, §11.1 accounts, §11.3 admin, §12 credentials). Earlier rulings: `docs/backend-core-decisions.md`. 5SIM facts: `docs/5sim-api-reference.md`.

## Global Constraints

- No floats anywhere in the money path. Credits `money.Credits`, naira `money.Kobo`, dollars `money.USD4`. Ratios use integer or `math/big` arithmetic, rounding down for credits granted.
- All external credentials (Korapay secret key, Google Play service-account JSON, Firebase service-account JSON, existing 5SIM/SMTP/Google client IDs) are stored only through `secrets.Store` (AES-256-GCM, 30 s cache). Never in env, never logged, never returned unmasked by any endpoint.
- Server env stays: `DATABASE_URL`, `JWT_SECRET`, `SETTINGS_ENCRYPTION_KEY` plus existing non-secret tunables. This plan adds only `KORAPAY_BASE_URL` (default `https://api.korapay.com`).
- Credits are granted only through `payments.Service.settle` (one path) and are idempotent per payment: ledger unique indexes `ledger_topup_payment_uq` / `ledger_reversal_payment_uq` are the final guard.
- Webhook bodies are never trusted for amounts: Korapay webhooks only trigger a re-query of the charge; Play notifications only trigger a purchase lookup.
- Email must be verified before a first top-up (spec §11.1). Blocked accounts cannot pay.
- Korapay minimum is ₦100; pack Korapay prices are whole naira (`korapay_kobo % 100 = 0`, `≥ 10000`).
- Admin login = email + password + TOTP (RFC 6238, SHA-1, 6 digits, 30 s step, ±1 step). Every admin write is audit-logged in the same transaction as the change where one exists.
- Admin API is served at `/admin/v1/*` by the same binary. nginx will proxy `admin.vesmo.techfamz.com/admin/v1/` to it, so the admin panel is same-origin: **no CORS**. Admin tokens travel only in `Authorization: Bearer`.
- Customer-facing error envelope stays `{"error":{"code","message",...}}` (existing `writeError`).
- Tests run against real Postgres: `TEST_DATABASE_URL=$(cat ~/.vesmo/test_database_url) go test -count=1 ./...` from `backend/`. Provider APIs are faked with `httptest` servers; no test touches the network.
- Execution: native, TDD per step, ledger at `.superpowers/sdd/2026-12-09-vesmo-payments-admin/progress.md`.

## Review Focus

1. **The same Korapay payment is confirmed several ways at once** (webhook retry + app "check" + sweeper): exactly one `topup`, final status `succeeded`. → `TestSettleConcurrentVerifiesCreditOnce` (Task 5).
2. **Paid amount differs from the pack price, or arrives in the wrong currency**: over/under rule from spec §10; non-NGN or zero-credit outcomes grant nothing and raise a reconcile item. → `TestCreditsFor*` (Task 3), `TestSettleWrongCurrencyNoCredit` (Task 5).
3. **A Play purchase token is submitted twice, or by another account**: same user gets the same payment back with no second credit; a different user is refused. → `TestSubmitPlayIdempotent`, `TestSubmitPlayOtherUserRefused` (Task 8).
4. **A purchase is refunded/voided after the credits were spent**: a `reversal` drives the balance negative, buying is then refused, and a repeat void does nothing. → `TestVoidedAfterSpendGoesNegative` (Task 9).
5. **Admin second factor is replayed or guessed**: a TOTP code accepted once is refused on reuse; 5 failed logins lock for 15 minutes; a disabled admin's existing session stops working. → `TestTOTPReplayRefused`, `TestLoginLockout`, `TestDisabledAdminSessionRejected` (Task 13).

---

## File Structure

```
backend/
  cmd/vesmo/main.go                 modify: wire payments, admin, FCM, DB alerter, worker, KORAPAY_BASE_URL
  cmd/vesmo/cli.go                  modify: `admin create|reset-totp|disable`; secret names from secrets pkg
  internal/config/config.go         modify: KorapayBaseURL
  internal/db/migrations/00008_payments.sql   packs, payments, webhook_events, settings columns
  internal/db/migrations/00009_admin.sql      admins, admin_sessions, audit_log, alerts, fx_history
  internal/money/money.go           modify: ParseNaira, FormatNaira
  internal/secrets/names.go         Names/Order (moved from cli.go), Seal/Open for TOTP secrets, ValidateServiceAccount
  internal/ratelimit/ratelimit.go   per-key token buckets with eviction; ClientIP
  internal/auth/codes.go            modify: daily cap 10 codes/user
  internal/korapay/client.go        Initialize, Query, VerifySignature
  internal/korapay/korapaytest/fake.go
  internal/playstore/client.go      Google Play Developer API wrapper (implements payments.Play)
  internal/payments/config.go       LoadConfig (non-secret provider settings + fee bp)
  internal/payments/packs.go        pack queries, standard rate, margin warnings
  internal/payments/credits.go      CreditsFor
  internal/payments/service.go      Service, StartKorapay, settle, Check, Reverse, Get
  internal/payments/korapay.go      HandleKorapayWebhook, verifyKorapay
  internal/payments/play.go         SubmitPlay, HandleRTDN, PushVerifier
  internal/payments/worker.go       sweep pending, consume retry, Google reporting, voided poll
  internal/notify/alerts.go         DBAlerter (alerts table + owner email)
  internal/notify/fcm.go            FCMNotifier
  internal/admin/totp.go            TOTP generate/verify
  internal/admin/service.go         Create, Login, Authenticate, Logout, Disable, ResetTOTP
  internal/admin/audit.go           Audit
  internal/admin/queries.go         dashboard, lists and details for the admin API
  internal/orders/admin.go          AdminRefund, Recheck, ResolveReview
  internal/httpapi/payments.go      customer pack + payment endpoints, webhooks
  internal/httpapi/ratelimit.go     limiter middleware for auth routes
  internal/httpapi/admin.go         admin routes, adminAuthed, login/logout
  internal/httpapi/admin_settings.go  settings, markups, popular, secrets, test connection
  internal/httpapi/admin_ops.go     packs, orders, customers, payments, reconcile, alerts, audit, dashboard
  backend/README.md                 modify: admin bootstrap, provider setup, webhook URLs
```

---

### Task 1: Schema, naira parsing, shared secret names

**Files:**
- Create: `internal/db/migrations/00008_payments.sql`, `internal/db/migrations/00009_admin.sql`, `internal/secrets/names.go`, `internal/secrets/names_test.go`
- Modify: `internal/money/money.go`, `internal/money/money_test.go`, `cmd/vesmo/cli.go` (use `secrets.Names`/`secrets.Order`), `internal/db/db_test.go`

**Interfaces:**
- Produces: tables below; `money.ParseNaira(s string) (money.Kobo, error)`, `money.FormatNaira(k money.Kobo) string`; `secrets.Names map[string]string` (admin/CLI name → stored name), `secrets.Order []string`; secret name constants `KorapaySecretKey="korapay_secret_key"`, `PlayServiceAccount="google_play_service_account"`, `FirebaseServiceAccount="firebase_service_account"`, `GoogleClientIDs="google_client_ids"`; `(*Store).Seal(aad string, plaintext []byte) (nonce, ct []byte, err error)`, `(*Store).Open(aad string, nonce, ct []byte) ([]byte, error)`; `secrets.ValidateServiceAccount(json string) error` (`ErrBadServiceAccount`).

`00008_payments.sql` (Up), exact:

```sql
ALTER TABLE settings
  ADD COLUMN public_api_url text NOT NULL DEFAULT '',
  ADD COLUMN play_package_name text NOT NULL DEFAULT '',
  ADD COLUMN rtdn_audience text NOT NULL DEFAULT '',
  ADD COLUMN rtdn_service_account text NOT NULL DEFAULT '',
  ADD COLUMN owner_alert_email text NOT NULL DEFAULT '',
  ADD COLUMN korapay_fee_bp int NOT NULL DEFAULT 200,
  ADD COLUMN google_external_fee_bp int NOT NULL DEFAULT 1100,
  ADD COLUMN play_fee_bp int NOT NULL DEFAULT 1500;

CREATE TABLE packs (
  id bigserial PRIMARY KEY,
  name text NOT NULL,
  credits bigint NOT NULL CHECK (credits > 0),
  korapay_kobo bigint NOT NULL CHECK (korapay_kobo >= 10000 AND korapay_kobo % 100 = 0),
  play_product_id text UNIQUE,
  play_kobo bigint CHECK (play_kobo > 0),
  badge text NOT NULL DEFAULT '',
  sort int NOT NULL DEFAULT 0,
  active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((play_product_id IS NULL) = (play_kobo IS NULL))
);

CREATE TABLE payments (
  id bigserial PRIMARY KEY,
  public_id uuid UNIQUE NOT NULL DEFAULT gen_random_uuid(),
  reference text UNIQUE NOT NULL,
  user_id bigint NOT NULL REFERENCES users (id),
  provider text NOT NULL CHECK (provider IN ('korapay','play')),
  pack_id bigint NOT NULL REFERENCES packs (id),
  pack_credits bigint NOT NULL,
  expected_kobo bigint NOT NULL,
  std_credits bigint NOT NULL,
  std_kobo bigint NOT NULL,
  status text NOT NULL CHECK (status IN ('pending','succeeded','failed','expired','reversed')),
  paid_kobo bigint,
  provider_fee_kobo bigint NOT NULL DEFAULT 0,
  google_fee_kobo bigint NOT NULL DEFAULT 0,
  credits_granted bigint,
  provider_ref text,
  checkout_url text,
  play_product_id text,
  play_purchase_token text UNIQUE,
  play_consumed_at timestamptz,
  ext_txn_token text,
  google_reported_at timestamptz,
  google_refund_reported_at timestamptz,
  google_report_error text,
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  settled_at timestamptz
);
CREATE INDEX payments_user_idx ON payments (user_id, id DESC);
CREATE INDEX payments_pending_idx ON payments (created_at) WHERE status = 'pending';

ALTER TABLE ledger_entries
  ADD CONSTRAINT ledger_entries_payment_fk FOREIGN KEY (payment_id) REFERENCES payments (id);

CREATE TABLE webhook_events (
  provider text NOT NULL,
  event_id text NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (provider, event_id)
);
```

`00009_admin.sql` (Up), exact:

```sql
CREATE TABLE admins (
  id bigserial PRIMARY KEY,
  email text UNIQUE NOT NULL,
  password_hash text NOT NULL,
  totp_nonce bytea NOT NULL,
  totp_ct bytea NOT NULL,
  totp_last_step bigint NOT NULL DEFAULT 0,
  failed_logins int NOT NULL DEFAULT 0,
  locked_until timestamptz,
  disabled_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE admin_sessions (
  id bigserial PRIMARY KEY,
  admin_id bigint NOT NULL REFERENCES admins (id),
  token_hash bytea UNIQUE NOT NULL,
  ip text NOT NULL DEFAULT '',
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE audit_log (
  id bigserial PRIMARY KEY,
  admin_id bigint REFERENCES admins (id),
  action text NOT NULL,
  target text NOT NULL DEFAULT '',
  detail jsonb NOT NULL DEFAULT '{}',
  ip text NOT NULL DEFAULT '',
  at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_at_idx ON audit_log (id DESC);
CREATE TABLE alerts (
  id bigserial PRIMARY KEY,
  key text NOT NULL,
  message text NOT NULL,
  count int NOT NULL DEFAULT 1,
  first_at timestamptz NOT NULL DEFAULT now(),
  last_at timestamptz NOT NULL DEFAULT now(),
  emailed_at timestamptz,
  resolved_at timestamptz
);
CREATE UNIQUE INDEX alerts_open_key_uq ON alerts (key) WHERE resolved_at IS NULL;
CREATE TABLE fx_history (
  id bigserial PRIMARY KEY,
  fx_kobo_per_usd bigint NOT NULL,
  admin_id bigint REFERENCES admins (id),
  at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE ledger_entries
  ADD CONSTRAINT ledger_entries_admin_fk FOREIGN KEY (admin_id) REFERENCES admins (id);
```

Both files get matching `-- +goose Down` sections dropping what they add, in reverse order.

- [ ] **Step 1: Write failing tests**
  - `TestParseNaira` table: `"3000"→300000`, `"3000.5"→300050`, `"3000.50"→300050`, `"0.01"→1`, `"0"→0`; errors for `"3000.505"`, `"-1"`, `""`, `"1e3"`, `".5"`, `"5."`. `TestFormatNaira`: `300050→"3000.50"`, `300000→"3000.00"`, `1→"0.01"`.
  - `TestSealOpenRoundTrip`: `Seal("admin_totp:1", b)` then `Open` with the same aad returns `b`; `Open` with aad `"admin_totp:2"` returns `ErrDecrypt`.
  - `TestValidateServiceAccount`: accepts `{"type":"service_account","client_email":"a@b.iam.gserviceaccount.com","private_key":"-----BEGIN PRIVATE KEY-----\n..."}`; rejects non-JSON, `"type":"authorized_user"`, missing `client_email`, missing `private_key` — each `errors.Is(err, ErrBadServiceAccount)`.
  - `TestMigrationsApplyAndRollBack` in `db_test.go` (extend the existing migrate test if one exists): after `Migrate`, `packs`, `payments`, `admins`, `alerts` exist and `settings.korapay_fee_bp = 200`; inserting a pack with `korapay_kobo=15050` fails (check violation).
  - `TestCLISecretNamesFromPackage`: `secrets.Names["korapay-secret-key"] == "korapay_secret_key"` and every `secrets.Order` entry is in `Names`.
- [ ] **Step 2: Run** `go test ./internal/money ./internal/secrets ./internal/db ./cmd/vesmo` — Expected: FAIL (undefined symbols / missing tables).
- [ ] **Step 3: Implement.** Migrations as above. `ParseNaira` mirrors `ParseUSD4` with 2 decimals. Move `secretNames`/`secretOrder` from `cli.go` into `secrets.Names`/`secrets.Order`, adding `korapay-secret-key`, `google-play-service-account`, `firebase-service-account`. `Seal`/`Open` reuse the store's AEAD (aad = the given string). `ValidateServiceAccount` decodes into `struct{Type, ClientEmail, PrivateKey string}` with json tags `type`, `client_email`, `private_key`.
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: all PASS.
- [ ] **Step 5: Commit** `feat: payments and admin schema, naira parsing, shared secret names`

---

### Task 2: Rate limiting on auth routes and a daily code cap

Closes the backend-core final ruling ("per-IP limits + daily code cap before public launch").

**Files:**
- Create: `internal/ratelimit/ratelimit.go`, `internal/ratelimit/ratelimit_test.go`, `internal/httpapi/ratelimit.go`
- Modify: `internal/httpapi/server.go` (wrap auth routes), `internal/auth/codes.go`, `internal/auth/service_test.go`, `internal/httpapi/api_test.go`

**Interfaces:**
- Produces: `ratelimit.New(per time.Duration, burst int) *Limiter`; `(*Limiter).Allow(key string) bool`; `ratelimit.ClientIP(r *http.Request) string` (host of `RemoteAddr`; when that host is loopback and `X-Real-IP` is a valid IP, returns `X-Real-IP` — nginx runs on the same host). Idle entries (full bucket, unused 10 min) are evicted on a sweep at most once a minute. `httpapi.Deps.AuthLimiter *ratelimit.Limiter` (nil = default `New(6*time.Second, 10)`: 10 burst, one token per 6 s). HTTP 429 `{"code":"rate_limited","message":"Too many requests. Try again in a minute."}`.
- `auth.maxCodesPerDay = 10` per user across purposes, counted over the last 24 h → `ErrTooManyAttempts`.

- [ ] **Step 1: Write failing tests**
  - `TestLimiterBurstThenRefuse`: `New(time.Minute, 3)`: 3× `Allow("a")` true, 4th false, `Allow("b")` true.
  - `TestClientIPTrustsRealIPOnlyFromLoopback`: RemoteAddr `127.0.0.1:5000` + `X-Real-IP: 203.0.113.9` → `203.0.113.9`; RemoteAddr `198.51.100.7:5000` + same header → `198.51.100.7`; loopback + `X-Real-IP: junk` → `127.0.0.1`.
  - `TestAuthRoutesRateLimited` (httpapi): Deps `AuthLimiter: ratelimit.New(time.Hour, 2)`; three `POST /v1/auth/login` from the same client → third is 429 `rate_limited`; `GET /v1/catalog/services` still 200.
  - `TestDailyCodeCap` (auth): with `Now` advanced 61 min between each, the 11th `SendVerifyCode`/`ForgotPassword` code within 24 h returns `ErrTooManyAttempts`; after advancing 24 h it succeeds.
- [ ] **Step 2: Run** `go test ./internal/ratelimit ./internal/auth ./internal/httpapi` — Expected: FAIL.
- [ ] **Step 3: Implement.** Limiter = `map[string]*entry{lim *rate.Limiter; seen time.Time}` behind a mutex. Middleware applies to every `/v1/auth/*` route, keyed `"auth:"+ClientIP(r)`. Daily cap query sits next to the hourly one in `createCode`: `SELECT count(*) FROM email_codes WHERE user_id=$1 AND created_at > $2` with `now-24h`.
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: per-IP rate limit on auth routes and daily email-code cap`

---

### Task 3: Credit packs, the credits rule, margin warnings, public pack list

**Files:**
- Create: `internal/payments/config.go`, `internal/payments/packs.go`, `internal/payments/credits.go`, `internal/payments/credits_test.go`, `internal/payments/packs_test.go`, `internal/httpapi/payments.go`
- Modify: `internal/httpapi/server.go` (route + `Deps.Payments *payments.Service`), `internal/httpapi/api_test.go`

**Interfaces:**
- Produces:
  - `type Config struct { PublicAPIURL, PlayPackage, RTDNAudience, RTDNServiceAccount, OwnerAlertEmail string; KorapayFeeBP, GoogleExternalFeeBP, PlayFeeBP int64; CreditValueKobo money.Kobo }`; `LoadConfig(ctx, q db.Querier) (Config, error)` (reads the `settings` row).
  - `type Pack struct { ID int64; Name string; Credits money.Credits; KorapayKobo money.Kobo; PlayProductID *string; PlayKobo *money.Kobo; Badge string; Sort int; Active bool }`
  - `ActivePacks(ctx, q db.Querier) ([]Pack, error)` ordered `sort, credits`; `PackByID(ctx, q, id) (Pack, error)`; `PackByPlayProduct(ctx, q, productID) (Pack, error)` (also inactive packs); `ErrPackNotFound`.
  - `StandardRate(ctx, q) (credits money.Credits, kobo money.Kobo, err error)`: the Korapay price per credit of the active pack with the fewest credits (ties → lowest `id`); `ErrNoPacks` when none.
  - `CreditsFor(paid, price money.Kobo, packCredits, stdCredits money.Credits, stdKobo money.Kobo) money.Credits`:
    - `paid >= price` → `packCredits + floor((paid-price)·stdCredits/stdKobo)`
    - otherwise `floor(paid·stdCredits/stdKobo)`
    - use `math/big`; `paid ≤ 0` or `stdKobo ≤ 0` → 0.
  - `type Warning struct { PackID int64; Method string /* "korapay"|"play" */; NetKoboPerCreditX100 int64 }`
  - `MarginWarnings(cfg Config, packs []Pack) []Warning`:
    - net per credit = `price·(10000 − feeBP)/10000/credits`
    - Korapay uses `KorapayFeeBP + GoogleExternalFeeBP`; Play uses `PlayFeeBP`
    - warns when net is below `CreditValueKobo`
    - compared with integer cross-multiplication, no division before comparing.
  - HTTP `GET /v1/packs` (public) → `{"packs":[{"id","name","credits","badge","korapay_kobo","play":{"product_id","kobo"}|null}]}`.

- [ ] **Step 1: Write failing tests**
  - `TestCreditsForExact`: pack 500 cr @ 300000 kobo, std 500/300000; paid 300000 → 500.
  - `TestCreditsForOverpay`: paid 330000 → 550; paid 300599 → 500 + floor(599·500/300000)=500.
  - `TestCreditsForUnderpay`: paid 150000 → 250; paid 599 → 0; paid 0 → 0.
  - `TestStandardRateSmallestPack`: active packs (500 cr, 300000) and (2000 cr, 1000000), inactive (100 cr, 100000) → (500, 300000).
  - `TestMarginWarnings`: credit value 550 kobo; pack 500 cr @ 300000 with Korapay 200 bp + external 1100 bp → net 522 per credit → warning `korapay`; a pack 500 cr @ 330000 → no Korapay warning; Play pack 500 cr @ 350000 with 1500 bp → net 595 → no warning.
  - `TestPublicPacks` (httpapi): two active packs and one inactive → 200 with 2 packs in sort order; the pack without a Play product has `"play": null`.
- [ ] **Step 2: Run** `go test ./internal/payments ./internal/httpapi` — Expected: FAIL.
- [ ] **Step 3: Implement** the functions above; `payments.Service` is introduced here as `type Service struct { DB *pgxpool.Pool; Korapay KorapayAPI; Play Play; Push PushVerifier; Secrets SecretGetter; Alert notify.Alerter; Now func() time.Time; Log *slog.Logger }`. Its fields are used from Task 5 on. Declare the `KorapayAPI` (Task 5), `Play` (Task 7) and `PushVerifier` (Task 9) interfaces now, with the method sets listed in those tasks.
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: credit packs, over/underpayment rule, margin warnings, GET /v1/packs`

---

### Task 4: Korapay client and fake

**Files:**
- Create: `internal/korapay/client.go`, `internal/korapay/client_test.go`, `internal/korapay/korapaytest/fake.go`
- Modify: `internal/config/config.go`, `internal/config/config_test.go` (`KORAPAY_BASE_URL`, default `https://api.korapay.com`)

**Interfaces:**
- Produces:
  - `type Client struct { BaseURL string; SecretKey func(context.Context) (string, error); HTTP *http.Client /* nil → 20 s timeout client */ }`
  - `type InitRequest struct { Reference string; Amount money.Kobo; CustomerName, CustomerEmail, NotificationURL, RedirectURL, Narration string }` (currency is always `NGN`)
  - `(c *Client) Initialize(ctx, r InitRequest) (checkoutURL string, err error)`: `POST {BaseURL}/merchant/api/v1/charges/initialize` with `Authorization: Bearer <secret>` and body `{"amount":<naira number>,"currency":"NGN","reference","narration","notification_url","redirect_url","customer":{"name","email"}}`. The amount is written as a JSON number via `json.Number(money.FormatNaira(...))` trimmed to whole naira, since packs are whole naira. It reads `data.checkout_url` from `{"status":true,"data":{...}}`.
  - `type Charge struct { Reference, Status, Currency, PaymentReference string; Amount, AmountPaid, Fee money.Kobo }`
  - `(c *Client) Query(ctx, reference string) (Charge, error)`: `GET {BaseURL}/merchant/api/v1/charges/{reference}`. It parses `data.amount`, `data.amount_paid` (falling back to `amount` when absent), `data.fee`, `data.currency`, `data.status`, `data.payment_reference` with `json.Number` → `money.ParseNaira`.
  - `VerifySignature(secret string, data []byte, signature string) bool`: hex HMAC-SHA256 of the raw `data` JSON bytes, constant-time compare.
  - Errors:
    - `ErrNotConfigured` when the key is `secrets.ErrNotSet`
    - `ErrNotFound` when the API answers 404
    - `*APIError{Status int; Message string}` for other non-2xx or `"status":false`
    - `ErrTransport` wrapping network or decode failures.
- `korapaytest.Server` (`NewServer(t)`) records init requests and serves `SetCharge(ref, Charge-like JSON fields)`. `Sign(secret, data []byte) string` is a helper for webhook tests.

- [ ] **Step 1: Write failing tests**
  - `TestInitializeSendsRequest`: fake records method, path `/merchant/api/v1/charges/initialize`, `Authorization: Bearer sk_test_x`, `amount` decodes as JSON number `3000`, `currency` `NGN`, customer email. It returns `checkout_url` `https://checkout.korapay.com/abc`.
  - `TestQueryParsesAmounts`: `{"status":true,"data":{"reference":"VSM1","status":"success","amount":"3000.00","amount_paid":"3300","fee":"45.5","currency":"NGN","payment_reference":"KPY-1"}}` → Amount 300000, AmountPaid 330000, Fee 4550. A numeric (non-string) amount `3000` also parses.
  - `TestQueryNotFound` → `ErrNotFound`; `TestQueryStatusFalse` (200 `{"status":false,"message":"bad"}`) → `*APIError`.
  - `TestNoKey` → `ErrNotConfigured`, and no HTTP request is made.
  - `TestVerifySignature`: matches `Sign`; wrong secret, tampered data or empty signature → false.
- [ ] **Step 2: Run** `go test ./internal/korapay ./internal/config` — Expected: FAIL.
- [ ] **Step 3: Implement** as specified. `json.Number` accepts both quoted and bare numbers when decoded with `UseNumber` into a custom `flexNumber` type (unquote if string).
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: Korapay client (initialize, query, webhook signature)`

---

### Task 5: Payments core: start a Korapay payment, settle once, check status

**Files:**
- Create: `internal/payments/service.go`, `internal/payments/service_test.go`
- Modify: `internal/httpapi/payments.go`, `internal/httpapi/server.go`, `internal/httpapi/api_test.go`

**Interfaces:**
- Consumes: Task 3 packs/credits, Task 4 `korapay.Client` through:
  - `type KorapayAPI interface { Initialize(ctx, korapay.InitRequest) (string, error); Query(ctx, ref string) (korapay.Charge, error) }`
  - `type SecretGetter interface { Get(ctx context.Context, name string) (string, error) }`
- Produces:
  - `type Payment struct { ID int64; PublicID uuid.UUID; Reference string; UserID int64; Provider, Status string; PackID int64; PackCredits money.Credits; ExpectedKobo money.Kobo; PaidKobo *money.Kobo; CreditsGranted *money.Credits; CheckoutURL string; CreatedAt time.Time }`
  - `type Outcome struct { Status string /* succeeded|failed|pending */; Currency string; Paid, ProviderFee money.Kobo; ProviderRef string }`
  - `(s *Service) StartKorapay(ctx, userID, packID int64, extTxnToken string) (Payment, error)`:
    - refusals: `ErrEmailUnverified`, `ErrBlocked`, `ErrPackNotFound` (inactive counts as not found), `ErrUnavailable` (Korapay key or `public_api_url` unset)
    - reference = `"VSM" + 20 upper-hex chars` from crypto/rand
    - snapshots the standard rate and inserts `pending` before calling Initialize
    - on Initialize failure, sets `failed` with `note` and returns `ErrUnavailable`
    - `notification_url` = `{public_api_url}/v1/webhooks/korapay`; `redirect_url` = `{public_api_url}/v1/payments/korapay/return`; narration `"Vesmo credits"`.
  - `(s *Service) settle(ctx, paymentID int64, o Outcome) (Payment, error)`, the **only** crediting path:
    - locks the payment row `FOR UPDATE`; acts only when the status is `pending`
    - `succeeded` + `Currency == "NGN"`: credits = `CreditsFor(o.Paid, expected, pack_credits, std_credits, std_kobo)`. If credits > 0, posts `ledger.KindTopup` with `PaymentID`. Records `paid_kobo`, `provider_fee_kobo`, `google_fee_kobo` (Korapay: `paid·GoogleExternalFeeBP/10000`; Play: `paid·PlayFeeBP/10000`, with provider fee 0), `credits_granted`, `settled_at`.
    - credits = 0 or currency ≠ NGN: still `succeeded` with 0 granted, plus a reconcile item `payment-review` (insert into `reconcile_items`, `ON CONFLICT DO NOTHING`) and an alert
    - `failed` → `failed`; `pending` → touch `updated_at` only.
  - `(s *Service) Check(ctx, userID int64, publicID uuid.UUID) (Payment, error)`: for the user's own Korapay `pending` payment, runs `verifyKorapay` (Query → Outcome; `success`→succeeded, `failed`/`expired`→failed, anything else pending), then returns the payment.
  - `(s *Service) Get(ctx, userID int64, publicID uuid.UUID) (Payment, error)`; `ErrNotFound`.
- HTTP (all authed except return page):
  - `POST /v1/payments/korapay` body `{"pack_id","external_transaction_token"}` → 201 `{"payment_id","reference","checkout_url","status"}`
  - `GET /v1/payments/{id}` and `POST /v1/payments/{id}/check` → `{"payment_id","provider","status","credits_granted","created_at"}`
  - `GET /v1/payments/korapay/return` → 200 `text/html` page "Payment received. You can return to Vesmo." (no state change)
  - error codes: `email_unverified` 403, `blocked` 403, `not_found` 404, `unavailable` 503.

- [ ] **Step 1: Write failing tests** (service tests use `dbtest.New`, `korapaytest`, a fake `SecretGetter` map)
  - `TestStartKorapayCreatesPendingAndCheckout`: verified user, pack 500/300000 → status `pending`, reference matches `^VSM[0-9A-F]{20}$`, fake received amount 3000 and `notification_url` ending `/v1/webhooks/korapay`.
  - `TestStartKorapayRequiresVerifiedEmail` → `ErrEmailUnverified`; blocked user → `ErrBlocked`; `korapay_secret_key` unset → `ErrUnavailable` with no row inserted.
  - `TestSettleSuccessCreditsOnce`: settle succeeded 300000 NGN → balance +500, one `topup`; settling again → unchanged balance, still one entry.
  - `TestSettleConcurrentVerifiesCreditOnce`: 5 goroutines call `Check` on the same pending payment (fake charge `success`) → exactly one `topup` row, balance 500.
  - `TestSettleOverpay`: paid 330000 → 550 credits; `TestSettleUnderpay`: paid 150000 → 250 credits.
  - `TestSettleWrongCurrencyNoCredit`: currency `USD` → status `succeeded`, credits_granted 0, balance 0, one `reconcile_items` row kind `payment-review`.
  - `TestCheckFailedCharge`: fake status `failed` → payment `failed`, no ledger rows.
  - httpapi `TestPaymentEndpoints`: unverified user → 403 `email_unverified`; verified → 201 with `checkout_url`; `GET /v1/payments/{id}` from another user → 404.
- [ ] **Step 2: Run** `go test ./internal/payments ./internal/httpapi` — Expected: FAIL.
- [ ] **Step 3: Implement** as specified. `settle` runs inside `db.WithTx`, and its alert key is `payment-review:<reference>`. Add the `payments` sentinels (`ErrEmailUnverified`, `ErrBlocked`, `ErrNotFound`, `ErrUnavailable`, later `ErrPurchaseMismatch`, `ErrPackNotFound`, `ErrPlayNotConfigured`, `ErrNotReversible`, `ErrInvalidPack`) to `httpapi.fail` as each one appears. `ErrNotReversible` maps to 409 `not_reversible`, and `ErrInvalidPack` to 400 `bad_request` with its message.
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: Korapay payment start, single settle path, payment status endpoints`

---

### Task 6: Korapay webhook and the pending-payment sweeper

**Files:**
- Create: `internal/payments/korapay.go`, `internal/payments/worker.go`, `internal/payments/korapay_test.go`, `internal/payments/worker_test.go`
- Modify: `internal/httpapi/payments.go`, `internal/httpapi/server.go`

**Interfaces:**
- Produces:
  - `(s *Service) HandleKorapayWebhook(ctx, body []byte, signature string) error`:
    - parses `{"event","data":<raw>}` and checks `VerifySignature(secret, rawData, signature)`; failure → `ErrBadSignature`
    - for events `charge.success` and `charge.failed`, finds the payment by `data.reference` and calls `verifyKorapay` (re-query; the body's amount is ignored)
    - unknown reference or other events → nil
    - transient Query errors are returned so the handler answers 500 and Korapay retries.
  - `POST /v1/webhooks/korapay`:
    - reads the raw body (64 KB cap)
    - takes the signature from `x-korapay-signature`, falling back to `Kora-Signature` (sources disagree on the name — see ruling below)
    - responses: 200 `{"ok":true}`; 401 on `ErrBadSignature`; 500 on transient error.
  - `type Worker struct { Svc *Service; Log *slog.Logger }`; `(w *Worker) Run(ctx) error` runs jobs on tickers in the `orders.Reconciler.Run` pattern:
    - `SweepPending` every 5 min
    - `ConsumePending` every 5 min (Task 8)
    - `ReportGoogle` every 10 min (Task 10)
    - `PollVoided` every 6 h (Task 9)
    Jobs not yet implemented are absent from the list until their task adds them.
  - `(s *Service) SweepPending(ctx) error`:
    - Korapay `pending` payments older than 2 min → `verifyKorapay`
    - still `pending` after 24 h → `expired` (only after a fresh Query in the same run says not success).

- [ ] **Step 1: Write failing tests**
  - `TestWebhookBadSignatureRejected` → `ErrBadSignature`, no Query made.
  - `TestWebhookTriggersRequery`: signed `charge.success` for a pending payment whose webhook body claims amount 999999, while the fake charge says 300000 → 500 credits (body amount ignored).
  - `TestWebhookUnknownReferenceIgnored` → nil.
  - `TestSweepPendingCreditsMissedWebhook`: pending payment created 3 min ago (set `created_at` in SQL), fake `success` → succeeded after `SweepPending`.
  - `TestSweepPendingExpiresAfter24h`: created 25 h ago, fake `processing` → `expired`; created 1 min ago → untouched (no Query call recorded).
  - httpapi `TestKorapayWebhookRoute`: correct signature in header `x-korapay-signature` → 200; in `Kora-Signature` → 200; wrong → 401.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: Korapay webhook (signed, re-queried) and pending-payment sweeper`

Ruling to ledger now: *signature header name — accept both `x-korapay-signature` (developer docs) and `Kora-Signature` (support FAQ); the signature is computed over the raw `data` bytes. If the live sandbox webhook (Task 18) fails verification, re-encode `data` compactly and compare again. Cost if wrong: webhooks are rejected, and the sweeper still credits within 5 minutes.*

---

### Task 7: Google Play Developer API wrapper

**Files:**
- Create: `internal/playstore/client.go`, `internal/playstore/client_test.go`
- Modify: `internal/payments/service.go` (declare the `Play` interface if not already)

**Interfaces:**
- Produces (in `payments`):
  ```go
  type PlayPurchase struct {
      OrderID   string
      State     int    // 0 purchased, 1 canceled, 2 pending
      Consumed  bool
      AccountID string // obfuscatedExternalAccountId
      Test      bool   // purchaseType == 0
  }
  type Voided struct{ Token, OrderID string }
  type Play interface {
      GetPurchase(ctx context.Context, productID, token string) (PlayPurchase, error)
      Consume(ctx context.Context, productID, token string) error
      ReportExternal(ctx context.Context, id string, amount money.Kobo, at time.Time, extToken string) error
      RefundExternal(ctx context.Context, id string, at time.Time) error
      ListVoided(ctx context.Context, since time.Time) ([]Voided, error)
  }
  var ErrPlayNotConfigured = errors.New("payments: google play not configured")
  ```
- `playstore.Client{ Secrets payments.SecretGetter; Package func(ctx) (string, error); Endpoint string /* tests */; HTTP *http.Client /* tests */ }`:
  - Builds `androidpublisher.NewService(ctx, option.WithAuthCredentialsJSON(option.ServiceAccount, json))`, cached by SHA-256 of the JSON. Tests use `option.WithEndpoint(Endpoint)`, `option.WithoutAuthentication()`, `option.WithHTTPClient`.
  - Calls:
    - `Purchases.Products.Get`
    - `Purchases.Products.Consume`
    - `Externaltransactions.Createexternaltransaction("applications/"+pkg, tx).ExternalTransactionId(id)`
      - `OriginalPreTaxAmount{Currency:"NGN", PriceMicros: kobo·10000}`
      - `OriginalTaxAmount{Currency:"NGN", PriceMicros:"0"}` with `ForceSendFields:["PriceMicros"]`
      - `TransactionTime` RFC 3339 UTC
      - `OneTimeTransaction{ExternalTransactionToken}`
      - `UserTaxAddress{RegionCode:"NG"}`
    - `Externaltransactions.Refundexternaltransaction("applications/"+pkg+"/externalTransactions/"+id, {FullRefund:{}, RefundTime})`
    - `Purchases.Voidedpurchases.List(pkg).StartTime(ms).Type(0)`, all pages.
  - Missing service account or empty package → `ErrPlayNotConfigured`.

- [ ] **Step 1: Write failing tests** against an `httptest` server that serves the androidpublisher REST paths:
  - `TestGetPurchase`: `GET .../applications/com.vesmo.app/purchases/products/pack_500/tokens/tok1` returns `{"purchaseState":0,"consumptionState":0,"orderId":"GPA.1","obfuscatedExternalAccountId":"u-1","purchaseType":0}` → `{OrderID:"GPA.1", State:0, Consumed:false, AccountID:"u-1", Test:true}`.
  - `TestConsume`: hits `POST .../tokens/tok1:consume`.
  - `TestReportExternal`: the body has `originalPreTaxAmount.priceMicros == "3000000000"` for 300000 kobo, `originalTaxAmount.priceMicros == "0"`, `userTaxAddress.regionCode == "NG"`; the query has `externalTransactionId=VSM...`.
  - `TestRefundExternal`: path ends `/externalTransactions/VSM1:refund`, body has `fullRefund`.
  - `TestListVoidedPaginates`: two pages via `tokenPagination.nextPageToken` → 3 tokens.
  - `TestPlayNotConfigured`: no service account → `ErrPlayNotConfigured`.
- [ ] **Step 2: Run** `go test ./internal/playstore` — Expected: FAIL.
- [ ] **Step 3: Implement.** Before writing calls, confirm each method/field name with `go doc google.golang.org/api/androidpublisher/v3 <Type>`, and ledger any difference as a ruling.
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: Google Play Developer API wrapper`

---

### Task 8: Play purchase submission and consume retry

**Files:**
- Create: `internal/payments/play.go`, `internal/payments/play_test.go` (fake `Play` in test file)
- Modify: `internal/payments/worker.go`, `internal/httpapi/payments.go`, `internal/httpapi/server.go`

**Interfaces:**
- Produces:
  - `(s *Service) SubmitPlay(ctx, userID int64, productID, token string) (Payment, error)`:
    1. Pack by Play product, otherwise `ErrPackNotFound`.
    2. `GetPurchase`. If `AccountID != ""` and it differs from the user's `public_id` → `ErrPurchaseMismatch`.
    3. `INSERT ... ON CONFLICT (play_purchase_token) DO NOTHING`, then `SELECT ... FOR UPDATE`. A row owned by another user → `ErrPurchaseMismatch`. Columns:
       - `reference = "PLAY" + first 20 upper-hex chars of SHA-256(token)`
       - `expected_kobo = pack.play_kobo`
       - std rate = `(pack.credits, pack.play_kobo)`, so a Play purchase always grants exactly the pack.
    4. Outcome by state:
       - State 0 → `settle(succeeded, Paid = play_kobo, Currency "NGN", ProviderRef = OrderID)`
       - State 2 → stays pending
       - State 1 → failed.
    5. After commit, if succeeded and `play_consumed_at IS NULL`, call `Consume` and set `play_consumed_at`. On a Consume error, log it and leave it to the worker.
  - Shared helper `(s *Service) playSettle(ctx, userID int64, pack Pack, token string, p PlayPurchase) (Payment, error)`, reused by RTDN (Task 9).
  - `(s *Service) ConsumePending(ctx) error`: succeeded Play payments with `play_consumed_at IS NULL` → Consume.
  - `POST /v1/payments/play` body `{"product_id","purchase_token"}` → 200 payment JSON + `"balance"`. Errors:
    - `purchase_mismatch` 403
    - `not_found` 404
    - `unavailable` 503 for `ErrPlayNotConfigured`
    - `blocked` 403
  - Email verification is **not** required for Play: Google has charged the customer already.

- [ ] **Step 1: Write failing tests**
  - `TestSubmitPlayCreditsAndConsumes`: fake purchase state 0 → balance +pack credits, fake saw one Consume, `play_consumed_at` set.
  - `TestSubmitPlayIdempotent`: submit the same token twice → same payment id, one `topup`, balance unchanged on the second call.
  - `TestSubmitPlayOtherUserRefused`: user A submits; user B submits the same token → `ErrPurchaseMismatch`. Separately, `AccountID` = some other user's public id → `ErrPurchaseMismatch`.
  - `TestSubmitPlayPendingThenNoCredit`: state 2 → `pending`, no ledger rows, no Consume.
  - `TestConsumeRetry`: Consume fails the first time → payment succeeded, `play_consumed_at` null; `ConsumePending` → consumed.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: Google Play purchase verification, crediting and consume retry`

---

### Task 9: Play real-time notifications, voided purchases and reversals

**Files:**
- Modify: `internal/payments/play.go`, `internal/payments/service.go`, `internal/payments/worker.go`, `internal/httpapi/payments.go`, `internal/httpapi/server.go`
- Test: `internal/payments/play_test.go`, `internal/httpapi/api_test.go`

**Interfaces:**
- Produces:
  - `type PushVerifier interface { Verify(ctx context.Context, bearer, audience string) (email string, err error) }`. The real implementation uses `idtoken.Validate(ctx, bearer, audience)` and requires `email_verified == true`. It is set on `Service.Push`.
  - `(s *Service) HandleRTDN(ctx, bearer string, body []byte) error`:
    - `ErrUnavailable` when `rtdn_audience` or `rtdn_service_account` is empty
    - `ErrBadSignature` when the verifier fails or the email differs from `rtdn_service_account`
    - decodes `{"message":{"data":<base64>,"messageId"},"subscription"}`
    - dedupes `messageId` in `webhook_events` (provider `play`) and ignores a `packageName` that differs from settings
    - `oneTimeProductNotification`:
      - type 1, payment exists and pending → re-fetch and `playSettle`
      - type 1, no payment → `GetPurchase`, then the user is found by `AccountID` (users.public_id); unknown → reconcile item `play-unlinked` (ref = reference format above) + alert
      - type 2 → a pending payment becomes `failed`
    - `voidedPurchaseNotification` → `Reverse(ctx, paymentID, nil, "Google Play refund/void")` when it maps to a succeeded payment
    - `testNotification` → nil.
  - `(s *Service) Reverse(ctx, paymentID int64, adminID *int64, reason string) error`:
    - succeeded payment with `credits_granted > 0` → `ledger.KindReversal` of `−credits_granted`, plus status `reversed` and `note`
    - already reversed → nil (no second entry)
    - anything else → `ErrNotReversible`.
  - `(s *Service) PollVoided(ctx) error`: `ListVoided(now−30d)` → `Reverse` for each matching succeeded payment.
  - `POST /v1/webhooks/play`: takes the bearer from `Authorization`. Responses: 200; 401 on `ErrBadSignature`; 503 on `ErrUnavailable`; 500 on transient errors (Pub/Sub retries).

- [ ] **Step 1: Write failing tests** (fake `PushVerifier` returns the configured email for token `"good"`)
  - `TestRTDNRejectsBadToken` → `ErrBadSignature`; `TestRTDNUnconfigured` → `ErrUnavailable`.
  - `TestRTDNPurchasedCreditsUnseenPurchase`: no prior payment; fake purchase `AccountID` = user's public id → payment succeeded, credits granted.
  - `TestRTDNDuplicateMessageIgnored`: same `messageId` twice → one ledger entry and the fake's GetPurchase called once.
  - `TestRTDNUnlinkedPurchaseFlagged`: empty `AccountID` → no payment, one `play-unlinked` reconcile item.
  - `TestVoidedAfterSpendGoesNegative`: user credited 500, spends 400 (`ledger.Post` purchase on a dummy order row), voided RTDN → balance −400. `orders.Buy` for that user → `ledger.ErrInsufficient`. A second voided RTDN with a new messageId → still one reversal.
  - `TestPollVoidedReverses`: fake `ListVoided` returns the token → payment `reversed`.
  - httpapi `TestPlayWebhookRoute`: missing bearer → 401.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: Play real-time notifications, voided purchases, credit reversals`

---

### Task 10: Report Korapay purchases to Google (billing choice)

**Files:**
- Modify: `internal/payments/worker.go`, `internal/payments/worker_test.go`

**Interfaces:**
- Produces: `(s *Service) ReportGoogle(ctx) error`.
  - Reports Korapay payments that are `succeeded`, have `ext_txn_token <> ''` and `google_reported_at IS NULL`: `ReportExternal(reference, paid_kobo, settled_at, ext_txn_token)`.
    - Success → set `google_reported_at`, clear `google_report_error`.
    - Error → store `google_report_error` (first 300 chars). If `settled_at` is older than 12 h, alert `google-report:<reference>` (Google's deadline is 24 h).
  - Refunds Korapay payments that are `reversed`, reported, and have `google_refund_reported_at IS NULL`: `RefundExternal(reference, now)` → set `google_refund_reported_at`.
  - `ErrPlayNotConfigured` → no-op that run, plus one alert `google-report-unconfigured` when any payment is waiting.

- [ ] **Step 1: Write failing tests**
  - `TestReportGoogleReportsOnce`: one succeeded payment with a token → the fake received the id and amount; a second run → no new call.
  - `TestReportGoogleSkipsWithoutToken`: empty token → no call.
  - `TestReportGoogleErrorAlertsNearDeadline`: fake error, `settled_at` 13 h ago → `google_report_error` set, alert key recorded by a test `Alerter`.
  - `TestReportGoogleRefundAfterReverse`: reported then reversed → `RefundExternal` called once.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement**; add the job to `Worker.Run`.
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: report outside-Play purchases and refunds to Google`

Open item to ledger: *the tax amount is reported as ₦0 with the pre-tax amount equal to the paid amount. The owner confirms the correct VAT treatment before launch. Cost if wrong: misreported tax to Google, corrected by changing one field.*

---

### Task 11: Owner alerts stored and emailed

**Files:**
- Create: `internal/notify/alerts.go`, `internal/notify/alerts_test.go`

**Interfaces:**
- Produces: `type DBAlerter struct { DB *pgxpool.Pool; Mail mail.Mailer; OwnerEmail func(context.Context) (string, error); Now func() time.Time; Log *slog.Logger }` implementing `notify.Alerter`. `Alert(ctx, key, msg)`:
  - upserts the open row for `key` (insert, or `count = count+1, last_at, message`)
  - emails the owner (subject `"Vesmo alert: "+key`, body `msg`) when `emailed_at IS NULL OR emailed_at < now − AlertWindow`, and sets `emailed_at`
  - no owner email set, or a send error → logs at error level and still records
  - also logs every alert like `LogAlerter`.
- `ResolveAlert(ctx, q db.Querier, id int64) error`: a later alert with the same key opens a new row.

- [ ] **Step 1: Write failing tests**
  - `TestAlertRecordsAndEmailsOnce`: two alerts with the same key 5 min apart → one row with count 2 and one email sent.
  - `TestAlertEmailsAgainAfterWindow`: 31 min later → second email.
  - `TestAlertWithoutOwnerEmailStillRecords`.
  - `TestResolvedAlertReopens`: resolve, then alert again → two rows, the new one open.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: stored owner alerts with email de-duplication`

---

### Task 12: Push notifications when a code arrives (FCM)

**Files:**
- Create: `internal/notify/fcm.go`, `internal/notify/fcm_test.go`

**Interfaces:**
- Produces: `type FCMNotifier struct { DB *pgxpool.Pool; Creds func(context.Context) (string, error); Endpoint string; HTTP *http.Client; Log *slog.Logger }`.
  - `Send(ctx, userID, orderPublicID, code, text) error` (synchronous) sends to each of the user's `push_tokens` via `fcm.NewService(...)`, `Projects.Messages.Send("projects/"+projectID, ...)`.
    - `projectID` = `project_id` from the service-account JSON.
    - The service is cached by SHA-256 of the JSON.
    - Message:
      - `Notification{Title: "Your code: "+code, Body: "Tap to open your number"}`; when the code is empty: `Title "SMS received"`, Body = the first 100 runes of text
      - `Data{"type":"sms","order_id":<uuid>}`
      - `Android{Priority:"high", Notification{ChannelId:"codes"}}`
    - A 404, or a 400 whose error body contains `UNREGISTERED` → delete that token.
  - `CodeReceived(...)` (implements `Notifier`) runs `Send` in a goroutine with `context.WithoutCancel` + 10 s timeout, at most 8 at once (buffered-channel semaphore; when full, it drops and logs). The poller is never blocked.
  - Credentials not set → log and return nil.
  - Never logs the code or text.

- [ ] **Step 1: Write failing tests** against an `httptest` FCM endpoint:
  - `TestFCMSendsToEachToken`: user with 2 tokens → 2 requests to `/v1/projects/vesmo-test/messages:send`, title `"Your code: 123456"`, `data.order_id` set.
  - `TestFCMNoCodeUsesText`: code `""`, text 150 runes → body length 100 runes, title `"SMS received"`.
  - `TestFCMDeletesUnregisteredToken`: server answers 404 for token A → A removed from `push_tokens`, B kept.
  - `TestFCMNotConfiguredIsNoop`: creds `secrets.ErrNotSet` → nil, no request.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement**; confirm field names with `go doc google.golang.org/api/fcm/v1 Message` first.
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: FCM push when an SMS code arrives`

---

### Task 13: Admin accounts, TOTP, sessions, audit, CLI bootstrap

**Files:**
- Create: `internal/admin/totp.go`, `internal/admin/totp_test.go`, `internal/admin/service.go`, `internal/admin/service_test.go`, `internal/admin/audit.go`, `internal/httpapi/admin.go`
- Modify: `cmd/vesmo/cli.go`, `cmd/vesmo/main.go` (usage), `cmd/vesmo/main_test.go`, `internal/httpapi/server.go`

**Interfaces:**
- Produces:
  - `admin.NewTOTPSecret() (raw []byte, b32 string, err error)` (20 random bytes; base32 without padding); `admin.TOTPCode(raw []byte, step int64) string`; `admin.OTPAuthURI(email, b32 string) string` = `otpauth://totp/Vesmo:<email>?secret=<b32>&issuer=Vesmo&digits=6&period=30`.
  - `type Service struct { DB *pgxpool.Pool; Secrets *secrets.Store; Now func() time.Time; bcryptCost int }`
  - `Create(ctx, email, password string) (otpURI string, err error)`: password 12–72 bytes (`ErrWeakPassword`); the TOTP secret is sealed with aad `"admin_totp:"+email`.
  - `ResetTOTP(ctx, email) (otpURI string, err error)`, which also revokes sessions; `Disable(ctx, email) error`, which revokes sessions.
  - `Login(ctx, email, password, code, ip string) (token string, adminID int64, err error)`:
    - always runs one bcrypt compare (dummy hash when unknown)
    - `ErrLocked` while `locked_until > now`
    - verifies the code for steps `now/30 − 1 … +1`, accepting only `step > totp_last_step`, then stores `totp_last_step = step`
    - wrong password or code → `failed_logins+1`; at 5 → `locked_until = now+15m`, `failed_logins = 0`
    - success → `failed_logins = 0`
    - every failure returns `ErrBadLogin` (no hint which factor failed)
    - token = 32 random bytes base64url; the session stores SHA-256; expiry `now+12h`.
  - `Authenticate(ctx, token) (adminID int64, err error)` → `ErrInvalidSession` when unknown, revoked, expired, or the admin is disabled.
  - `Logout(ctx, token) error`.
  - `admin.Audit(ctx, q db.Querier, adminID int64, action, target string, detail any, ip string) error`.
  - HTTP:
    - `POST /admin/v1/login` `{"email","password","code"}` → 200 `{"token","expires_at"}`
      - 401 `bad_login`; 423 `locked`
      - per-IP limiter `"admin:"+ip`, `ratelimit.New(12*time.Second, 5)`, separate from customer auth
    - `POST /admin/v1/logout`
    - `adminAuthed(h)` middleware puts the admin id in the context
    - `adminID(r)`, `clientIP(r)` helpers
  - Every successful login and logout is audited (`admin.login`, `admin.logout`).
  - CLI:
    - `vesmo admin create --email E` (password on stdin; prints the otpauth URI once, plus "add this to your authenticator app")
    - `vesmo admin reset-totp --email E`
    - `vesmo admin disable --email E`

- [ ] **Step 1: Write failing tests**
  - `TestTOTPRFC6238Vectors`: raw `"12345678901234567890"`, step `59/30=1` → `"287082"`; step `1111111109/30` → `"081804"`; step `1234567890/30` → `"005924"`.
  - `TestLoginSuccess`: code for the current step → token; `Authenticate(token)` → the admin id.
  - `TestTOTPReplayRefused`: log in with code C, log out, log in again with the same C in the same step → `ErrBadLogin`.
  - `TestLoginLockout`: 5 wrong codes → the 6th attempt with correct credentials → `ErrLocked`; at +16 min → success.
  - `TestDisabledAdminSessionRejected`: log in, `Disable` → `Authenticate` → `ErrInvalidSession`.
  - `TestSessionExpires`: at +12h01m → `ErrInvalidSession`.
  - `TestAdminLoginRoute` (httpapi): bad code → 401 `bad_login`; good → 200; `GET /admin/v1/dashboard` without a token → 401 (route stubbed until Task 17: handler returns `{}`); an `audit_log` row `admin.login` exists.
  - `TestCLIAdminCreate` (main_test): `run(["admin","create","--email","o@x.io"])` with stdin password → output contains `otpauth://totp/Vesmo:o@x.io?secret=`.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement** (`bcryptCost` lowered in tests as in `auth`).
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: admin accounts with TOTP, sessions, lockout, audit log, CLI bootstrap`

---

### Task 14: Admin API — pricing settings, markups, popular services, credentials

**Files:**
- Create: `internal/httpapi/admin_settings.go`, `internal/httpapi/admin_test.go` (shared admin test helper: create admin, log in, return bearer)
- Modify: `internal/httpapi/server.go` (`Deps.Admin *admin.Service`, `Deps.Secrets *secrets.Store`; 5SIM calls go through the existing `Deps.Orders.FiveSim`)

**Interfaces:**
- Produces (all `adminAuthed`; every write is audited with action names as listed):
  - `GET /admin/v1/settings` → every `settings` column. Money fields are integers in their unit (`*_kobo`, `*_bp`, `low_balance_usd4`), plus `"configured"` and the pack margin `warnings` (Task 3).
  - `PUT /admin/v1/settings` (partial JSON; unknown fields → 400) → `settings.update`.
    - Validation:
      - `default_markup_bp ≥ 0`
      - `min_price_credits ≥ 1`
      - `fx_kobo_per_usd > 0`, `credit_value_kobo > 0`
      - fee bp 0–5000
      - `max_active_orders` 1–20, `cancel_limit_per_hour` 1–100
      - `public_api_url` must start with `https://` (or `http://127.0.0.1` / `http://localhost` for dev)
      - `owner_alert_email` must contain `@`
    - When the fx value changes, insert `fx_history`.
    - When any pricing field changes (fx, markup, credit value, min price, min success), run `catalog.Store.Rebuild` before responding.
    - Raising `credit_value_kobo` returns `{"warning_credits_bought_cheaper": <sum of positive balances>}`.
  - `GET /admin/v1/fx-history?limit=50`.
  - `PUT /admin/v1/markups/{product}` `{"markup_bp"}` (≥ 0) and `DELETE /admin/v1/markups/{product}` → Rebuild; `markup.set`/`markup.clear`. `GET /admin/v1/markups`.
  - `PUT /admin/v1/popular` `{"services":["whatsapp",...]}` → ranks 1..n, clears the others; unknown slug → 400; `popular.set`.
  - `GET /admin/v1/secrets` → `[{"name":"fivesim-api-key","set":true,"masked":"••••abcd","updated_at"}]` in `secrets.Order`.
  - `PUT /admin/v1/secrets/{name}` `{"value"}` → `secrets.Store.Set(..., updatedBy = "admin:<id>")`.
    - Service-account names must pass `secrets.ValidateServiceAccount`.
    - Unknown name → 404; too short → 400 `bad_request`.
    - Audit `secret.set` with the detail `{"name"}` only, **never the value**.
  - `DELETE /admin/v1/secrets/{name}` → `secret.delete`.
  - `POST /admin/v1/secrets/fivesim-api-key/test` → `{"ok":true,"balance_usd4":...}` or `{"ok":false,"error":"..."}` (5SIM `Profile` with a 10 s timeout).

- [ ] **Step 1: Write failing tests**
  - `TestAdminSettingsUpdateRebuildsAndAudits`: PUT `fx_kobo_per_usd` 160000 → 200; a listing's credits changed from before; one `fx_history` row; `audit_log` has `settings.update`.
  - `TestAdminSettingsValidation`: negative markup → 400; `public_api_url` `http://evil` → 400; unknown field → 400.
  - `TestAdminSecretSetNeverEchoed`: PUT `korapay-secret-key` `sk_live_abcdefgh1234` → GET shows `masked` ending `1234`; no response body or `audit_log.detail` contains `sk_live_abcdefgh`.
  - `TestAdminSecretServiceAccountValidated`: `google-play-service-account` with `{"type":"authorized_user"}` → 400.
  - `TestAdminFiveSimTestConnection`: fake 5SIM profile balance → `ok:true`.
  - `TestAdminPopularUnknownSlug` → 400.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: admin API for pricing, markups, popular services and credentials`

---

### Task 15: Admin API — credit packs

**Files:**
- Modify: `internal/httpapi/admin_ops.go` (create), `internal/payments/packs.go`, `internal/httpapi/admin_test.go`

**Interfaces:**
- Produces:
  - `payments.CreatePack(ctx, tx, Pack) (Pack, error)`, `UpdatePack(ctx, tx, Pack) (Pack, error)`, `ListPacks(ctx, q, includeInactive bool)`, `ReorderPacks(ctx, tx, ids []int64)`.
  - Invalid values → `ErrInvalidPack` with a message:
    - Korapay price must be whole naira ≥ ₦100
    - Play product and Play price must be set together
    - credits > 0
  - A duplicate Play product → `ErrInvalidPack`.
  - Packs are never deleted (payments reference them); deactivate instead.
  - HTTP (audited `pack.create`/`pack.update`/`pack.reorder`):
    - `GET /admin/v1/packs` → packs + `warnings`
    - `POST /admin/v1/packs`
    - `PUT /admin/v1/packs/{id}`
    - `PUT /admin/v1/packs/order` `{"ids":[...]}`
    - Responses include the current `warnings`.

- [ ] **Step 1: Write failing tests**
  - `TestAdminCreatePackWithWarning`: create 500 cr @ ₦3,000 with credit value ₦5.50 and default fees → 201, response `warnings` has `{pack_id, method:"korapay"}`.
  - `TestAdminPackValidation`: ₦150.50 → 400; Play product without a Play price → 400; duplicate Play product → 400.
  - `TestAdminDeactivatePackHidesFromPublic`: PUT `active:false` → `GET /v1/packs` no longer lists it.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: admin API for credit packs`

---

### Task 16: Admin API — orders and customers

**Files:**
- Create: `internal/orders/admin.go`, `internal/orders/admin_test.go`, `internal/admin/queries.go`
- Modify: `internal/httpapi/admin_ops.go`, `internal/httpapi/admin_test.go`

**Interfaces:**
- Produces:
  - `(s *orders.Service) AdminRefund(ctx, orderID, adminID int64, reason string) error`:
    - only for `COMPLETED` orders
    - posts `ledger.KindRefund` (unique index guards); status → `REFUNDED`, `needs_review = false`, event note `"admin refund: "+reason`
    - other states → `ErrNotActive`; empty reason → `ErrBadRequest`.
  - `(s *orders.Service) Recheck(ctx, orderID int64) (fivesim.Order, bool, error)` = `FiveSim.Check` + `ApplyRemote`, only for orders with a 5SIM id. The `/recheck` response includes the returned 5SIM order as `"remote"`, which is the "raw 5SIM data" view of spec §11.3.
  - `(s *orders.Service) ResolveReview(ctx, orderID int64) error` (clears `needs_review`).
  - `admin.ListOrders(ctx, q, f OrderFilter{Query, Status string; Review bool; BeforeID int64; Limit int})`:
    - `Query` matches order public id, phone, product or user email (ILIKE)
    - `Limit` 1–100, default 50.
  - `admin.OrderDetail(ctx, q, id)`: order + user email + SMS + `order_events` timeline + ledger rows for the order.
  - `admin.ListUsers(ctx, q, query string, beforeID int64, limit int)`; `admin.UserDetail(ctx, q, id)` (user, last 100 ledger entries, last 20 orders, last 20 payments).
  - `admin.Adjust(ctx, tx, userID, adminID int64, credits money.Credits, reason string)` → `ledger.KindAdjustment`. Negative adjustments are capped by the ledger rules (→ `ErrInsufficient` → 409).
  - `admin.SetBlocked(ctx, tx, userID int64, blocked bool)`: blocking also revokes the user's refresh tokens.
  - HTTP (audited: `order.refund`, `order.recheck`, `order.resolve`, `user.adjust`, `user.block`, `user.unblock`):
    - `GET /admin/v1/orders`, `GET /admin/v1/orders/{id}`
    - `POST /admin/v1/orders/{id}/refund` `{"reason"}`, `/recheck`, `/resolve`
    - `GET /admin/v1/users`, `GET /admin/v1/users/{id}`
    - `POST /admin/v1/users/{id}/adjust` `{"credits","reason"}`, `/block`, `/unblock`.

- [ ] **Step 1: Write failing tests**
  - `TestAdminRefundCompletedOrder`: COMPLETED order 302 credits → balance +302, status REFUNDED; a second call → `ErrNotActive`; one `refund` ledger row.
  - `TestAdminRefundRequiresReason` → `ErrBadRequest`.
  - `TestAdminOrdersFilterReview`: one `needs_review` order among three → `review=true` returns 1.
  - `TestAdminAdjustAudited`: +100 with reason → balance +100, ledger `adjustment` with `admin_id`, audit `user.adjust`; empty reason → 400.
  - `TestAdminBlockRevokesSessions`: block → the user's refresh fails; `POST /v1/orders` → 403 `blocked`.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: admin API for orders and customers`

---

### Task 17: Admin API — payments, reconciliation, alerts, audit log, dashboard

**Files:**
- Modify: `internal/admin/queries.go`, `internal/httpapi/admin_ops.go`, `internal/httpapi/admin_test.go`

**Interfaces:**
- Produces:
  - `GET /admin/v1/payments?provider=&status=&unreported=1&q=`, where `unreported` = succeeded Korapay payments with a token and `google_reported_at IS NULL`. `GET /admin/v1/payments/{id}`.
  - `(s *payments.Service) Recheck(ctx, paymentID int64) (Payment, error)` (exported for the admin API): Korapay → `verifyKorapay`; Play → `GetPurchase` + `playSettle`. Any status other than `pending` returns the payment unchanged.
  - `POST /admin/v1/payments/{id}/recheck` → `Recheck`.
  - `POST /admin/v1/payments/{id}/reverse` `{"reason"}` → `payments.Service.Reverse(..., &adminID, reason)`. Audited `payment.recheck` / `payment.reverse`.
  - `GET /admin/v1/reconcile?open=1`, `POST /admin/v1/reconcile/{id}/resolve` (`reconcile.resolve`).
  - `GET /admin/v1/alerts?open=1`, `POST /admin/v1/alerts/{id}/resolve` (`alert.resolve`).
  - `GET /admin/v1/audit?before=&limit=`.
  - `admin.Dashboard(ctx, q, from time.Time) (Dashboard, error)` + `GET /admin/v1/dashboard?period=today|7d|30d|all` (default `30d`):
    - `fivesim_balance_usd4` (live `Profile`, 5 s timeout; `null` + `fivesim_error` on failure)
    - `cash_in_kobo` = Σ `paid_kobo − provider_fee_kobo − google_fee_kobo` over `succeeded` payments settled in the period
    - `cash_out_kobo` = Σ `cost_usd4·fx_kobo_per_usd/10000` over `COMPLETED` orders created in the period
    - `est_profit_kobo` = Σ `credits·credit_value_kobo − cost_usd4·fx_kobo_per_usd/10000` over the same orders; `top_services` (product, orders, est profit) top 10
    - `credits_held` = Σ positive balances; `negative_accounts` count
    - `active_orders`
    - `success_rate_bp` = completed / (completed + refunded) in the period (0 when no orders)
    - `review_queue`, `open_reconcile`, `open_alerts` (the latest 20 open alerts).

- [ ] **Step 1: Write failing tests**
  - `TestAdminReversePayment`: the user's only credits are 500 from a succeeded payment, unspent. Reversing it with a reason → balance 0, status `reversed`, a `payment.reverse` audit row. A second reverse → 200 with no new ledger row. Reversing a `pending` payment → 409 `not_reversible`.
  - `TestAdminUnreportedFilter`: two Korapay payments, one reported → `unreported=1` returns 1.
  - `TestDashboardFigures`: seed one succeeded payment (paid 300000, Korapay fee 4500, Google fee 33000) and one COMPLETED order (cost 6000 usd4, fx 150000, credits 302, credit value 550). Expect `cash_in_kobo` 262500, `cash_out_kobo` 90000, `est_profit_kobo` 302·550 − 90000 = 76100, and `success_rate_bp` 10000.
  - `TestDashboardFiveSimDown`: fake 5SIM 503 → 200 with `fivesim_balance_usd4: null` and an `fivesim_error`.
  - `TestAuditLogPaginates`: 3 audit rows, `limit=2` → 2 newest, then `before=<id>` → 1.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: admin API for payments, reconciliation, alerts, audit log and dashboard`

---

### Task 18: Wire everything into `serve`, document setup, live sandbox check

**Files:**
- Modify: `cmd/vesmo/main.go`, `cmd/vesmo/main_test.go`, `backend/README.md`, `docs/backend-core-decisions.md` (append a "Plan 1B" section with this plan's rulings)

**Interfaces:**
- Consumes: everything above.
- `serve` builds:
  - `korapay.Client{BaseURL: cfg.KorapayBaseURL, SecretKey: sec.Get(korapay_secret_key)}`
  - `playstore.Client{Secrets: sec, Package: settings play_package_name}`
  - a `payments.Service` with an `idtoken`-backed `PushVerifier`
  - `notify.DBAlerter{Mail: SettingsMailer, OwnerEmail: settings owner_alert_email}`, used by orders, payments and the reconciler (replaces `LogAlerter`)
  - `notify.FCMNotifier{Creds: sec.Get(firebase_service_account)}`, replacing `LogNotifier`
  - `admin.Service`
  - the `payments.Worker` started like the other workers
  - httpapi `Deps` with all new fields.
- README:
  - bootstrap the first admin with `vesmo admin create`
  - set credentials in admin (or `vesmo secrets set`)
  - webhook URLs `https://api.vesmo.techfamz.com/v1/webhooks/korapay` and `/v1/webhooks/play`
  - RTDN push subscription with authentication: the audience and service-account email go into the admin settings
  - the app must set `obfuscatedAccountId` = the user's `public_id` on Play purchases and send the billing-choice `externalTransactionToken` with Korapay starts (input for Plan 3)
  - nginx must proxy `admin.vesmo.techfamz.com/admin/v1/` to the binary and set `X-Real-IP` (input for Plan 4).

- [ ] **Step 1: Write failing test** `TestServeSmokePaymentsAndAdmin` (extend the existing smoke test). Start `serve` on `127.0.0.1:0` with a test DB, then check:
  - `GET /v1/packs` → 200
  - `POST /admin/v1/login` with a CLI-created admin and the current TOTP → 200
  - `GET /admin/v1/dashboard` with that token → 200
  - `POST /v1/webhooks/korapay` with no signature → 401.
- [ ] **Step 2: Run** `go test ./cmd/vesmo` — Expected: FAIL.
- [ ] **Step 3: Implement the wiring and docs.**
- [ ] **Step 4: Run** `go test -count=1 ./...` and `go vet ./...` — Expected: all PASS, vet clean.
- [ ] **Step 5: Live check (owner-gated, Korapay sandbox only).** Stop and ask the owner for a Korapay **test** secret key. With it:
  1. Start a ₦100 test pack payment through a dev server.
  2. Pay on the sandbox checkout with Korapay's test card.
  3. Confirm the credits arrive through the webhook (via a tunnel, if the owner provides one) or through the sweeper/`check`.
  Record the real webhook header name and signature behaviour in `docs/backend-core-decisions.md`. Skip with a ledger note if the owner has no Korapay account yet. Google Play and FCM live checks wait for the Play Console app (Plan 3).
- [ ] **Step 6: Commit** `feat: serve wires payments, admin API, push and stored alerts`

---

## Not in this plan (by design)

- Flutter-side billing choice UI, Play Billing Library integration, FCM token registration UX → Plan 3.
- The admin web UI → Plan 2 (consumes the `/admin/v1` API above).
- nginx, TLS, backups → Plan 4.
- Admin user management via the web UI (CLI only in v1); automatic exchange-rate fetching; referral bonuses.
