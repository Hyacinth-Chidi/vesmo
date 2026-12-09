# Vesmo Backend Core Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A single Go binary that keeps the 5SIM catalogue priced in credits, lets signed-in customers buy one-time numbers with credits, watches orders until the code arrives, and refunds automatically when it doesn't.

**Architecture:**
- One Go module at `backend/`: standard-library HTTP server, PostgreSQL via pgx, and background workers in the same process (catalogue refresher, order poller, reconciler).
- Money is integer-only: credits, kobo, and USD in units of $0.0001.
- The ledger is append-only with a cached balance updated in the same transaction.
- Everything that talks to 5SIM goes through one rate-limited client, with a fake 5SIM server for tests.

**Tech Stack:**
- Go ≥ 1.22 (`net/http` method+path patterns, `log/slog`)
- PostgreSQL ≥ 15
- `github.com/jackc/pgx/v5` (pgxpool, CopyFrom)
- `github.com/pressly/goose/v3` (embedded SQL migrations)
- `github.com/golang-jwt/jwt/v5`
- `golang.org/x/crypto/bcrypt`
- `golang.org/x/time/rate`
- `google.golang.org/api/idtoken`
- `github.com/google/uuid`

**Spec:** `docs/superpowers/specs/2026-12-08-vesmo-design.md`. API facts: `docs/5sim-api-reference.md`, including its "Phase 0 results" section once Plan 0 is done.

**Out of scope here (Plan 1B):** Korapay, Google Play Billing, the admin HTTP API, two-factor admin login, FCM push, email alerts. This plan defines the `notify.Notifier` and `notify.Alerter` interfaces with log-only implementations that 1B replaces.

## Global Constraints

