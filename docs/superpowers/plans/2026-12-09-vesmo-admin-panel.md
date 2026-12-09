# Vesmo Plan 2: admin panel — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. **Owner's rule for this project: execute natively (superpowers:executing-plans), no subagents.**

**Goal:** A phone-first, desktop-friendly admin web app that lets the owner run Vesmo through the existing `/admin/v1` API: dashboard, orders, customers, payments, pricing, packs, credentials and settings, review queue and alerts, and the audit log.

**Architecture:**
- **Hosting:** a Next.js App Router app in `admin/`, built as a static export (plain files, no Node process on the VPS). nginx serves it at `admin.vesmo.techfamz.com` and proxies `/admin/v1/` on the same host to the Go binary, so every call is same-origin.
- **Rendering:** every page is a client component that fetches with the admin token from `sessionStorage`.
- **Routes:** detail pages use a query string (`/orders/view?id=12`), because static export forbids dynamic route segments.
- **Backend:** two small changes in `backend/` (Task 1).

**Tech Stack:**
- Next.js 16.5 (App Router, `output: 'export'`), React 19.3
- TypeScript 5.9 (not 7: pinned for Next/ESLint compatibility)
- Tailwind CSS 4.3
- Tests: Vitest 5 + Testing Library + jsdom
- npm 11 on Node 26
- No component library and no data-fetching library: a small fetch hook (YAGNI)

**Spec:** `docs/superpowers/specs/2026-12-08-vesmo-design.md` §11.3 (admin panel), §7 (pricing), §9 (ledger), §10 (payments), §12 (credentials, nginx). API reference = the handlers in `backend/internal/httpapi/admin*.go` and `backend/README.md` § Admin API.

## Global Constraints

- **Money:** never use floating point for money anywhere: not in parsing, display or sending.
  - Amounts arrive as integers (`*_kobo`, `*_usd4`, `*_bp`, credits) and are sent back as integers.
  - Text inputs are parsed with the exact decimal parser in `lib/money.ts`.
- **Secrets:** never shown. The API returns them masked. Inputs for secrets are `type="password"`, cleared after saving, and never logged.
- **Sign-in:**
  - The admin token lives only in `sessionStorage` (key `vesmo.admin.session`), never `localStorage` or cookies. Closing the tab signs out.
  - Any 401 signs out and returns to `/login?next=<current path>`.
- **Destructive actions ask first:** refund, reverse, adjust, block/unblock, delete a credential and clear a markup all need a confirmation. Refund, reverse and adjust require a written reason. The confirm button is disabled while its request is in flight (no double submits).
- **Layout:** phone-first.
  - Usable at 360 px wide: lists become cards, and navigation sits behind a menu button.
  - From `md` (768 px) up: a left sidebar and tables.
- **Copy:** plain English with no jargon. Money shows as `₦3,000.00`, dollars as `$1.2000`, credits as `1,234 credits`, rates as `15%` or `15.5%`.
- **Static export:**
  - No dynamic route segments, `rewrites`, server actions, `cookies()` or `next/image` optimisation in the exported build.
  - Pages reading `useSearchParams` are wrapped in `<Suspense>`.
- **Dev setup:** `npm run dev` proxies `/admin/v1/*` to `VESMO_API` (default `http://127.0.0.1:8080`) via `rewrites`, which are only defined in development.
- **Admin accounts:** created and reset only with `vesmo admin ...` on the server. There are no admin-user screens.
- **Tests:**
  - Frontend: `cd admin && npm test` (Vitest, jsdom, `fetch` stubbed; no network).
  - Backend: `TEST_DATABASE_URL=$(cat ~/.vesmo/test_database_url) go test -count=1 ./...` in `backend/`.
- **Execution:** native, TDD per step. Ledger at `.superpowers/sdd/2026-12-09-vesmo-admin-panel/progress.md`. Work on a new branch `admin-panel` off `main`.

## Review Focus

1. **The session expires (12 h) or is revoked while the owner is mid-task.** Any request answering 401 clears the session and lands on `/login?next=<path>`. After signing in again the owner is back on that page. → `apiClientSignsOutOn401` and `loginReturnsToNext` (Task 3).
2. **Money typed the way people type it:** `3,000`, `3000.5`, ` 3000 `, `3000.505`, `1e3`, `-5`. Every input gives exact kobo, basis points or USD4, or a clear inline error. Nothing is silently rounded. → `parseDecimal` table tests (Task 2) and `packFormRejectsBadPrice` (Task 9).
3. **Double-tapping Refund / Reverse / Adjust on a slow connection** sends exactly one request. → `confirmActionSubmitsOnce` (Task 4).
4. **The API is down or answers 5xx/502** (e.g. 5SIM or Korapay unreachable). The page shows a readable error, keeps whatever it already showed, and offers Retry; the dashboard still renders with "5SIM balance unavailable". → `useApiKeepsDataOnError` (Task 4) and `dashboardShowsFiveSimError` (Task 5).
5. **Long values on a phone** (emails, payment references, raw SMS text, JSON audit detail) wrap or scroll inside their card instead of widening the page. → `listViewRendersCardsWithBreakableText` (Task 4) plus the 360 px manual check (Task 12).

---

## File Structure

