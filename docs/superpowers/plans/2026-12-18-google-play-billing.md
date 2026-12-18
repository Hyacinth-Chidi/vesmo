# Google Play Billing in the App Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Android customers pay for a vCredit pack with Google Play or Korapay from a "Pay with" sheet. Every Google Play purchase is confirmed with Google, credited exactly once, and reported at what Google really collected.

**Architecture:** The backend already verifies, credits and consumes Play purchases (`internal/payments/play.go`, `rtdn.go`, worker). This plan:
- drops the naira Play price and records Play sales in dollars;
- fetches each order's real amounts from Google's Orders API;
- adds a "Korapay in the app" switch;
- lets the app ask for Play packs.

The Flutter app gets three parts: a thin layer over `in_app_purchase`, a purchase controller that runs for the whole app session, and the wallet's "Pay with" sheet.

**Tech Stack:**
- **Backend:** Go, pgx, goose, `google.golang.org/api/androidpublisher/v3` (v0.317.0).
- **Admin panel:** Next.js and vitest.
- **App:** Flutter 3.50.2 / Dart 3.14.2, Riverpod 3, `in_app_purchase` ^3.3.2 (needs Flutter ≥ 3.44, Dart ≥ 3.12).

**Spec:** `docs/superpowers/specs/2026-12-17-google-play-billing-design.md` (approved 2026-12-18).

## Global Constraints

- **Two repos:**
  - Backend and admin panel: `vesmo`, branch `play-billing` (exists).
  - App: `vesmo-app`, new branch `play-billing` from `main`.
- **Execute in this session:** no subagents of any kind. The final review is a self-review and must be reported as one.
- **Commits:** the owner's git profile only, with no `Co-Authored-By` or other Claude lines. Merge or push only when the owner asks.
- **TDD:** watch every new test fail before writing its code.
- **Crediting a Play purchase:**
  - only after Google reports it purchased (`purchaseState` 0);
  - exactly once per purchase token;
  - only to the Vesmo account whose public ID equals the purchase's `obfuscatedExternalAccountId`.
- **Completing a purchase:** the app calls `completePurchase` only after the server answered `succeeded` for it.
- **Compatibility:** installed apps that don't send `play=1` keep today's `/v1/packs` answer. The website stays Korapay only.
- **Money is integers:** minor units, micros (millionths of a major unit) or USD4 (ten-thousandths of a dollar). Floats appear only to display a formatted price.
- **App look:** `showVesmoSheet` sheets, toast A, no green anywhere, black-and-white tick, no delivery-time claims.
- **Copy, exactly as in the spec:**
  - sheet rows "Google Play" / "Saved cards and Google Play balance" and "Korapay" / "Card, bank transfer or mobile money";
  - "Not available right now";
  - "Payment pending. Your vCredits arrive when Google confirms it.";
  - "This purchase belongs to another Vesmo account. Sign in to that account to receive it.";
  - "Top-up received".
- **Check the docs** before using a library API named here: Context7 `/websites/pub_dev_packages_in_app_purchase`, and the androidpublisher v3 source in the Go module cache.

Test commands:
- **Backend:** `cd backend && export PATH="$HOME/sdk/go/bin:$PATH" TEST_DATABASE_URL="$(cat ~/.vesmo/test_database_url)" && go test ./... -count=1`. Local Postgres must be running.
- **Admin panel:** `cd admin && npm test && npm run lint && npm run typecheck`.
- **App:** `cd vesmo-app && export PATH="/c/dev/flutter/bin:$PATH" && flutter test && flutter analyze`.

## Review Focus

1. **Two Vesmo accounts on one phone:** a purchase made as account A reaches the app while B is signed in. The server refuses it, the app leaves it unfinished, and the customer is told to sign in to the other account. Test: Task 8, `a purchase for another account is not completed`.
2. **An already-credited purchase comes back as "restored"** (the app died before finishing it). There must be no second credit and no second "Top-up received". Test: Task 8, `a restored purchase that was already credited shows nothing`.
3. **The network drops while the app sends a purchase.** It stays unfinished with Google and is credited on the next wallet visit. Test: Task 8, `a network failure leaves the purchase for later`.
4. **The owner edits a pack while a Google purchase is pending** (a cash payment). The customer gets the pack as it was when they bought it. Test: Task 1, `TestPendingPlayPurchaseKeepsItsPackSnapshot`.
5. **Google's order is in a currency the rate feed lacks.** The sale keeps its dollar estimate, and after 24 hours one reconcile item appears, once. Test: Task 5, `TestPlayOrderInUnknownCurrencyGivesUpAfterADay`.

---

## Part 1: backend and admin panel (repo `vesmo`, branch `play-billing`)

### Task 1: Play packs carry only a product ID; Play sales are recorded in dollars

