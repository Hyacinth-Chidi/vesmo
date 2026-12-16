# Global Currencies Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans (the owner wants native execution, no subagents) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Customers pay for vCredit packs in their own currency where Korapay collects it, and in US dollars elsewhere. The owner runs one USD price per pack and sees his earnings in dollars, with a naira equivalent.

**Architecture:** A new `currency` package in the backend holds the currencies table, the price math and a daily rates job. Pricing moves from naira to a USD vCredit value. Packs gain a USD price, optional fixed local prices and fee floors. Payments carry their currency and USD values, and the dashboard reports in USD. The admin panel, the Flutter app and the landing page read prices with their currency (code, symbol, digits) from the API instead of assuming naira.

**Tech Stack:** Go 1.x + pgx + goose (backend), Next.js 16 + TanStack Query + vitest (admin, landing), Flutter 3.50 + Riverpod (app, repo `vesmo-app`), Kotlin method channel (Android).

**Spec:** `docs/superpowers/specs/2026-12-16-global-currencies-design.md`

## Global Constraints

- Money is integers only: Go `int64`/`math/big`, TypeScript integer numbers, Dart `int`. No floats anywhere in money.
- **Migrations are additive.** A rollback runs the previous code on the new schema. Old columns stay and stay valid: `packs.korapay_kobo` (≥ 10000, multiple of 100), `orders.fx_kobo_per_usd`, `orders.credit_value_kobo`, `settings.fx_kobo_per_usd`, `settings.credit_value_kobo`. New code keeps writing them where noted.
- Units: `rate_e4` = minor units of the currency per 1 USD × 10 000. vCredit value `credit_value_usd6` = millionths of a dollar. Reports use `USD4` (ten-thousandths of a dollar, the existing `money.USD4`). Pack base price `usd_cents`.
- Currencies (code, symbol, digits): NGN ₦ 2, KES KSh 2, GHS GH₵ 2, ZAR R 2, XOF CFA 0, XAF FCFA 0, EGP E£ 2, TZS TSh 2, USD $ 2.
- Country → currency (only where Korapay collects): NG→NGN, KE→KES, GH→GHS, ZA→ZAR, CI→XOF, CM→XAF, EG→EGP, TZ→TZS. Every other country → USD.
- Seeds: `margin_bp` 500 (USD 0). Steps in minor units: NGN 5000, KES 500, GHS 100, ZAR 100, XOF 50, XAF 50, EGP 500, TZS 50000, USD 1. `min_minor`: NGN 10000, others 0. Enabled at switch-over: NGN and USD only.
- Rates feed: `GET https://open.er-api.com/v6/latest/USD`, once a day. Ignore a missing or zero rate, or a move of more than 20% from the last good rate. Alert when an enabled, unpinned currency's rate is more than 72 h old. Credit "Rates by ExchangeRate-API" (link https://www.exchangerate-api.com) in the admin Currencies tab.
- Exact customer copy: `Top-ups aren't available in your country yet.` · toast `Prices just updated` · onboarding `Pay with card, bank or mobile money. No code in time means an automatic refund.` · help `Can I get my vCredits back as cash?`
- Commits use the owner's git profile with **no** `Co-Authored-By` trailer. No subagents.
- Test commands: backend `cd backend && go test ./...` (with `TEST_DATABASE_URL`), `go vet ./...`, `gofmt -l .`; admin and landing `npm test`, `npm run lint`, `npm run typecheck`, `npm run build`; app `flutter analyze`, `flutter test`.

## Review Focus

1. **Shown vs charged.** Rates update between the wallet loading and "Buy". The server must answer `price_changed`, never charge a different amount.
2. **A bad feed.** A missing currency, a zero rate, a 10× jump or a feed outage must leave the last good rate in place, never price a pack at 0 or below its fee floor.
3. **Webhook in another currency or amount.** A KES payment reported as USD, or an underpayment in XOF, must go to review or credit at that currency's own standard rate.
4. **Zero-digit currencies.** XOF and XAF amounts go to Korapay as whole numbers ("3150", not "31.50"), are parsed back the same way, and display without decimals.
5. **Old clients and rollback.** An app already installed sends `pack_id` only and reads `korapay_kobo`. The previous backend must still work on the new schema. Both must keep working.

---

### Task 1: Currencies table, switch-over migration and price math

**Files:**
- Create: `backend/internal/db/migrations/00015_currencies.sql`
- Create: `backend/internal/currency/currency.go`, `backend/internal/currency/currency_test.go`
- Modify: `backend/internal/dbtest/` (add `NewAt`)