```
backend/internal/ledger/ledger.go            modify: json tags on Entry
backend/internal/httpapi/admin.go            modify: GET /admin/v1/me, GET /admin/v1/services
backend/internal/httpapi/admin_ui_test.go    tests for the two endpoints
admin/                                       new Next.js app
  package.json, next.config.ts, tsconfig.json, postcss.config.mjs, eslint.config.mjs
  vitest.config.mts, vitest.setup.ts
  app/layout.tsx, app/globals.css            root layout, Tailwind, colour tokens
  app/login/page.tsx                         sign-in (email, password, 6-digit code)
  app/(panel)/layout.tsx                     AuthGuard + Shell for every signed-in page
  app/(panel)/page.tsx                       dashboard
  app/(panel)/orders/page.tsx, orders/view/page.tsx
  app/(panel)/customers/page.tsx, customers/view/page.tsx
  app/(panel)/payments/page.tsx, payments/view/page.tsx
  app/(panel)/pricing/page.tsx               rates, markups, popular services, FX history
  app/(panel)/packs/page.tsx
  app/(panel)/review/page.tsx                reconcile items + alerts
  app/(panel)/settings/page.tsx              credentials + provider/payment settings + limits
  app/(panel)/audit/page.tsx
  lib/money.ts                               parseDecimal, format helpers (no floats)
  lib/session.ts                             sessionStorage token
  lib/api.ts                                 api(), ApiError, 401 handling
  lib/types.ts                               API response types
  lib/hooks.ts                               useApi, usePaged
  components/Shell.tsx                       nav (sidebar md+, menu on phone), header
  components/ui.tsx                          Button, Field, Badge, Card, PageHeader, ErrorBanner, Empty
  components/ConfirmAction.tsx               confirm dialog, optional required reason
  components/ListView.tsx                    table on md+, cards on phone
  test/mockFetch.ts, test/nav.ts             fetch stub and next/navigation mock
docs/deploy/nginx-admin.conf                 example server block for admin.vesmo.techfamz.com
admin/README.md
```

---

### Task 1: Backend: admin identity, service search, ledger JSON

**Files:**
- Modify: `backend/internal/ledger/ledger.go` (json tags), `backend/internal/httpapi/admin.go` (routes and handlers)
- Test: `backend/internal/httpapi/admin_ui_test.go`

**Interfaces:**
- Produces:
  - `GET /admin/v1/me` → `{"id":1,"email":"owner@x.io"}`
  - `GET /admin/v1/services?q=&popular=1&limit=` → `{"services":[{"slug","name","popular_rank":1|null,"in_stock":true,"country_count":3}]}`. It reuses `catalog.Store.Services` with limit 1–200 (default 50), ordered as the store returns them.
  - `ledger.Entry` serialises as `{"id","user_id","kind","amount","order_id","payment_id","admin_id","reason","created_at"}`.

- [ ] **Step 1: Write failing tests**
  - `TestAdminMe`: after `login`, `GET /admin/v1/me` → 200 with `email == "owner@x.io"`; without a token → 401.
  - `TestAdminServices`: `?q=whats` → one service `whatsapp` with `popular_rank` 1; `?popular=1` → only ranked services.
  - `TestAdminUserLedgerJSON`: `GET /admin/v1/users/{id}` after a +100 adjustment → `ledger[0]` has keys `kind == "adjustment"` and `amount == 100` (lowercase keys).
- [ ] **Step 2: Run** `go test ./internal/httpapi -run 'TestAdminMe|TestAdminServices|TestAdminUserLedgerJSON'` — Expected: FAIL (404s / missing keys).
- [ ] **Step 3: Implement.** Add the json tags to `ledger.Entry`. The admin email comes from `SELECT email FROM admins WHERE id = $1`.
- [ ] **Step 4: Run** the full backend suite — Expected: all PASS. The customer `/v1/me/ledger` keeps its own JSON shape, so it is unaffected.
- [ ] **Step 5: Commit** `feat(backend): admin me and service search endpoints; ledger JSON field names`

---

### Task 2: Scaffold the admin app; exact money parsing and formatting

**Files:**
- Create: `admin/` via `create-next-app`, `admin/vitest.config.mts`, `admin/vitest.setup.ts`, `admin/lib/money.ts`, `admin/lib/money.test.ts`
- Modify: root `.gitignore` (`admin/node_modules`, `admin/.next`, `admin/out`)

**Interfaces:**
- Produces (`lib/money.ts`):
  - `parseDecimal(input: string, decimals: number): bigint | null`
    - Trims spaces and accepts thousands commas only in groups of 3.
    - Returns null for: empty, sign, exponent, too many decimals, or a misplaced comma.
    - Result = value × 10^decimals.
  - `parseNairaToKobo(s)`, `parsePercentToBP(s)` (2 decimals), `parseUSDToUSD4(s)` (4 decimals): each returns `number | null`, and null above `Number.MAX_SAFE_INTEGER`.
  - `formatKobo(k: number): string` → `"₦3,000.00"` (negative `"-₦50.00"`).
  - `formatUSD4(u: number): string` → `"$1.2000"`.
  - `formatCredits(c: number): string` → `"1,234 credits"` (`"1 credit"`).
  - `formatBP(bp: number): string` → `"15%"`, `"15.5%"`, `"0.25%"` (trailing zeros dropped).
  - `formatDate(iso: string): string` → `"9 Dec 2026, 14:05"` in Africa/Lagos time (`Intl.DateTimeFormat('en-NG', {timeZone: 'Africa/Lagos', ...})`).