**Files:**
- Create: `backend/internal/db/migrations/00018_play_product_only.sql`
- Modify:
  - `backend/internal/payments/packs.go`: `Pack`, `packCols`, scan, `Floors`, `validatePack`
  - `backend/internal/payments/play.go`: `SubmitPlay`, `playSettle`
  - `backend/internal/httpapi/admin_ops.go`: admin pack JSON in and out
  - `backend/internal/httpapi/payments.go`: `playPrice` keeps only `product_id`
  - `admin/app/(panel)/packs/page.tsx`
  - `admin/lib/types.ts`
- Test:
  - `backend/internal/payments/play_test.go`, `backend/internal/payments/packs_test.go`
  - `admin/app/(panel)/packs/packs.test.tsx`
  - every test that sets `play_kobo`: find them with `grep -rn "play_kobo\|PlayKobo" backend/internal --include=*_test.go` (10 today)

**Interfaces:**
- **Produces, for Tasks 3, 5 and 7:**
  - `payments.Pack` without `PlayKobo`.
  - Play payment rows with `currency 'USD'`, `rate_e4` set to USD's rate, and `expected_kobo = std_kobo = pack.USDCents` at insert. That is the estimate until Task 5.
  - `Floors` returns Korapay floors only.
  - `/v1/packs` `play` is `{"product_id": "..."}`.
  - Admin `Pack` type has no `play_kobo`.

- [ ] **Step 1: Write the failing backend tests.** The first three go in `play_test.go`, the rest in `packs_test.go`:

```go
// TestPlaySaleRecordedInDollars. Pack: 330 V, usd_cents 349, play_product_id "pack_330";
// play_fee_bp 1500. SubmitPlay with State 0 and AccountID = the user's public ID ->
//   currency "USD", paid_kobo 349, credits_granted 330, google_fee_kobo 52,
//   paid_usd4 34900, fees_usd4 5200; balance +330.
// TestPendingPlayPurchaseKeepsItsPackSnapshot. SubmitPlay with State 2 -> status "pending".
//   UPDATE packs SET usd_cents = 499, credits = 500. Then State 0 and SubmitPlay again ->
//   credits_granted 330, paid_kobo 349.
// TestSubmitPlayNeedsTheAccountID. AccountID "" -> ErrPurchaseMismatch; nothing credited.
// TestPlayProductIDWithoutPrice. A pack with PlayProductID "pack_330" saves.
//   PlayProductID "Pack 330" -> ErrInvalidPack with
//   "The Play product ID may use lowercase letters, numbers, _ and . only."
// TestFloorsAreKorapayOnly. A pack with a Play product ID -> no Floor with Method "play".
```

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./internal/payments -run 'PlaySaleRecordedInDollars|PendingPlayPurchaseKeepsItsPackSnapshot|SubmitPlayNeedsTheAccountID|PlayProductIDWithoutPrice|FloorsAreKorapayOnly' -count=1`
Expected: FAIL. The currency is "NGN", the empty account ID is accepted, and a product ID alone is refused with "Set both the Google Play product ID and its price, or neither."

- [ ] **Step 3: Migration `00018_play_product_only.sql`**
  - **Up:** drop the CHECK `(play_product_id IS NULL) = (play_kobo IS NULL)`. Postgres named it, so find it in `pg_constraint` (the definition mentions `play_kobo IS NULL`) and drop it inside a goose `StatementBegin`/`StatementEnd` `DO` block.
  - **Leave `play_kobo` in place, unused,** so the previous release still runs after a rollback. A later release drops it.
  - **Down:** re-add the CHECK as `NOT VALID`.

- [ ] **Step 4: Change the backend code**
  - **`Pack`:** remove `PlayKobo`; drop it from `packCols` and the scan.
  - **`validatePack`:** remove the both-or-neither and Play price cases; keep `productIDRe`.
  - **`Floors`:** delete the Play block.
  - **`playSettle`:** insert `currency 'USD'`, `rate_e4` = USD's `Rate()`, `expected_kobo = std_kobo = pack.USDCents` and `std_credits = pack.Credits`. Settle with `Outcome{Currency: "USD", PaidMinor: p.ExpectedMinor, ...}` from the stored payment, never from the pack as it is now.
  - **`SubmitPlay`:** refuse when `pp.AccountID != publicID.String()`, including the empty ID.
  - **JSON:** the admin pack JSON loses `play_kobo`; `/v1/packs` `playPrice` loses `kobo`.

- [ ] **Step 5: Run the Step 2 command, then the backend suite**

Expected: PASS.

- [ ] **Step 6: Write the failing admin test.** In `packs.test.tsx`, replace `packPlayFieldsTogether` with:

```ts
it("a Google Play pack needs only its product ID", ...)
// settings: credit_value_usd6 10000, play_fee_bp 1500.
// Type credits 330, tick "Also sell on Google Play", type ID "pack_330".
//   expect hint "Set at least $3.89 in Play Console"
//   expect no "Google Play price" field
//   expect the saved body to include play_product_id "pack_330" and no play_kobo key
// The list row shows "Google Play (pack_330)".
```

- [ ] **Step 7: Run it and watch it fail**

Run: `cd admin && npm test -- packs`
Expected: FAIL. The "Google Play price (₦)" field still exists and the hint is missing.

- [ ] **Step 8: Change the admin pack form** (`packs/page.tsx`)
  - **Remove** the `playPrice` field, its state and its validation.
  - **Hint under "Google Play product ID":** when credits > 0, `Set at least ${formatIn(floorCents(credits, s.credit_value_usd6, s.play_fee_bp), "USD")} in Play Console`; otherwise "Use the same ID in Play Console".
  - **List row:** ` · Google Play (${p.play_product_id})`.
  - **`types.ts`:** drop `play_kobo`; `Floor.method` is `"korapay"` only.

- [ ] **Step 9: Run the admin test and checks**

Run: `npm test && npm run lint && npm run typecheck`
Expected: PASS and clean.

- [ ] **Step 10: Commit** `Play packs carry only a product ID; Play sales are recorded in dollars`

### Task 2: "Korapay in the app" switch

**Files:**
- Create: `backend/internal/db/migrations/00019_korapay_in_app.sql`. Up: `ALTER TABLE settings ADD COLUMN korapay_in_app boolean NOT NULL DEFAULT true`. Down drops it.
- Create: `admin/components/Switch.tsx`, moved out of `admin/components/CurrenciesSection.tsx`.
- Modify:
  - `backend/internal/httpapi/admin_settings.go`: `settingSpec` gains `isBool`.
  - `backend/internal/payments/config.go`: `KorapayInApp bool`, loaded in `LoadConfig`.
  - `backend/internal/payments/service.go`: `StartKorapay`.
  - `backend/internal/httpapi/server.go`: maps the new error.
  - `admin/app/(panel)/settings/page.tsx`: the Korapay tab.
  - `admin/components/CurrenciesSection.tsx`: imports the moved `Switch`.
  - `admin/lib/types.ts`: `korapay_in_app: boolean`.
- Test:
  - the settings tests in `backend/internal/httpapi`;
  - the Korapay start tests in `backend/internal/payments` (`service_test.go` or `popup_test.go`);
  - `admin/app/(panel)/settings/settings.test.tsx`.

**Interfaces:**
- **Produces, for Tasks 3 and 10:**
  - `payments.Config.KorapayInApp bool`;
  - `payments.ErrKorapayOffInApp` → HTTP 403 with code `korapay_off` and message "Korapay isn't available in the app right now.";
  - settings JSON field `korapay_in_app`.

- [ ] **Step 1: Write the failing tests**
  - **`TestSettingsKorapayInAppIsABoolean`:**
    - PATCH `{"korapay_in_app": false}` returns 200, and GET shows `false`.
    - PATCH `{"korapay_in_app": "no"}` returns 400 with "korapay_in_app must be true or false."
  - **`TestKorapayOffInAppRefusesAppCheckout`:**
    - With the switch off, `StartKorapay(..., popup=false)` returns `ErrKorapayOffInApp` and creates no payment.
    - With `popup=true` (the website), a pending payment is created as today.
  - **Admin, `turning Korapay off in the app`:**
    - The Korapay tab shows the switch "Korapay in the app" (aria-checked true) with the hint "Off hides Korapay in the Android app. The website keeps it."
    - Clicking it PATCHes `/settings` with `{"korapay_in_app": false}`.
  - **The existing currency switch tests keep passing.**

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./internal/httpapi ./internal/payments -run 'KorapayInApp|KorapayOffInApp' -count=1` and `cd admin && npm test -- settings`
Expected: FAIL. The API answers that the setting `korapay_in_app` is unknown, and the admin panel has no switch.

- [ ] **Step 3: Implement**
  - **Settings API:** `settingSpec{col: "korapay_in_app", isBool: true}`. The PATCH decoder accepts only JSON `true` or `false` for it.
  - **`StartKorapay`:** checks the flag before creating anything, only when `popup` is false. Old installed apps show this message as a toast, so it must not mention Google Play.
  - **Admin panel:** move `Switch` to `components/Switch.tsx` and use it in the Korapay tab.

- [ ] **Step 4: Run both suites and the admin panel checks**

Expected: PASS.

- [ ] **Step 5: Commit** `Settings: switch Korapay off in the app without touching the website`

### Task 3: Packs for the app with Google Play

**Files:**
- Modify: `backend/internal/httpapi/payments.go` (`packs`, `packJSON`).
- Test: the file that tests `GET /v1/packs` (find it with `grep -rln '"/v1/packs' backend/internal/httpapi/*_test.go`).

**Interfaces:**
- **Consumes:** `Config.KorapayInApp` (Task 2) and `Pack.PlayProductID` (Task 1).
- **Produces, for Task 7:** `GET /v1/packs?country=XX&play=1` returns `{"currency": {...}|null, "packs": [{"id", "name", "credits", "badge", "price_minor": int|null, "korapay_kobo", "play": {"product_id"}|null}], "korapay_in_app": bool}`.