**Interfaces:**
- Produces:
  - `currency.Currency{Code, Symbol string; Digits int; Enabled bool; RateE4 int64; RateAt *time.Time; PinnedRateE4 *int64; MarginBP, StepMinor, MinMinor int64}`
  - `func (c Currency) Rate() int64`: the pinned rate if set, else `RateE4`.
  - `currency.Styles map[string]Style` with `Style{Symbol string; Digits int}`.
  - `currency.CountryCurrency map[string]string`
  - `func Load(ctx, q db.Querier) (map[string]Currency, error)`
  - `func ForCountry(country string, cs map[string]Currency) (Currency, bool)`: the local currency if enabled, else USD if enabled, else false.
  - `func Price(usdCents int64, c Currency) (int64, error)`: returns `ErrNoRate` when `Rate() == 0`.
  - `func ToUSD4(minor, rateE4 int64) int64`: computes `minor × 10^8 / rateE4`.
  - `func FromUSDCents(cents, rateE4 int64) int64`: computes `ceil(cents × rateE4 / 10^6)` with no margin.
  - `func FormatMajor(minor int64, digits int) string`: Korapay's amount string.
  - `func Format(minor int64, code string) string`: e.g. "₦8,150", "KSh 650", "CFA 3,150", "$4.99".
  - `dbtest.NewAt(t, version int64) (*pgxpool.Pool, func())`: migrates to `version`; the returned func migrates the rest.

- [ ] **Step 1: Write the failing tests** in `currency_test.go`:
  - `TestPriceAddsMarginAndRoundsUpToStep`: NGN, `RateE4 1_550_000_000` (₦1,550/$), margin 500, step 5000, usdCents 499 → `815000`. The math: 499 × 1.55e9 × 10500 / 10^10 = 812122.5, ceil 812123, round up to 5000 → 815000.
  - `TestPriceZeroDigitCurrency`: XOF, `RateE4 6_000_000`, margin 500, step 50, 499 → `3150`.
  - `TestPriceRespectsMinimum`: NGN min 10000, usdCents 1 → `10000`.
  - `TestPriceUsesPinnedRate`: pinned `1_600_000_000` overrides `RateE4`.
  - `TestPriceWithoutRate`: `Rate() == 0` → `ErrNoRate`.
  - `TestForCountry`: NG with NGN enabled → NGN. KE with KES off → USD. FR → USD. FR with USD off → `false`.
  - `TestFormatMajor`: (815000, 2) → "8150"; (499, 2) → "4.99"; (1050, 2) → "10.50"; (3150, 0) → "3150".
  - `TestFormat`: `Format(815000,"NGN")` = "₦8,150"; `Format(65000,"KES")` = "KSh 650"; `Format(3150,"XOF")` = "CFA 3,150"; `Format(499,"USD")` = "$4.99".
  - `TestToUSD4`: `ToUSD4(815000, 1_550_000_000)` = 52580 ($5.2580, truncated).
  - `TestSwitchOverBackfill`, using `dbtest.NewAt(t, 14)`:
    - Insert settings `fx_kobo_per_usd 155000, credit_value_kobo 550`, a pack `korapay_kobo 500000`, a succeeded NGN payment `paid_kobo 500000, provider_fee_kobo 10000`, and an order `fx 155000, cv 550`. Then migrate the rest.
    - Expect: `settings.credit_value_usd6` = 3548 (rounded to nearest); `google_external_fee_bp` = 0; NGN `pinned_rate_e4` = 1_550_000_000.
    - Expect: pack `usd_cents` = 323 (500000 × 100 / 155000, rounded to nearest), and `pack_prices` has (pack, NGN, 500000).
    - Expect: payment `currency` NGN, `rate_e4` 1_550_000_000, `paid_usd4` 32258, `fees_usd4` 645; order `credit_value_usd6` 3548.

- [ ] **Step 2: Run them.** Run: `go test ./internal/currency/`. Expected: FAIL, because the package and migration don't exist.

- [ ] **Step 3: Write the migration** `00015_currencies.sql`:
  - The `currencies` table, columns as in the Interfaces, with `updated_at`, seeded per Global Constraints. USD gets `rate_e4 1_000_000` and margin 0.
  - `settings` gets `credit_value_usd6 bigint NOT NULL DEFAULT 0`, backfilled as `round(credit_value_kobo × 10^6 / fx)` when `fx > 0`. Set `google_external_fee_bp = 0`. Set NGN `pinned_rate_e4 = fx × 10^4` when `fx > 0`.
  - `packs` gets `usd_cents bigint NOT NULL DEFAULT 0`, backfilled as `round(korapay_kobo × 100 / fx)`.
  - New table `pack_prices(pack_id → packs ON DELETE CASCADE, currency → currencies, fixed_minor bigint CHECK > 0, PK(pack_id, currency))`, backfilled with each pack's NGN `korapay_kobo`.
  - `payments` gets `currency text NOT NULL DEFAULT 'NGN' REFERENCES currencies`, `rate_e4 bigint`, `paid_usd4 bigint` and `fees_usd4 bigint`. Backfill succeeded rows using the latest `fx_history` entry at or before `settled_at`, else the settings rate. Add `COMMENT ON COLUMN` for every `*_kobo` payment column: "minor units of payments.currency".
  - `orders` gets `credit_value_usd6 bigint`, backfilled the same way. Set `DEFAULT 0` on `orders.fx_kobo_per_usd` and `orders.credit_value_kobo`.
  - The down migration drops the new objects only.