- Integers stay `number` in the app (they are below 2^53); `bigint` is used only inside parsing.

- [ ] **Step 1: Scaffold.**
  - From the repo root, on the new branch `admin-panel`: `npx create-next-app@16.5.1 admin --ts --tailwind --eslint --app --no-src-dir --import-alias "@/*" --use-npm --no-turbopack --skip-git`. If flag names differ, run `--help` and ledger the ruling.
  - Pin `"typescript": "~5.9.3"`.
  - Add dev dependencies: `vitest@^5`, `@vitejs/plugin-react@^6`, `jsdom@^31`, `@testing-library/react@^16`, `@testing-library/user-event@^14`, `@testing-library/jest-dom@^8`.
  - Scripts: `"test": "vitest run"`, `"typecheck": "tsc --noEmit"`.
  - `vitest.config.mts`: jsdom environment, the React plugin, `@` alias → project root, setup file `vitest.setup.ts` (imports `@testing-library/jest-dom/vitest`).
  - Delete the starter page content.
- [ ] **Step 2: Write failing tests** `lib/money.test.ts`:
  - `parseDecimal` table:
    - `("3000",2)→300000n`, `("3,000",2)→300000n`, `(" 3000.5 ",2)→300050n`, `("0.01",2)→1n`
    - `("3000.505",2)→null`, `("1e3",2)→null`, `("-5",2)→null`, `("3,00",2)→null`, `("",2)→null`, `(".5",2)→null`, `("5.",2)→null`, `("1,2345",2)→null`
  - `parsePercentToBP("15.5") === 1550`, `parsePercentToBP("101.5") === 10150`; `parseUSDToUSD4("1.2") === 12000`.
  - `formatKobo(300050) === "₦3,000.50"`, `formatKobo(-5000) === "-₦50.00"`; `formatUSD4(12000) === "$1.2000"`.
  - `formatCredits(1) === "1 credit"`, `formatCredits(1234) === "1,234 credits"`.
  - `formatBP(1500) === "15%"`, `formatBP(1550) === "15.5%"`, `formatBP(25) === "0.25%"`.
  - `formatDate("2026-12-09T13:05:00Z") === "9 Dec 2026, 14:05"`.
- [ ] **Step 3: Run** `cd admin && npm test` — Expected: FAIL (module missing).
- [ ] **Step 4: Implement `lib/money.ts`.** Parse with a regex, then bigint arithmetic; format with integer division and padding. Never `parseFloat` or `toFixed` on money.
- [ ] **Step 5: Run** `npm test && npm run typecheck && npm run build`. Expected: tests PASS; `next build` succeeds (without the export settings yet).
- [ ] **Step 6: Commit** `feat(admin): scaffold Next.js admin app with exact money parsing and formatting`

---

### Task 3: API client, session, sign-in page, auth guard, shell

**Files:**
- Create: `admin/next.config.ts`, `admin/lib/session.ts`, `admin/lib/api.ts`, `admin/lib/types.ts`, `admin/test/mockFetch.ts`, `admin/test/nav.ts`, `admin/app/login/page.tsx`, `admin/app/(panel)/layout.tsx`, `admin/components/Shell.tsx`, `admin/app/(panel)/page.tsx` (placeholder heading "Dashboard")
- Test: `admin/lib/api.test.ts`, `admin/app/login/login.test.tsx`, `admin/components/Shell.test.tsx`

**Interfaces:**
- Produces:
  - `session.ts`: `type Session = {token: string; expiresAt: string}`; `getSession(): Session | null` (null when missing or past `expiresAt`), `setSession(s)`, `clearSession()`. Key `vesmo.admin.session`.
  - `api.ts`:
    - `class ApiError extends Error { status: number; code: string }`. The message is the API's `error.message`, or `"Could not reach the server. Check your connection and try again."` on a network failure.
    - `api<T>(path: string, init?: {method?: string; body?: unknown; signal?: AbortSignal}): Promise<T>`. It prefixes `/admin/v1`, adds the JSON and `Authorization` headers, and parses JSON.
    - On 401 for any path except `/login`: `clearSession()`, then `window.location.assign('/login?next=' + encodeURIComponent(location.pathname + location.search))`, then throws.
    - `onSignOut` is never called for the login call itself.
  - `types.ts`: TypeScript types matching the JSON of every admin endpoint listed in `backend/README.md` § Admin API and the handlers. Names: `Dashboard`, `OrderRow`, `OrderDetail`, `UserRow`, `UserDetail`, `PaymentRow`, `Pack`, `PackWarning`, `Settings`, `FXEntry`, `Markup`, `ServiceItem`, `SecretItem`, `ReconcileItem`, `AlertRow`, `AuditEntry`, `LedgerEntry`, `AdminMe`.
  - `test/mockFetch.ts`: `mockFetch(routes: Record<string, (req: {body: any; query: URLSearchParams}) => {status?: number; body: unknown} | Promise<...>>)`. Keys look like `"GET /admin/v1/orders"` (path without query). It returns `{calls: {method, path, query, body}[]}` and stubs `globalThis.fetch` via `vi.stubGlobal`. Unknown routes → 404 JSON.
  - `test/nav.ts`: `vi.mock('next/navigation')` helpers: `navState.push`/`replace` spies, settable `navState.search` and `navState.pathname`.
  - `Shell`: nav items, in this order and with these labels:
    - Dashboard `/`
    - Orders `/orders`
    - Customers `/customers`
    - Payments `/payments`
    - Pricing `/pricing`
    - Packs `/packs`
    - Review & alerts `/review`
    - Settings `/settings`
    - Audit log `/audit`
    - The header shows the admin email (`GET /me`) and a "Sign out" button (`POST /logout`, then `clearSession`, then `/login`).
    - The current item is highlighted.
    - On phones a "Menu" button toggles the nav.
  - `(panel)/layout.tsx`: with no valid session → `router.replace('/login?next=…')` and render nothing; otherwise `<Shell>{children}</Shell>`.
  - `next.config.ts`:
    - production: `{output: 'export', trailingSlash: true, images: {unoptimized: true}}`
    - development: `{rewrites: [{source: '/admin/v1/:path*', destination: (process.env.VESMO_API ?? 'http://127.0.0.1:8080') + '/admin/v1/:path*'}]}`