- [ ] **Step 1: Write the failing tests**
  - **`TestPacksForTheAppIncludePlayOnlyPacks`:** USD switched off, country `FR`, one pack with product `pack_330`.
    - With `play=1`: `currency` is null, and the pack is listed with `price_minor` null and `play.product_id` `"pack_330"`.
    - Without `play=1`: `{"currency": null, "packs": []}`, as today.
  - **`TestPacksForTheAppSayWhetherKorapayIsOn`:**
    - With `play=1`: `korapay_in_app` is true by default and false after switching it off.
    - Without `play=1`: the key is absent.

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./internal/httpapi -run 'PacksForTheApp' -count=1`
Expected: FAIL. The packs list is empty, and the `korapay_in_app` key is missing.

- [ ] **Step 3: Implement**
  - `play := r.URL.Query().Get("play") == "1"`.
  - `PriceMinor` becomes `*int64`.
  - With `play`, a pack that has a product ID but no price (no currency, `ErrNoPrice` or `ErrNoRate`) is listed with a null price.
  - With `play`, add `korapay_in_app` from `payments.LoadConfig`.

- [ ] **Step 4: Run the backend suite**

Expected: PASS.

- [ ] **Step 5: Commit** `Packs API: Google Play packs and the Korapay switch for the app`

### Task 4: Exchange rates for every currency

**Files:**
- Create: `backend/internal/db/migrations/00020_fx_feed_rates.sql`:
  `CREATE TABLE fx_feed_rates (code text PRIMARY KEY CHECK (code ~ '^[A-Z]{3}$'), per_usd_e6 bigint NOT NULL CHECK (per_usd_e6 > 0), at timestamptz NOT NULL);`. Down drops it.
- Create: `backend/internal/currency/feed_rates.go`
- Modify: `backend/internal/currency/rates.go`. `UpdateRates` saves the whole feed before it updates the currencies table.
- Test: `backend/internal/currency/feed_rates_test.go`

**Interfaces:**
- **Produces, for Task 5:**
  - `func SaveFeedRates(ctx context.Context, q db.Querier, rates map[string]string, now time.Time) error`. Upserts every parsable, positive rate and skips the rest.
  - `func MicrosToUSD4(ctx context.Context, q db.Querier, code string, micros int64) (int64, error)`.
    - `USD`: `micros / 100`.
    - Any other currency: round half up of `micros × 10⁴ / per_usd_e6`.
    - `ErrNoRate` when the currency has no feed rate.

- [ ] **Step 1: Write the failing tests**

```go
// TestSaveFeedRatesKeepsEveryCurrency. Rates {"EUR":"0.92","JPY":"155.3","XYZ":"abc","BAD":"0"}
//   -> EUR 920000, JPY 155300000; no row for XYZ or BAD.
// TestMicrosToUSD4. EUR at 0.92: 4_990_000 -> 54239. NGN at 1386.33: 8_200_000_000 -> 59149.
//   USD: 3_490_000 -> 34900. "XAF", not saved -> ErrNoRate.
// TestUpdateRatesSavesTheWholeFeed. A fake Feed returns EUR and NGN -> both rows in
//   fx_feed_rates, and NGN's currencies row updates as before.
```

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./internal/currency -run 'FeedRates|MicrosToUSD4|SavesTheWholeFeed' -count=1`
Expected: FAIL with "undefined: SaveFeedRates".

- [ ] **Step 3: Implement**
  - `per_usd_e6` is `ParseRateE4(major, 2)`, the same decimal parser.
  - No daily-move guard here: these rates only value Google's payouts in reports.

- [ ] **Step 4: Run the backend suite**

Expected: PASS.

- [ ] **Step 5: Commit** `Rates: keep the feed's rate for every currency`

### Task 5: What Google really collected

**Files:**
- Create: `backend/internal/db/migrations/00021_play_orders.sql`.
  - **Columns on `payments`:** `play_test boolean NOT NULL DEFAULT false`, `play_currency text`, `play_total_micros bigint`, `play_tax_micros bigint`, `play_payout_micros bigint`, `play_order_at timestamptz`.
  - **Index:** `CREATE INDEX payments_play_order_idx ON payments (settled_at) WHERE provider = 'play' AND status = 'succeeded' AND play_order_at IS NULL;`
  - **Down** drops them.
- Create: `backend/internal/payments/play_orders.go`
- Modify:
  - `backend/internal/payments/play_types.go`: Play interface, `PlayOrder`.
  - `backend/internal/payments/play.go`: insert `play_test`.
  - `backend/internal/payments/worker.go`: the new job.
  - `backend/internal/playstore/client.go`: `GetOrder`.
  - the `fakePlay` in `play_test.go`: gains `orders map[string]PlayOrder` and `orderErr error`.
- Test: `backend/internal/payments/play_orders_test.go`, `backend/internal/playstore/client_test.go`