- [ ] **Step 4: Implement `currency.go`** to the interfaces. Do all multiply-then-divide steps in `math/big`. Write `Price` as `ceil(usdCents × rate × (10000 + margin) / 10^10)`, then round up to `StepMinor`, then apply `max(MinMinor, ·)`. Add `dbtest.NewAt` using goose `UpTo`.

- [ ] **Step 5: Run them.** Run: `go test ./internal/currency/ && go test ./...`. Expected: PASS. The full suite still passes, because nothing reads the new columns yet.

- [ ] **Step 6: Commit.** `git commit -m "feat(currency): currencies table, switch-over migration and price math"`

### Task 2: Daily exchange rates

**Files:**
- Create: `backend/internal/currency/rates.go`, `rates_test.go`
- Modify: `backend/internal/config/config.go` (+ test), `backend/cmd/vesmo/main.go`

**Interfaces:**
- Consumes: `currency.Load`, the `currencies` table.
- Produces:
  - `type Feed interface { Latest(ctx) (map[string]string, error) }`, returning decimal strings in major units per USD.
  - `ERAPIFeed{Client *http.Client; URL string}`. It decodes with `UseNumber` and errors unless `result == "success"`.
  - `func ParseRateE4(major string, digits int) (int64, error)`
  - `func UpdateRates(ctx, q db.Querier, f Feed, now time.Time, alert func(key, msg string)) error`
  - `type RateUpdater struct{ DB *pgxpool.Pool; Feed Feed; Every time.Duration; Alert func(ctx, key, msg string); Log *slog.Logger }`, with `Run(ctx) error`, which runs immediately and then every `Every`.
  - Config adds `CURRENCY_REFRESH` (default `24h`).

- [ ] **Step 1: Write the failing tests:**
  - `TestParseRateE4`: ("1550.12", 2) → 1_550_120_000; ("600", 0) → 6_000_000; ("0", 2) → error.
  - `TestUpdateRatesStoresRates`: a fake feed gives NGN "1550", KES "129.5" and XOF "600". The rows get `rate_e4` and `rate_at = now`. USD is untouched.
  - `TestUpdateRatesKeepsLastGoodRate`: missing KES, zero GHS, and NGN moving from 1550 to 2000 (more than 20%). Those rows are unchanged, and an alert `rate-jump:NGN` is raised.
  - `TestStaleRateAlerts`: KES enabled and fetched 4 days ago → `rate-stale:KES`. KES pinned → no alert. KES disabled → no alert.
  - `TestERAPIFeed`: an `httptest` server returns `{"result":"success","rates":{"NGN":1550.12}}` → "1550.12". `{"result":"error"}` → error.
  - Config test: `CURRENCY_REFRESH` defaults to 24h.

- [ ] **Step 2: Run them.** Run: `go test ./internal/currency/ ./internal/config/`. Expected: FAIL (undefined).

- [ ] **Step 3: Implement.** In `main.go`, add `start("rates", (&currency.RateUpdater{...}).Run)` beside the catalog refresher. Use the existing alerter (once a day per key) and `ERAPIFeed{URL: "https://open.er-api.com/v6/latest/USD"}`.

- [ ] **Step 4: Run them.** Run: `go test ./...`. Expected: PASS.

- [ ] **Step 5: Live check (read-only).** Run: `curl -s https://open.er-api.com/v6/latest/USD | grep -oE '"(NGN|KES|GHS|ZAR|XOF|XAF|EGP|TZS)":[0-9.]+'`. Expected: 8 rates. If any currency is missing, ledger it as a ruling: that currency can only use a pinned rate.

- [ ] **Step 6: Commit.** `git commit -m "feat(currency): daily exchange rates with guards and stale alerts"`

### Task 3: Number prices from a USD vCredit value

**Files:**
- Modify: `backend/internal/pricing/pricing.go` (+ test), `backend/internal/catalog/store.go`, `backend/internal/orders/service.go`, `backend/internal/admin/queries.go`, `backend/internal/httpapi/admin_settings.go` (+ tests), and the catalog/orders tests that set settings.

**Interfaces:**
- Consumes: `settings.credit_value_usd6`, `currency.Load` (the NGN rate for the old columns).
- Produces:
  - `pricing.Settings` loses `FXKoboPerUSD` and `CreditValueKobo`, and gains `CreditValueUSD6 int64`. `Configured()` is `CreditValueUSD6 > 0`.
  - `CreditPrice(cost USD4, s, markupBP)` = `max(MinPriceCredits, 1, ceil(cost × 100 × (10000 + markup) / (10000 × CreditValueUSD6)))`.
  - `MaxCost` is its exact inverse (floor).
  - Orders insert `credit_value_usd6`, and still fill `fx_kobo_per_usd` (NGN effective rate ÷ 10^4) and `credit_value_kobo` (`cv6 × fx / 10^6`) for rollback.
  - The admin settings field `credit_value_usd6` is writable (min 1, a pricing field) and dual-writes `credit_value_kobo` and `fx_kobo_per_usd` from the NGN rate.
  - `fx_kobo_per_usd` and `credit_value_kobo` are no longer writable. `GET /admin/v1/fx-history` and the code that writes `fx_history` are removed. The admin order detail returns `credit_value_usd6` in place of `fx_kobo_per_usd` and `credit_value_kobo`.