- [ ] **Step 1: Write failing tests**
  - `apiClientSendsTokenAndParses`: with a session set, `api('/orders')` sends `Authorization: Bearer t1` to `/admin/v1/orders` and returns the parsed body.
  - `apiClientSignsOutOn401`: the route answers 401 → session cleared, `location.assign` called with `/login?next=%2Fpayments%3Fstatus%3Dpending` (when the current URL is `/payments?status=pending`), and the promise rejects with an `ApiError` of status 401.
  - `apiClientErrorMessage`: a 409 body `{"error":{"code":"not_active","message":"That isn't possible for this order now."}}` → `ApiError` with that code and message. A fetch rejection → the network message.
  - `loginSuccessStoresSession`: fill email, password and code; submit → POST body `{email, password, code}`; session stored; `router.replace('/')`.
  - `loginReturnsToNext`: with `?next=/orders/view?id=5` → `replace('/orders/view?id=5')`. With `?next=https://evil.example` → `replace('/')` (only paths starting with a single `/` are allowed).
  - `loginShowsErrors`: 401 → "Wrong email, password or code."; 423 → the locked message from the API; 429 → the rate-limit message. The submit button is disabled while the request runs.
  - `codeFieldAcceptsOnlySixDigits`: typing `12a3456789` leaves `123456`; `inputMode="numeric"`, `autoComplete="one-time-code"`.
  - `shellHighlightsCurrentAndSignsOut`: pathname `/orders` → the Orders link has `aria-current="page"`. Sign out calls `POST /admin/v1/logout`, clears the session and navigates to `/login`.
- [ ] **Step 2: Run** `npm test` — Expected: FAIL.
- [ ] **Step 3: Implement.** The login page is a client component wrapped in `<Suspense>` for `useSearchParams`, with fields labelled "Email", "Password" and "6-digit code".
- [ ] **Step 4: Run** `npm test && npm run typecheck && npm run build` — Expected: PASS, and `out/login/index.html` exists.
- [ ] **Step 5: Commit** `feat(admin): sign-in, session handling, auth guard and navigation shell`

---

### Task 4: Shared building blocks: data hooks, list view, confirm action, UI kit

**Files:**
- Create: `admin/lib/hooks.ts`, `admin/components/ui.tsx`, `admin/components/ListView.tsx`, `admin/components/ConfirmAction.tsx`
- Test: `admin/lib/hooks.test.tsx`, `admin/components/ListView.test.tsx`, `admin/components/ConfirmAction.test.tsx`

**Interfaces:**
- Produces:
  - `useApi<T>(path: string | null): {data: T | undefined; error: ApiError | undefined; loading: boolean; reload: () => void}`
    - null path → idle.
    - A failed reload keeps the previous `data` and sets `error`.
  - `usePaged<T extends {id: number}>(path: string, key: string, limit = 50): {items: T[]; error; loading; hasMore: boolean; loadMore(); reload()}`
    - Appends `before=<last id>&limit=` (keeping the existing query).
    - `hasMore` = last page length equals `limit`.
    - Changing `path` resets the list.
  - `ui.tsx`:
    - `Button({variant?: 'primary'|'secondary'|'danger'; busy?: boolean} & ButtonHTMLAttributes)`: busy disables it and shows "Working…".
    - `Field({label, hint?, error?, children})`
    - `Badge({tone: 'green'|'amber'|'red'|'grey'|'blue', children})`
    - `statusTone(status: string)`: maps `COMPLETED`/`succeeded` → green; `ACTIVE`/`CREATED`/`pending` → blue; `REFUNDED`/`reversed`/`expired` → grey; `FAILED`/`failed` → red.
    - `Card`, `PageHeader({title, actions?})`, `ErrorBanner({error, onRetry?})`, `Empty({children})`, `Loading()`
  - `ListView<T>({rows: T[]; columns: {header: string; cell: (r: T) => ReactNode; primary?: boolean}[]; href?: (r: T) => string; empty: string})`
    - md+ renders a `<table>`; below md renders `<ul>` cards. Both exist in the DOM, switched with Tailwind `hidden md:table` / `md:hidden`.
    - Card text uses `break-words`/`[overflow-wrap:anywhere]`.
  - `ConfirmAction({label, title, body?, confirmLabel, variant?, requireReason?: boolean, reasonLabel?: string, onConfirm: (reason: string) => Promise<void>})`
    - Renders a button that opens an accessible dialog (`role="dialog"`, focus on the first field, Escape closes).
    - The reason is required when `requireReason` (trimmed, non-empty).
    - Confirm is disabled while pending; the dialog closes on success and shows the `ApiError` message on failure.