**Interfaces:**
- **Consumes:** `currency.MicrosToUSD4` (Task 4) and the Play rows from Task 1.
- **Produces, for Task 6:**
  - `type PlayOrder struct { Currency string; TotalMicros, TaxMicros, PayoutMicros int64 }`;
  - the Play interface gains `GetOrder(ctx context.Context, orderID string) (PlayOrder, error)`;
  - `func (s *Service) FetchPlayOrders(ctx context.Context) error`;
  - `const OrderEvery = 5 * time.Minute`, `const PlayOrderGiveUp = 24 * time.Hour`;
  - worker job "fetch play orders".

- [ ] **Step 1: Write the failing tests**

```go
// TestPlaySaleRemembersTestPurchases. SubmitPlay with pp.Test true -> play_test true.
// TestFetchPlayOrderRecordsWhatGoogleCollected. A credited sale with provider_ref "GPA.1",
//   feed EUR 0.92, order {EUR, total 4_990_000, tax 800_000, payout 3_560_000} ->
//   play_currency "EUR", play_total_micros 4990000, play_tax_micros 800000,
//   play_payout_micros 3560000, paid_usd4 54239, fees_usd4 15543, play_order_at set.
// TestFetchPlayOrderTestPurchaseCountsNothing. play_test true -> paid_usd4 0, fees_usd4 0,
//   play_order_at set; GetOrder not called.
// TestFetchPlayOrderRetriesAfterAnError. orderErr once -> row untouched; the next run fills it.
// TestPlayOrderInUnknownCurrencyGivesUpAfterADay. Order in XAF (no feed rate).
//   Settled 1 h ago -> untouched.
//   Settled 25 h ago -> play_order_at set, play_currency NULL, paid_usd4 still 34900,
//     one reconcile item of kind 'play-order-missing'.
//   A second run adds nothing.
```

In `client_test.go`, `TestGetOrder`:
- The test server answers `GET …/applications/{pkg}/orders/GPA.1` with:
  - total `{"currencyCode":"EUR","units":"4","nanos":990000000}`;
  - tax `{"units":"0","nanos":800000000}`;
  - developerRevenueInBuyerCurrency `{"units":"3","nanos":560000000}`.
- Expected result: `PlayOrder{"EUR", 4990000, 800000, 3560000}`.

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./internal/payments ./internal/playstore -run 'PlayOrder|TestPurchases|GetOrder' -count=1`
Expected: FAIL to compile with "undefined: PlayOrder".

- [ ] **Step 3: Implement**
  - **`playstore.Client.GetOrder`:**
    - calls `svc.Orders.Get(pkg, orderID)`;
    - micros = `units × 10⁶ + nanos / 1000`;
    - the currency comes from `Total.CurrencyCode`.
    - The service account needs Play Console's "View financial data" permission, which is on the owner checklist.
  - **`playSettle`:** inserts `play_test = pp.Test`.
  - **`FetchPlayOrders`:** handles up to 100 rows matching the partial index, oldest first:
    - **Test purchase:** set the dollar amounts to zero and stamp `play_order_at`.
    - **Order found and both conversions succeed:**
      - `paid_usd4 = MicrosToUSD4(total)`;
      - `fees_usd4 = MicrosToUSD4(total − payout)`;
      - store the `play_*` columns and stamp `play_order_at`.
    - **Otherwise** (an error, no rate, or an empty `provider_ref`):
      - If the sale was settled more than `PlayOrderGiveUp` ago, stamp `play_order_at` with `play_currency` NULL and add a reconcile item. Use `INSERT … ('play-order-missing', reference, ...) ON CONFLICT DO NOTHING`, with the detail "Google's order details never arrived. The sale counts at the pack's dollar price."
      - Otherwise, leave it for the next run.
  - **Worker:** add the job `{"fetch play orders", OrderEvery, w.Svc.FetchPlayOrders}`.

- [ ] **Step 4: Run the backend suite**

Expected: PASS.

- [ ] **Step 5: Commit** `Payments: record what Google really collected for each Play sale`

### Task 6: The payments list shows what the Google buyer paid

**Files:**
- Modify:
  - `backend/internal/admin/queries.go`: `PaymentRow` and `paymentRowCols` gain `play_currency` and `play_total_micros`.
  - `admin/lib/types.ts`
  - `admin/lib/money.ts`: `formatMicros`.
  - `admin/app/(panel)/payments/page.tsx`
  - `admin/app/(panel)/payments/view/page.tsx`
- Test: the payments-list test in `backend/internal/admin`, `admin/lib/money.test.ts`, `admin/app/(panel)/payments/payments.test.tsx`

**Interfaces:**
- **Consumes:** the `play_*` columns (Task 5).
- **Produces:**
  - `formatMicros(micros: number, code: string): string`, using `Intl.NumberFormat("en", { style: "currency", currency: code })` on `micros / 1e6`;
  - `PaymentRow.play_currency: string | null` and `PaymentRow.play_total_micros: number | null`.

- [ ] **Step 1: Write the failing tests**
  - **`formatMicros`:** `(4990000, "EUR")` gives "€4.99"; `(500000000, "JPY")` gives "¥500".
  - **Payments list:**
    - A Play row with `play_currency` "EUR" and `play_total_micros` 4990000 shows "€4.99" in Paid.
    - A Play row without `play_currency` shows its dollar estimate, "$3.49".
    - The payment view shows the same.
  - **Backend:** the payments list JSON carries both fields.

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./internal/admin -count=1` and `cd admin && npm test -- payments money`
Expected: FAIL. The fields and `formatMicros` are missing.