- [ ] **Step 1: Write the failing tests:**
  - Change the existing `pricing_test.go` cases to `CreditValueUSD6`.
  - Add `TestCreditPriceFromUSDValue`: cost 10000 ($1.0000), markup 1000 (10%), cv6 10000 ($0.01) → 110 credits.
  - Add `TestMaxCostInvertsCreditPrice`: for 50 random costs, `CreditPrice(MaxCost(CreditPrice(c))) == CreditPrice(c)`.
  - In `admin_settings_test`: PUT `credit_value_usd6` stores it and dual-writes `credit_value_kobo`. PUT `fx_kobo_per_usd` → 400 unknown field.
  - In orders tests: a new order stores `credit_value_usd6`.

- [ ] **Step 2: Run them.** Run: `go test ./internal/pricing/ ./internal/orders/ ./internal/httpapi/`. Expected: FAIL.

- [ ] **Step 3: Implement**, updating every compile error. Catalog, orders and admin test setup now set `credit_value_usd6` instead of fx and kobo values.

- [ ] **Step 4: Run them.** Run: `go vet ./... && go test ./...`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(pricing): price numbers from a USD vCredit value"`

### Task 4: Pack prices per currency and fee floors

**Files:**
- Modify: `backend/internal/payments/packs.go`, `config.go` (+ `packs_test.go`)

**Interfaces:**
- Consumes: `currency.Currency`, `currency.Price`, `currency.FromUSDCents`, `settings.credit_value_usd6`.
- Produces:
  - `payments.Pack` gains `USDCents int64` and `Fixed map[string]int64`. `KorapayKobo` stays, mirroring the NGN price.
  - `payments.Config.CreditValueKobo` becomes `CreditValueUSD6`.
  - `func PackPrice(p Pack, c currency.Currency) (int64, error)`: the fixed price if any, else `currency.Price(p.USDCents, c)`.
  - `type Floor struct{ PackID int64 "pack_id"; Method string "method"; Currency string "currency"; FloorMinor int64 "floor_minor"; PriceMinor int64 "price_minor"; Below bool "below" }` (JSON tags as quoted).
  - `func Floors(cfg Config, packs []Pack, cs map[string]currency.Currency) []Floor`, which replaces `MarginWarnings` and `Warning`.
    - Korapay floor in cents: `ceil(credits × cv6 / (10000 − (KorapayFeeBP + GoogleExternalFeeBP)))`. It's checked against `USDCents`, and against each enabled currency's fixed price, converted with `FromUSDCents` at today's rate.
    - Play floor: `ceil(credits × cv6 / (10000 − PlayFeeBP))`, checked against `PlayKobo` converted to USD at NGN's rate.
  - Create and update accept `USDCents` (≥ 1) and `Fixed` (codes must exist, values > 0). `pack_prices` is replaced as a set. `korapay_kobo` is written as the NGN price, rounded up to ₦1 and at least 10000. If NGN has no rate, the previous value is kept.

- [ ] **Step 1: Write the failing tests:**
  - `TestPackPriceUsesFixedPrice` and `TestPackPriceConverts` (499 cents in NGN → 815000, as in Task 1).
  - `TestFloorsFlagPriceBelowFee`: credits 1000, cv6 3548, Korapay fee 200, external 0 → floor 363. `USDCents` 350 → `Below`. 400 → not.
  - `TestFloorsCheckFixedLocalPrices`: the same pack (floor 363 cents) at ₦1,550 has an NGN floor of 562650 kobo. A fixed NGN 600000 is fine; a fixed NGN 500000 is `Below`.
  - `TestFloorsPlay`: a Play price below its floor is flagged.
  - `TestSavePackKeepsKorapayKoboValid`: a pack with `USDCents` 7 and NGN not fixed stores `korapay_kobo ≥ 10000` and a multiple of 100.
  - `TestSavePackReplacesFixedPrices`.

- [ ] **Step 2: Run them.** Run: `go test ./internal/payments/`. Expected: FAIL.

- [ ] **Step 3: Implement.** Remove `MarginWarnings` and `Warning`, and update their callers (the admin packs handler) to return `floors`.

- [ ] **Step 4: Run them.** Run: `go test ./...`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(payments): pack prices per currency and fee floors"`

### Task 5: Payments in any currency

**Files:**
- Modify: `backend/internal/korapay/client.go` (+ test), `backend/internal/payments/service.go`, `korapay.go`, `play.go` (+ tests)