- [ ] **Step 1: Write failing tests**
  - `useApiKeepsDataOnError`: first load OK, then the route answers 502 → after `reload()`, `data` is still the first body and `error.message` is the API message.
  - `usePagedLoadsMore`: page 1 has 50 items (ids 100…51) → `hasMore` is true; `loadMore()` requests `before=51&limit=50`; page 2 has 3 items → 53 items and `hasMore` is false.
  - `listViewRendersCardsWithBreakableText`: a row with a 120-character email → the card element has a class containing `break-words` or `overflow-wrap`, and the table has class `hidden md:table`.
  - `confirmActionSubmitsOnce`: `onConfirm` returns a pending promise. Clicking Confirm twice quickly → one call. While pending the button is disabled.
  - `confirmActionRequiresReason`: Confirm is disabled until a non-space reason is typed; `onConfirm` receives the trimmed reason.
  - `confirmActionShowsError`: `onConfirm` rejects with `ApiError('…', 409, 'not_active')` → the message is shown and the dialog stays open.
- [ ] **Step 2: Run** `npm test` — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `npm test && npm run typecheck` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(admin): data hooks, responsive list view, confirm dialog and UI kit`

---

### Task 5: Dashboard (and a look-and-feel check with the owner)

**Files:**
- Modify: `admin/app/(panel)/page.tsx`
- Test: `admin/app/(panel)/dashboard.test.tsx`

**Interfaces:**
- Consumes: `GET /dashboard?period=today|7d|30d|all` (`Dashboard` type), `useApi`, `formatKobo`, `formatUSD4`, `formatCredits`, `formatBP`.
- Produces the dashboard:
  - **Period switch:** Today / 7 days / 30 days (default) / All time. The choice is kept in the URL (`?period=`).
  - **Tiles:**
    - 5SIM balance: amber when below `low_balance_usd4` (from `GET /settings`); "5SIM balance unavailable" plus the error when the balance is null.
    - Money in (`cash_in_kobo`) and Money out (`cash_out_kobo`).
    - Estimated profit, with the hint "Values credits at the credit value for pricing".
    - Credits customers hold, with the count of negative accounts in red when it is above 0.
    - Active orders.
    - Success rate.
  - **Needs attention:** review queue count (link `/orders?review=1`), open reconcile items (link `/review`), and the latest open alerts with time and message (link `/review`).
  - **Best services:** a list of product, orders and estimated profit.

- [ ] **Step 1: Write failing tests**
  - `dashboardShowsFigures`: a mocked dashboard (`cash_in_kobo` 262500, `cash_out_kobo` 90000, `est_profit_kobo` 76100, `success_rate_bp` 10000, `fivesim_balance_usd4` 12345) shows `₦2,625.00`, `₦900.00`, `₦761.00`, `100%` and `$1.2345`.
  - `dashboardShowsFiveSimError`: balance null with `fivesim_error` "fivesim: unauthorized" → shows "5SIM balance unavailable" and the error text; the other tiles still render.
  - `dashboardPeriodSwitch`: clicking "7 days" requests `/admin/v1/dashboard?period=7d` and updates the URL query.
  - `dashboardLowBalanceWarning`: balance 40000 against `low_balance_usd4` 50000 → the balance tile has `data-tone="amber"`.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `npm test && npm run typecheck && npm run build` — Expected: PASS.
- [ ] **Step 5: Owner look-and-feel check (stop and ask; the owner's rule is to use the superpowers visual companion).**
  1. Start the Go backend with a dev database containing some seeded data, and `npm run dev`.
  2. Capture the sign-in page and the dashboard at 360 px and at 1280 px.
  3. Show them in the superpowers visual companion (never Claude artifacts) and ask the owner for changes to colours, density and wording.
  4. Apply agreed changes to `globals.css` tokens, `Shell` and the dashboard before Task 6.
  5. Ledger what the owner chose.
- [ ] **Step 6: Commit** `feat(admin): dashboard`

---

### Task 6: Orders: list and detail with refund, recheck, resolve

**Files:**
- Create: `admin/app/(panel)/orders/page.tsx`, `admin/app/(panel)/orders/view/page.tsx`
- Test: `admin/app/(panel)/orders/orders.test.tsx`

**Interfaces:**
- Consumes: `GET /orders?q=&status=&review=1&user=`, `GET /orders/{id}`, `POST /orders/{id}/refund {reason}`, `POST /orders/{id}/recheck`, `POST /orders/{id}/resolve`.
- **List page:**
  - Search box (order id, phone, service, email), a status filter (All, Active, Completed, Refunded, Failed) and a "Needs review" toggle. Filters live in the URL.
  - Columns: Service · Country, Customer email, Credits, Status badge, Review flag, Created.
  - A row links to `/orders/view?id=`.
- **Detail page:**
  - Summary: phone, service, country, status, credits, 5SIM cost (`$`), exchange rate and credit value used, estimated profit (`credits·credit_value − cost·fx/10000`, computed in integer kobo), expiry, problem note.
  - SMS list: full text, code highlighted, time.
  - Timeline (events), ledger rows, and a customer link (`/customers/view?id=`).
  - Actions:
    - "Refund" (confirm, required reason; shown only for COMPLETED).
    - "Check with 5SIM" (shows the "changed" result and the raw 5SIM reply in a collapsible `<pre>`).
    - "Mark reviewed" (shown only when `needs_review`).
    - Each action reloads the page data.

- [ ] **Step 1: Write failing tests**
  - `ordersListFiltersInURL`: toggling "Needs review" requests `review=1` and the URL gets `?review=1`.
  - `orderDetailRefund`: a COMPLETED order → Refund → reason "SMS was spam" → POST body `{"reason":"SMS was spam"}` → detail reloaded. An ACTIVE order shows no Refund button.
  - `orderDetailRecheckShowsRemote`: recheck answers `{"changed":true,"remote":{"ID":5001}}` → shows "Updated from 5SIM" and the JSON.
  - `orderDetailProfit`: credits 302, credit value 550, cost 6000, fx 150000 → shows `₦761.00`.
  - `orderDetailNotFound`: 404 → "This order doesn't exist."
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `npm test && npm run typecheck` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(admin): orders list and detail with refund, recheck and review`

