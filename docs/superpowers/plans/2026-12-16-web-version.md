# Vesmo on the web: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task (the owner forbids subagents; execution is native). Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Turn vesmo.techfamz.com into the product. Visitors land, find an app and a country, sign in, top up through Korapay and buy a number, all in the browser. Google gets a page per app and per country to rank.

**Architecture:** The existing landing site (Next.js 16 static export served by nginx) grows into the web app:
- **Signed-out pages** (homepage, app pages, country pages) are built ahead of time from a new catalog export endpoint, and rebuilt daily.
- **Signed-in pages** are static shells that talk to the existing customer API through the same domain. The access token is kept in memory and the refresh token in an HttpOnly cookie.
- **The backend** gains a web sign-in mode, a client column on refresh tokens (app 60 days, web 30 days since last use), two catalog endpoints, a web config endpoint and a Korapay pop-up checkout mode for the website.

**Tech Stack:**
- **Backend:** Go, pgx, goose migrations, PostgreSQL 17.
- **Landing site:** Next.js 16.5.1 (output: export), React 19.3, Tailwind v4 plus the site's own CSS, vitest and Testing Library.
- **Admin panel:** Next.js and vitest.
- **Infrastructure:** nginx and GitHub Actions.

**Spec:** [docs/superpowers/specs/2026-12-16-web-version-design.md](../specs/2026-12-16-web-version-design.md). Approved mockups are in `.superpowers/brainstorm/4536-1797425777/content/`: `web-home-v3.html`, `web-account-layouts.html` (A), `web-account-pages.html`, `web-mobile-landing.html`, `web-mobile-options.html` (A) and `web-seo-pages.html`.

## Global Constraints

- **Commits** carry the owner's git profile only, with no `Co-Authored-By` trailer. Merge and push only when the owner asks.
- **TDD:** every behaviour gets a test that you watch fail before writing the code.
- **Context7** before using a library API you haven't used in this repo.
- **Backend test env:** `export PATH="$HOME/sdk/go/bin:$PATH" TEST_DATABASE_URL="$(cat ~/.vesmo/test_database_url)"`, run from `backend/`. PostgreSQL is at `~/sdk/pgsql`, with data in `~/sdk/pgdata`.
- **Landing and admin checks:** `npm test`, `npm run lint`, `npm run typecheck`, `npm run build`, each run in its own folder.
- **Money is integers only.** Credits are whole vCredits, and money is in the currency's smallest unit.
- **Migrations only add things.** Rollback must stay safe.
- **Design:**
  - Silver Vesmo look, with the fonts self-hosted as today.
  - No green anywhere. The success tick is black and white; red is for errors.
  - Toast style A: it drops from the top and leaves after about 3 seconds.
  - The phone tab capsule is `#2C2C2C`. No shake.
  - Skeletons, never spinners.
  - `prefers-reduced-motion` is respected.
- **Copy rules:**
  - Use the search keywords ("virtual number", "virtual phone number", "receive SMS online", "SMS verification").
  - No delivery-time claims; "usually within a minute" never appears.
  - Some apps block virtual numbers, and the FAQ says so.
  - vCredits "don't expire while your account is open" (terms.md).
- **URLs** end in `/`. Canonical addresses use `https://vesmo.techfamz.com`.
- **Web sign-in:**
  - The access token lives in memory only.
  - The refresh token is never readable by page scripts: cookie `vesmo_refresh`, `HttpOnly; Secure; SameSite=Strict; Path=/v1/auth/`.
  - Web calls send `X-Vesmo-Client: web`.
- **Session lifetimes:** app 60 days since last use, web 30 days since last use. Each refresh renews the period.
- **Third-party scripts:** none on signed-out pages. Google's sign-in script loads only when a sign-in sheet opens; Korapay's pop-up script loads only when Pay is pressed.
- **Order polling:** every 3000 ms while the tab is visible, every 15000 ms while hidden. Support threads poll every 15000 ms.
- **First deploy goes in two steps.** The landing build reads `/v1/catalog/export`, which must be live first. Merge and deploy main up to the last backend task (Task 5) first; once the backend is live, merge the rest. The owner approves each push.

## Review Focus

1. **Two tabs open on the same account, both refreshing at once.**
   - Risk: replay detection would treat the second rotation of the same cookie as theft and sign the customer out everywhere.
   - Expected: refreshes are serialised across tabs (Web Locks) and happen once per tab.
   - Test: Task 7.
2. **Signing in or creating an account in the middle of a purchase.**
   - Expected: the purchase continues exactly once, with the same idempotency key, even across the email-code step and a page reload.
   - Test: Task 9.
3. **The Korapay pop-up closing without payment, after payment, or with a payment still processing.**
   - Expected: one check per pop-up, the right toast, the balance updates once, and a second Pay still works.
   - Test: Task 12.
4. **A catalog that's unreachable, malformed or has awkward names at build time.**
   - Expected: the build fails loudly rather than publishing an empty site.
   - Accented or symbol-only names still get sensible slugs, and slug collisions name both sides.
   - Test: Task 6.
5. **The access token expiring while the page sits open** (laptop asleep).
   - Expected: the next call refreshes and retries once. If refreshing fails, the page signs out cleanly and offers sign-in instead of breaking.
   - Test: Task 7.

## Decisions this plan makes beyond the spec

The owner sees these in the hand-off.