**Interfaces:**
- Consumes: `PackPrice`, `currency.Load`, `ForCountry`, `ToUSD4`, `Format`, `FormatMajor`.
- Produces:
  - `korapay.InitRequest` changes `Amount money.Kobo` to `AmountMinor int64`, plus `Currency string` and `Digits int`. The body sends `currency` and `amount: FormatMajor`.
  - The verify and webhook parsing return `PaidMinor` and `FeeMinor`, parsed with the reported currency's digits from `currency.Styles`.
  - `payments.Outcome` changes `Paid` and `ProviderFee` to `PaidMinor` and `FeeMinor`.
  - `payments.Payment` gains `Currency string` and `RateE4 int64`. Its `ExpectedKobo`, `StdKobo` and `PaidKobo` fields are renamed `ExpectedMinor`, `StdMinor` and `PaidMinor`; the columns stay as they are.
  - `StartKorapay(ctx, userID, packID int64, cur string, shownMinor *int64, extTxnToken string) (Payment, error)`:
    - An empty `cur` means NGN. A currency that's off or has no rate → `ErrCurrencyUnavailable`.
    - A `shownMinor` that's set and differs from the price → `ErrPriceChanged`, with no row inserted.
    - The standard rate is the smallest active pack's price in `cur`.
    - It stores `currency`, `rate_e4` (`c.Rate()`), the expected and standard amounts, and calls `Initialize` with the currency.
  - `settle`:
    - A reported currency that differs from `p.Currency` goes to review with 0 credits.
    - Credits use `CreditsFor` on minor units, unchanged.
    - It writes `paid_usd4 = ToUSD4(paid, p.RateE4)` and `fees_usd4 = ToUSD4(fee + googleFee, p.RateE4)`.
    - Review messages use `currency.Format`.
  - Play payments stay NGN, with `rate_e4` set to NGN's rate at settle time.

- [ ] **Step 1: Write the failing tests** (use the existing fake Korapay):
  - `TestStartKorapayChargesLocalCurrency`: KES enabled at 129.5, a pack at 499 cents → payment currency KES, and the fake received `currency KES` and `amount "680"`. The math: 499 × 129.5 × 1.05 = 678.5, rounded up to step 5 → 680.
  - `TestStartKorapayPriceChanged`: `shownMinor` off by 1 → `ErrPriceChanged`, and the payments count is unchanged.
  - `TestStartKorapayCurrencyOff` → `ErrCurrencyUnavailable`.
  - `TestStartKorapayWithoutCurrencyIsNaira`: the old-app request → NGN, using `korapay_kobo`'s price.
  - `TestSettleOtherCurrencyGoesToReview`.
  - `TestSettleRecordsUSDValues`.
  - `TestUnderpaymentUsesSameCurrencyRate`.
  - In the korapay client: `TestInitializeZeroDigitAmount` (XOF 3150 → `"3150"`) and `TestParseWebhookAmountByCurrency` (XOF "3150" → 3150; NGN "8150.50" → 815050).

- [ ] **Step 2: Run them.** Run: `go test ./internal/korapay/ ./internal/payments/`. Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run them.** Run: `go test ./...`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(payments): charge and settle in the customer's currency"`

### Task 6: Customer API: prices for a country, buying with the shown amount

**Files:**
- Modify: `backend/internal/httpapi/payments.go` (+ `payments_test.go`), `server.go` (error mapping)

**Interfaces:**
- Produces:
  - `GET /v1/packs?country=XX` returns `{"currency": {"code","symbol","digits"} | null, "packs": [{id, name, credits, badge, price_minor, korapay_kobo, play}]}`.
    - `korapay_kobo` stays for installed apps.
    - With no usable currency: `currency: null, packs: []`.
  - `GET /v1/me/ledger`: each `topup` entry gains `paid: {minor, currency} | null`, read from its payment (`ledger_entries.payment_id`). Other kinds get `null`.
    - A missing `country` means NG, which is the old behaviour.
  - `POST /v1/payments/korapay` takes `{pack_id, currency?, amount_minor?, external_transaction_token?}`.
  - Errors: `ErrPriceChanged` → 409 `price_changed` "Prices just updated." `ErrCurrencyUnavailable` → 422 `currency_unavailable` "Top-ups aren't available in your country yet."

- [ ] **Step 1: Write the failing tests:**
  - `TestPacksForKenya` (KES prices and currency), `TestPacksForFranceIsUSD`, `TestPacksWithoutCountryIsNaira`, and `TestPacksNoCurrency` (USD off, FR → null/[]).
  - `TestStartTopUpPriceChanged409` and `TestStartTopUpOldAppBody`.
  - `TestLedgerTopUpShowsAmountPaid`: a settled KES top-up's ledger entry carries `paid {minor: 68000, currency: "KES"}`; a purchase entry carries `null`.

- [ ] **Step 2: Run them.** Run: `go test ./internal/httpapi/ -run 'Packs|TopUp'`. Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run them.** Run: `go test ./...`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(api): pack prices for the customer's country"`

### Task 7: Admin API: currencies, packs and payments

**Files:**
- Create: `backend/internal/httpapi/admin_currencies.go` (+ test)
- Modify: `backend/internal/httpapi/admin_money.go` (packs, payments; + tests), `server.go` (routes)