---

### Task 7: Customers: list and detail with adjust, block

**Files:**
- Create: `admin/app/(panel)/customers/page.tsx`, `admin/app/(panel)/customers/view/page.tsx`
- Test: `admin/app/(panel)/customers/customers.test.tsx`

**Interfaces:**
- Consumes: `GET /users?q=`, `GET /users/{id}`, `POST /users/{id}/adjust {credits, reason}`, `POST /users/{id}/block`, `POST /users/{id}/unblock`.
- **List page:** search (email or name); columns are Email, Name, Balance (red when negative), Verified, Blocked badge, Joined.
- **Detail page:**
  - Profile and balance.
  - "Adjust credits": a whole number that may be negative (e.g. `-50`), validated as an integer with no decimals, plus a required reason. Confirm text: "Add 100 credits to a@x.com?" or "Remove 50 credits from a@x.com?".
  - "Block" / "Unblock" with confirmation. The block text explains it signs the customer out and stops purchases.
  - Ledger list showing kind, amount (± with colour), reason and time.
  - Recent orders (linking to order detail) and recent payments (linking to payment detail).

- [ ] **Step 1: Write failing tests**
  - `customerAdjust`: entering `-50` with reason "duplicate bonus" → POST body `{"credits":-50,"reason":"duplicate bonus"}`. Entering `1.5` → inline error "Whole credits only", and no request is sent.
  - `customerAdjustInsufficient`: 409 `insufficient_credits` → the API message is shown in the dialog.
  - `customerBlockToggle`: a blocked customer shows "Unblock"; confirming posts to `/unblock`.
  - `customerNegativeBalanceRed`: balance -400 → the balance has `data-tone="red"`.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `npm test && npm run typecheck` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(admin): customers list and detail with credit adjustments and blocking`

---

### Task 8: Payments: list and detail with recheck, reverse, unreported view

**Files:**
- Create: `admin/app/(panel)/payments/page.tsx`, `admin/app/(panel)/payments/view/page.tsx`
- Test: `admin/app/(panel)/payments/payments.test.tsx`

**Interfaces:**
- Consumes: `GET /payments?provider=&status=&unreported=1&q=&user=`, `GET /payments/{id}`, `POST /payments/{id}/recheck`, `POST /payments/{id}/reverse {reason}`.
- **List page:**
  - Search (reference, email, provider reference), Provider filter (All, Korapay, Google Play), Status filter, and a "Not yet reported to Google" toggle (`unreported=1`) showing a count banner when non-empty.
  - Columns: Reference, Customer, Provider, Status, Paid (₦), Credits granted, Created.
- **Detail page:**
  - Amounts: expected, paid, Korapay/Play fee, Google fee, net = paid − fees.
  - Credits granted, provider reference.
  - Google reporting state: reported at, report error, refund reported at.
  - Note and settled time.
  - Actions:
    - "Check again" (pending only).
    - "Reverse" (succeeded only; confirm, required reason). The body warns: "Takes back N credits. The balance can go below zero."

- [ ] **Step 1: Write failing tests**
  - `paymentsUnreportedToggle`: the toggle requests `unreported=1` and shows "1 Korapay purchase not yet reported to Google".
  - `paymentReverse`: a succeeded payment with 500 credits granted → the dialog body contains "Takes back 500 credits"; confirming posts `{"reason":"chargeback"}`.
  - `paymentNet`: paid 300000, provider fee 4500, google fee 33000 → net `₦2,625.00`.
  - `paymentRecheckProviderError`: 502 `provider_error` → the message is shown and the page keeps its data.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `npm test && npm run typecheck` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(admin): payments list and detail with recheck and reversal`

---

### Task 9: Pricing and packs