- [ ] **Step 3: Implement.** The Paid cell uses `formatMicros` when `play_currency` is set, and the existing `formatIn` otherwise.

- [ ] **Step 4: Run both suites and the admin panel checks**

Expected: PASS and clean.

- [ ] **Step 5: Commit** `Admin: Google Play payments show what the buyer paid`

## Part 2: the app (repo `vesmo-app`, new branch `play-billing`)

### Task 7: API for Google Play packs and purchases

**Files:**
- Modify: `lib/api/models.dart`, `lib/api/vesmo_api.dart`, `lib/api/http_api.dart`, `test/fake_api.dart`, `lib/ui/screens/wallet_screen.dart` (temporary filter)
- Test: `test/http_api_test.dart`

**Interfaces:**
- **Consumes:** the packs answer from Task 3, and `POST /v1/payments/play`, which already returns the payment fields plus `balance`.
- **Produces, for Tasks 8 and 10:**
  - `Pack.priceMinor` is `int?`, plus a new `String? playProductId` (from `play.product_id`).
  - `PackList.korapayInApp` (`bool`; true when the key is absent).
  - `packs({required String country})` sends `play=1`.
  - `Future<PlayResult> submitPlay(String productId, String purchaseToken)`, with `class PlayResult { final Payment payment; final int balance; }`.
  - `FakeVesmoApi` gains `PlayResult? playResult`, `Object? playError` and `final playCalls = <(String, String)>[]`.

- [ ] **Step 1: Write the failing tests**
  - **`packs asks for Google Play packs`:**
    - The request has `play=1`.
    - A pack with `price_minor: null` and `play: {product_id: "pack_330"}` reads as `priceMinor == null`, `playProductId == "pack_330"`.
    - `korapay_in_app: false` reads as `korapayInApp == false`.
  - **`submitPlay posts the token and reads the balance`:**
    - The body is `{"product_id":"pack_330","purchase_token":"tok"}`.
    - The result is `balance == 1570` and `payment.status == "succeeded"`.

- [ ] **Step 2: Run them and watch them fail**

Run: `flutter test test/http_api_test.dart`
Expected: FAIL. `submitPlay` is undefined, and `play=1` isn't sent.

- [ ] **Step 3: Implement.** Until Task 10, the wallet lists only packs with a `priceMinor`, so it compiles and behaves as today.

- [ ] **Step 4: Run the suite and the analyzer**

Run: `flutter test && flutter analyze`
Expected: PASS, with no issues.

- [ ] **Step 5: Commit** `API: Google Play packs and purchases`

### Task 8: Google Play billing and the purchase controller

**Files:**
- Modify: `pubspec.yaml` (`in_app_purchase: ^3.3.2`), `test/test_app.dart` (`testContainer` gains `PlayBilling? play`; the default is a `FakePlayBilling` with billing unavailable)
- Create: `lib/state/play_billing.dart`, `lib/state/play_purchases.dart`, `test/fake_play_billing.dart`
- Test: `test/play_purchases_test.dart`

**Interfaces:**
- **Consumes:** `submitPlay`, `PlayResult` (Task 7), `sessionProvider` (`me.id` is the public ID; `refreshMe()`), `ApiException` (`code == 'network'` for no connection).
- **Produces, for Tasks 9 and 10:**

```dart
enum PlayStatus { pending, purchased, restored, error, canceled }
class PlayUpdate { final String productId; final String token; final PlayStatus status; final String? error; final Object? raw; }
class PlayProduct { final String id; final String price; final Object? raw; } // price: Google's formatted price
abstract class PlayBilling {
  Stream<List<PlayUpdate>> get updates;
  Future<bool> available();
  Future<Map<String, PlayProduct>> products(Set<String> ids); // IDs Google doesn't know are left out
  Future<void> buy(PlayProduct product, {required String accountId});
  Future<void> restore();
  Future<void> complete(PlayUpdate update); // never throws
}
final playBillingProvider = Provider<PlayBilling>((ref) => PluginPlayBilling());

sealed class PlayEvent {}
class PlayReceived extends PlayEvent { final int credits; }
class PlayPending extends PlayEvent {}
class PlayOtherAccount extends PlayEvent {}
class PlayFailed extends PlayEvent { final String message; }
final playPurchasesProvider = NotifierProvider<PlayPurchases, PlayEvent?>(PlayPurchases.new);
// PlayPurchases: void start(); Future<void> buy(PlayProduct p); Future<void> restore();
```