**Interfaces:**
- Produces:
  - `GET /admin/v1/currencies` returns `{"currencies":[{code, symbol, digits, enabled, rate_e4, rate_at, pinned_rate_e4, margin_bp, step_minor, min_minor, stale}], "source":{"name":"ExchangeRate-API","url":"https://www.exchangerate-api.com"}}`.
  - `PUT /admin/v1/currencies/{code}` takes `{enabled?, pinned_rate_e4?: int|null, margin_bp?, step_minor?, min_minor?}`.
    - Enabling needs `Rate() > 0` → else 400 `no_rate`.
    - USD's rate can't be pinned.
    - `margin_bp` must be 0–5000, and `step_minor` ≥ 1.
    - Each change writes an audit entry.
  - The admin pack JSON adds `usd_cents`, `fixed` `{CODE: minor}`, and `prices` `{CODE: minor}` for enabled currencies. The list response carries `floors` in place of `warnings`. POST and PUT accept `usd_cents` and `fixed`.
  - The admin payment JSON adds `currency`, `paid_usd4` and `fees_usd4`.

- [ ] **Step 1: Write the failing tests:** `TestAdminCurrenciesList` (source present), `TestAdminEnableCurrencyNeedsRate`, `TestAdminPinRate` (and clearing it with null), `TestAdminCurrencyAudit`, `TestAdminPacksShowPricesAndFloors`, `TestAdminSavePackFixedPrices`, and `TestAdminPaymentsShowCurrency`.

- [ ] **Step 2: Run them.** Run: `go test ./internal/httpapi/ -run Admin`. Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run them.** Run: `go test ./...`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(admin-api): currencies, local pack prices and floors"`

### Task 8: Dashboard in dollars

**Files:**
- Modify: `backend/internal/admin/dashboard.go` (+ test)