**Files:**
- Create: `admin/app/(panel)/pricing/page.tsx`, `admin/app/(panel)/packs/page.tsx`
- Test: `admin/app/(panel)/pricing/pricing.test.tsx`, `admin/app/(panel)/packs/packs.test.tsx`

**Interfaces:**
- Consumes: `GET/PUT /settings`, `GET /fx-history`, `GET /markups`, `PUT/DELETE /markups/{product}`, `GET /services?q=` and `?popular=1`, `PUT /popular {services}`, `GET /packs`, `POST /packs`, `PUT /packs/{id}`, `PUT /packs/order {ids}`.
- **Pricing page:**
  - **Prices form** sends only the changed fields with `PUT /settings`:
    - Exchange rate (₦ per $1, 2 decimals → `fx_kobo_per_usd`)
    - Credit value for pricing (₦ per credit → `credit_value_kobo`)
    - Default markup (% → `default_markup_bp`)
    - Minimum price (credits)
    - Minimum success rate (% → `min_success_rate_bp`)
  - After saving: show "Prices updated", and when the API returns `warning_credits_bought_cheaper`, show "Customers hold N credits bought at the old, lower value."
  - **Exchange-rate history** table.
  - **Per-service markups:**
    - Add: a service search via `/services?q=`, then a markup in %.
    - Edit the % inline.
    - Remove (confirm).
  - **Popular services:**
    - An ordered list with up/down buttons and remove.
    - Add via service search.
    - "Save order" → `PUT /popular`.
- **Packs page:**
  - List (all packs, inactive greyed) with the margin warnings from the API shown on the pack they belong to: "Korapay price nets ₦5.22 per credit after fees — below your credit value of ₦5.50."
  - Create/edit form:
    - Name, Credits, Korapay price (₦, whole naira), badge, active.
    - "Also sell on Google Play" toggle → Play product ID plus Play price (₦).
  - Reorder with up/down, then "Save order" → `PUT /packs/order`.
  - API 400 messages are shown inline.

- [ ] **Step 1: Write failing tests**
  - `pricingSendsOnlyChanged`: change the exchange rate to `1,600` → `PUT` body exactly `{"fx_kobo_per_usd":160000}`.
  - `pricingRejectsBadPercent`: markup `30.555` → inline error, no request.
  - `pricingCreditValueWarning`: the response contains `warning_credits_bought_cheaper: 700` → the warning text shows `700 credits`.
  - `popularReorderSaves`: move the 2nd service up, then Save → `{"services":["telegram","whatsapp"]}`.
  - `packFormRejectsBadPrice`: Korapay price `3000.50` → "Use whole naira (no kobo)" and no request; `3,000` → body `korapay_kobo: 300000`.
  - `packWarningShown`: a warning `{pack_id: 1, method: "korapay", net_kobo_per_credit_x100: 52200}` with credit value 550 → pack 1 shows "₦5.22 per credit" and "₦5.50".
  - `packPlayFieldsTogether`: Play toggle on with an empty product ID → inline error; toggle off → the body has `play_product_id: null, play_kobo: null`.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `npm test && npm run typecheck` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(admin): pricing (rates, markups, popular services) and credit packs`

---

### Task 10: Settings and credentials

**Files:**
- Create: `admin/app/(panel)/settings/page.tsx`
- Test: `admin/app/(panel)/settings/settings.test.tsx`

**Interfaces:**
- Consumes: `GET/PUT /settings`, `GET /secrets`, `PUT /secrets/{name} {value}`, `DELETE /secrets/{name}`, `POST /secrets/fivesim-api-key/test`.
- Sections:
  1. **Credentials.** One row per name in API order, with friendly labels:
     - 5SIM API key
     - Korapay secret key
     - Google Play service account (JSON)
     - Firebase service account (JSON)
     - Google sign-in client IDs
     - Email server (SMTP host), SMTP username, SMTP password, From address

     Each row shows "Set · ••••abcd · updated 9 Dec 2026" or "Not set". "Replace" opens an input: a `type="password"` field, or a `<textarea>` for the JSON keys, with no autocomplete. Saving clears the input. "Remove" asks to confirm first. The 5SIM row has "Test connection", which shows "Connected — balance $1.2000, rating 96" or the error.
  2. **Payments and Google:**
     - Public API address (`public_api_url`)
     - Owner alert email
     - Play package name
     - Play notification audience and service account (`rtdn_audience`, `rtdn_service_account`)
     - Fee rates in % (`korapay_fee_bp`, `google_external_fee_bp`, `play_fee_bp`)
  3. **Limits:**
     - Max active orders per customer
     - Cancellations per hour
     - Low 5SIM balance alert ($ → `low_balance_usd4`)
- Each section saves only its changed fields; API 400 messages are shown under the form.

- [ ] **Step 1: Write failing tests**
  - `secretReplaceNeverEchoes`: type `sk_live_abcdefgh1234`, then Save → `PUT /admin/v1/secrets/korapay-secret-key` with that value. After saving, the input is empty and the page text does not contain `sk_live_abcdefgh`.
  - `secretInputsArePasswordFields`: the Korapay input has `type="password"` and `autocomplete="off"`; the Google Play input is a textarea.
  - `fiveSimTestConnection`: `{ok:true, balance_usd4:12000, rating:96}` → "Connected — balance $1.2000, rating 96"; `{ok:false, error:"fivesim: unauthorized"}` → the error shown.
  - `feesSaveAsBP`: Korapay fee `1.5` → body `{"korapay_fee_bp":150}`.
  - `lowBalanceUSD`: `5` → body `{"low_balance_usd4":50000}`.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `npm test && npm run typecheck` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(admin): settings and credentials`