- **The 5SIM API key is a database-managed system secret (owner's decision).**
  - It is stored AES-256-GCM-encrypted in the `secrets` table (Task 2b), never in env or config files.
  - It is read through `secrets.Store`, so changes apply within 30 s without a restart.
  - It is never logged or returned in plain text; displays use the masked form.
- **The server environment holds only** `DATABASE_URL`, `JWT_SECRET` and `SETTINGS_ENCRYPTION_KEY` (base64 of 32 random bytes).
- **No floats in the money path.**
  - `money.Credits`, `money.Kobo` and `money.USD4` (1 unit = $0.0001) are `int64`.
  - 5SIM decimals are parsed from JSON number text, never via `float64`.
- **Order statuses are exactly:** `CREATED`, `ACTIVE`, `COMPLETED`, `REFUNDED`, `FAILED`.
- **Ledger kinds are exactly:** `topup`, `bonus`, `purchase`, `refund`, `reversal`, `adjustment`.
  - Each order has exactly one `purchase` and at most one `refund`.
  - Each payment has at most one `topup` and at most one `reversal` (unique indexes).
- **Default timings and limits** (all overridable by env, §Task 14):

| Setting | Default |
|---|---|
| catalogue refresh | 10 min |
| order poll | 4 s |
| 5SIM rate limit | 20 req/s (burst 5) |
| reconcile | 15 min |
| 5SIM balance check | 5 min |
| balance verification | 24 h |
| expiry grace | 2 min |
| stuck-order review | 10 min after expiry |
| CREATED recovery | after 1 min |
| max active orders per customer | 3 |
| cancel limit | 5 per hour |

- **The full price list is never decoded into memory at once.** It is stream-decoded and fed to `COPY`.
- **Customers see order `public_id` (UUID)**, never internal ids.
- **All times are UTC** and `timestamptz`.
- **JSON error shape:** `{"error":{"code":"<snake_case>","message":"<human text>"}}`, plus extra fields where stated.
- **DB tests need `TEST_DATABASE_URL`.** Each test gets its own schema via `dbtest.New(t)`.
- **Check library APIs (pgx, goose, jwt, idtoken) against current docs** (Context7) before writing calls.

## Review Focus

1. **Double-tap Buy or a network retry** with the same idempotency key must return the same order with one debit. *(Test in Task 9: `TestBuyIdempotent`.)*
2. **Two simultaneous buys when the balance covers only one:** exactly one succeeds, and the balance never goes negative. *(Task 9: `TestBuyConcurrentInsufficient`.)*
3. **5SIM times out or returns 5xx during buy.** We don't know whether a number was bought, so the order stays `CREATED` (no instant refund) and recovery settles it. *(Task 9: `TestBuyAmbiguousFailureStaysCreated`; Task 12: `TestRecoverCreated*`.)*
4. **The same SMS comes back on every poll:** it is stored once and notified once. *(Task 10: `TestApplyRemoteDedupesSMS`.)*
5. **Server restart mid-order:** ACTIVE orders resume polling from the DB, and CREATED orders are recovered. *(Task 11: `TestPollerResumesActiveFromDB`; Task 12.)*

---

## File Structure

```
backend/
  go.mod                         module vesmo
  cmd/vesmo/main.go              subcommands: serve, migrate, settings, credits
  internal/config/config.go      Config from env
  internal/db/db.go              Open pool, WithTx
  internal/db/migrations/*.sql   goose migrations (embedded)
  internal/db/migrate.go         Migrate(ctx, pool)
  internal/dbtest/dbtest.go      per-test schema + migrations
  internal/money/money.go        Credits, Kobo, USD4, ParseUSD4, FormatUSD4
  internal/secrets/secrets.go    encrypted system secrets (5SIM key; later payment keys)
  internal/fivesim/client.go     5SIM HTTP client + limiter/backoff
  internal/fivesim/types.go      Order, SMS, Profile, Country, Offer
  internal/fivesim/errors.go     error mapping
  internal/fivesim/prices.go     DecodePrices (streaming)
  internal/fivesim/testdata/prices_sample.json
  internal/fivesim/fivesimtest/server.go   fake 5SIM for tests
  internal/pricing/pricing.go    Settings, CreditPrice, MaxCost
  internal/catalog/store.go      settings, offers, listings, queries
  internal/catalog/refresh.go    Refresh + Refresher worker
  internal/catalog/names.go      curated popular services
  internal/ledger/ledger.go      Post, History, VerifyBalances
  internal/auth/service.go       register/login/google/refresh/codes
  internal/auth/tokens.go        JWT + opaque refresh tokens
  internal/mail/mail.go          Mailer interface, LogMailer, SMTPMailer
  internal/notify/notify.go      Notifier, Alerter interfaces + log impls
  internal/orders/service.go     Buy, Cancel, ReportUsed, Done, ReportProblem, Get, List
  internal/orders/apply.go       ApplyRemote (state transitions)
  internal/orders/poller.go      Poller worker
  internal/orders/reconcile.go   Reconciler worker
  internal/httpapi/server.go     routes, middleware, JSON helpers
  internal/httpapi/catalog.go    public catalogue handlers
  internal/httpapi/auth.go       auth handlers
  internal/httpapi/me.go         profile, ledger, push tokens
  internal/httpapi/orders.go     order handlers
```

---

### Task 1: Toolchain, repo, module skeleton, DB and migrations

**Files:**
- Create: `.gitignore` (root): `backend/bin/`, `*.env`, `.env*`, `phase0/results/`
- Create: `backend/go.mod`, `backend/internal/config/config.go`, `backend/internal/db/db.go`, `backend/internal/db/migrate.go`, `backend/internal/db/migrations/00001_settings.sql`, `backend/internal/dbtest/dbtest.go`
- Test: `backend/internal/dbtest/dbtest_test.go`

**Interfaces:**
- Produces:
  - `config.Load() (config.Config, error)`, reading env (fields listed in Task 14)
  - `db.Open(ctx, url string) (*pgxpool.Pool, error)`
  - `db.WithTx(ctx, pool, func(pgx.Tx) error) error`: commits on nil, rolls back on error or panic
  - `db.Migrate(ctx, pool) error`: goose up with embedded `migrations/*.sql`
  - `dbtest.New(t *testing.T) *pgxpool.Pool`: creates schema `t_<8 random hex>`, sets `search_path` via pool `RuntimeParams`, runs `db.Migrate`, drops the schema on cleanup. Calls `t.Skip` if `TEST_DATABASE_URL` is unset.
- Migration `00001_settings.sql`: a single-row `settings` table, created here so the migration pipeline is proven.

```sql
CREATE TABLE settings (
  id int PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  fx_kobo_per_usd bigint NOT NULL DEFAULT 0,
  default_markup_bp bigint NOT NULL DEFAULT 3000,
  credit_value_kobo bigint NOT NULL DEFAULT 0,
  min_price_credits bigint NOT NULL DEFAULT 10,
  min_success_rate_bp int NOT NULL DEFAULT 0,
  max_active_orders int NOT NULL DEFAULT 3,
  cancel_limit_per_hour int NOT NULL DEFAULT 5,
  low_balance_usd4 bigint NOT NULL DEFAULT 50000,
  updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO settings DEFAULT VALUES;
```

- [ ] **Step 1: Install tools.**
  - `winget install GoLang.Go`
  - PostgreSQL 16+ (EDB installer or winget)
  - Create a login role and an empty DB `vesmo_test`
  - Set `TEST_DATABASE_URL=postgres://<user>:<pass>@localhost:5432/vesmo_test?sslmode=disable`

  Verify: `go version` prints ≥ 1.22, and `psql "$TEST_DATABASE_URL" -c "select 1"` returns 1.
- [ ] **Step 2:** `git init` at the workspace root. Add `.gitignore`. Run `go mod init vesmo` in `backend/`.
- [ ] **Step 3: Write the failing test** `TestNewRunsMigrations`:
  - `pool := dbtest.New(t)`
  - `select count(*) from settings` returns 1
  - `select max_active_orders from settings` returns 3
- [ ] **Step 4:** Run `cd backend && go test ./internal/dbtest/...`. Expected: FAIL (package missing).
- [ ] **Step 5:** Implement `config`, `db`, `migrate` and `dbtest` as specified.
- [ ] **Step 6:** Run `go test ./internal/dbtest/...`. Expected: PASS.
- [ ] **Step 7: Commit** `chore: scaffold backend module, db, migrations, test helper`

### Task 2: Money types

**Files:** Create `backend/internal/money/money.go`; Test `backend/internal/money/money_test.go`

**Interfaces:**
- Produces:
  - `type Credits int64`, `type Kobo int64`, `type USD4 int64`
  - `ParseUSD4(s string) (USD4, error)`: decimal text with ≤ 8 fractional digits, rounded half-up to 4 decimals. Errors on negative, empty or exponent forms.
  - `FormatUSD4(v USD4) string`: always 4 decimals, e.g. `"0.2769"`

- [ ] **Step 1: Write the failing table test** `TestParseUSD4`:

| Input | Expected |
|---|---|
| `"0.2769"` | `2769` |
| `"21"` | `210000` |
| `"0.06"` | `600` |
| `"10.7"` | `107000` |
| `"0.76923"` | `7692` |
| `"0.76925"` | `7693` |
| `"1e-3"` | error |
| `"-1"` | error |

  Also `TestFormatUSD4`: `FormatUSD4(8517)=="0.8517"`, `FormatUSD4(210000)=="21.0000"`.
- [ ] **Step 2:** Run `go test ./internal/money/`. Expected: FAIL.
- [ ] **Step 3:** Implement with string splitting on `.`, with no `strconv.ParseFloat`.
- [ ] **Step 4:** Run the test. Expected: PASS.
- [ ] **Step 5: Commit** `feat(money): integer money types and 5SIM decimal parsing`

### Task 2b: Encrypted system secrets

**Files:** Create `backend/internal/db/migrations/00002_secrets.sql`, `backend/internal/secrets/secrets.go`; Test `backend/internal/secrets/secrets_test.go`

**Interfaces:**
- **Migration:** `secrets(name text PRIMARY KEY, nonce bytea NOT NULL, ciphertext bytea NOT NULL, last4 text NOT NULL, updated_at timestamptz NOT NULL DEFAULT now(), updated_by text NOT NULL)`
- Produces:

```go
const FiveSimAPIKey = "fivesim_api_key"
var ErrNotSet, ErrBadEncryptionKey, ErrDecrypt error
type Store struct{ /* DB, aead, cache */ }
func New(db *pgxpool.Pool, encryptionKeyB64 string) (*Store, error) // key must decode to exactly 32 bytes, else ErrBadEncryptionKey
func (s *Store) Set(ctx context.Context, name, value, updatedBy string) error
func (s *Store) Get(ctx context.Context, name string) (string, error)       // ErrNotSet; cached 30 s; Set invalidates the cache entry
func (s *Store) Masked(ctx context.Context, name string) (masked string, updatedAt time.Time, err error) // "••••" + last4
func (s *Store) Delete(ctx context.Context, name string) error
```

- **Encryption:**
  - AES-256-GCM with a fresh random 12-byte nonce per `Set`
  - **additional authenticated data = `name`**, so a ciphertext copied onto a different secret name fails to decrypt
  - `last4` = the last 4 characters of the value (the whole value if it is shorter)
  - empty values are rejected
- **Nothing here logs values.**

- [ ] **Step 1: Write the failing tests:**
  - `TestSetGetRoundTrip`
  - `TestCiphertextHasNoPlaintext`: the stored `ciphertext` bytes do not contain the value
  - `TestWrongKeyCannotDecrypt`: a second `Store` with a different key gets `ErrDecrypt`
  - `TestCiphertextBoundToName`: copying row A's nonce and ciphertext onto row B by SQL makes `Get(B)` return `ErrDecrypt`
  - `TestGetNotSet`
  - `TestMasked`: `"abcdef123456"` gives `"••••3456"`
  - `TestSetInvalidatesCache`
  - `TestBadEncryptionKey`: a 16-byte key gives `ErrBadEncryptionKey`
- [ ] **Step 2:** Run `go test ./internal/secrets/`. Expected: FAIL.
- [ ] **Step 3:** Implement with `crypto/aes` + `crypto/cipher`.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5: Commit** `feat(secrets): AES-GCM encrypted system secrets store`

### Task 3: 5SIM client and fake server

**Files:**
- Create: `backend/internal/fivesim/{types.go,errors.go,client.go}`, `backend/internal/fivesim/fivesimtest/server.go`
- Test: `backend/internal/fivesim/client_test.go`

**Interfaces:**
- Consumes: `money.ParseUSD4`
- Produces:

```go
type Profile struct { Balance, FrozenBalance money.USD4; Rating int }
type Country struct { Slug, Name, ISO, Prefix string }
type SMS     struct { CreatedAt, Date time.Time; Sender, Text, Code string }
type Order   struct { ID int64; Phone, Operator, Product, Country, Status string
                      Price money.USD4; CreatedAt, Expires time.Time; SMS []SMS }

type KeyFunc func(ctx context.Context) (string, error)   // prod: secretsStore.Get(ctx, secrets.FiveSimAPIKey)
func New(baseURL string, key KeyFunc, rps float64, hc *http.Client) *Client
// /guest/* calls never call KeyFunc. /user/* calls do; if it returns secrets.ErrNotSet (or ""), they fail with ErrNoAPIKey without any HTTP request.
func (c *Client) Profile(ctx) (Profile, error)
func (c *Client) Countries(ctx) ([]Country, error)               // GET /guest/countries; Name = text_en, ISO/Prefix = first key of iso/prefix maps
func (c *Client) BuyActivation(ctx, country, operator, product string, maxPrice money.USD4) (Order, error) // maxPrice 0 → no maxPrice param
func (c *Client) Check(ctx, id int64) (Order, error)
func (c *Client) Finish(ctx, id int64) (Order, error)
func (c *Client) Cancel(ctx, id int64) (Order, error)
func (c *Client) Ban(ctx, id int64) (Order, error)
func (c *Client) ListOrders(ctx, limit, offset int) ([]Order, error) // /user/orders?category=activation&limit=&offset=&order=id&reverse=true → Data
// Client fields settable for tests: BackoffMin (default 2s), BackoffMax (default 60s)
```

- **Errors** (`errors.go`), mapped from the HTTP status and the **trimmed, lower-cased** plain-text body:
  - `ErrNoFreePhones` ← "no free phones"
  - `ErrNotEnoughBalance` ← "not enough user balance"
  - `ErrNotEnoughRating` ← "not enough rating"
  - `ErrOrderHasSMS` ← "order has sms"
  - `ErrOrderExpired` ← "order expired"
  - `ErrOrderNotFound` ← "order not found" or 404
  - `ErrHostingOrder` ← "hosting order"
  - `ErrServerOffline` ← "server offline"
  - `ErrUnauthorized` ← 401
  - `ErrNoAPIKey`: no key configured (from `KeyFunc`), no request sent
  - `ErrRateLimited` ← 429 or 503
  - `*APIError{Status int; Body string}` for any other non-2xx
  - `ErrTransport` (wrapping the cause) for network or timeout errors, or a 5xx with an empty body. **This is the "ambiguous" error class.**
  - Add any extra error strings found in Phase 0 (for example a cancel-too-early message) as named sentinels.
- **Rate limiting and backoff:**
  - Every request waits on a `rate.Limiter(rps, 5)`.
  - After `ErrRateLimited`, all calls wait out a shared cool-down: BackoffMin, doubling up to BackoffMax, reset to zero on the next success.
  - The failing call returns `ErrRateLimited`; it does not retry by itself.
- **The key** is sent only in the `Authorization` header. `APIError.Body` must never contain it.
- **`fivesimtest.Server`** (httptest-based; times serialised RFC 3339; prices as JSON numbers):

```go
func NewServer(t *testing.T) *Server   // s.URL
func (s *Server) SetProfile(p fivesim.Profile)
func (s *Server) OnBuy(fn func(country, operator, product, maxPrice string) (status int, body string))
func (s *Server) SetOrder(o fivesim.Order)                       // served by /user/check/{id}
func (s *Server) OnAction(action string, fn func(id int64) (status int, body string)) // "cancel"|"ban"|"finish"
func (s *Server) SetOrdersList(orders []fivesim.Order)
func (s *Server) ServePricesFile(path string)                    // /guest/prices
func (s *Server) SetCountries(cs []fivesim.Country)
func (s *Server) Calls(pathPrefix string) int
func OrderJSON(o fivesim.Order) string                           // 5SIM wire format, for OnBuy/OnAction bodies
```

- [ ] **Step 1: Write the failing tests:**
  - `TestBuyParsesOrder`: fake returns the docs' buy example JSON. Expect `ID==11631253`, `Phone=="+447350690992"`, `Price==210000`, `Status=="PENDING"`, and `Expires` 15 min after `CreatedAt`.
  - `TestBuyPassesMaxPrice`: `maxPrice=8517` sends query `maxPrice=0.8517`; `maxPrice=0` sends no param.
  - `TestErrorMapping`: table over body/status → sentinel, covering every mapping above, including `"No free phones\n"` → `ErrNoFreePhones`.
  - `TestRateLimitedCooldown`: with BackoffMin=10ms, the fake answers 429 then 200. The first call returns `ErrRateLimited`, and the second succeeds no earlier than 10ms later.
  - `TestTransportErrorIsAmbiguous`: a server that closes the connection gives `errors.Is(err, fivesim.ErrTransport)`.
  - `TestAPIKeyNotInErrors`: the key string does not appear in `err.Error()` for any error.
  - `TestNoAPIKey`: with a `KeyFunc` returning `secrets.ErrNotSet`, `Profile` returns `ErrNoAPIKey` and the fake saw 0 `/user/` calls, while `Countries` (guest) still works.
  - `TestKeyReadPerCall`: changing what `KeyFunc` returns between two calls makes the second request carry the new `Authorization` header (no restart needed).
- [ ] **Step 2:** Run `go test ./internal/fivesim/...`. Expected: FAIL.
- [ ] **Step 3:** Implement types, errors, client and fake server.
- [ ] **Step 4:** Run `go test ./internal/fivesim/...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(fivesim): rate-limited 5SIM client, error mapping, fake server`

### Task 4: Streaming price decoder

**Files:** Create `backend/internal/fivesim/prices.go`, `backend/internal/fivesim/testdata/prices_sample.json`; Test `backend/internal/fivesim/prices_test.go`

**Interfaces:**
- Produces:
  - `type Offer struct { Country, Product, Operator string; Cost money.USD4; Count int64; RateBP *int32 }`. RateBP is `rate × 100`, rounded; `nil` when `rate` is absent.
  - `func DecodePrices(r io.Reader, fn func(Offer) error) error`: walks `{country:{product:{operator:{...}}}}` with `json.Decoder.Token()`, decoding one operator object at a time with `UseNumber()`. Unknown fields (`rate1`, `rate720`, ...) are ignored.
  - `func (c *Client) PricesStream(ctx, fn func(Offer) error) error`: `GET /guest/prices` into `DecodePrices`.
- Fixture `prices_sample.json` (exact content):

```json
{"nigeria":{"whatsapp":{"virtual2":{"cost":0.2769,"count":0,"rate":0},
                        "virtual34":{"cost":0.2769,"count":2299967,"rate":0,"rate24":0}},
            "telegram":{"virtual34":{"cost":0.32,"count":5000}}},
 "usa":{"whatsapp":{"virtual8":{"cost":0.85,"count":26329,"rate":22.92,"rate1":22.92},
                    "virtual28":{"cost":1.9231,"count":23124,"rate":6.36},
                    "virtual58":{"cost":6.6,"count":0}}},
 "england":{"facebook":{"vodafone":{"cost":21,"count":10,"rate":99.99}},
            "telegram":{"virtual2":{"cost":0.5,"count":0}}}}
```

- [ ] **Step 1: Write the failing test** `TestDecodePricesSample`:
  - 8 offers are emitted
  - `usa/whatsapp/virtual8` has `Cost==8500`, `Count==26329`, `*RateBP==2292`
  - `nigeria/telegram/virtual34` has `RateBP==nil`
  - `england/facebook/vodafone` has `Cost==210000`, `*RateBP==9999`
  - `nigeria/whatsapp/virtual2` has `*RateBP==0`

  Also `TestDecodePricesStopsOnCallbackError`: the callback returns an error on the first offer, and `DecodePrices` returns that error.
- [ ] **Step 2:** Run `go test ./internal/fivesim/ -run Prices`. Expected: FAIL.
- [ ] **Step 3:** Implement `DecodePrices` and `PricesStream`.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5: Commit** `feat(fivesim): streaming price decoder`

### Task 5: Pricing rules

**Files:** Create `backend/internal/pricing/pricing.go`; Test `backend/internal/pricing/pricing_test.go`

**Interfaces:**
- Produces:

```go
type Settings struct {
  FXKoboPerUSD money.Kobo; DefaultMarkupBP int64; CreditValueKobo money.Kobo
  MinPriceCredits money.Credits; MinSuccessRateBP int32
  MaxActiveOrders, CancelLimitPerHour int; LowBalance money.USD4
}
func (s Settings) Configured() bool                                    // FXKoboPerUSD > 0 && CreditValueKobo > 0
func CreditPrice(cost money.USD4, s Settings, markupBP int64) money.Credits
func MaxCost(credits money.Credits, s Settings, markupBP int64) money.USD4
```

- **Formulas** (spec §7). Use `math/big` so nothing overflows.

```
CreditPrice = max(MinPriceCredits, ceil( cost × FX × (10000 + markupBP) / (10000 × 10000 × CreditValue) ))
MaxCost     = floor( credits × 10000 × 10000 × CreditValue / (FX × (10000 + markupBP)) )
```

- [ ] **Step 1: Write the failing tests.** Use `S := Settings{FXKoboPerUSD:150000, CreditValueKobo:550, MinPriceCredits:10, DefaultMarkupBP:3000}`.
  - `TestCreditPriceSpecExample`: `CreditPrice(8500,S,3000)==302`
  - `TestCreditPriceSmall`: `CreditPrice(600,S,3000)==22`
  - `TestCreditPriceMinFloor`: `CreditPrice(100,S,3000)==10`
  - `TestMaxCostCoversCost`: `MaxCost(302,S,3000)==8517`
  - `TestMaxCostRoundTrip`: for costs 1..200000 step 997, `MaxCost(CreditPrice(c,S,3000),S,3000) >= c`
  - `TestNoOverflow`: `CreditPrice(10_000_000, Settings{FXKoboPerUSD:10_000_000, CreditValueKobo:550, MinPriceCredits:10}, 100_000) == 200_000_000`
  - `TestConfigured`: zero FX or zero credit value gives false
- [ ] **Step 2:** Run `go test ./internal/pricing/`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5: Commit** `feat(pricing): credit price and max-cost rules`

### Task 6: Catalogue store, refresh and listings

**Files:**
- Create: `backend/internal/db/migrations/00003_catalog.sql`, `backend/internal/catalog/{store.go,refresh.go,names.go}`
- Test: `backend/internal/catalog/catalog_test.go`

**Interfaces:**
- Consumes: `fivesim.DecodePrices`/`PricesStream`, `fivesim.Country`, `pricing.*`, `fivesimtest.Server`, `dbtest.New`
- **Migration tables:**
  - `service_markups(product text PK, markup_bp bigint NOT NULL)`
  - `services(slug text PK, name text NOT NULL, popular_rank int NULL)`
  - `countries(slug text PK, name text, iso text, prefix text)`
  - `offers(country, product, operator text, cost_usd4 bigint, stock bigint, rate_bp int NULL, PRIMARY KEY(country,product,operator))`
  - `listings(product, country text, credits bigint, max_cost_usd4 bigint, rate_bp int NULL, in_stock boolean NOT NULL, PRIMARY KEY(product,country))`
  - index `listings(product)`
- Produces:

```go
type PriceSource interface {
  PricesStream(ctx, func(fivesim.Offer) error) error
  Countries(ctx) ([]fivesim.Country, error)
}
type Store struct{ DB *pgxpool.Pool }
func LoadSettings(ctx, q db.Querier) (pricing.Settings, error)   // db.Querier = pgx Query/QueryRow/Exec subset, add to internal/db
func (s *Store) Refresh(ctx, src PriceSource) (offers int, err error)
func (s *Store) Rebuild(ctx) error
func (s *Store) Services(ctx, q string, popularOnly bool, limit int) ([]ServiceItem, error)
func (s *Store) Countries(ctx, product, sort, q string) ([]CountryItem, error) // sort "success" (default) | "price"; q filters country name/slug
func (s *Store) Listing(ctx, product, country string) (Listing, error)         // ErrNotListed; out-of-stock listings ARE returned (InStock=false)
type ServiceItem struct { Slug, Name string; FromCredits *money.Credits; InStock bool; CountryCount int; PopularRank *int }
type CountryItem struct { Slug, Name, ISO, Prefix string; Credits money.Credits; SuccessRateBP *int32; InStock bool }
type Listing struct { Product, Country string; Credits money.Credits; MaxCost money.USD4; MarkupBP int64; InStock bool }
type Refresher struct { Store *Store; Src PriceSource; Every time.Duration; Log *slog.Logger }
func (r *Refresher) Run(ctx) error   // refresh immediately, then every Every; logs and continues on error
```

- **Refresh:** in one transaction, `DELETE FROM offers`, then `CopyFrom` fed by a goroutine running `PricesStream` (streaming). Then upsert `countries`, then upsert `services` for every product seen, then `Rebuild`.
- **Rebuild** (in one transaction, delete then insert `listings`). **Every (product, country) pair in `offers` gets a listing**, because the owner wants the full 5SIM catalogue visible:
  - stream all offers ordered by product, country, `stock > 0 DESC`, cost
  - **in-stock pairs** (some operator with `stock > 0`):
    - `minCost` = cheapest in-stock cost
    - `markup` = `service_markups` row or `DefaultMarkupBP`
    - `credits = CreditPrice(minCost)`, `maxCost = MaxCost(credits)`
    - `rate_bp` = max non-null `rate_bp` among in-stock offers with `cost ≤ maxCost`
    - `in_stock = true`
  - **out-of-stock pairs:** `minCost` = cheapest cost over all operators, the same formulas, `rate_bp` = max non-null rate over all operators, `in_stock = false`
  - skip the pair if `MinSuccessRateBP > 0` and the rate is null or below it
  - **no listings at all when `!Configured()`**
- **`names.go`:** curated popular services, in order:
  - `whatsapp` "WhatsApp", `telegram` "Telegram", `google` "Google", `facebook` "Facebook"
  - `instagram` "Instagram", `tiktok` "TikTok", `openai` "OpenAI (ChatGPT)", `twitter` "X (Twitter)"
  - popular_rank 1–8
  - other slugs: name is the slug with its first letter upper-cased
- `Services`:
  - every service with ≥ 1 listing
  - `q` matches slug or name case-insensitively
  - order: popular rank first, then in-stock before out-of-stock, then name
  - `FromCredits` = min credits over **in-stock** listings (nil if none)
  - `InStock` = any in-stock listing
- `Countries`:
  - listings for a product joined to `countries`, **in-stock first, always**
  - within each group, "success" sorts by `rate_bp DESC NULLS LAST, credits ASC`; "price" sorts by `credits ASC`
  - `q` filters by country name or slug, case-insensitively

- [ ] **Step 1: Write the failing tests** (fake serves `prices_sample.json` and countries `nigeria`/`usa`/`england`; settings FX 150000, credit value 550, min 10):
  - `TestRefreshAndListings`:
    - after `Refresh`, `Countries(ctx,"whatsapp","success","")` returns `usa` (credits 302, rate 2292, in stock) then `nigeria` (credits ceil(2769×150000×13000/(1e8×550)) = 99, rate 0, in stock)
    - `usa` is priced from virtual8 (in stock, cost 8500); virtual58 (count 0) does not set the price
  - `TestOutOfStockListedLast`:
    - `Countries(ctx,"telegram","price","")` returns `nigeria` (in stock, credits 114) then `england` (`InStock==false`, credits 178)
    - `Listing(ctx,"telegram","england")` returns `InStock==false`
  - `TestCountrySearch`: `Countries(ctx,"whatsapp","success","NIG")` returns only `nigeria`
  - `TestListingsEmptyWhenNotConfigured`: credit value 0 gives `Services` empty
  - `TestMinSuccessRateHides`: `MinSuccessRateBP=1000` hides `nigeria/whatsapp` (rate 0), `nigeria/telegram` (nil) and `england/telegram` (nil)
  - `TestServicesSearchAndPopular`:
    - `Services(ctx,"whats",false,20)` returns one item named "WhatsApp" with `*FromCredits==99` and `InStock`
    - `Services(ctx,"tele",false,20)` returns "Telegram" with `*FromCredits==114` (england's out-of-stock 178 is ignored)
  - `TestServiceMarkupOverride`: a `service_markups` row whatsapp=5000 raises usa/whatsapp to `CreditPrice(8500,S,5000)` after `Rebuild`
  - `TestRefreshReplacesOffers`: a second refresh with a fixture missing `england` removes `england/facebook` from listings
- [ ] **Step 2:** Run `go test ./internal/catalog/`. Expected: FAIL.
- [ ] **Step 3:** Implement the migration, store, refresh and names.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5: Commit** `feat(catalog): streamed refresh, credit listings, search`

### Task 7: Users and ledger

**Files:**
- Create: `backend/internal/db/migrations/00004_users_ledger.sql`, `backend/internal/ledger/ledger.go`
- Test: `backend/internal/ledger/ledger_test.go`

**Interfaces:**
- **Migration:**
  - `users(id bigserial PK, public_id uuid UNIQUE NOT NULL DEFAULT gen_random_uuid(), email text UNIQUE NOT NULL, email_verified_at timestamptz, password_hash text, google_sub text UNIQUE, name text NOT NULL DEFAULT '', balance bigint NOT NULL DEFAULT 0, blocked_at timestamptz, created_at timestamptz NOT NULL DEFAULT now())`. Email is stored lower-cased.
  - `ledger_entries(id bigserial PK, user_id bigint NOT NULL REFERENCES users, kind text NOT NULL CHECK (kind IN ('topup','bonus','purchase','refund','reversal','adjustment')), amount bigint NOT NULL CHECK (amount <> 0), order_id bigint, payment_id bigint, admin_id bigint, reason text NOT NULL DEFAULT '', created_at timestamptz NOT NULL DEFAULT now())`
  - partial unique indexes:
    - `(order_id) WHERE kind='purchase'`
    - `(order_id) WHERE kind='refund'`
    - `(payment_id) WHERE kind='topup'`
    - `(payment_id) WHERE kind='reversal'`
  - index `(user_id, id DESC)`
  - (Order and payment FKs are added by the migrations that create those tables.)
- Produces:

```go
type Kind string // KindTopup, KindBonus, KindPurchase, KindRefund, KindReversal, KindAdjustment
type Entry struct { ID int64; UserID int64; Kind Kind; Amount money.Credits
                    OrderID, PaymentID, AdminID *int64; Reason string; CreatedAt time.Time }
var ErrInsufficient, ErrDuplicate, ErrInvalidEntry error
func Post(ctx, tx pgx.Tx, e Entry) (newBalance money.Credits, err error)
func History(ctx, q db.Querier, userID, beforeID int64, limit int) ([]Entry, error) // newest first; beforeID 0 = latest
type Mismatch struct { UserID int64; Cached, Sum money.Credits }
func VerifyBalances(ctx, q db.Querier) ([]Mismatch, error)
```

- **Post rules:**
  - Sign by kind: `purchase` and `reversal` must be < 0; `topup`, `bonus` and `refund` must be > 0; `adjustment` must be ≠ 0. Anything else gives `ErrInvalidEntry`.
  - `purchase` and `refund` need OrderID; `topup` and `reversal` need PaymentID; `adjustment` needs AdminID and a non-empty Reason.
  - Insert the entry, then `UPDATE users SET balance = balance + amount ... RETURNING balance`.
  - **Entries that add credits (amount > 0) always succeed**, even on a negative balance, so a top-up or refund after a reversal is never refused.
  - An entry that removes credits and leaves a balance < 0 gives `ErrInsufficient`, **except for `reversal`**, which may go negative.
  - A unique violation gives `ErrDuplicate`.

- [ ] **Step 1: Write the failing tests:**
  - `TestPostUpdatesBalance`: bonus +100, then purchase −30 (order 1). Balance is 70, and `History` returns 2 entries, newest first.
  - `TestPurchaseInsufficient`: balance 10, purchase −30 gives `ErrInsufficient`; the balance stays 10 after rollback.
  - `TestReversalMayGoNegative`: balance 10, reversal −30 (payment 9) gives balance −20.
  - `TestDuplicateRefund`: a second refund for the same order gives `ErrDuplicate`.
  - `TestSignRules`: purchase +5, refund −5, and an adjustment without a reason each give `ErrInvalidEntry`.
  - `TestVerifyBalances`: corrupt `users.balance` by direct SQL; one `Mismatch` is reported.
- [ ] **Step 2:** Run `go test ./internal/ledger/`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ledger): append-only credit ledger with cached balance`

### Task 8: Accounts and sign-in

**Files:**
- Create: `backend/internal/db/migrations/00005_auth.sql`, `backend/internal/auth/{service.go,tokens.go}`, `backend/internal/mail/mail.go`
- Test: `backend/internal/auth/service_test.go`

**Decision (call, not in spec):** email verification and password reset use **6-digit codes typed into the app** (15 min TTL, max 5 attempts per code), not links. That way no web page is needed.

**Interfaces:**
- **Migration:**
  - `refresh_tokens(id bigserial PK, user_id bigint REFERENCES users, token_hash bytea UNIQUE NOT NULL, expires_at timestamptz NOT NULL, revoked_at timestamptz, replaced_by bigint)`
  - `email_codes(id bigserial PK, user_id bigint REFERENCES users, purpose text CHECK (purpose IN ('verify','reset')), code_hash bytea NOT NULL, attempts int NOT NULL DEFAULT 0, expires_at timestamptz NOT NULL, used_at timestamptz)`
  - `push_tokens(token text PK, user_id bigint REFERENCES users, platform text NOT NULL DEFAULT 'android', updated_at timestamptz NOT NULL DEFAULT now())`
- Produces:

```go
// mail
type Mailer interface { Send(ctx context.Context, to, subject, body string) error }
type LogMailer struct{ Log *slog.Logger }                  // dev: logs subject + body
type SMTPMailer struct{ Host string; Port int; User, Pass, From string }

// auth
type Tokens struct { AccessToken string; AccessExpiresAt time.Time; RefreshToken string }
type Claims struct { UserID int64 }
type GoogleIdentity struct { Sub, Email, Name string; EmailVerified bool }
type IDTokenVerifier interface { Verify(ctx, idToken string) (GoogleIdentity, error) } // prod impl wraps idtoken.Validate with configured audiences
type Service struct { DB *pgxpool.Pool; Mail mail.Mailer; Google IDTokenVerifier; JWTSecret []byte; Now func() time.Time }
func (s *Service) Register(ctx, email, password, name string) (Tokens, error)   // sends a verify code
func (s *Service) Login(ctx, email, password string) (Tokens, error)
func (s *Service) GoogleSignIn(ctx, idToken string) (Tokens, error)
func (s *Service) Refresh(ctx, refreshToken string) (Tokens, error)
func (s *Service) Logout(ctx, refreshToken string) error
func (s *Service) SendVerifyCode(ctx, userID int64) error
func (s *Service) VerifyEmail(ctx, userID int64, code string) error
func (s *Service) ForgotPassword(ctx, email string) error   // always nil (no account enumeration)
func (s *Service) ResetPassword(ctx, email, code, newPassword string) error  // revokes all refresh tokens
func (s *Service) Authenticate(accessToken string) (Claims, error)
var ErrEmailTaken, ErrWeakPassword, ErrBadCredentials, ErrBlocked, ErrInvalidToken, ErrInvalidCode, ErrTooManyAttempts error
```

- **Values:**
  - access JWT: HS256, 15 min, `sub` = user id
  - refresh token: 32 random bytes base64url, stored as SHA-256, TTL 30 days, rotated on each refresh
  - presenting an already-rotated refresh token revokes all of that user's tokens
  - bcrypt cost 12 (chosen over argon2id for low memory on the shared VPS)
  - password minimum 8 characters
  - codes: 6 digits from `crypto/rand`, stored hashed
- **Google sign-in:**
  - an existing `google_sub` logs in
  - otherwise, if the Google email is verified and matches an existing user, link `google_sub` to that user and set `email_verified_at`
  - otherwise create the user, already verified

- [ ] **Step 1: Write the failing tests** (fake verifier and a capturing mailer):
  - `TestRegisterLoginRefresh`: register gives tokens, `Authenticate(access)` gives the right UserID, and `Refresh` gives a new refresh token. Reusing the old one gives `ErrInvalidToken`, and afterwards the new one is also revoked.
  - `TestRegisterDuplicateEmailCaseInsensitive`: `A@x.com` then `a@x.com` gives `ErrEmailTaken`.
  - `TestVerifyEmailCode`: the code from the captured mail sets `email_verified_at`. A wrong code 5 times gives `ErrTooManyAttempts`, and an expired code (`Now` +16 min) gives `ErrInvalidCode`.
  - `TestResetPasswordRevokesSessions`.
  - `TestForgotPasswordUnknownEmailNoError`.
  - `TestGoogleLinksVerifiedEmail`.
  - `TestBlockedUserCannotLogin`.
- [ ] **Step 2:** Run `go test ./internal/auth/`. Expected: FAIL.
- [ ] **Step 3:** Implement `mail`, tokens and the service.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5: Commit** `feat(auth): email/password + Google sign-in, rotating refresh tokens, email codes`

### Task 9: Orders, part 1: buying

**Gate:** read the Phase 0 results in `docs/5sim-api-reference.md` first.
- If `maxPrice` with `operator=any` was **not** enforced, change `Buy` to purchase the specific cheapest in-stock operator from `offers` (no `maxPrice`). Also add `Operator` to `catalog.Listing`, and update `TestBuyPassesMaxCost` to assert the operator instead.

**Files:**
- Create: `backend/internal/db/migrations/00006_orders.sql`, `backend/internal/notify/notify.go`, `backend/internal/orders/service.go`
- Test: `backend/internal/orders/buy_test.go`

**Interfaces:**
- Consumes: `catalog.Store.Listing`, `catalog.LoadSettings`, `ledger.Post`, `fivesim.*` errors, `fivesimtest.Server`
- **Migration:**
  - `orders(id bigserial PK, public_id uuid UNIQUE NOT NULL DEFAULT gen_random_uuid(), user_id bigint NOT NULL REFERENCES users, product text NOT NULL, country text NOT NULL, credits bigint NOT NULL, max_cost_usd4 bigint NOT NULL, cost_usd4 bigint, fx_kobo_per_usd bigint NOT NULL, credit_value_kobo bigint NOT NULL, status text NOT NULL CHECK (status IN ('CREATED','ACTIVE','COMPLETED','REFUNDED','FAILED')), fivesim_id bigint UNIQUE, phone text, operator text, expires_at timestamptz, finished_at timestamptz, needs_review boolean NOT NULL DEFAULT false, problem_note text, idempotency_key text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(user_id, idempotency_key))`
  - `order_sms(id bigserial PK, order_id bigint NOT NULL REFERENCES orders, sender text, text text NOT NULL, code text, received_at timestamptz NOT NULL, UNIQUE(order_id, received_at, text))`
  - `order_events(id bigserial PK, order_id bigint NOT NULL REFERENCES orders, from_status text, to_status text NOT NULL, note text NOT NULL DEFAULT '', at timestamptz NOT NULL DEFAULT now())`
  - add FK `ledger_entries.order_id → orders.id`
  - index `orders(status) WHERE status IN ('CREATED','ACTIVE')`
- Produces:

```go
// notify
type Notifier interface { CodeReceived(ctx context.Context, userID int64, orderPublicID uuid.UUID, code, text string) error }
type Alerter  interface { Alert(ctx context.Context, key, message string) error } // implementations de-dupe the same key within 30 min
type LogNotifier struct{ Log *slog.Logger }; type LogAlerter struct{ Log *slog.Logger }

// orders
type FiveSim interface {               // satisfied by *fivesim.Client
  BuyActivation(ctx, country, operator, product string, maxPrice money.USD4) (fivesim.Order, error)
  Check(ctx, id int64) (fivesim.Order, error)
  Finish(ctx, id int64) (fivesim.Order, error)
  Cancel(ctx, id int64) (fivesim.Order, error)
  Ban(ctx, id int64) (fivesim.Order, error)
  ListOrders(ctx, limit, offset int) ([]fivesim.Order, error)
}
type Service struct { DB *pgxpool.Pool; Catalog *catalog.Store; FiveSim FiveSim
                      Notify notify.Notifier; Alert notify.Alerter; Now func() time.Time }
type Order struct { ID int64; PublicID uuid.UUID; UserID int64; Product, Country, Status string
                    Credits money.Credits; Phone string; ExpiresAt *time.Time; SMS []SMS
                    NeedsReview bool; CreatedAt time.Time }
type SMS struct { Sender, Text, Code string; ReceivedAt time.Time }
type BuyRequest struct { Product, Country string; ShownCredits money.Credits; IdempotencyKey string }
type PriceChangedError struct { Current money.Credits }   // implements error
var ErrTooManyActive, ErrNotListed, ErrNoNumbers, ErrUnavailable, ErrBlocked, ErrNotFound error   // plus ledger.ErrInsufficient passes through
// Task 10 adds: ErrHasSMS, ErrCancelCooldown, ErrNotActive
func (s *Service) Buy(ctx, userID int64, r BuyRequest) (Order, error)
func (s *Service) Get(ctx, userID int64, publicID uuid.UUID) (Order, error)            // ErrNotFound
func (s *Service) List(ctx, userID int64, activeOnly bool, beforeID int64, limit int) ([]Order, error)
```

- **Buy algorithm** (spec §8.2):
  1. **Transaction 1:**
     - `SELECT ... FOR UPDATE` on the user row; a blocked user gives `ErrBlocked`
     - an existing order with this idempotency key is returned as-is
     - count of CREATED + ACTIVE orders ≥ `MaxActiveOrders` gives `ErrTooManyActive`
     - `Listing()` missing gives `ErrNotListed`
     - `!listing.InStock` gives `ErrNoNumbers` (no order row, no debit, no 5SIM call)
     - `credits ≠ ShownCredits` gives `PriceChangedError{Current}`
     - insert the order as `CREATED`, with the current FX and credit value
     - `ledger.Post(purchase, −credits)`
  2. **Outside the transaction:** `BuyActivation(country, "any", product, listing.MaxCost)`.
  3. **Transaction 2, on success:** store `fivesim_id`, phone, operator, `cost_usd4`=Price and `expires_at`; set `ACTIVE`; record the event.
  4. **Transaction 2, on error:**
     - `ErrNoFreePhones` → `FAILED` + refund, return `ErrNoNumbers`
     - `ErrNotEnoughBalance` and `ErrNotEnoughRating` → `FAILED` + refund + `Alert("fivesim-balance"|"fivesim-rating", ...)`, return `ErrUnavailable`
     - `ErrNoAPIKey` / `ErrUnauthorized` → `FAILED` + refund + `Alert("fivesim-key", ...)`, return `ErrUnavailable`. Test `TestBuyNoAPIKeyRefundsAndAlerts`.
     - any other non-ambiguous error → `FAILED` + refund + Alert, return `ErrUnavailable`
     - `ErrTransport` / `ErrRateLimited` / `ErrServerOffline` → **leave `CREATED`** (recovery decides) and return `ErrUnavailable`

- [ ] **Step 1: Write the failing tests** (fake 5SIM, catalogue seeded via `Refresh` of the sample, user granted 1000 bonus credits):
  - `TestBuyHappyPath`: buy usa/whatsapp at 302 gives `ACTIVE`, the phone set, balance 698, and exactly one purchase entry.
  - `TestBuyPassesMaxCost`: the fake sees `maxPrice=0.8517` and operator `any`.
  - `TestBuyPriceChanged`: shown 300 gives `*PriceChangedError{Current:302}`, no order row, balance unchanged.
  - `TestBuyNoFreePhonesRefunds`: `FAILED`, balance back to 1000, a refund entry exists.
  - `TestBuyOutOfStockNoCharge`: buying england/telegram at 178 gives `ErrNoNumbers`, no order row, balance 1000, and `fake.Calls("/user/buy")==0`.
  - `TestBuyOwner5SIMBalanceEmpty`: gives `ErrUnavailable` and the alerter got key `fivesim-balance`.
  - `TestBuyTooManyActive`: the 4th concurrent active order gives `ErrTooManyActive`.
  - `TestBuyIdempotent` *(Review Focus 1)*: the same key twice gives the same PublicID, one debit, and one 5SIM buy call.
  - `TestBuyConcurrentInsufficient` *(Review Focus 2)*: balance 302 and two goroutines buying at 302 with different keys. Exactly one succeeds, the other gets `ledger.ErrInsufficient`, and the final balance is 0.
  - `TestBuyAmbiguousFailureStaysCreated` *(Review Focus 3)*: the fake closes the connection. The order stays `CREATED`, there is no refund entry, and `ErrUnavailable` is returned.
- [ ] **Step 2:** Run `go test ./internal/orders/ -run Buy`. Expected: FAIL.
- [ ] **Step 3:** Implement the migration, `notify` and `Buy`/`Get`/`List`.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5: Commit** `feat(orders): buy flow with idempotency, limits, price check, refunds`

### Task 10: Orders, part 2: status changes and customer actions

**Files:** Create `backend/internal/orders/apply.go`; Modify `backend/internal/orders/service.go`; Test `backend/internal/orders/apply_test.go`

**Interfaces:**
- Produces:

```go
func (s *Service) ApplyRemote(ctx, orderID int64, remote fivesim.Order) (changed bool, err error)
func (s *Service) Cancel(ctx, userID int64, publicID uuid.UUID) (Order, error)      // ErrHasSMS, ErrCancelCooldown, ErrNotActive
func (s *Service) ReportUsed(ctx, userID int64, publicID uuid.UUID) (Order, error)  // 5SIM ban
func (s *Service) Done(ctx, userID int64, publicID uuid.UUID) (Order, error)        // 5SIM finish; only COMPLETED
func (s *Service) ReportProblem(ctx, userID int64, publicID uuid.UUID, note string) error // COMPLETED only; sets needs_review, problem_note
```

- **ApplyRemote rules** (spec §8.1 and §8.3). One transaction, `SELECT ... FOR UPDATE` on the order:
  - **New SMS** (dedupe on `UNIQUE(order_id, received_at, text)` with `ON CONFLICT DO NOTHING`): insert it. If the order was `ACTIVE`, set it to `COMPLETED`. Call `Notify.CodeReceived` once per newly inserted SMS, **after commit**. The code is empty when 5SIM extracted none, and the text is always passed.
  - **`ACTIVE` and remote `CANCELED`/`TIMEOUT`/`BANNED` with no SMS:** set `REFUNDED` and `ledger.Post(refund, +credits)`.
  - **`ACTIVE` and remote `FINISHED` with no SMS:** set `COMPLETED` with `needs_review=true` (no automatic refund).
  - **`ACTIVE` and remote `PENDING`/`RECEIVED` when `Now > expires_at + 10 min`:** set `needs_review=true` (status unchanged).
  - **Terminal local statuses** (`REFUNDED`, `FAILED`) never change. `COMPLETED` only gains SMS.
  - Every status change inserts an `order_events` row.
- **Cancel:**
  - if the order has any SMS → `ErrHasSMS`
  - if the user's REFUNDED orders that went through a customer cancel in the last hour ≥ `CancelLimitPerHour` → `ErrCancelCooldown` (count `order_events` with note `customer_cancel`)
  - call `FiveSim.Cancel`, then `ApplyRemote` with the response
  - `fivesim.ErrOrderHasSMS` → call `Check` + `ApplyRemote`, then return `ErrHasSMS`
- **ReportUsed:** same shape, using `Ban` (event note `customer_ban`).

- [ ] **Step 1: Write the failing tests** (each starts from an `ACTIVE` order created through `Buy`):
  - `TestApplyRemoteCodeCompletes`: remote `RECEIVED` with one SMS (code "09363") gives `COMPLETED`, one `order_sms` row, the notifier called once with "09363", and no refund.
  - `TestApplyRemoteDedupesSMS` *(Review Focus 4)*: applying the same remote 3 times gives 1 SMS row and 1 notification.
  - `TestApplyRemoteSMSWithoutCode`: SMS text "hello" with empty code gives `COMPLETED`, and the notifier gets code "" and text "hello".
  - `TestApplyRemoteTimeoutRefunds`: remote `TIMEOUT` with no SMS gives `REFUNDED` and the balance restored. Applying again does not double-refund.
  - `TestApplyRemoteBannedRefunds`.
  - `TestApplyRemoteFinishedNoSMSFlagsReview`.
  - `TestApplyRemoteStuckFlagsReview`: `Now` = expires + 11 min with remote `RECEIVED` gives `needs_review` and status `ACTIVE`.
  - `TestCancelRefunds`.
  - `TestCancelWithSMSRefused`.
  - `TestCancelCooldown`: the 6th cancel within an hour gives `ErrCancelCooldown`.
  - `TestReportProblemOnlyCompleted`.
- [ ] **Step 2:** Run `go test ./internal/orders/ -run 'Apply|Cancel|Report'`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5: Commit** `feat(orders): status transitions, cancel, ban, done, problem reports`

### Task 11: Order poller

**Files:** Create `backend/internal/orders/poller.go`; Test `backend/internal/orders/poller_test.go`

**Interfaces:**
- Produces:

```go
type Poller struct { Svc *Service; Every time.Duration; Log *slog.Logger }
func (p *Poller) Run(ctx) error          // ticks every Every until ctx done
func (p *Poller) Tick(ctx) (checked int, err error)
```

- **Tick:**
  - loads orders that are `ACTIVE`, or `COMPLETED` with `finished_at IS NULL`, ordered by oldest `updated_at`
  - **`ACTIVE`:** `FiveSim.Check`, then `ApplyRemote`
  - **`COMPLETED`, unfinished, past `expires_at`:** `FiveSim.Finish`. On success or `ErrOrderExpired`/`ErrOrderNotFound`, set `finished_at = Now`.
  - **`COMPLETED`, unfinished, not yet expired:** `Check`, then `ApplyRemote`, so later SMS still arrive
  - errors are logged and the loop continues
  - on `ErrRateLimited`, stop this tick early

- [ ] **Step 1: Write the failing tests:**
  - `TestPollerResumesActiveFromDB` *(Review Focus 5)*: insert an `ACTIVE` order directly in the DB (simulating a restart), point the fake at an SMS for it, and call `Tick`. The order becomes `COMPLETED`.
  - `TestPollerFinishesAfterExpiry`: a `COMPLETED` order with `Now` > expires gives one `finish` call on the fake and `finished_at` set. A second `Tick` makes no further 5SIM calls for it.
  - `TestPollerStopsOnRateLimit`: the fake returns 429 for the first check, so `Tick` returns after 1 call even with 3 active orders.
- [ ] **Step 2:** Run `go test ./internal/orders/ -run Poller`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5: Commit** `feat(orders): poller with restart-safe resume and finish-after-expiry`

### Task 12: Reconciler

**Files:** Create `backend/internal/orders/reconcile.go`, `backend/internal/db/migrations/00007_reconcile.sql`; Test `backend/internal/orders/reconcile_test.go`

**Interfaces:**
- **Migration:** `reconcile_items(id bigserial PK, kind text NOT NULL, ref text NOT NULL, detail text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), resolved_at timestamptz, UNIQUE(kind, ref))`
- Produces:

```go
type Reconciler struct { Svc *Service; Log *slog.Logger }
func (r *Reconciler) RecoverCreated(ctx) error   // CREATED older than 1 min
func (r *Reconciler) SyncRecent(ctx) error       // ListOrders(100,0) vs our orders
func (r *Reconciler) CheckBalance(ctx) error     // Profile; Alert "fivesim-low-balance" when Balance < settings.LowBalance; Alert "fivesim-key" on ErrNoAPIKey/ErrUnauthorized
func (r *Reconciler) VerifyLedger(ctx) error     // ledger.VerifyBalances; each mismatch → reconcile_items kind "ledger"
func (r *Reconciler) Run(ctx, recoverEvery, syncEvery, balanceEvery, ledgerEvery time.Duration) error
```

Extend `FiveSim` with `Profile(ctx) (fivesim.Profile, error)`.

- **RecoverCreated:**
  - for each stale `CREATED` order, find 5SIM orders from `ListOrders(100,0)` with the same product and country, `created_at` within ±2 min, and an id not already linked to any local order
  - **exactly 1 match:** adopt it. Set fivesim_id, phone, cost and expiry, set `ACTIVE`, then `ApplyRemote`.
  - **0 matches and older than 5 min:** `FAILED` + refund
  - **>1 matches:** `needs_review` plus a `reconcile_items` row (kind "created_ambiguous")
- **SyncRecent:**
  - 5SIM orders linked locally go through `ApplyRemote`
  - 5SIM orders not linked and not explained by a `CREATED` order become `reconcile_items` (kind "unknown_5sim_order")

- [ ] **Step 1: Write the failing tests:**
  - `TestRecoverCreatedAdoptsSingleMatch`
  - `TestRecoverCreatedFailsWhenNone`: the order is older than 5 min with no match, giving `FAILED` and the balance restored
  - `TestRecoverCreatedAmbiguous`
  - `TestSyncRecentAppliesRemoteStatus`: a local `ACTIVE` order, remote `TIMEOUT`, gives `REFUNDED`
  - `TestSyncRecentRecordsUnknown`
  - `TestCheckBalanceAlerts`: profile balance 100 < LowBalance 50000 gives an alert with key "fivesim-low-balance"
  - `TestVerifyLedgerRecordsMismatch`
- [ ] **Step 2:** Run `go test ./internal/orders/ -run 'Recover|Sync|CheckBalance|VerifyLedger'`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5: Commit** `feat(orders): reconciler for crash recovery, drift, balance and ledger checks`

### Task 13: Customer HTTP API

**Files:**
- Create: `backend/internal/httpapi/{server.go,catalog.go,auth.go,me.go,orders.go}`
- Test: `backend/internal/httpapi/api_test.go`

**Interfaces:**
- Consumes: `catalog.Store`, `auth.Service`, `orders.Service`, `ledger.History`
- Produces: `httpapi.New(deps Deps) http.Handler`, with `type Deps struct { Catalog *catalog.Store; Auth *auth.Service; Orders *orders.Service; DB *pgxpool.Pool; Log *slog.Logger }`
- **Routes** (Go 1.22 patterns). **Auth** = `Authorization: Bearer <access>`.

| Route | Auth | Body / query → response |
|---|---|---|
| `GET /healthz` | – | `{"ok":true}` |
| `GET /v1/catalog/services` | – | `?q=&popular=1&limit=50` → `{"services":[{"slug","name","from_credits"(null if none in stock),"in_stock","country_count","popular":bool}]}` |
| `GET /v1/catalog/services/{slug}/countries` | – | `?sort=success\|price&q=` → `{"countries":[{"slug","name","iso","prefix","credits","success_rate","in_stock"}]}` (success_rate = rate_bp/100 as number, or null; in-stock rows first) |
| `POST /v1/auth/register` | – | `{email,password,name}` → tokens |
| `POST /v1/auth/login` | – | `{email,password}` → tokens |
| `POST /v1/auth/google` | – | `{id_token}` → tokens |
| `POST /v1/auth/refresh` | – | `{refresh_token}` → tokens |
| `POST /v1/auth/logout` | – | `{refresh_token}` → 204 |
| `POST /v1/auth/forgot-password` | – | `{email}` → 204 |
| `POST /v1/auth/reset-password` | – | `{email,code,password}` → 204 |
| `POST /v1/auth/verify-email` | ✓ | `{code}` → 204 |
| `POST /v1/auth/verify-email/resend` | ✓ | → 204 |
| `GET /v1/me` | ✓ | `{"id"(public uuid),"email","name","email_verified","balance"}` |
| `GET /v1/me/ledger` | ✓ | `?before=&limit=50` → `{"entries":[{"id","kind","amount","created_at","order_id"(public uuid or null)}]}` |
| `POST /v1/me/push-tokens` | ✓ | `{token}` → 204 (upsert) |
| `POST /v1/orders` | ✓ | `{service,country,credits,idempotency_key}` → 201 order |
| `GET /v1/orders` | ✓ | `?active=1&before=&limit=` → `{"orders":[...]}` |
| `GET /v1/orders/{id}` | ✓ | order |
| `POST /v1/orders/{id}/cancel` | ✓ | → order |
| `POST /v1/orders/{id}/used` | ✓ | → order |
| `POST /v1/orders/{id}/done` | ✓ | → order |
| `POST /v1/orders/{id}/problem` | ✓ | `{note}` → 204 |

- **Tokens JSON:** `{"access_token","access_expires_at","refresh_token"}`
- **Order JSON:**
  - `{"id"(public uuid),"service","country","credits","status","phone","expires_at","created_at","needs_review","can_cancel","sms":[{"sender","text","code","received_at"}]}`
  - `can_cancel` = status `ACTIVE` and no SMS
- **Error codes → HTTP:**

| Code | HTTP | Extra fields |
|---|---|---|
| `bad_request` | 400 | |
| `unauthorized` | 401 | |
| `blocked` | 403 | |
| `not_found` | 404 | |
| `email_taken` | 409 | |
| `weak_password` | 400 | |
| `bad_credentials` | 401 | |
| `invalid_code` | 400 | |
| `too_many_attempts` | 429 | |
| `price_changed` | 409 | `current_credits` |
| `insufficient_credits` | 402 | `balance` |
| `too_many_active` | 409 | |
| `not_listed` | 404 | |
| `no_numbers` | 409 | |
| `unavailable` | 503 | |
| `has_sms` | 409 | |
| `cancel_cooldown` | 429 | |
| `not_active` | 409 | |
| `internal` | 500 | |

- **Middleware:**
  - panic recovery returns `internal` with no details
  - request log line (method, path, status, duration), **never logging bodies or the Authorization header**
  - 64 KB body limit
  - JSON content type

- [ ] **Step 1: Write the failing tests** (`httptest.Server` over `New(deps)` with the fake 5SIM and a refreshed catalogue):
  - `TestGuestCanBrowse`: services and countries return 200 without a token. `GET /v1/catalog/services/telegram/countries?q=eng` returns `england` with `"in_stock":false`.
  - `TestBuyRequiresAuth`: `POST /v1/orders` without a token gives 401 `unauthorized`
  - `TestRegisterBuyFlow`: register, grant 1000 bonus via `ledger.Post`, buy usa/whatsapp at 302 (201, status `ACTIVE`, `can_cancel` true), then `GET /v1/me` shows balance 698
  - `TestPriceChangedShape`: 409 with `error.code=="price_changed"` and `error.current_credits==302`
  - `TestInsufficientShape`: 402 `insufficient_credits`
  - `TestOtherUsersOrderIsNotFound`: user B fetching user A's order id gets 404
  - `TestPanicReturnsInternal`
- [ ] **Step 2:** Run `go test ./internal/httpapi/`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5: Commit** `feat(httpapi): public catalogue, auth, account and order endpoints`

### Task 14: Binary wiring, operator CLI, smoke test

**Files:**
- Create: `backend/cmd/vesmo/main.go`
- Modify: `backend/internal/config/config.go` (final fields)
- Test: `backend/cmd/vesmo/main_test.go`
- Create: `backend/README.md` (env vars, commands, how to run tests)

**Interfaces:**
- **`config.Config` fields (env name → default):**

| Env | Default |
|---|---|
| `DATABASE_URL` | required |
| `HTTP_ADDR` | `127.0.0.1:8080` |
| `FIVESIM_BASE_URL` | `https://5sim.net/v1` |
| `FIVESIM_RPS` | `20` |
| `JWT_SECRET` | required, ≥ 32 bytes |
| `SETTINGS_ENCRYPTION_KEY` | required; base64 of 32 bytes (unlocks DB-stored provider keys) |