1. **The homepage's third figure is "numbers in stock",** not "minutes to receive a code". The spec's anti-goal rules out delivery-time claims until Vesmo measures them.
2. **The Google web client ID is its own setting,** "Google web client ID" on the App sign-in tab. It isn't secret. The backend adds it to the accepted sign-in IDs and serves it from `/v1/web-config`.
3. **Cookie refreshes must come from the Website address.** Their `Origin` must match the new **Website address** setting (default `https://vesmo.techfamz.com`). For local development, set it to `http://localhost:3100`.
4. **Sign-in sheets have addresses** like `?sheet=sign-in&next=/wallet/`. Values: `sign-in`, `create-account`, `verify-email`, `reset-password`.
5. **"Worth about ₦…" under the balance** uses the smallest pack's price per vCredit, rounded down.
6. **Korapay opens as a pop-up on the wallet page** (owner's call after the design was approved). The backend no longer creates a checkout link for website payments. A new non-secret **Korapay public key** setting goes on the Korapay tab, and it refuses anything that looks like the secret key (`sk_…`).
7. **The security rules are missing on HTML pages today.** nginx's `location ~* \.html$` drops the site-wide security headers, CSP included. The nginx task repeats them there.
8. **Privacy default text gains a paragraph about the sign-in cookie.** If the owner has already edited the privacy page in the admin panel, the stored copy wins, so they paste the paragraph in themselves.
9. **Slug overrides:** if an app and a country ever share a slug, the build fails. The fix is a line in `landing/content/slugs.ts`.

## File structure

**Backend (`backend/`)**
- `internal/db/migrations/00016_refresh_client.sql`: `client` column on `refresh_tokens`.
- `internal/db/migrations/00017_web_settings.sql`: `website_url` and `google_web_client_id` on `settings`.
- `internal/auth/tokens.go`, `internal/auth/service.go`: the `Client` type, per-client lifetimes and the client threaded through sign-in.
- `internal/auth/audiences.go`: merges the Google client IDs.
- `internal/httpapi/web_session.go`: cookie, `Origin` check and website address loader.
- `internal/httpapi/auth.go`: handlers use web mode.
- `internal/httpapi/catalog.go`, `internal/catalog/export.go`: export and per-country endpoints.
- `internal/httpapi/web_config.go`: `GET /v1/web-config`.
- `internal/payments/config.go`, `internal/payments/service.go`, `internal/httpapi/payments.go`: return to the website.
- `internal/httpapi/admin_settings.go`: the two new settings.
- `cmd/vesmo/main.go`: the audiences wiring.
- `internal/legal/defaults/privacy.md`: the cookie paragraph.

**Admin (`admin/`)**
- `lib/settingsTabs.ts`, `app/(panel)/settings/page.tsx`, `lib/types.ts`: the two new fields.

**Landing (`landing/`)**
- `lib/catalog.ts`: build-time catalog, slugs and page index.
- `content/slugs.ts`, `content/apps.ts`: slug overrides, and hand-written text for the top 20 apps.
- `lib/client.ts`, `lib/session.tsx`: authed fetch, refresh, session state and the signed-in hint.
- `lib/sheets.ts`, `components/sheets/*`: sign-in, create account, verify email, reset password, Google button.
- `components/Toast.tsx`: toast A.
- `lib/api.ts`: live public reads (extended).
- `components/shop/BuyPanel.tsx`, `components/shop/useBuy.ts`: buy panel and buying.
- `components/SimCard.tsx`: the silver SIM card, shared by the landing and signed-in pages.
- `components/app/*`: AppFrame, SignedInHeader, AvatarMenu, PhoneTabBar, NumbersView, WalletView, SupportView, AccountView.
- `app/numbers/`, `app/wallet/`, `app/support/`, `app/account/`: signed-in pages.
- `components/landing/*`: homepage sections, desktop and phone.
- `components/SiteHeader.tsx`, `components/SiteFooter.tsx`: header and footer.
- `app/virtual-number/[slug]/page.tsx`, `components/seo/*`, `lib/seo.ts`: app and country pages, metadata and JSON-LD.
- `app/sitemap.ts`, `app/robots.ts`, `scripts/check-build.mjs`: sitemap, robots and build checks.
- `lib/priceCountry.ts`: country for prices.
- `test/fixtures/catalog.json`: small catalog for tests and local builds.

**Deploy**
- `deploy/nginx/vesmo-landing.conf`: proxy, CSP, headers on HTML.
- `.github/workflows/ci-cd.yml`: daily schedule.
- `deploy/test/config_test.sh`: checks for both.
- `deploy/README.md`: runbook.

---

### Task 1: Refresh tokens remember the client (app 60 days, web 30 days)

**Files:**
- Create: `backend/internal/db/migrations/00016_refresh_client.sql`
- Modify: `backend/internal/auth/tokens.go`, `backend/internal/auth/service.go`, `backend/internal/httpapi/auth.go`, plus every caller the compiler finds
- Test: `backend/internal/auth/service_test.go`

**Interfaces:**
- Produces:
  ```go
  type Client string
  const ClientApp Client = "app"; const ClientWeb Client = "web"
  func (c Client) RefreshTTL() time.Duration       // app 60*24h, web 30*24h; unknown → app
  type Tokens struct { …existing…; Client Client; RefreshExpiresAt time.Time }
  func (s *Service) Register(ctx, email, password, name string, c Client) (Tokens, error)
  func (s *Service) Login(ctx, email, password string, c Client) (Tokens, error)
  func (s *Service) GoogleSignIn(ctx, idToken string, c Client) (Tokens, error)
  // issueTokens(ctx, q, userID, c) stores client; Refresh reads it and keeps it.
  ```
- The httpapi handlers pass `auth.ClientApp` in this task. Task 3 switches them to web mode.

- [ ] **Step 1: Write the failing tests** in `internal/auth/service_test.go`
  - `TestAppSessionLasts60DaysSinceLastUse`:
    1. Register with `ClientApp`.
    2. Advance the clock 59 days; Refresh succeeds.
    3. Advance 59 days from that refresh; Refresh succeeds (sliding).
    4. Advance 61 days; Refresh returns `ErrInvalidToken`.
  - `TestWebSessionLasts30DaysSinceLastUse`:
    1. Login with `ClientWeb`.
    2. Advance 29 days; Refresh succeeds.
    3. Advance 31 days; `ErrInvalidToken`.
  - `TestRotationKeepsClient`:
    - A web token's Refresh returns `Tokens.Client == ClientWeb`, with `RefreshExpiresAt == now+30d`.
    - `SELECT client FROM refresh_tokens` for the new row is `'web'`.
  - `TestRefreshExpired`: change the advance from 31 to 61 days. Its meaning is now "app tokens expire after 60 days".
- [ ] **Step 2: Run and see them fail**
  - Run: `go test ./internal/auth/ -run 'Session|Rotation|RefreshExpired' -count=1`
  - Expected: compile errors (`undefined: ClientApp`).
- [ ] **Step 3: Migration `00016_refresh_client.sql`**
  - Up: `ALTER TABLE refresh_tokens ADD COLUMN client text NOT NULL DEFAULT 'app' CHECK (client IN ('app','web'));`
  - Down: drop the column.
- [ ] **Step 4: Implement**
  - Add the `Client` type and `RefreshTTL`.
  - Thread `c Client` through `Register`, `Login`, `newSession`, `GoogleSignIn` and `issueTokens`.
  - `Refresh` selects `client` and issues with it.
  - Remove the `refreshTTL` constant.
  - Fix every caller (`httpapi/auth.go` passes `auth.ClientApp`) and update existing tests' calls.
- [ ] **Step 5: Run the package and the whole backend**
  - Run: `go test ./internal/auth/ -count=1 && go test ./... -count=1`
  - Expected: `ok` for every package.
- [ ] **Step 6: Commit**
  - `git commit -m "auth: refresh tokens remember app or web; app sessions last 60 days"`

### Task 2: Website settings (Website address, Google web client ID, Korapay public key)

**Files:**
- Create: `backend/internal/db/migrations/00017_web_settings.sql`
- Modify: `backend/internal/httpapi/admin_settings.go`, `backend/internal/payments/config.go`
- Modify: `admin/lib/types.ts`, `admin/lib/settingsTabs.ts`, `admin/app/(panel)/settings/page.tsx`
- Test: `backend/internal/httpapi/admin_settings_test.go`, `admin/app/(panel)/settings/settings.test.tsx`, `admin/lib/settingsTabs.test.ts` (if it exists; otherwise add the case to `settings.test.tsx`)

**Interfaces:**
- Produces:
  - settings columns `website_url text NOT NULL DEFAULT 'https://vesmo.techfamz.com'`, `google_web_client_id text NOT NULL DEFAULT ''` and `korapay_public_key text NOT NULL DEFAULT ''`;
  - `payments.Config.WebsiteURL string` and `payments.Config.KorapayPublicKey string`;
  - setting specs `website_url` (check `publicURL`), `google_web_client_id` (check `googleClientID`) and `korapay_public_key` (check `korapayPublicKey`).
- `func googleClientID(s string) bool` matches `^[0-9]+-[a-z0-9]+\.apps\.googleusercontent\.com$`.
- `func korapayPublicKey(s string) bool` matches `^pk_(test|live)_[A-Za-z0-9]+$`.

- [ ] **Step 1: Failing backend tests** (`admin_settings_test.go`), `TestWebsiteSettings`:
  - PUT `{"website_url":"https://vesmo.techfamz.com/wallet"}` → 400, because paths aren't allowed.
  - `"http://localhost:3100"` → 200.
  - `{"google_web_client_id":"abc"}` → 400.
  - `"123-abc.apps.googleusercontent.com"` → 200.
  - `""` → 200.
  - `{"korapay_public_key":"sk_live_abc123"}` → 400 (a secret key must never be stored here); `"pk_live_abc123"` → 200.
  - GET `/admin/v1/settings` shows `website_url` defaulting to `https://vesmo.techfamz.com`.
- [ ] **Step 2: Run it**
  - Run: `go test ./internal/httpapi/ -run TestWebsiteSettings -count=1`
  - Expected: FAIL (unknown setting).
- [ ] **Step 3: Implement**
  - Write the migration (Down drops all three columns).
  - Add the three `settingSpecs`.
  - Add `WebsiteURL` and `KorapayPublicKey` to `payments.Config`, loaded in `LoadConfig`.
- [ ] **Step 4: Failing admin tests** (`settings.test.tsx`):
  - The Korapay tab shows "Korapay public key", with the hint "Starts with pk_live_. Opens Korapay's checkout on the website."
  - The Korapay tab shows "Website address", with the hint "Your website's address. Website sign-ins only work from here."
  - The Korapay tab's status is amber "Public key missing" when the secret key and address are set but the public key isn't.
  - The App sign-in tab shows "Google web client ID", with the hint "From Google Cloud → Credentials → Web application. Lets customers sign in with Google on the website."
  - Saving each PUTs only that key.
- [ ] **Step 5: Run it**
  - Run: `cd admin && npm test -- settings`
  - Expected: FAIL (fields missing).
- [ ] **Step 6: Implement the admin fields**
  - `Settings` type: add `website_url`, `google_web_client_id`, `korapay_public_key`.
  - Add the `FIELD_SPECS` entries (text).
  - `TABS`: korapay fields gain `"korapay_public_key"` and `"website_url"`; app-sign-in fields gain `"google_web_client_id"`.
  - `tabStatus("korapay")`: after the existing checks, an empty `korapay_public_key` gives amber "Public key missing".
- [ ] **Step 7: Verify everything**
  - Run: `go test ./... -count=1` and `cd admin && npm test && npm run lint && npm run typecheck`
  - Expected: all pass.
- [ ] **Step 8: Commit**
  - `git commit -m "settings: website address, Google web client ID, Korapay public key"`

### Task 3: Web sign-in mode (cookie, Origin check, logout)

**Files:**
- Create: `backend/internal/httpapi/web_session.go`
- Modify: `backend/internal/httpapi/auth.go`
- Test: `backend/internal/httpapi/web_session_test.go`

**Interfaces:**
- Consumes:
  - `auth.ClientWeb`, `Tokens.RefreshExpiresAt` (Task 1);
  - settings `website_url` (Task 2).
- Produces:
  - `const refreshCookie = "vesmo_refresh"`;
  - `func webClient(r *http.Request) bool`, true when the `X-Vesmo-Client` header is `web`;
  - `func (a *api) websiteURL(ctx) (string, error)`;
  - `func sameOrigin(origin, website string) bool`, which compares scheme and host:port and is false for an empty origin;
  - `func setRefreshCookie(w, t auth.Tokens)` and `func clearRefreshCookie(w)` (MaxAge -1).
  - In `tokensJSON`, `refresh_token` becomes `omitempty`.
- **Behaviour:**
  - **Sign-in, sign-up and Google sign-in with the web header:** sign in as `ClientWeb`, set the cookie, and send the body without `refresh_token`.
  - **Refresh and logout with no `refresh_token` in the body:** read the cookie, but only when `sameOrigin(Origin, website)`. Otherwise answer 403 `bad_origin`, "Sign in again on the Vesmo website.", without touching the token.
  - **A cookie refresh succeeds:** set the new cookie and send the body without `refresh_token`.
  - **A cookie refresh fails with 401:** clear the cookie.
  - **Logout with the cookie:** revoke it, clear the cookie, answer 204.
  - **A body token always wins:** the app is unchanged.

- [ ] **Step 1: Failing tests** in `web_session_test.go`
  - Add a local helper `doWeb(t, e, method, path string, body any, cookie, origin string) (*http.Response, map[string]any)` that sets `X-Vesmo-Client: web`, `Origin` and `Cookie` when they aren't empty.
  - `TestWebLoginSetsCookieNotBody`:
    - Login → 200.
    - `Set-Cookie` holds `vesmo_refresh=` with `HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/v1/auth/` and `Max-Age=2592000`.
    - The body has `access_token` and `me`, and no `refresh_token` key.
  - `TestWebRegisterSetsCookie`: register → 201 with the cookie set.
  - `TestAppLoginUnchanged`: no header → the body has `refresh_token` and there's no `Set-Cookie`.
  - `TestWebRefreshFromCookie`:
    - Body `{}`, cookie and `Origin: https://vesmo.techfamz.com` → 200.
    - The new cookie value differs from the old, and the body has no `refresh_token`.
  - `TestWebRefreshRefusesOtherOrigins`:
    - `Origin: https://evil.example` → 403 `bad_origin`.
    - A missing Origin → 403.
    - Afterwards the original cookie still refreshes (it wasn't rotated).
  - `TestWebRefreshBadCookieClearsIt`: cookie `vesmo_refresh=nope` → 401, with `Set-Cookie` holding `vesmo_refresh=` and `Max-Age=0`.
  - `TestWebLogoutRevokesAndClears`: logout → 204 and the cookie is cleared; a refresh with the old cookie → 401.
  - `TestWebOriginFollowsWebsiteSetting`: `UPDATE settings SET website_url='http://localhost:3100'` → that origin refreshes; `https://vesmo.techfamz.com` is now refused.
- [ ] **Step 2: Run them**
  - Run: `go test ./internal/httpapi/ -run 'TestWeb|TestAppLogin' -count=1`
  - Expected: FAIL (no Set-Cookie, refresh_token in the body).
- [ ] **Step 3: Implement**
  - Write `web_session.go`.
  - Update `writeSignedIn`, `register`, `login`, `google`, `refresh` and `logout` so the client comes from `webClient(r)`.
- [ ] **Step 4: Run httpapi and the whole backend**
  - Run: `go test ./internal/httpapi/ -count=1 && go test ./... -count=1`
  - Expected: `ok` everywhere.
- [ ] **Step 5: Commit**
  - `git commit -m "httpapi: web sign-in keeps the refresh token in an HttpOnly cookie"`

### Task 4: Korapay pop-up checkout for the website

**Files:**
- Modify: `backend/internal/payments/service.go` (StartKorapay), `backend/internal/httpapi/payments.go` (startKorapay)
- Test: `backend/internal/payments/service_test.go`, `backend/internal/httpapi/currency_api_test.go` (or the file holding the Korapay start tests)

**Interfaces:**
- Consumes: `payments.Config.KorapayPublicKey` (Task 2).
- Produces:
  ```go
  type Popup struct { Key, Reference, Currency, NotificationURL, CustomerName, CustomerEmail string; AmountMinor int64 }
  func (s *Service) StartKorapay(ctx, userID, packID int64, cur string, shownMinor *int64, extTxnToken string, popup bool) (Payment, *Popup, error)
  ```
  - **With `popup`:**
    1. An empty public key → `ErrUnavailable`, before any payment row.
    2. Record the pending payment exactly as today.
    3. Skip `Korapay.Initialize`.
    4. Return `Popup` with `NotificationURL = public_api_url + "/v1/webhooks/korapay"`.
  - **Without:** as today, and `Popup` is nil.
- HTTP body field `"checkout"`:
  - `""` or `"redirect"`: today's behaviour.
  - `"popup"`: 201 with the usual payment JSON plus `"popup": {"key","reference","amount_minor","currency","customer":{"name","email"},"notification_url"}`, and no `checkout_url`.
  - Anything else: 400 `bad_request`, "Unknown checkout.", before any payment row.

- [ ] **Step 1: Failing tests**
  - `TestStartKorapayPopupSkipsCheckoutLink` (payments):
    - `kora.Inits()` is empty and the payment is pending.
    - `Popup.Reference == p.Reference`, `AmountMinor == p.ExpectedMinor`, `Currency == p.Currency` and `Key == "pk_test_abc"`.
    - `NotificationURL` is the public API address plus `/v1/webhooks/korapay`.
  - `TestStartKorapayPopupNeedsPublicKey`: an empty key → `ErrUnavailable`, and `payments` has no new row.
  - `TestPopupPaymentSettlesFromWebhook`: a signed webhook for a pop-up payment's reference (fake Korapay `SetCharge` success) → succeeded, and the pack's credits are granted.
  - `TestPopupUnderpaymentGetsFewerCredits`: Korapay reports half the amount → fewer credits than the pack, never more.
  - `TestKorapayStartCheckoutField` (httpapi):
    - `"popup"` → 201 with `popup.key` and no `checkout_url`.
    - `"https://evil.example"` → 400, with 0 inits and no payment row.
    - `""` → today's `checkout_url`.
- [ ] **Step 2: Run them**
  - Run: `go test ./internal/payments/ ./internal/httpapi/ -run 'Popup|CheckoutField' -count=1`
  - Expected: FAIL (too many arguments / missing popup).
- [ ] **Step 3: Implement**
  - Add the parameter, the `Popup` result and the handler field.
  - Update the other callers of `StartKorapay`.
- [ ] **Step 4: Run the whole backend**
  - Run: `go test ./... -count=1`
  - Expected: all `ok`.
- [ ] **Step 5: Commit**
  - `git commit -m "payments: Korapay pop-up checkout for the website"`

### Task 5: Catalog export, apps per country, and web config

**Files:**
- Create: `backend/internal/catalog/export.go`, `backend/internal/httpapi/web_config.go`, `backend/internal/auth/audiences.go`
- Modify: `backend/internal/httpapi/catalog.go`, `backend/internal/httpapi/server.go` (routes), `backend/internal/catalog/refresh.go` and `rebuild.go` (clear the cache), `backend/cmd/vesmo/main.go`
- Test: `backend/internal/catalog/export_test.go`, `backend/internal/httpapi/catalog_web_test.go`, `backend/internal/auth/audiences_test.go`

**Interfaces:**
- Produces, Go:
  ```go
  // catalog
  type ServiceInCountry struct { Slug, Name string; Credits money.Credits; SuccessRateBP *int32; InStock bool; PopularRank *int }
  func (s *Store) Export(ctx) ([]byte, error)            // JSON below; cached ≤10 min; Refresh/Rebuild clear it
  func (s *Store) ServicesIn(ctx, country, q string) ([]ServiceInCountry, error) // in-stock first, popular rank (nulls last), credits, name
  // auth
  func Audiences(listed func(context.Context) (string, error), web func(context.Context) (string, error)) func(context.Context) ([]string, error)
  //   listed = comma-separated secret (secrets.ErrNotSet → none); web = settings.google_web_client_id; trims, drops empties, dedupes
  ```
- Produces, HTTP:
  - `GET /v1/catalog/export`, with `Cache-Control: public, max-age=300`:
    ```json
    {"generated_at":"<RFC3339>",
     "services":[{"slug":"whatsapp","name":"WhatsApp","popular_rank":1}],
     "countries":[{"slug":"england","name":"United Kingdom","iso":"gb","prefix":"+44"}],
     "listings":[{"service":"whatsapp","country":"england","credits":302,"stock":1450}]}
    ```
    - Only in-stock listings are included.
    - Services and countries are only those named in a listing.
    - `stock` is `SUM(offers.stock)` for the pair.
  - `GET /v1/catalog/countries/{slug}/services?q=` → `{"services":[{"slug","name","credits","in_stock","success_rate"}]}`. An unknown country gets an empty list.
  - `GET /v1/web-config` → `{"google_client_id": "<id>" | null}`. It's public, with `Cache-Control: public, max-age=300`.
- Wiring: `main.go` builds the Google verifier with `auth.Audiences(secret getter, settings reader)`.

- [ ] **Step 1: Failing store tests** (`export_test.go`)
  - `TestExportListsInStockOnly`:
    - Seed through the fake 5SIM with one pair out of stock.
    - The export omits that pair, and services or countries left without listings are absent.
    - `stock` equals the sum of the pair's offers.
  - `TestExportCachedUntilRefresh`:
    1. Export twice → identical bytes.
    2. `UPDATE listings SET credits = credits + 1` → still the old bytes.
    3. `store.Refresh(...)` → new bytes.
  - `TestServicesInCountry`: ordering is in-stock first, then popular rank, then credits; `q` filters by name.
- [ ] **Step 2: Failing HTTP and audience tests**
  - `TestCatalogExportEndpoint`: 200, the four top-level keys, and `Cache-Control: public, max-age=300`.
  - `TestCountryServicesEndpoint`: shape and order; `/v1/catalog/countries/nowhere/services` → 200 with `[]`.
  - `TestWebConfig`: `null` when unset; the ID after `UPDATE settings SET google_web_client_id=…`; no token needed.
  - `TestAudiencesMergeWebClientID`:
    - `"a, b,,a"` plus `"w"` → `["a","b","w"]`.
    - Listed `ErrNotSet` plus `"w"` → `["w"]`.
    - Both empty → `[]`.
- [ ] **Step 3: Run them**
  - Run: `go test ./internal/catalog/ ./internal/httpapi/ ./internal/auth/ -run 'Export|ServicesIn|CountryServices|WebConfig|Audiences' -count=1`
  - Expected: FAIL (undefined).
- [ ] **Step 4: Implement**
  - Export is one query over `listings JOIN services`, `countries LEFT JOIN`, and an `offers` sum.
  - The cache sits behind a `sync.Mutex` on `Store`.
  - Wire the routes and update `main.go`.
- [ ] **Step 5: Run the whole backend**
  - Run: `go test ./... -count=1`
  - Expected: all `ok`.
- [ ] **Step 6: Commit**
  - `git commit -m "catalog: export for the website, apps per country, and web config"`

> **First deploy, step one.** Main can be fast-forwarded to this commit and deployed on its own, so `/v1/catalog/export` is live before the landing build needs it. That push is the owner's call.

### Task 6: Build-time catalog, slugs and page index (landing)

**Files:**
- Create: `landing/lib/catalog.ts`, `landing/content/slugs.ts`, `landing/test/fixtures/catalog.json`
- Test: `landing/lib/catalog.test.ts`

**Interfaces:**
- Produces:
  ```ts
  export type CatalogExport = { generated_at: string;
    services: { slug: string; name: string; popular_rank: number | null }[];
    countries: { slug: string; name: string; iso: string; prefix: string }[];
    listings: { service: string; country: string; credits: number; stock: number }[] };
  export type CountryRow = { apiSlug: string; slug: string; name: string; iso: string; prefix: string; credits: number; stock: number };
  export type AppRow = { apiSlug: string; slug: string; name: string; rank: number | null; credits: number; stock: number };
  export type AppPage = { kind: "app"; slug: string; apiSlug: string; name: string; rank: number | null;
    from: number; stock: number; countries: CountryRow[] /* cheapest first */ };
  export type CountryPage = { kind: "country"; slug: string; apiSlug: string; name: string; iso: string; prefix: string;
    from: number; stock: number; apps: AppRow[] /* popular first, then cheapest */ };
  export type SiteIndex = { apps: AppPage[] /* popular first, then name */; countries: CountryPage[] /* by name */;
    bySlug: Map<string, AppPage | CountryPage>; totals: { countries: number; apps: number; stock: number } };
  export function slugify(name: string, fallback: string): string;
  export function buildIndex(c: CatalogExport, overrides?: Record<string, string>): SiteIndex;
  export async function loadCatalog(): Promise<CatalogExport>;
  export async function siteIndex(): Promise<SiteIndex>; // memoised for the build
  ```
  - `content/slugs.ts` exports `SLUG_OVERRIDES: Record<string, string>`, keyed `"app:<apiSlug>"` or `"country:<apiSlug>"`. It starts empty.
  - `loadCatalog` reads the JSON file at `VESMO_CATALOG_FILE` if set. Otherwise it fetches `${VESMO_API ?? "https://api.vesmo.techfamz.com"}/v1/catalog/export`. On a non-200 response, or missing or non-array `services`/`countries`/`listings`, it throws `Error("catalog: …")`.
- Fixture `test/fixtures/catalog.json`:
  - about 6 apps: whatsapp (rank 1), telegram (2), google (3), and three unranked, one named "Réunion Radio" to test accents;
  - about 5 countries: england → "United Kingdom" (gb, +44), nigeria, usa, reunion → "Réunion", cotedivoire → "Côte d'Ivoire";
  - listings to match.

- [ ] **Step 1: Failing tests** (`catalog.test.ts`)
  - `slugify`:
    - `"United Kingdom"` → `"united-kingdom"`
    - `"Réunion"` → `"reunion"`
    - `"Côte d'Ivoire"` → `"cote-divoire"`
    - `"X (Twitter)"` → `"x-twitter"`
    - `"+++"` with fallback `"plus"` → `"plus"`
  - `buildIndex` sorts an app's countries cheapest first and a country's apps popular first.
  - `totals` sums correctly.
  - A slug used by both an app and a country throws a message containing the slug and both names. An override in the second argument resolves it.
  - `loadCatalog`:
    - With `VESMO_CATALOG_FILE` set, it reads the fixture.
    - With a stubbed fetch returning 500, it rejects `/catalog: /`.
    - `{services: []}` without listings rejects.
- [ ] **Step 2: Run them**
  - Run: `cd landing && npm test -- lib/catalog`
  - Expected: FAIL (module not found).
- [ ] **Step 3: Implement**
  - `slugify`: NFKD, drop combining marks, lowercase, drop apostrophes, non-alphanumerics become `-`, trim `-`.
  - Set `VESMO_CATALOG_FILE` to the fixture in `vitest.setup.ts`.
- [ ] **Step 4: Run all landing tests and typecheck**
  - Run: `npm test && npm run typecheck`
  - Expected: all pass.
- [ ] **Step 5: Commit**
  - `git commit -m "landing: build-time catalog, slugs and page index"`

### Task 7: Web session (authed client, refresh, signed-in hint)

**Files:**
- Create: `landing/lib/client.ts`, `landing/lib/session.tsx`
- Modify: `landing/app/layout.tsx` (head hint script), `landing/app/globals.css` (hint classes)
- Test: `landing/lib/client.test.ts`, `landing/lib/session.test.tsx`

**Interfaces:**
- Produces:
  ```ts
  // lib/client.ts
  export type Me = { id: string; email: string; name: string; email_verified: boolean; balance: number; support_unread: number };
  export type SignedIn = { access_token: string; access_expires_at: string; me?: Me };
  export class ApiError extends Error { status: number; code: string; extra: Record<string, unknown> }
  export function setAccessToken(t: string | null): void;
  export function hasHint(): boolean;                 // localStorage "vesmo.signedIn" === "1"
  export function setHint(on: boolean): void;         // also sets/removes <html data-session="1">
  export async function refreshSession(): Promise<SignedIn | null>;
  export async function api<T>(path: string, init?: { method?: string; body?: unknown; signal?: AbortSignal }): Promise<T>;
  export function onSignedOut(fn: () => void): () => void;
  export const HINT_SCRIPT: string;
  // lib/session.tsx
  export type SessionStatus = "loading" | "signedOut" | "signedIn";
  export function SessionProvider(props: { children: React.ReactNode; eager?: boolean }): JSX.Element;
  export function useSession(): { status: SessionStatus; me: Me | null;
    signedIn(r: SignedIn & { me: Me }): void; signOut(): Promise<void>; reloadMe(): Promise<void> };
  ```
- `HINT_SCRIPT` is exactly:
  `try{if(localStorage.getItem("vesmo.signedIn")==="1")document.documentElement.dataset.session="1"}catch(e){}`
- **`refreshSession`:**
  - Single-flight within the tab: one shared in-flight promise.
  - Wrapped in `navigator.locks.request("vesmo-refresh", …)` when `navigator.locks` exists.
  - Sends `POST /v1/auth/refresh` with `credentials: "same-origin"`, headers `X-Vesmo-Client: web` and `Content-Type: application/json`, and body `{}`.
  - 200 stores the access token.
  - 401 or 403 clears the token and hint and returns null.
  - A network failure throws `ApiError` with status 0.
- **`api`:**
  - Sends a Bearer token and `X-Vesmo-Client: web`.
  - On 401, it calls `refreshSession()` once and retries once.
  - If that still fails, it fires the `onSignedOut` listeners and throws `ApiError(401)`.
- **`SessionProvider`:**
  - It refreshes on mount when `eager` is set or `hasHint()` is true; otherwise it goes straight to `signedOut`.
  - After a refresh it loads `GET /v1/me`.
  - `signOut` posts `/v1/auth/logout` with `{}`, clears the token and hint, and sets `signedOut`.
- CSS: `html[data-session="1"] .signed-out-only{display:none}`.

- [ ] **Step 1: Failing client tests** (`client.test.ts`)
  - "refresh sends the web header and same-origin credentials with an empty body"
  - "two refreshSession calls at once make one request"
  - "refresh runs inside navigator.locks when available": stub `navigator.locks.request` and expect the name `"vesmo-refresh"`.
  - "api retries once after a 401 with the refreshed token": the second call's `Authorization` is `Bearer <new>`.
  - "api signs out when refresh fails": the listener is called, `hasHint()` is false, and the call rejects with status 401.
  - "the access token is never written to storage": after a sign-in, no `localStorage` or `sessionStorage` value contains the token.
- [ ] **Step 2: Failing session tests** (`session.test.tsx`)
  - "a hint without a valid cookie ends signed out and clears the hint"
  - "an eager provider refreshes without a hint and loads /v1/me"
  - "signOut posts logout and clears the token and hint"
- [ ] **Step 3: Run them**
  - Run: `npm test -- lib/client lib/session`
  - Expected: FAIL (module not found).
- [ ] **Step 4: Implement**
  - Add `<head><script dangerouslySetInnerHTML={{ __html: HINT_SCRIPT }} /></head>` to `layout.tsx`. The CSP already allows inline scripts.
- [ ] **Step 5: Run all checks**
  - Run: `npm test && npm run lint && npm run typecheck`
  - Expected: all pass.
- [ ] **Step 6: Commit**
  - `git commit -m "landing: web session with cookie refresh, one refresh at a time across tabs"`

### Task 8: Toast and sign-in sheets (with Google)

**Files:**
- Create: `landing/components/Toast.tsx`, `landing/lib/sheets.ts`, `landing/components/sheets/SheetHost.tsx`, `SignInSheet.tsx`, `CreateAccountSheet.tsx`, `VerifyEmailSheet.tsx`, `ResetPasswordSheet.tsx`, `GoogleButton.tsx`
- Test: `landing/components/Toast.test.tsx`, `landing/components/sheets/sheets.test.tsx`, `landing/test/noGreen.test.ts`

**Interfaces:**
- Consumes: `useSession`, `api`, `ApiError` (Task 7).
- Produces:
  ```ts
  export type SheetName = "sign-in" | "create-account" | "verify-email" | "reset-password";
  export function openSheet(name: SheetName, next?: string): void;  // replaceState ?sheet=…&next=…
  export function closeSheet(): void;                              // removes both params
  export function onSignedInOnce(fn: () => void): () => void;       // fired after any sheet completes sign-in
  export function toast(text: string, kind?: "success" | "error" | "info"): void;
  export function ToastHost(): JSX.Element;
  export function SheetHost(): JSX.Element; // reads ?sheet via useSearchParams (inside <Suspense>)
  ```
- **The sheets:**
  - **Sign in:** `POST /v1/auth/login {email,password}`. On success → `signedIn`. If `me.email_verified` is false, open `verify-email`; otherwise close and go to `next` if it's set.
  - **Create account:** `POST /v1/auth/register {email,password,name}` → `verify-email`.
  - **Verify email:** `POST /v1/auth/verify-email {code}`. "Send a new code" posts `/v1/auth/verify-email/resend`.
  - **Reset password:**
    1. `POST /v1/auth/forgot-password {email}`.
    2. `POST /v1/auth/reset-password {email,code,password}`.
    3. Open `sign-in` with the toast "Password changed. Sign in with your new password."
  - **Errors:** each sheet shows the server's message in the sheet. For example, "Wrong email or password."
- **Google:**
  - `GoogleButton` fetches `/v1/web-config`. A null ID renders nothing.
  - Otherwise it injects `https://accounts.google.com/gsi/client` once.
  - Then it calls `google.accounts.id.initialize({client_id, callback})` and `renderButton(el, {theme:"filled_black", size:"large", shape:"pill", text:"continue_with"})`.
  - The callback posts `/v1/auth/google {id_token: credential}`.
- **Toast A:**
  - One at a time, at the top, `role="status"`, gone after about 3 s; swiping up dismisses it.
  - The success icon is a white circle with a black tick, the error icon a red "!", the info icon a grey "i".

- [ ] **Step 1: Failing tests**
  - "?sheet=sign-in opens the sign-in sheet; closing removes it from the address"
  - "signing in stores the session and goes to next; a wrong password shows the server message"
  - "creating an account opens the email code sheet; the code is posted"
  - "reset password: email, then code and new password, then sign in with a toast"
  - "the Google button renders nothing without a web client ID"
  - "Google's script loads only after a sign-in sheet opens, and only once"
  - "a new toast replaces the old one; success shows the black-and-white tick"
  - `noGreen.test.ts`: no file under `components/` or `app/` (except the variable definition in `globals.css`) contains `var(--green)` or `#3dd68c`.
- [ ] **Step 2: Run them**
  - Run: `npm test -- sheets Toast noGreen`
  - Expected: FAIL (modules missing). `noGreen` may already pass; if it does, confirm it fails when you add a temporary `var(--green)` to a component, then remove it.
- [ ] **Step 3: Implement**
  - The sheet's motion is a spring-like slide up of about 300 ms, with no motion under reduced motion.
- [ ] **Step 4: Run all checks**
  - Run: `npm test && npm run lint && npm run typecheck`
  - Expected: all pass.
- [ ] **Step 5: Commit**
  - `git commit -m "landing: toasts and sign-in sheets, Google sign-in on demand"`

### Task 9: Buy panel and buying

**Files:**
- Create: `landing/components/shop/BuyPanel.tsx`, `landing/components/shop/useBuy.ts`
- Modify: `landing/lib/api.ts` (live reads)
- Test: `landing/components/shop/BuyPanel.test.tsx`

**Interfaces:**
- Consumes: `api`, `useSession` (Task 7); `openSheet`, `onSignedInOnce`, `toast` (Task 8); `AppRow` and `CountryRow` (Task 6).
- Produces:
  ```ts
  // lib/api.ts (public, no token)
  export function getCountriesFor(service: string): Promise<LiveCountry[] | null>; // /v1/catalog/services/{s}/countries?sort=price
  export function getServicesIn(country: string, q?: string): Promise<LiveService[] | null>; // /v1/catalog/countries/{c}/services
  export function searchServices(q: string): Promise<Service[] | null>;           // /v1/catalog/services?q=
  // BuyPanel
  export function BuyPanel(props: { popular: AppRow[]; countries: CountryRow[]; open?: { app?: string; country?: string } }): JSX.Element;
  // useBuy
  export function useBuy(): { buy(p: { service: string; country: string; credits: number }): Promise<void>; busy: boolean };
  ```
- **The panel:**
  - A search box for "an app, website or country", the popular apps with "from V n", a divider, then countries with "from V n" and "All n".
  - The search filters the build lists at once, then adds live `searchServices` results.
  - Picking an app loads its countries live, cheapest first. Out-of-stock rows read "Out of stock" and can't be bought.
  - Picking a country loads its apps live.
  - Each row has a "Buy for V n" pill.
  - On phones (under 900 px) an Apps | Countries switch shows one list at a time, as in `web-mobile-options.html` (A).
- **`useBuy`:**
  - **Signed out:** save `{service,country,credits,key}` as `sessionStorage["vesmo.pendingBuy"]` and `openSheet("sign-in")`.
  - **After sign-in, or on mount when signed in with a pending buy:** remove the pending buy first, then post it.
  - **The request:** `POST /v1/orders {service,country,credits,idempotency_key:key}`, with the key made by `crypto.randomUUID()` when the buy is first tried.
  - **201:** toast "Number ready" and push `/numbers/?id=<id>`.
  - **409 `price_changed`:** update the row to `extra.current_credits` and toast "The price changed to V n. Tap Buy again."
  - **402 `insufficient_credits`:** toast "Not enough vCredits" and push `/wallet/`.
  - **403 `email_unverified`:** keep the pending buy and `openSheet("verify-email")`. Verifying fires `onSignedInOnce`, which resumes it.
  - **Other errors:** toast the server message.

- [ ] **Step 1: Failing tests**
  - "lists popular apps and countries from the build data before any request"
  - "picking an app loads its countries cheapest first; out-of-stock rows can't be bought"
  - "picking a country loads the apps sold there"
  - "Buy while signed out opens sign-in and buys exactly once after signing in": one `POST /v1/orders`, its key equals the pending key, and the pending buy is cleared.
  - "a pending buy survives a reload and is bought once": remount with a session and a stored pending buy.
  - "a price change shows the new price and doesn't buy"
  - "not enough vCredits goes to the wallet"
- [ ] **Step 2: Run them**
  - Run: `npm test -- shop`
  - Expected: FAIL (module missing).
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run all checks**
  - Run: `npm test && npm run lint && npm run typecheck`
  - Expected: all pass.
- [ ] **Step 5: Commit**
  - `git commit -m "landing: buy panel with live prices; a purchase survives signing in"`

### Task 10: Signed-in frame and Your numbers

**Files:**
- Create: `landing/components/SimCard.tsx`, `landing/components/app/AppFrame.tsx`, `SignedInHeader.tsx`, `AvatarMenu.tsx`, `PhoneTabBar.tsx`, `NumbersView.tsx`, `landing/lib/orders.ts`, `landing/app/numbers/page.tsx`
- Test: `landing/components/app/numbers.test.tsx`, `landing/components/app/frame.test.tsx`

**Interfaces:**
- Consumes: Tasks 6–9.
- Produces:
  ```ts
  export type Order = { id: string; service: string; country: string; credits: number; status: string; phone: string;
    expires_at: string | null; created_at: string; needs_review: boolean; can_cancel: boolean; sms: { code: string; text: string; at: string }[] };
  export function usePolledOrder(id: string | null): { order: Order | null; reload(): Promise<void> }; // 3000 ms visible, 15000 ms hidden; stops when status !== "active"
  export function SimCard(props: { phone: string; service: string; code?: string; countdown?: string; tilt?: boolean }): JSX.Element;
  export function AppFrame(props: { children: React.ReactNode; tab: "services" | "orders" | "wallet" | "account"; build: { popular: AppRow[]; countries: CountryRow[] } }): JSX.Element;
  export function NumbersView(props: { focus?: string }): JSX.Element;
  ```
  - Check the `sms` item fields against `smsJSON` in `backend/internal/httpapi/orders.go` before writing the type.
- **`AppFrame`:**
  - On desktop: `SignedInHeader` (balance pill with the silver V coin, the amount and "Top up" → `/wallet/`; then the avatar), the buy panel on the left, and children on the right. No footer.
  - On phones: children, with `PhoneTabBar` (Services `/`, Orders `/numbers/`, Wallet `/wallet/`, Account `/account/`; the active tab in the `#2C2C2C` capsule).
  - On phones with `tab="services"`: the active number as a compact `SimCard` on top (if there is one), then the `BuyPanel`, instead of the children.
  - Signed out (`status === "signedOut"`): `openSheet("sign-in", <current path>)`, with a skeleton behind.
- **`AvatarMenu`:** name and email, then "Your numbers" with the active count, "Wallet", "Support", "Account", and "Sign out" in red.
- **`NumbersView`:**
  - It shows `GET /v1/orders?active=1` and `GET /v1/orders`.
  - **Before a code:** each active order is a big `SimCard` with a countdown to `expires_at`, the line "Use this number in {Service}. The code appears here the moment it arrives.", "Copy number", "Cancel and refund" (`POST /cancel`, only when `can_cancel`) and "Number already used" (`POST /used`).
  - **After a code:** the code is on the card, with "Copy code", "Done" (`POST /done`) and "Code didn't work" (`POST /problem`).
  - **Earlier numbers** show their codes, tagged "Done" or "Refunded".
  - `?id=` focuses that order.
- `app/numbers/page.tsx` sets `robots: { index: false }`.

- [ ] **Step 1: Failing tests**
  - "polls every 3 s while visible and every 15 s while hidden, and stops when the order finishes" (fake timers plus `visibilitychange`)
  - "the code appears on the SIM card when it arrives"
  - "Cancel and refund posts cancel and updates the card"
  - "the avatar menu lists the pages and signs out"
  - "the phone tab bar marks the current page"
  - "signed-out visitors get the sign-in sheet with next=/numbers/"
- [ ] **Step 2: Run them**
  - Run: `npm test -- components/app`
  - Expected: FAIL.
- [ ] **Step 3: Implement**
  - Match the `web-account-pages.html` and `web-mobile-options.html` (A) mockups.
- [ ] **Step 4: Run all checks**
  - Run: `npm test && npm run lint && npm run typecheck && npm run build` with `VESMO_CATALOG_FILE=test/fixtures/catalog.json`
  - Expected: all pass, and the build writes `out/numbers/index.html`.
- [ ] **Step 5: Commit**
  - `git commit -m "landing: signed-in frame and Your numbers with live code"`

### Task 11: Homepage (desktop v3, phone landing, signed-in swap)

**Files:**
- Create: `landing/components/landing/DeskHero.tsx`, `PhoneLanding.tsx`, `PacksSection.tsx`, `HowItWorks.tsx`, `Faq.tsx`, `landing/components/SiteHeader.tsx`
- Modify: `landing/app/page.tsx`, `landing/components/SiteFooter.tsx`, `landing/app/globals.css`, `landing/app/layout.tsx` (metadata, providers)
- Remove: `landing/components/Hero.tsx`, `landing/components/PricesSection.tsx` (PacksSection replaces it; carry its tests over)
- Test: `landing/app/home.test.tsx` (rewrite), `landing/components/landing/PacksSection.test.tsx`

**Interfaces:**
- Consumes:
  - `siteIndex()` (Task 6), `BuyPanel` (Task 9), `AppFrame` and `NumbersView` (Task 10);
  - `getPacks` and `formatMinor`, plus `countryFromTimeZone` (existing).
- Produces:
  - `export default async function Home()`;
  - `export const metadata`: title "Virtual numbers for SMS verification | Vesmo", the description, and canonical `/`;
  - `SiteHeader({ variant: "landing" })`: logo, How it works, Prices, Sign in, Create account.
- **Exact copy:**
  - H1: "Virtual numbers for SMS verification".
  - Lead: "Receive SMS online with a virtual phone number from {C}+ countries. Verify WhatsApp, Telegram, Google and {A} other apps in seconds."
    - `C` = `floor(totals.countries/10)*10`.
    - `A` = `floor((totals.apps-3)/100)*100`, formatted `en-US`.
  - Buttons under the lead: "Create account" (`openSheet("create-account")`) and "Get the Android app" (the existing `PlayButton`, hidden while `site.playUrl` is unset).
  - Figures: countries, apps and websites, and "numbers in stock". This is decision 1, not "minutes".
  - Packs heading: "Top up once, spend on any app".
    - Each pack shows "About n WhatsApp numbers", where n = `floor(credits / whatsapp.from)`. If WhatsApp is missing, use the first popular app.
    - Button: "Create account to top up" → `openSheet("create-account", "/wallet/")`.
    - Note: "Pay by card, bank transfer or mobile money through Korapay. vCredits don't expire while your account is open."
  - Phone sections, in this order:
    1. "Get a virtual number", with "No code, no charge. Refunds are automatic."
    2. "Get a virtual number for any app"
    3. "How to receive SMS online" (three steps)
    4. "Virtual numbers for popular apps" (links to app pages)
    5. "Virtual phone numbers by country" (links to country pages)
    6. Packs
    7. "Questions about virtual SMS"
    8. Footer
  - Desktop shows the same text, laid out as `web-home-v3.html`: the panel 380 px on the left, and the hero with a tilted `SimCard` showing "Code arrived" and "482 913".
  - The phone layout under 900 px is `web-mobile-landing.html`.
- **Signed in:** the landing sections sit in `.signed-out-only`. `<AppFrame tab="services"><NumbersView/></AppFrame>` renders when the status is `signedIn`. The footer is only in the landing tree.

- [ ] **Step 1: Failing tests**
  - "one H1, the keyword headline"
  - "the lead and figures come from the catalog" (fixture totals)
  - "phone sections appear in order with their headings"
  - "packs show in the visitor's currency with 'About n WhatsApp numbers'"
  - "signed out: footer with Terms, Privacy, Delete account; signed in: the numbers view and no footer"
  - "metadata: title, description, canonical /"
  - "the layout includes the hint script"
- [ ] **Step 2: Run them**
  - Run: `npm test -- app/home landing/PacksSection`
  - Expected: FAIL.
- [ ] **Step 3: Implement**
  - Carry the existing FAQ and support link over, rewritten with the keywords.
- [ ] **Step 4: Run all checks**
  - Run: `npm test && npm run lint && npm run typecheck && npm run build` with the fixture catalog
  - Expected: all pass.
- [ ] **Step 5: Commit**
  - `git commit -m "landing: homepage is the shop, with a phone landing page"`

### Task 12: Wallet (packs, Korapay pop-up, history)

**Files:**
- Create: `landing/components/app/WalletView.tsx`, `landing/lib/priceCountry.ts`, `landing/lib/korapay.ts`, `landing/app/wallet/page.tsx`
- Test: `landing/components/app/wallet.test.tsx`, `landing/lib/priceCountry.test.ts`, `landing/lib/korapay.test.ts`

**Interfaces:**
- Consumes: Tasks 7, 8 and 10; `getPacks`, `formatMinor`.
- Produces:
  ```ts
  export const PRICE_COUNTRIES: { code: string; name: string }[]; // NG, KE, GH, ZA, CI, CM, EG, TZ, and "ZZ" = "Other (US dollars)"
  export function priceCountry(): string;             // localStorage "vesmo.priceCountry", else countryFromTimeZone(visitorTimeZone())
  export function setPriceCountry(code: string): void;
  export function WalletView(): JSX.Element;
  // lib/korapay.ts
  export type Popup = { key: string; reference: string; amount_minor: number; currency: string; customer: { name: string; email: string }; notification_url: string };
  export const KORAPAY_SCRIPT: string; // from Korapay's Checkout Standard docs
  export function openKorapay(p: Popup, digits: number): Promise<"success" | "failed" | "closed">;
  ```
- Before writing `lib/korapay.ts`, read Korapay's Checkout Standard page (developers.korapay.com/docs/checkout-standard) and record in it:
  - the script address;
  - whether `amount` is in major units (convert from `amount_minor` with the currency's digits if so);
  - the option names (`key`, `reference`, `amount`, `currency`, `customer`, `notification_url`, `onSuccess`, `onFailed`, `onClose`).
- **The wallet page:**
  - The balance as the big silver coin, with "vCredits, worth about {money}". The worth is `floor(balance × smallestPack.price_minor / smallestPack.credits)`, hidden when there are no packs.
  - The packs; the selected one is outlined.
  - "Pay {price}" → `POST /v1/payments/korapay {pack_id, currency, amount_minor, checkout:"popup"}` → `openKorapay(popup, digits)`. The script loads once, only after Pay is pressed.
  - A `currency` of null shows "Top-ups aren't available in your country yet."
  - 403 `email_unverified` → `openSheet("verify-email")`.
  - 409 `price_changed` → reload the packs and toast "Prices just updated. Check the new price and pay again."
  - 503 `unavailable` → toast the server's message.
- **When the pop-up finishes:**
  - `"success"`: `POST /v1/payments/{id}/check` once.
    - `succeeded` → toast "{n} vCredits added" (success) and `reloadMe()`.
    - `pending` → toast "Your payment is still processing. Your vCredits arrive as soon as Korapay confirms." (info).
    - `failed` → toast "The payment didn't go through." (error).
  - `"failed"`: toast "The payment didn't go through." (error).
  - `"closed"`: check once quietly; `succeeded` → the success toast and `reloadMe()`, anything else → no toast.
  - Pay works again afterwards.
- **History** (`GET /v1/me/ledger`): top-ups with the amount paid, numbers bought, and refunds with their reason.
  - Check the ledger JSON in `backend/internal/httpapi/me.go` before writing the type.

- [ ] **Step 1: Failing tests**
  - "packs use the saved country for prices, else the time zone"
  - "Pay asks for a pop-up checkout with the shown amount and opens Korapay with the returned details" (stub `window.Korapay`; assert the `initialize` options and the amount's units)
  - "Korapay's script loads once, only after Pay is pressed"
  - "success checks the payment once, toasts by status and rolls the balance": one case each for succeeded, pending and failed
  - "closing without paying checks once quietly, and a second Pay works"
  - "unverified email opens the code sheet"
- [ ] **Step 2: Run them**
  - Run: `npm test -- wallet priceCountry korapay`
  - Expected: FAIL.
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run all checks**
  - Run: `npm test && npm run lint && npm run typecheck`
  - Expected: all pass.
- [ ] **Step 5: Commit**
  - `git commit -m "landing: wallet with Korapay pop-up checkout"`

### Task 13: Support and Account

**Files:**
- Create: `landing/components/app/SupportView.tsx`, `landing/components/app/AccountView.tsx`, `landing/app/support/page.tsx`, `landing/app/account/page.tsx`
- Test: `landing/components/app/support.test.tsx`, `landing/components/app/account.test.tsx`

**Interfaces:**
- Consumes: Tasks 7, 8, 10 and 12 (`PRICE_COUNTRIES`, `setPriceCountry`).
- **Support:**
  - Conversations come from `GET /v1/support/threads`.
  - The open conversation is `GET /v1/support/threads/{id}`, polled every 15000 ms.
  - "Reply": `POST …/messages {body}`.
  - "New conversation": topic from the backend's `support.Topics` keys (`backend/internal/support/support.go`), an optional linked number (`order_id`), and the body → `POST /v1/support/threads`.
  - Your messages are white bubbles, Vesmo's are dark.
  - On phones it's a list, and tapping opens the conversation.
- **Account:**
  - The avatar initial, name, and email with a black-and-white "Verified" tick when `email_verified`.
  - Rows:
    - "Country for prices": a select of `PRICE_COUNTRIES` that saves at once and toasts "Prices now in {currency}".
    - "Password": opens `reset-password` with the email filled in.
    - "Help and support" → `/support/`.
    - "Terms" and "Privacy".
    - "Sign out".
    - "Delete account" in red: confirm with the password → `POST /v1/me/delete {password}`. On 403 `wrong_password`, show "That password isn't right."; on success, sign out and toast "Your account is deleted."
  - On phones, Support is reached from Account.

- [ ] **Step 1: Failing tests**
  - "lists conversations and opens one; a reply is posted and shown"
  - "the open conversation polls every 15 s"
  - "starting a conversation can link a number"
  - "account shows the Verified tick only when verified"
  - "changing the country for prices saves it and toasts"
  - "delete account: wrong password shows the message; the right one signs out"
- [ ] **Step 2: Run them**
  - Run: `npm test -- support account`
  - Expected: FAIL.
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run all checks**
  - Run: `npm test && npm run lint && npm run typecheck`
  - Expected: all pass.
- [ ] **Step 5: Commit**
  - `git commit -m "landing: support conversations and account settings"`

### Task 14: App and country pages, sitemap, robots, build checks

**Files:**
- Create: `landing/app/virtual-number/[slug]/page.tsx`, `landing/components/seo/AppPageView.tsx`, `CountryPageView.tsx`, `Breadcrumbs.tsx`, `JsonLd.tsx`, `landing/lib/seo.ts`, `landing/content/apps.ts`, `landing/app/sitemap.ts`, `landing/app/robots.ts`, `landing/scripts/check-build.mjs`
- Modify: `landing/package.json` (`"build": "next build && node scripts/check-build.mjs"`)
- Test: `landing/app/virtual-number/seo.test.tsx`, `landing/scripts/check-build.test.ts`

**Interfaces:**
- Consumes: `siteIndex` (Task 6), `BuyPanel` (Task 9), `SiteHeader` and `SiteFooter` (Task 11), `useBuy` (Task 9).
- Produces:
  ```ts
  export function generateStaticParams(): Promise<{ slug: string }[]>; export const dynamicParams = false;
  export function generateMetadata({ params }): Promise<Metadata>;
  export function pageMeta(p: { title: string; description: string; path: string }): Metadata; // canonical + openGraph
  export function breadcrumbLd(items: { name: string; path: string }[]): object;
  export function faqLd(faq: { q: string; a: string }[]): object;
  export function organizationLd(): object;
  export const APP_CONTENT: Record<string, { intro: string[]; faq: { q: string; a: string }[] }>; // top 20 by popular_rank
  export const SHORT_NAMES: Record<string, string>; // "United Kingdom" → "UK", "United States" → "US", …
  export function checkBuild(outDir: string): string[]; // problems; empty = good
  ```
- **App page:**
  - Title: "{App} virtual number for SMS verification | Vesmo".
  - H1: "{App} virtual number".
  - Three figures: the cheapest price and its country, the number of countries, and numbers in stock.
  - "How to verify {App} with a virtual number" (three steps).
  - The FAQ from `APP_CONTENT`, or a template.
  - "Also popular": 6 links.
  - Desktop: `BuyPanel open={{app}}`.
  - Phone: "Cheapest countries for {App}" rows with Buy pills (`useBuy`; the server's price check protects stale prices).
- **Country page:**
  - Title: "{Country} virtual phone number ({prefix}) | Vesmo".
  - H1: "{Short} virtual phone number".
  - "Apps that work with {Short} numbers", with prices.
- **Both:** breadcrumb plus `BreadcrumbList` JSON-LD, FAQ plus `FAQPage` JSON-LD, the landing footer, and canonical `/virtual-number/{slug}/`.
- **The homepage** gains `organizationLd()`.
- **`sitemap.ts`** (`dynamic = "force-static"`): `/`, `/privacy/`, `/terms/`, `/delete-account/`, and every page in the index.
- **`robots.ts`:** allow `/`; disallow `/numbers/`, `/wallet/`, `/support/` and `/account/`; point at the sitemap.
- **`checkBuild`:**
  - Every `out/**/index.html` must have exactly one `<h1`, a `<title>` and a `<link rel="canonical"`.
  - Signed-in pages carry `noindex` and don't count.
  - The sitemap's URLs must exactly equal the built public pages.
  - It prints problems and exits 1.
- **`APP_CONTENT`** is drafted by the builder for owner review: two or three honest sentences per app, with app-specific FAQs. It says when an app is known to block virtual numbers, and makes no delivery-time claims.

- [ ] **Step 1: Failing tests**
  - "an app page has its H1, figures, steps, FAQ and 'Also popular'"
  - "a country page has its H1 with the short name, the prefix and its apps"
  - "metadata has the title pattern and a canonical with a trailing slash"
  - "JSON-LD is valid JSON with BreadcrumbList and FAQPage"
  - "the sitemap lists exactly the index pages and the four fixed pages"
  - "robots disallows the signed-in pages"
  - `checkBuild` on a temp folder:
    - a page with two H1s is reported;
    - a page missing from the sitemap is reported;
    - a clean folder → `[]`.
  - "no page text promises delivery times": no rendered app page contains "within a minute" or "seconds to receive".
- [ ] **Step 2: Run them**
  - Run: `npm test -- virtual-number check-build`
  - Expected: FAIL.
- [ ] **Step 3: Implement**
- [ ] **Step 4: Full build with the fixture**
  - Run: `VESMO_CATALOG_FILE=test/fixtures/catalog.json npm run build`
  - Expected: `out/virtual-number/whatsapp/index.html` and `out/virtual-number/united-kingdom/index.html` exist, `out/sitemap.xml` lists them, and check-build prints nothing and exits 0.
- [ ] **Step 5: Commit**
  - `git commit -m "landing: a page per app and per country, sitemap and build checks"`

### Task 15: Deploy, legal text, runbook

**Files:**
- Modify: `deploy/nginx/vesmo-landing.conf`, `.github/workflows/ci-cd.yml`, `deploy/test/config_test.sh`, `deploy/README.md`, `backend/internal/legal/defaults/privacy.md`, `landing/README.md` (create if missing)
- Test: `deploy/test/config_test.sh`, `backend/internal/legal/legal_test.go`

**Interfaces:**
- **nginx `vesmo-landing.conf`:**
  - `location ^~ /v1/webhooks/ { return 404; }` and `location ^~ /admin/ { return 404; }`.
  - `location /v1/` → `proxy_pass http://127.0.0.1:8420`, all methods, `proxy_set_header Host $host; proxy_set_header X-Real-IP $remote_addr; proxy_read_timeout 30s; client_max_body_size 64k;`. It replaces the GET-only block.
  - The CSP becomes:
    ```
    default-src 'self'; script-src 'self' 'unsafe-inline' https://accounts.google.com/gsi/client; style-src 'self' 'unsafe-inline' https://accounts.google.com/gsi/style; img-src 'self' data:; font-src 'self'; connect-src 'self' https://accounts.google.com/gsi/; frame-src https://accounts.google.com/gsi/; frame-ancestors 'none'; base-uri 'self'; form-action 'self'
    ```
  - Add Korapay's pop-up script and frame hosts to `script-src` and `frame-src`, exactly as recorded in `landing/lib/korapay.ts` (Task 12).
  - The `\.html$` location repeats all security headers, CSP included (decision 6).
  - Signed-in pages (`/numbers/`, `/wallet/`, `/support/`, `/account/`) send `Cache-Control: no-store`.
- **Workflow:**
  - Add `schedule: - cron: "23 4 * * *"`.
  - In `changes`, a `schedule` event on `refs/heads/main` sets `deploying=true` and `landing=true` only (`backend`, `admin` and `deploy_tools` false).
  - The landing build reads the live API by default; no secret is needed.
- **`privacy.md`** gains: "The website keeps you signed in with one cookie, `vesmo_refresh`. It's strictly necessary, can't be read by the site's scripts, and lasts 30 days since you last used the website, or until you sign out. Vesmo uses no tracking or advertising cookies."
- **`deploy/README.md`** covers:
  - applying the nginx change on the VPS (copy the file, `nginx -t`, reload; certbot's 443 lines stay);
  - the two-step first deploy;
  - the Google web client ID setup, with Authorized JavaScript origins `https://vesmo.techfamz.com` and `http://localhost:3100`.
- **`landing/README.md`** covers: `VESMO_API`, `VESMO_CATALOG_FILE`, and setting the Website address to `http://localhost:3100` for local sign-in.

- [ ] **Step 1: Failing checks**
  - `config_test.sh` gains:
    - `landingProxiesAllCustomerRoutes`: `location /v1/` with no `limit_except`;
    - `landingHidesWebhooksAndAdmin`;
    - `landingCspAllowsGoogle`;
    - `landingCspAllowsKorapay`;
    - `htmlLocationKeepsCsp`;
    - `scheduleRebuildsLandingDaily`: cron present, with the `schedule` branch setting only `landing=true`.
  - `legal_test.go` gains `TestPrivacyMentionsSignInCookie`.
- [ ] **Step 2: Run them**
  - Run: `bash deploy/test/config_test.sh` and `go test ./internal/legal/ -count=1`
  - Expected: the new checks FAIL.
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run all deploy tests and the backend**
  - Run: `bash deploy/test/config_test.sh && bash deploy/test/server-setup_test.sh && bash deploy/test/vesmo-deploy_test.sh && go test ./... -count=1`
  - Expected: all pass.
- [ ] **Step 5: Commit**
  - `git commit -m "deploy: website proxies the customer API, daily rebuild, cookie in privacy"`

### Task 16: Screenshots against the mockups, docs

**Files:**
- Modify: any landing file the screenshots show is off; `docs/superpowers/specs/2026-12-16-web-version-design.md` (status line only)

- [ ] **Step 1: Build with the fixture and serve it**
  - Run: `cd landing && VESMO_CATALOG_FILE=test/fixtures/catalog.json npm run build`, then serve `out/` through a stub that answers the `/v1/` calls. Reuse the scratchpad stub-server pattern from the admin redesign.
- [ ] **Step 2: Take screenshots with headless Edge** at 1440 px and 390 px:
  - `/` signed out;
  - `/` signed in (stub refresh 200);
  - `/wallet/`;
  - `/account/`;
  - `/virtual-number/whatsapp/`;
  - `/virtual-number/united-kingdom/`.
- [ ] **Step 3: Compare each with its mockup**
  - Fix differences in layout, copy or colour. No green, and the tick is black and white.
  - Re-run `npm test && npm run lint && npm run typecheck && npm run build` after the fixes.
  - Expected: all pass, check-build is clean.
- [ ] **Step 4: Run the full suites one last time**
  - Run: the backend `go test ./... -count=1`, `admin` `npm test`, `landing` `npm test`, and `bash deploy/test/config_test.sh`
  - Expected: all green.
- [ ] **Step 5: Commit**
  - `git commit -m "landing: match the approved mockups"`

---

## Build record (added after the build, 2026-12-17)

Every decision made while building this plan, in the order it was made, each with what it costs if wrong. The final review was a self-review by the builder, because the owner asked for no subagents.

### Decisions made during the build

- Korapay checkout switched from redirect to Checkout Standard pop-up — owner's request 2026-12-16 (expected a dialog) — cost if wrong: Task 4/12 rework back to redirect
- **Task 2:** App sign-in tab blurb now mentions the website — the tab now holds the website's Google ID — cost if wrong: wording only
- **Task 3:** cookie Max-Age is the session length (Client.RefreshTTL), not time-until-expiry — every renewal restarts the window, and time-until gave 2591999 — cost if wrong: cookie outlives the token by under a second
- **Task 4:** a pop-up start with no public key also raises the 'payments-unconfigured' alert — same pattern as the missing API URL and secret key — cost if wrong: one extra alert email a day at most
- **Task 5:** the web-config and export handlers live in web_config.go (no change to catalog.go) — keeps website-only endpoints together — cost if wrong: file placement only
- **Task 5:** Audiences propagates a failure reading the web client ID (Google sign-in then answers unavailable) rather than ignoring it — a database error shouldn't silently drop the website's audience — cost if wrong: Google sign-in unavailable during a DB outage, which would fail anyway
- **Task 6:** VESMO_CATALOG_FILE in vitest.setup resolves from process.cwd() — import.meta.url is not a file: URL under jsdom — cost if wrong: tests must run from landing/ (npm test does)
- **Task 6:** apps or countries with no listing in the export get no page and don't count in totals — matches the spec's 'nothing in stock, no page' — cost if wrong: none
- **Task 7:** added logout() and NETWORK_MESSAGE to lib/client.ts (signOut uses logout; it must not trigger a refresh on 401) — cost if wrong: none, additive
- **Task 7:** a network failure on the mount refresh shows signed out but keeps the hint, so the next visit retries — not specified; clearing it would sign people out whenever they're offline — cost if wrong: an offline visitor briefly sees signed-out buttons
- **Task 7:** <html suppressHydrationWarning> — the head script sets data-session before hydration on purpose — cost if wrong: none (only silences the html element's own attribute warning)
- **Task 8:** SheetHost reads ?sheet through useSyncExternalStore over location (popstate + an event fired by openSheet/closeSheet), not useSearchParams — same behaviour, needs no Suspense, testable without mocking the router; Next's router stays in sync because replaceState keeps history.state — cost if wrong: a sheet opened by a Next <Link> href with ?sheet wouldn't show until the next event
- **Task 8:** added publicPost and messageOf to lib/client.ts — sign-in endpoints must not trigger a refresh on 401 (that's a wrong password, not an expired session) — cost if wrong: none
- **Task 8:** next= is followed only for same-site paths (/…, not //… or /\…), via router.push — prevents an open redirect from a crafted link — cost if wrong: none
- **Task 8:** VerifyEmailSheet sends signed-out visitors to the sign-in sheet; extra copy not in the brief: 'Email verified.' toast, 'We sent a new code.' toast, 'Back to sign in' and 'Use a different email' links — cost if wrong: wording only
- **Task 9:** flags come from the flag-icons package (7.8.0, MIT, exact pin), copied into public/flags by a predev/prebuild script and git-ignored — the design calls for bundled round flags and the app already uses this set; no network fetch at runtime — cost if wrong: one devDependency and a copy step to remove.
- **Task 9:** useBuy takes an optional onPriceChange(buy) so the panel can show the new price on the row after a price_changed answer — the plan only said "toast the new price"; showing it on the row keeps "Tap Buy again" honest — cost if wrong: none.
- **Task 9:** a 401 during a buy holds the pending buy and opens sign-in instead of only toasting — a session that expired mid-visit should not lose the purchase — cost if wrong: none.
- **Task 9:** pressing Buy while the session is still loading holds the buy and resumes once the session settles (signed in → buy; signed out → sign-in sheet) — avoids a sign-in sheet flashing for a signed-in customer on a fresh page — cost if wrong: a short wait before the buy goes through.
- **Task 10:** the Order type uses the backend's SMS fields (sender, text, code, received_at), not the brief's {code, text, at} — smsJSON in backend/internal/httpapi/orders.go is the contract — cost if wrong: none.
- **Task 10:** order statuses are upper case (CREATED, ACTIVE, COMPLETED, REFUNDED, FAILED); polling runs while ACTIVE or CREATED; FAILED shows as "Refunded" because markFailed refunds it — the brief's lower-case "active" would never match — cost if wrong: none.
- **Task 10:** "Code didn't work" opens a new support conversation linked to the number (/support/?new=1&order=<id>), as the app's "Report a problem" does, instead of POST /problem — the backend only accepts /problem on COMPLETED orders, and a number showing its code is still ACTIVE. Task 13 must read ?new=1&order= — cost if wrong: one extra step for the customer.
- **Task 10:** AppFrame's build is FrameBuild {popular, countries, names} from frameBuildFrom/frameBuild in lib/catalog.ts; popular is up to 12 ranked apps; names maps every app's API slug to its display name (orders carry slugs only), with the app's prettyName fallback — cost if wrong: ~30 KB of names per signed-in page.
- **Task 10:** SessionProvider, SheetHost and ToastHost are mounted in the root layout now, not in Task 11 — /numbers/ is the first page that needs them — cost if wrong: none; Task 11 skips that step.
- **Task 10:** usePolledOrder(id, initial?) also returns replace(order) — the card shows an action's answer at once and the first poll waits one interval when the list already gave the order — cost if wrong: none.
- **Task 10:** "Cancel and refund" and "Number already used" ask an inline confirm first ("Yes, cancel" / "Yes, refund me" / "Keep it"), as the app does — cost if wrong: one extra click.
- **Task 10:** Sign out from the avatar menu goes home with the toast "You're signed out." and no sign-in sheet; a session that ends by itself still opens the sheet — cost if wrong: none.
- **Task 10:** Earlier shows the first page GET /v1/orders returns, with no "Show more" — the list answer carries no cursor to page with — cost if wrong: very old numbers aren't listed on the web.
- **Task 10:** while signed out, the frame shows "Sign in to see this page." with a Sign in button behind the sheet, so closing the sheet doesn't leave a bare skeleton — cost if wrong: none.
- **Task 11:** the homepage is one tree that CSS arranges two ways (desktop grid: panel left, hero and packs right; phones: a scrolling landing page in the design's order) — two trees would mean two H1s and every heading twice, which the "one H1" test and the SEO rules forbid. DeskHero is the shared hero (desk-only and phone-only pieces inside it); PhoneLanding holds AppLinks and CountryLinks; HomeShell swaps in the app frame for customers; SheetButton opens a sheet from server-rendered markup — cost if wrong: none.
- **Task 11:** the lead and figures stay exact below 10 countries or 100 apps, and drop "and N other apps" when there are none — the brief's formula prints "0+ countries" for a young catalog; with today's live catalog the output is exactly the brief's — cost if wrong: none.
- **Task 11:** figures read "150+" countries, "1,200+" apps and websites, and compact stock ("2.4M") — cost if wrong: wording only.
- **Task 11:** homepage description "Receive SMS online with a virtual phone number. Verify WhatsApp, Telegram, Google and other apps, pay in your own currency, and get your vCredits back if no code comes." — the brief named no wording — cost if wrong: wording only.
- **Task 11:** on phones "Get a virtual number" scrolls to the buy panel (#buy) and Create account sits in the header's menu; on desktop the hero shows Create account (and the Play button once its URL is set) — follows the two approved mockups — cost if wrong: none.
- **Task 11:** the packs show "Prices in {currency name}" (Intl.DisplayNames, e.g. "Nigerian Naira") — cost if wrong: wording only.
- **Task 11:** the landing lists 12 app links (popular first) and the 24 countries with the most stock — cost if wrong: a different set of links.
- **Task 11:** step 3 says "If no code comes before the number expires, your vCredits come back" instead of the mockup's "No code in 20 minutes…" — the design forbids delivery-time claims Vesmo doesn't measure — cost if wrong: none.
- **Task 11:** the FAQ gains "What is a virtual phone number?", "Can I use a virtual number for WhatsApp?" (says some apps sometimes block virtual numbers) and "What if the SMS code never arrives?", keeps the old answers rewritten with the keywords, and ends with the support address — cost if wrong: wording only.
- **Task 11:** the old hero and section styles are removed (their .code and .from rules leaked into the new SIM card and buy panel) and .wrap widens from 1180 to 1320 px site-wide so header, content and footer line up — cost if wrong: legal pages are slightly wider (their text column keeps its 680 px limit).
- **Task 11:** AppLogo and CountryFlag check on mount whether their image already failed before React loaded, and show the letter tile — server-rendered lists otherwise showed the browser's broken-image icon (seen in the screenshots) — cost if wrong: none.
- **Task 11:** the order type and formatting moved to lib/orderFormat.ts (lib/orders.ts re-exports them) so the server-rendered hero can use SimCard; SimCard gained caption and status props — cost if wrong: none.
- **Task 12:** Korapay's script is https://korablobstorage.blob.core.windows.net/modal-bucket/korapay-collections.min.js and `amount` is in whole units (docs charge ₦22,000 as 22000; the backend's hosted checkout converts the same way), so the pop-up gets amount_minor / 10^digits — checked on developers.korapay.com/docs/checkout-standard (Context7 has no Korapay entry) — cost if wrong: a wrong charge amount, which the server's amount check would catch.
- **Task 12:** a failed card only counts when the pop-up closes, because the customer can try again inside Korapay's pop-up; a success settles at once — cost if wrong: the failure toast waits until the pop-up closes.
- **Task 12:** Korapay's onPending (a bank transfer it is still waiting on) takes the success path, so the server check answers "still processing" — the brief's three outcomes have no pending — cost if wrong: none.
- **Task 12:** if Korapay's script can't load, the wallet toasts "Couldn't open Korapay's checkout. Check your connection and try again." and the next Pay tries the script again — cost if wrong: wording only.
- **Task 12:** "worth about" is rounded down to whole units (₦7,500, not ₦7,500.40) — cost if wrong: precision only.
- **Task 12:** the pack with a badge starts selected (the mockup's "Best value"), else the first — cost if wrong: one extra click.
- **Task 12:** refund reasons come from the order, because the backend stores no reason for automatic refunds: a code arrived → "Refund, code didn't work", none → "Refund, no code came" (a cancelled number also reads "no code came"); history names come from GET /v1/orders — cost if wrong: a cancel isn't told apart from an expiry.
- **Task 12:** the history leaves out the mockup's "Download statement" — neither the design nor the brief describes one — cost if wrong: a later small addition.
- **Task 12:** a 401 during Pay shows no toast (the frame already opens sign-in), and currency_unavailable reloads the packs and toasts the server's message — cost if wrong: none.
- **Task 12:** ToastHost clears the showing toast when it unmounts (test "a toast doesn't outlive the page that showed it") — a toast left from one test was found by the next; a toast with no host to show it shouldn't reappear later either — cost if wrong: none.
- **Task 12:** added CURRENCIES and formatPaid to lib/currency.ts, matching the backend's currencies table, so history shows each top-up in the currency it was paid in — cost if wrong: a new currency needs adding there too.
- **Task 13:** /support/ and /account/ both sit under the Account tab on phones — the design reaches Support from Account — cost if wrong: one prop.
- **Task 13:** support uses the app's words: topics "A number or code", "Payment or vCredits", "My account", "Something else"; statuses open "Waiting for us", answered "Replied", closed "Closed"; messages from author "support" are Vesmo's dark bubbles — cost if wrong: wording only.
- **Task 13:** ?id= opens a conversation and ?new=1&order= the new-message form; each move is pushed to history so the phone's Back returns to the list — cost if wrong: none.
- **Task 13:** opening a conversation refreshes the list and the profile so its unread mark and the menu badge clear — cost if wrong: one extra request.
- **Task 13:** the linked-number list shows the 20 most recent orders; an ?order= not among them shows as "This number" — cost if wrong: an older number can't be picked by name.
- **Task 13:** delete sends the typed value as both password and email, because accounts made with Google have no password and the backend confirms those with the email; the field's hint says so — cost if wrong: none (the server still checks).
- **Task 13:** a 409 active_orders on delete shows the server's message and a "See my numbers" link, as the app does — cost if wrong: none.
- **Task 13:** unverified accounts show a "Verify your email" button (opens the code sheet) where the tick would be — cost if wrong: none.
- **Task 13:** AppFrame provides useLeave(message) used by the avatar menu, the Sign out row and delete ("Your account is deleted."), so leaving never triggers the lapsed-session sign-in sheet — cost if wrong: none.
- **Task 13:** the reset-password sheet starts with the signed-in email filled in — cost if wrong: none.
- **Task 13:** the country toast names the currency the server really prices in (from GET /v1/packs), so a currency that's switched off reads "Prices now in US Dollar"; no currency → "Top-ups aren't available in that country yet."; a failed read → "Country for prices saved." — cost if wrong: wording only.
- **Task 13:** Terms and Privacy are separate rows (the brief) rather than the mockup's single "Terms and privacy" — cost if wrong: one row.
- **Task 13:** currencyName moved to lib/currency.ts and is shared by the homepage packs, the wallet and the account — cost if wrong: none.
- **Task 14:** the landing header's links point at "/#how", "/#prices", "/#questions" (Next Link) so they work from every landing page, and a signed-in customer sees one "My numbers" link to "/" instead of Sign in and Create account — cost if wrong: none.
- **Task 14:** BuyPanel's open prop gains an optional name, so the panel opens on apps that aren't in the popular list (e.g. Airbnb) with their real name — cost if wrong: none.
- **Task 14:** "Cheapest countries for {App}" and "Apps that work with {Short} numbers" (Buy pills) are phone-only; desktop uses the buy panel's live list beside them, and the built HTML holds both for search engines — cost if wrong: desktop shows one list instead of two.
- **Task 14:** phone lists show 6 countries / 12 apps, then a "See all N" button — cost if wrong: none.
- **Task 14:** country pages show the country code, the cheapest price and numbers in stock as their figures, have no steps section (the brief names none), and use a four-question template FAQ — cost if wrong: copy only.
- **Task 14:** "Also popular" lists other apps in index order (popular first) on app pages and other countries by stock on country pages — cost if wrong: none.
- **Task 14:** the build check caught the Privacy, Terms and Delete account pages with no <h1> or canonical in their HTML (their text loads in the browser); each now shows a fixed headline from the first paint that the saved title replaces, and has a canonical address — cost if wrong: none.
- **Task 14:** JSON-LD escapes "<" as \u003c so data can never close its script tag; checkBuild also reports sitemap entries with no page and a missing sitemap — cost if wrong: none.
- **Task 14:** APP_CONTENT covers whatsapp, telegram, google, facebook, instagram, tiktok, openai, twitter, discord, microsoft, amazon, snapchat, linkedin, uber, paypal, viber, wechat, tinder, apple, signal — drafted for owner review; no delivery-time or "instant" claims, says when an app sometimes refuses virtual numbers, and warns that numbers are one-time — cost if wrong: copy edits.
- **Task 15:** the website's /v1/ block is `location ^~ /v1/` (not plain `location /v1/`) so no regex location (e.g. \.html$) can ever take an API path — cost if wrong: none.
- **Task 15:** Korapay's script needs more than script-src and frame-src: read from the script itself, it calls api.korapay.com from the page (connect-src), loads a font and an icon from korablobstorage (font-src, img-src), and frames checkout.korapay.com, or test-checkout.korapay.com with test keys; all are in the CSP and recorded in lib/korapay.ts — cost if wrong: a blocked pop-up, which the screenshot/real-payment test would show.
- **Task 15:** the signed-in pages' no-store location repeats every security header (nginx drops server headers in a location with its own add_header) and sits before the .html location, because nginx uses the first matching regex and /wallet/ is served as /wallet/index.html; config_test checks the order — cost if wrong: none.
- **Task 15:** the runbook replaces the installed landing site with the new file and re-adds HTTPS with `certbot install --nginx --cert-name vesmo.techfamz.com -d vesmo.techfamz.com --redirect` (checked against certbot's docs via Context7), with a backup to restore if nginx -t fails — cost if wrong: the owner restores the backup.
- **Task 15:** the privacy cookie sentence goes in "What we collect" as a "Cookies" bullet; cookie name and 30-day lifetime confirmed in internal/httpapi/web_session.go and internal/auth/tokens.go — cost if wrong: none.
- **Task 15:** scripts/serve.mjs (local preview only) now proxies all /v1/ methods with headers and bodies and answers 404 for /v1/webhooks/ and /admin/, like nginx; it has no test (a dev tool) — cost if wrong: local preview only.
- **Task 16:** homepage lead said "in seconds" — removed as a delivery-time claim (spec forbids them until measured); tests changed first and watched failing — cost if wrong: one word of copy.
- **Task 16:** wallet packs sit 4 across on desktop, 2x2 on phone, matching the mockup instead of the auto-fit grid that orphaned the 4th pack — cost if wrong: CSS only.
- **Task 16:** Edge's simulated-time screenshots stuck on skeletons about half the time while real-time loads rendered 12/12; screenshots are taken in real time over the debugging port instead — the site was not at fault — cost if wrong: none to the product.
- **Task 16:** the hero's global .sub rule (30px bottom margin) leaked into Your numbers, wallet and support rows; row .sub rules now set their own margin and line-height — verified by measuring the row and by screenshot, not a unit test (jsdom has no layout) — cost if wrong: CSS only.
- **Task 16:** "V" and its number are joined by a non-breaking space in running text (country lead, phone landing lists, Also popular) via vc(); buttons and meta descriptions keep a plain space — test "a V price never breaks across lines" RED→GREEN (re-checked RED against raw textContent because jest-dom turns nbsp into spaces) — cost if wrong: none.
- **Task 16:** the phone Pay button label is centred — CSS only.

### Fixed in the final review

- brand names shown as capitalised slugs ("Linkedin", "Paypal", "Wechat") in public page titles — re-graded Important because these pages are indexed by Google — TestServiceNamesKeepBrandCasing RED→GREEN, backend suite 23/23 packages.

### Small issues found in the final review, all since handled (2026-12-17)

- Phone numbers showed unspaced (+447700900123): now spaced the way the app shows them (+44 7700 900123); "Copy number" still copies the plain digits.
- A refresh that hung held the cross-tab lock: a refresh now gives up after 15 seconds and counts as a network failure.
- A lost refresh answer made the next refresh look like theft and signed the account out everywhere: a reuse within 30 seconds of the rotation now fails on its own (backend, deployed 2026-12-17 as bb919e1). Two refreshes racing had the same effect and are fixed by the same rule.
- Signing out while the server couldn't be reached left the cookie valid: the site now remembers it and ends the cookie on the next visit, unless the customer has signed in again.
- Three backend files looked unformatted: a false alarm from Windows line endings; the committed files are gofmt-clean.