- [ ] **Step 1: Write the failing tests** (`FakePlayBilling` records `bought`, `restores`, `completed` and has `emit(List<PlayUpdate>)`):
  - **`a purchase is sent to the server, then completed`:**
    - `purchased(pack_330, tok1)` leads to `playCalls == [("pack_330","tok1")]`.
    - `completed == ["tok1"]`.
    - The event is `PlayReceived(330)` (the balance went up).
  - **`a purchase for another account is not completed`:** `playError = ApiException(403, 'purchase_mismatch', ...)` leaves `completed` empty, and the event is `PlayOtherAccount`.
  - **`a restored purchase that was already credited shows nothing`:** the result's balance equals the current balance, so `completed == ["tok1"]` and there is no event.
  - **`a network failure leaves the purchase for later`:**
    - `ApiException.network()` leaves it uncompleted, with no event.
    - Then `restore()` re-emits it as `restored`, and with success it is completed with `PlayReceived`.
  - **`a pending purchase says pending and is not sent`:** `playCalls` stays empty, and the event is `PlayPending`.
  - **`a Google error names Google Play and restores`:** a `PlayFailed` message containing "Google Play", and `restores` goes up by 1.
  - **`a cancelled purchase does nothing`.**
  - **`updates while signed out are left for later`:** no `playCalls`, then signing in calls `restore()`.
  - **`buying passes the public ID as the account ID`:** `bought == [("pack_330", "u1")]`.
  - **`the same token arriving twice is sent once`:** purchased and restored for `tok1` in one batch lead to a single `playCalls` entry.

- [ ] **Step 2: Run them and watch them fail**

Run: `flutter test test/play_purchases_test.dart`
Expected: FAIL to compile, since `PlayBilling` is undefined.

- [ ] **Step 3: Implement**
  - **`PluginPlayBilling`** wraps `InAppPurchase.instance`:
    - `purchaseStream` becomes `PlayUpdate`, with `token = verificationData.serverVerificationData`;
    - `buy` calls `buyConsumable(purchaseParam: PurchaseParam(productDetails: raw, applicationUserName: accountId), autoConsume: false)`;
    - `restore` calls `restorePurchases()`;
    - `complete` calls `completePurchase(raw)` when `pendingCompletePurchase` and swallows errors, because the server has usually consumed the purchase already.
    - Confirm in the plugin docs that `applicationUserName` becomes `obfuscatedAccountId` on Android.
  - **`PlayPurchases`:**
    - `start()` subscribes once.
    - It calls `restore()` when signed in, and again on every sign-in.
    - Updates are ignored while signed out.
    - One token is handled at a time.
    - `PlayReceived` fires only when the returned balance beats the balance the app had, and it is followed by `refreshMe()`.
    - Errors other than `purchase_mismatch` and `network` give `PlayFailed(errorText(e))`, and the purchase is not completed.

- [ ] **Step 4: Run the suite and the analyzer**

Run: `flutter test && flutter analyze`
Expected: PASS, with no issues.

- [ ] **Step 5: Commit** `Google Play billing: purchases are confirmed by the server before they are finished`

### Task 9: Purchase messages anywhere in the app

**Files:**
- Modify: `lib/ui/shell.dart`
- Test: `test/play_messages_test.dart`

**Interfaces:**
- **Consumes:** `playPurchasesProvider` (Task 8) and `showTopUpReceived(context, credits)`.

- [ ] **Step 1: Write the failing tests** (full app via `pumpApp`, on the Services tab):
  - Emit a credited purchase: "Top-up received" and "+V 330" appear.
  - A pending update shows the toast "Payment pending. Your vCredits arrive when Google confirms it."
  - `purchase_mismatch` shows the error toast "This purchase belongs to another Vesmo account. Sign in to that account to receive it."

- [ ] **Step 2: Run them and watch them fail**

Run: `flutter test test/play_messages_test.dart`
Expected: FAIL, because nothing is shown.

- [ ] **Step 3: Implement.** The shell's `initState` calls `ref.read(playPurchasesProvider.notifier).start()`. Then `ref.listen(playPurchasesProvider, …)` maps each event to the sheet or toast above; `PlayFailed` shows an error toast with its message. Follow the existing `notice` listener's pattern.

- [ ] **Step 4: Run the suite and the analyzer**

Expected: PASS.

- [ ] **Step 5: Commit** `App: Google Play purchase messages show on any screen`

### Task 10: The "Pay with" sheet