---

### Task 11: Review & alerts, audit log

**Files:**
- Create: `admin/app/(panel)/review/page.tsx`, `admin/app/(panel)/audit/page.tsx`
- Test: `admin/app/(panel)/review/review.test.tsx`, `admin/app/(panel)/audit/audit.test.tsx`

**Interfaces:**
- Consumes: `GET /reconcile?open=1`, `POST /reconcile/{id}/resolve`, `GET /alerts?open=1`, `POST /alerts/{id}/resolve`, `GET /audit?before=&limit=`, `GET /orders?review=1`.
- **Review page:** three sections.
  - **Orders waiting for review:** count and link to `/orders?review=1`.
  - **Things to check:** reconcile items with kind in plain words:
    - `payment-review` → "Payment needs a look"
    - `play-unlinked` → "Google Play purchase with no customer"
    - `ambiguous`/other 5SIM kinds → "5SIM order to check"
    - anything else → the raw kind

    Each item shows its reference, detail and time. "Mark handled" asks to confirm.
  - **Alerts:** message, how many times, first and last seen. "Resolve". A "Show resolved" toggle drops `open=1`.
- **Audit log page:**
  - A paged list: when, who (admin email or "System"), action in plain words (e.g. `settings.update` → "Changed settings", `secret.set` → "Replaced a credential", `order.refund` → "Refunded an order"; unknown → raw), target, IP.
  - The detail JSON sits in a collapsible block that wraps.
  - "Load more".

- [ ] **Step 1: Write failing tests**
  - `reviewResolveItem`: clicking "Mark handled" then confirming → `POST /admin/v1/reconcile/7/resolve`, and the item leaves the list after reload.
  - `reviewKindLabels`: kind `play-unlinked` → "Google Play purchase with no customer".
  - `alertsShowResolvedToggle`: the toggle requests `/alerts` without `open=1`.
  - `auditLoadMoreAndLabels`: page 1 has 50 entries; Load more → `before=<last id>`. Action `secret.set` shows "Replaced a credential"; `admin_email` null shows "System".
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `npm test && npm run typecheck` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(admin): review queue, alerts and audit log`

---

### Task 12: Static build, serving, end-to-end check

**Files:**
- Create: `docs/deploy/nginx-admin.conf`, `admin/README.md`
- Modify: `backend/README.md` (link to the admin README), `admin/package.json` (`"export": "next build"`; the output is `out/`)

**Interfaces:**
- `docs/deploy/nginx-admin.conf`: `server_name admin.vesmo.techfamz.com`, with:
  - `root /srv/vesmo/admin/out`
  - `location /admin/v1/ { proxy_pass http://127.0.0.1:8080; proxy_set_header X-Real-IP $remote_addr; proxy_set_header Host $host; }`
  - `location / { try_files $uri $uri/ $uri.html /404.html; }`
  - security headers: `X-Frame-Options DENY`, `Referrer-Policy no-referrer`, a `Content-Security-Policy` allowing `'self'` only with `style-src 'self' 'unsafe-inline'` for Next's inline styles
  - `Cache-Control: no-store` for `*.html`, and long caching for `/_next/static/`

  TLS lines are left as comments for Plan 4.
- `admin/README.md`: dev (`VESMO_API=http://127.0.0.1:8080 npm run dev`), test, build, the deploy copy step, and "admins are created on the server with `vesmo admin create`".

- [ ] **Step 1: Write failing test** `admin/test/export.test.ts`. After `npm run build` (run in `beforeAll` via `execSync`, timeout 240 s), these must exist:
  - `out/index.html`, `out/login/index.html`, `out/orders/view/index.html`, `out/settings/index.html`
  - and no `out/**/[` dynamic segment folders.
- [ ] **Step 2: Run** `npm test -- export` — Expected: PASS if Tasks 2–11 followed the static rules. If it FAILs, fix the offending page (dynamic segment, server feature) and ledger it.
- [ ] **Step 3: End-to-end check (manual, ledgered).**
  1. Start the backend (`vesmo serve` on a dev DB with an admin created by `vesmo admin create`).
  2. Serve `admin/out` with a tiny static server that proxies `/admin/v1` to it, or run `npm run dev`.
  3. Sign in with a real TOTP code.
  4. Visit every page at 360 px and 1280 px width. Confirm:
     - no horizontal page scroll
     - every list loads
     - a refund and a credit adjustment work against the dev DB
     - signing out returns to sign-in
     - an expired or removed session returns to sign-in with `next`
  5. Record the result per page in the ledger.
- [ ] **Step 4: Run** `npm test && npm run typecheck && npm run lint && npm run build` (admin) and the backend suite — Expected: all PASS.
- [ ] **Step 5: Commit** `feat(admin): static export, nginx example and docs`

---

## Not in this plan

- Admin-user management screens (CLI only, owner call) and per-admin permissions.
- Charts and graphs on the dashboard: numbers only in v1.
- The Flutter app (Plan 3) and real deployment, TLS and backups (Plan 4).