There is **no** `FIVESIM_API_KEY` env var. The key lives in the `secrets` table (Task 2b).

**Owner rule: every external service credential is admin-managed in the database, never in env.** The Google sign-in client IDs and the SMTP login are therefore also secrets, read per use:
- `google_client_ids`: comma-separated. Google sign-in returns `unavailable` while it is empty.
- `smtp_host`, `smtp_port`, `smtp_user`, `smtp_pass`, `smtp_from`: while `smtp_host` is unset, `LogMailer` is used.

So `auth.Service` and `mail` read them through small provider funcs backed by `secrets.Store`, not fixed struct fields. Adjust the wiring, and add a `vesmo secrets set <name>` CLI that accepts these names.
| `CATALOG_REFRESH` | `10m` |
| `POLL_INTERVAL` | `4s` |
| `RECOVER_EVERY` | `1m` |
| `RECONCILE_EVERY` | `15m` |
| `BALANCE_CHECK_EVERY` | `5m` |
| `LEDGER_CHECK_EVERY` | `24h` |

- **Subcommands:**
  - `vesmo migrate`
  - `vesmo serve`: migrate, then start the HTTP server plus Refresher, Poller and Reconciler goroutines. Graceful shutdown on SIGINT/SIGTERM: 10 s HTTP drain, and workers stop via context.
  - `vesmo settings show`
  - `vesmo settings set [--fx-ngn 1500] [--credit-value-ngn 5.50] [--markup-percent 30] [--min-credits 10] [--min-success-percent 0] [--max-active 3] [--cancel-limit 5] [--low-balance-usd 5]`
    - converts naira to kobo and percent to basis points
    - calls `catalog.Store.Rebuild` afterwards
  - `vesmo settings markup <service> <percent>|--clear`
  - `vesmo credits grant --email E --credits N --reason R`
    - posts a `bonus` entry
    - **for testing before payments exist (Plan 1B)**
  - `vesmo secrets set fivesim-api-key`: reads the value from **stdin**, never from a flag, so it stays out of shell history. Stored via `secrets.Store.Set` with updatedBy `cli`.
  - `vesmo secrets show`: masked values and update times only
  - `vesmo secrets keygen`: prints a fresh base64 32-byte value for `SETTINGS_ENCRYPTION_KEY`
  - The admin panel (Plans 1B/2) replaces the CLI as the normal way to manage secrets.
  - `serve` builds the 5SIM client with `KeyFunc` = `secretsStore.Get(ctx, secrets.FiveSimAPIKey)`.