**Files:**
- Create: `lib/ui/screens/pay_with_sheet.dart`
- Modify: `lib/ui/screens/wallet_screen.dart` (remove Task 7's temporary filter)
- Test: `test/wallet_test.dart`

**Interfaces:**
- **Consumes:** `playBillingProvider`, `playPurchasesProvider` (Task 8), `PackList.korapayInApp`, `Pack.playProductId`, the nullable `Pack.priceMinor` (Task 7).
- **Produces:** `enum PayMethod { googlePlay, korapay }` and `Future<PayMethod?> showPayWithSheet(BuildContext context, {required int credits, required String playPrice, required String korapayPrice})`.

- [ ] **Step 1: Write the failing tests** (`FakePlayBilling(available: true, products: {"pack_1": PlayProduct(id: "pack_1", price: "₦8,200")})`, pack 1 also `playProductId "pack_1"`):
  - **`both methods open the Pay with sheet`:**
    - The sheet shows "Google Play", "Saved cards and Google Play balance", "₦8,200", "Korapay", "Card, bank transfer or mobile money" and "₦3,000".
    - Choosing Google Play makes `bought == [("pack_1","u1")]` and doesn't call `startKorapay`.
  - **`only Korapay goes straight to Korapay`:** Google doesn't know the product, so there's no sheet and the in-app checkout opens as today.
  - **`only Google Play goes straight to Google Play`:** `korapayInApp` is false, so there's no sheet and `bought` has one entry.
  - **`a Google Play only pack shows Google's price`:** `priceMinor` is null, so the card shows "₦8,200".
  - **`no way to pay shows Not available right now`:** `priceMinor` is null and there's no product, so the card shows that text and tapping does nothing.
  - **`Google Play needs no email check`:** with an unverified email, Google Play buys, and Korapay shows today's verify prompt.
  - **`billing unavailable hides Google Play`:** `available` is false, so the flow is Korapay only, as today.
  - **`visiting the wallet restores unfinished purchases`:** `restores` goes up when the wallet opens.
  - **Existing wallet tests keep passing,** including "no top-ups where no currency is sold" when the list is empty.

- [ ] **Step 2: Run them and watch them fail**

Run: `flutter test test/wallet_test.dart`
Expected: FAIL, because there's no sheet and nothing is bought.

- [ ] **Step 3: Implement**
  - **After the packs load:** if `available()`, load `products` for the packs' product IDs.
  - **Korapay is possible** when `korapayInApp && priceMinor != null && currency != null`. Google Play is possible when its product loaded.
  - **The card price** is Korapay's price, else Google's, else "Not available right now".
  - **Tapping a pack:**
    - both methods: open the sheet;
    - one method: use it directly;
    - Google Play: `playPurchases.buy(product)`, with no email check;
    - Korapay: today's flow (email check, in-app checkout, payment check).
  - **The sheet** uses `showVesmoSheet` and puts Google Play first. Its title is `formatCredits(credits)`.
  - **Marks:** the Google Play mark from Simple Icons in silver, and a silver "K" monogram for Korapay. No green.

- [ ] **Step 4: Run the suite and the analyzer**

Expected: PASS.

- [ ] **Step 5: Commit** `Wallet: choose Google Play or Korapay for a pack`

### Task 11: Release signing and the testing build (needs the owner)

Release builds are signed with the debug key today (`android/app/build.gradle.kts`), and Play refuses those. `android/.gitignore` already ignores `key.properties` and `*.jks`.

**Files:**
- Modify: `android/app/build.gradle.kts`

- [ ] **Step 1: Configure release signing.** When `android/key.properties` exists, the release build type signs with it, using `storeFile`, `storePassword`, `keyAlias` and `keyPassword`. Without the file, release stays debug-signed, so local runs still work, and Play refuses such a bundle.

- [ ] **Step 2: STOP and ask the owner first, because this step creates a secret**
  - Create the upload key outside the repo: `keytool -genkeypair -v -keystore "$USERPROFILE/.vesmo/vesmo-upload.jks" -keyalg RSA -keysize 2048 -validity 10000 -alias upload`.
  - Use a random password, written only into `android/key.properties`. Never show it in chat.
  - The owner backs up both files in their password manager.
  - Confirm `git check-ignore android/key.properties` prints the path.

- [ ] **Step 3: Build the bundle**

Run: `flutter build appbundle --release`, then `keytool -printcert -jarfile build/app/outputs/bundle/release/app-release.aab`
Expected: the bundle exists and its certificate is the upload key, not "CN=Android Debug".

- [ ] **Step 4: Commit** `Android: sign release builds with the upload key`. Then give the owner the `.aab` path for internal testing. Every later upload needs a higher `versionCode` (`pubspec.yaml` `version: 1.0.0+N`).

## Finish

- **Final review:** after Task 11, review the whole of both branches yourself against the spec and this plan's Review Focus, and record it in the ledger as a self-review.
- **Owner gates:**
  - merging and pushing `vesmo`, which deploys the backend and admin panel;
  - pushing `vesmo-app`;
  - uploading the bundle;
  - the Play Console checklist in the spec.
- **Deploy order:** the backend goes live before testers get the build. An app on an older server still works, without Google Play packs.