**Interfaces:**
- Produces the `/admin/v1/dashboard` JSON, replacing every `*_kobo` money field:
  - `earnings_usd4`: delivered orders (the same status filter as today's `est_profit_kobo`), Σ `credits × credit_value_usd6 / 100 − COALESCE(cost_usd4, 0)`.
  - `topups_usd4`: succeeded payments, Σ `paid_usd4 − fees_usd4`.
  - `spend_usd4`: Σ `cost_usd4` of delivered orders.
  - `balances_usd4`: `credits_held × current credit_value_usd6 / 100`.
  - `ngn_rate_e4`: NGN's current `Rate()`.
  - `series.points[]`: `{at, earnings_usd4, topups_usd4}`.
  - `previous`: `{earnings_usd4, topups_usd4, spend_usd4} | null`.
  - `top_services[]`: `{product, orders, earnings_usd4}`.

- [ ] **Step 1: Write the failing tests:**
  - `TestDashboardTopUpsAreNotEarnings`: one top-up and no orders → `earnings_usd4` 0, `topups_usd4` > 0.
  - `TestDashboardSumsCurrenciesInUSD`: an NGN payment worth $5.2580 plus a KES payment worth $5.0000 → topups = 102580 before fees.
  - `TestDashboardOldNairaOrdersConvert`: a backfilled order.
  - `TestDashboardBalancesInUSD`.

- [ ] **Step 2: Run them.** Run: `go test ./internal/admin/`. Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run them.** Run: `go test ./...`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(dashboard): earnings, top-ups and balances in dollars"`

### Task 9: Admin panel: Pricing and the Currencies tab

**Files:**
- Modify: `admin/lib/types.ts`, `admin/lib/money.ts` (+ `money.test.ts`), `admin/lib/settingsTabs.ts` (+ test), `admin/app/(panel)/pricing/page.tsx` (+ test), `admin/app/(panel)/settings/page.tsx` (+ test)
- Create: `admin/components/CurrenciesSection.tsx` (+ test)

**Interfaces:**
- Consumes: Task 7's currencies API and Task 3's `credit_value_usd6`.
- Produces:
  - `formatMinor(minor, {symbol, digits})`; `formatUSD4Money(u)` ("$1,240.50"); `formatNGNApprox(usd4, ngnRateE4)` ("≈ ₦1.9m"; "≈ ₦640k" below a million; "≈ ₦980" below a thousand); `parseMinor(s, digits)`; `parseUSD6(s)`.
  - A new tab `{ id: "currencies", label: "Currencies", blurb: "Prices in your customers' currencies: today's rates, your margin and rounding." }`.
    - Its status: green when every enabled currency is fresh or pinned; amber with "N stale rates" otherwise.
  - The Pricing page shows **vCredit value ($)** with 6 decimals. The ₦ exchange-rate field and the FX history are removed. The markups are unchanged.

- [ ] **Step 1: Write the failing tests:**
  - The money helpers, with the examples above.
  - `CurrenciesSection`: it lists 9 currencies with symbol, today's rate in major units, its age and the margin. Switching one on calls PUT. Pinning, then clearing, works. The credit line "Rates by ExchangeRate-API" links to its site. A stale row shows "3 days old".
  - The tab status test.
  - The Pricing page saves `credit_value_usd6` from "$0.003548".

- [ ] **Step 2: Run them.** Run: `cd admin && npm test`. Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run them.** Run: `npm test && npm run lint && npm run typecheck`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(admin-panel): currencies tab and USD vCredit value"`

### Task 10: Admin panel: Packs and Payments

**Files:**
- Modify: `admin/app/(panel)/packs/page.tsx` (+ `packs.test.tsx`), `admin/app/(panel)/payments/page.tsx` and its detail (+ tests)

**Interfaces:**
- Consumes: Task 7's pack and payment JSON, and Task 9's money helpers.
- Produces:
  - **Pack form:** "Price ($)" (`usd_cents`), then one row per enabled currency showing the customer price and an optional "Fixed price" input. A new pack's price is pre-filled from its Korapay floor.
  - **Floors:** each pack shows "Covers fees from $3.63", and a warning when a price is below its floor (method and currency named).
  - **Payments:** the list and detail show the amount in the payment's currency with `formatMinor`, plus its USD value.

- [ ] **Step 1: Write the failing tests:** the packs form edits a fixed KES price and sends `fixed`; the floor text and warning render; a new pack pre-fills the floor; a payment row shows "KSh 680" and "$5.00".

- [ ] **Step 2: Run them.** Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run them.** Run: `npm test && npm run lint && npm run typecheck`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(admin-panel): local pack prices, fee floors, payment currencies"`

### Task 11: Admin panel: dashboard in dollars

**Files:**
- Modify: `admin/app/(panel)/page.tsx` (dashboard; + `dashboard.test.tsx`), `admin/components/dashboard/MoneyChart.tsx` (+ test), `admin/lib/series.ts` (+ test)

**Interfaces:**
- Consumes: Task 8's JSON.
- Produces:
  - **Headline:** "Earnings" `formatUSD4Money`, with `formatNGNApprox` beneath it and the change against the previous period.
  - **Figures:** "Customer top-ups" (caption "Customers' money until they spend it"), "5SIM spend" and "Customer balances" (caption "vCredits not spent yet"), each with ≈ ₦.
  - **Chart:** earnings is the solid line and top-ups the dashed line, with legend labels "Earnings" and "Top-ups".
  - **Best services:** ranked by earnings.

- [ ] **Step 1: Write the failing tests:** the headline label and values; the ≈ ₦ line; top-ups are never inside the headline; the chart legend; the empty state (a flat line, as today).

- [ ] **Step 2: Run them.** Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run them.** Run: `npm test && npm run lint && npm run typecheck && npm run build`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(admin-panel): dashboard earnings in dollars with naira equivalent"`

### Task 12: App: country for prices (repo `vesmo-app`)

**Files:**
- Modify: `android/app/src/main/kotlin/com/techfamz/vesmo/MainActivity.kt`
- Create: `lib/state/region.dart`, `lib/ui/screens/country_sheet.dart`, `test/region_test.dart`, `test/country_sheet_test.dart`
- Modify: `lib/ui/screens/account_screen.dart`, `test/test_app.dart`

**Interfaces:**
- Produces:
  - **Kotlin:** a MethodChannel `vesmo/region`, whose method `countries` returns `{"sim": simCountryIso, "network": networkCountryIso}` (lower case, may be empty).
  - `regionReaderProvider`: `Provider<Future<Map<String, String>> Function()>`, overridden in tests.
  - `RegionStore`: secure storage key `vesmo.region`, holding a country code or `"OTHER"`.
  - `regionProvider`: `AsyncNotifierProvider<RegionController, String>`. It resolves the saved choice, then the SIM, then the network, then `PlatformDispatcher.locale.countryCode`, then `"OTHER"`. It returns upper case, and has `choose(String code)`.
  - `supportedCountries`: an ordered list of `(code, name)`: Nigeria, Kenya, Ghana, South Africa, Côte d'Ivoire, Cameroon, Egypt, Tanzania, plus `("OTHER", "Other countries — US dollars")`.
  - **Profile:** a row "Country for prices" showing the current name, which opens `showCountrySheet`.

- [ ] **Step 1: Write the failing tests:** the resolution order (saved > SIM > network > locale > OTHER); `choose` saves; the Profile row shows "Kenya"; the sheet lists 9 options, and tapping one saves it and closes.

- [ ] **Step 2: Run them.** Run: `flutter test test/region_test.dart test/country_sheet_test.dart`. Expected: FAIL.

- [ ] **Step 3: Implement.** In `MainActivity`, override `configureFlutterEngine` to register the channel with `TelephonyManager`.

- [ ] **Step 4: Run them.** Run: `flutter analyze && flutter test`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat: country for prices from the SIM, changeable in Profile"`

### Task 13: App: wallet prices in the customer's currency (repo `vesmo-app`)

**Files:**
- Modify: `lib/api/models.dart`, `lib/api/vesmo_api.dart`, `lib/api/http_api.dart`, `lib/format.dart`, `lib/ui/screens/wallet_screen.dart`, `lib/ui/onboarding/onboarding_screen.dart`, `lib/ui/screens/help_screen.dart`; tests `test/fake_api.dart`, `test/wallet_test.dart`, `test/format_test.dart`, `test/http_api_test.dart`, `test/onboarding_test.dart`

**Interfaces:**
- Consumes: Task 6's API and Task 12's `regionProvider`.
- Produces:
  - `PackCurrency{code, symbol, digits}`.
  - `Pack` gains `priceMinor`; `korapayKobo` goes.
  - `PackList{PackCurrency? currency; List<Pack> packs}`.
  - `VesmoApi.packs({required String country})` returns `PackList`. `"OTHER"` is sent as `country=ZZ`.
  - `startKorapay(int packId, {required String currency, required int amountMinor})`.
  - `formatMoney(int minor, PackCurrency c)`, which replaces `formatNaira`.
  - `LedgerEntry` gains `paidMinor` and `paidCurrency` (both nullable). The app keeps a code → `PackCurrency` table for the nine currencies, so a history row can format any of them.
  - **History:** a top-up row shows what was paid under the vCredits, e.g. "+1,000 V" with "KSh 680" beneath.
  - **Wallet:**
    - shows `formatMoney(p.priceMinor, currency)`;
    - with `currency == null`, shows `Top-ups aren't available in your country yet.` and no buy buttons;
    - on `ApiException` code `price_changed`, shows the toast `Prices just updated` and reloads;
    - reloads when `regionProvider` changes.
  - The onboarding and help copy from Global Constraints.

- [ ] **Step 1: Write the failing tests:**
  - `formatMoney`: "₦8,150", "KSh 680", "CFA 3,150", "$4.99".
  - The wallet shows KSh prices for KE.
  - The price-changed toast, after which the list reloads.
  - The not-available state.
  - Buying sends currency and amount.
  - The onboarding text.
  - `http_api` sends `?country=KE`.
  - A top-up history row shows "KSh 680"; a purchase row shows no money.

- [ ] **Step 2: Run them.** Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run them.** Run: `flutter analyze && flutter test`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat: wallet prices in the customer's currency"`

### Task 14: Landing page

**Files:**
- Create: `landing/lib/currency.ts` (+ test)
- Modify: `landing/lib/api.ts`, `landing/components/PricesSection.tsx` (+ test), `landing/components/Hero.tsx`, `landing/app/page.tsx` (+ `home.test.tsx`)

**Interfaces:**
- Produces:
  - `countryFromTimeZone(tz: string): string`:
    - Africa/Lagos NG, Africa/Nairobi KE, Africa/Accra GH, Africa/Johannesburg ZA, Africa/Abidjan CI, Africa/Douala CM, Africa/Cairo EG, Africa/Dar_es_Salaam TZ;
    - anything else ZZ.
  - `formatMinor(minor, {symbol, digits})`.
  - `getPacks(country)` returns `{currency, packs}`.
  - **Copy:**
    - The section heading becomes "Pay in your currency, spend vCredits".
    - The Hero stat changes from `₦ / pay in naira` to `Local / pay in your currency`.
    - The FAQ answer "How do I pay?" becomes: "Open the Wallet tab and buy a vCredit pack through Korapay, by card, bank transfer or mobile money depending on your country. Prices are in your local currency where Korapay supports it, otherwise in US dollars."
    - The FAQ question "Can I get my vCredits back as naira?" becomes "…as cash?".

- [ ] **Step 1: Write the failing tests:** the time zone map; KES prices render for Africa/Nairobi; USD for Europe/Paris; the new copy; nothing renders with `currency: null`.

- [ ] **Step 2: Run them.** Run: `cd landing && npm test`. Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run them.** Run: `npm test && npm run lint && npm run typecheck && npm run build`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(landing): prices in the visitor's currency"`

### Task 15: Legal defaults, docs and final checks

**Files:**
- Modify: `backend/internal/legal/defaults/terms.md`, `privacy.md` (+ `legal` tests if they pin text), `backend/README.md` and `docs/` mentions of naira pricing

**Interfaces:**
- Produces the copy edits.
  - **Terms:**
    - "can't be swapped back to naira" becomes "can't be swapped back to money";
    - "You buy them in packs priced in naira" becomes "You buy them in packs priced in your local currency, or in US dollars where Korapay doesn't support your currency";
    - after the Nigerian consumer law sentence, add: "If you live outside Nigeria, you also keep the rights your own country's consumer laws give you."
  - **Privacy:** after the NDPA complaint sentence, add: "If you live outside Nigeria, you may also have rights under your own country's data protection law, and you can complain to its regulator."

- [ ] **Step 1: Write the failing test**, if `legal` tests pin text; otherwise add `TestDefaultsAreCurrencyNeutral`, asserting the defaults contain no "naira".

- [ ] **Step 2: Run it.** Expected: FAIL.

- [ ] **Step 3: Edit** the texts and docs.

- [ ] **Step 4: Run everything:**
  - backend `go vet ./... && go test ./... && gofmt -l .`;
  - admin and landing `npm test && npm run lint && npm run typecheck && npm run build`;
  - app `flutter analyze && flutter test`.

  Expected: all PASS.

- [ ] **Step 5: Screenshots.** Build the admin panel and screenshot it with the stub server: the Currencies tab, Packs and the dashboard, on desktop and phone. Compare them against the design.

- [ ] **Step 6: Commit.** `git commit -m "docs: currency-neutral legal defaults and docs"`