- [ ] **Step 1: Write the failing test** `TestServeSmoke`:
  - start `serve` in-process against `TEST_DATABASE_URL`, with `FIVESIM_BASE_URL` pointed at the fake (serving `prices_sample.json`) and `HTTP_ADDR=127.0.0.1:0`
  - run `settings set --fx-ngn 1500 --credit-value-ngn 5.50`, and `secrets set fivesim-api-key` with stdin `test-key`. The fake asserts `Authorization: Bearer test-key`.
  - register, `credits grant 1000`, then `GET /v1/catalog/services/whatsapp/countries` shows `usa` at 302
  - buy it; the fake delivers an SMS; within 3 poll intervals (POLL_INTERVAL=50ms) `GET /v1/orders/{id}` shows `COMPLETED` with the code
  - cancel the context; the process exits cleanly within 11 s
- [ ] **Step 2:** Run `go test ./cmd/vesmo/`. Expected: FAIL.
- [ ] **Step 3:** Implement `main.go` (subcommands with the stdlib `flag` package, one FlagSet per subcommand) and finalise `config`.
- [ ] **Step 4:** Run `go test ./...` (whole backend). Expected: all PASS.
- [ ] **Step 5: Manual check against real 5SIM (catalogue only, costs nothing):**
  - `vesmo migrate && vesmo settings set --fx-ngn 1500 --credit-value-ngn 5.50 && vesmo serve`
  - then `curl localhost:8080/v1/catalog/services?popular=1`
  - Expected: WhatsApp, Telegram and the rest with `from_credits`. The process RSS stays under ~100 MB during a refresh (check with Task Manager).
- [ ] **Step 6: Commit** `feat: vesmo binary with serve, migrate, settings and credits commands`

---

## Next plans (not in this document)

- **1B: Payments, admin API, push and alerts.**
  - Korapay provider + webhook
  - Google Play Billing + billing choice reporting + RTDN reversals
  - credit packs, payments tables, overpay/underpay rule
  - admin users with TOTP + audit log, admin endpoints for everything in spec §11.3
  - FCM `Notifier`, email/Telegram `Alerter`
  - replaces `credits grant` as the way credits enter
- **2: Next.js admin panel** (static export).
- **3: Flutter app.** Starts with a screen design pass with the owner in the superpowers visual companion.
- **4: Deployment** (nginx, systemd, Postgres, backups).
