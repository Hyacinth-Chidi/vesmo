# Admin redesign (data layer, skeletons, dashboard, settings): implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans (the owner prefers native execution, with no subagents). Steps use checkbox (`- [ ]`) syntax.

**Goal:** TanStack Query behind all admin data, skeleton loading, dashboard A with a money chart, settings A with tabs, and sidebar icons.

**Architecture:**

- **Backend:** adds a bucketed money series and previous-period totals to `GET /admin/v1/dashboard`.
- **Data hooks:** the panel's `useApi`/`usePaged` keep their names but run on one module-level TanStack `QueryClient`, passed explicitly to each hook, so pages and tests need no provider.
- **New UI pieces:** `Skeleton`, `MoneyChart`, `RollingNumber` and the settings tab pieces.

**Tech stack:** Go + pgx (PostgreSQL 17), Next.js 16 static export, React 19, vitest + Testing Library, `@tanstack/react-query` 5.108.4, `lucide-react` 1.85.0.

**Spec:** `docs/superpowers/specs/2026-12-14-admin-dashboard-settings-redesign-design.md`

## Global constraints

- **New dependencies:** only `@tanstack/react-query@5.108.4` and `lucide-react@1.85.0`, both with exact pins (`npm install --save-exact`).
- **Time:** all buckets are in Lagos time (`wat` in httpapi; `'Africa/Lagos'` in SQL).
- **Money definitions** (same as the existing totals):
  - money in = succeeded payments by `settled_at`, net of `provider_fee_kobo + google_fee_kobo`;
  - money out and profit = COMPLETED orders by `created_at`.
- **Buckets:**

  | Period | Bucket |
  |---|---|
  | `today` | hours from 00:00 Lagos up to the current hour |
  | `7d` | 7 days ending today |
  | `30d` | 30 days ending today |
  | `all` | weeks if the first money activity is under 365 days ago, otherwise months; from that first bucket to now |

  Empty buckets are zeros.
- **`previous`:** totals for `[from − (now − from), from)`, and `null` for `all`.
- **Profit change:** `(cur − prev) / |prev|`, hidden when `prev` is 0 or `previous` is null.
- **Query client:**
  - key `["api", path]`;
  - `staleTime` 30 000 ms;
  - `refetchOnWindowFocus: true`;
  - retry at most 2 times, only for status 0 (network) or ≥ 500;
  - signing out (Shell button or any 401) runs `queryClient.clear()`.
- **Motion:**
  - figures roll over 600 ms and the chart line eases over 500 ms;
  - under `prefers-reduced-motion: reduce`, there is no shimmer and no roll or ease.
- **Copy:**
  - sentence case;
  - "vCredits" with the V coin;
  - the settings tabs are exactly `5SIM`, `Korapay`, `Google Play`, `App sign-in`, `Email`, `Security`;
  - `?tab=` values are `5sim`, `korapay`, `google-play`, `app-sign-in`, `email`, `security`.
- **Tests:**
  - all existing tests stay green, except the ones this plan rewrites;
  - backend: `go vet ./... && go test ./...`;
  - admin: `npm run lint && npm run typecheck && npm test && npm run build`.

## Review focus

1. **Shared browser.** After sign-out or a 401, no cached admin data may show to the next person in that browser. Test in Task 2.
2. **Unsaved settings.** A background refetch while the owner types in a settings field must keep what they typed. Test in Task 6.
3. **A brand-new install.** All-zero series with `previous` totals of 0 must show a flat chart and the "No money in during this period" note, with no `NaN`/`Infinity` and no change figure. Test in Task 5.
4. **5SIM balance unavailable** (`fivesim_balance_usd4` null): the strip shows "Unavailable", and the attention line does not claim the balance is low. Test in Task 5.
5. **Lagos midnight.** A payment at 23:30 UTC belongs to the next Lagos day. Test in Task 1. A one-point series (just after midnight on "Today") renders without division by zero. Test in Task 5.

---

### Task 1: Dashboard series and previous totals (backend)

**Files:**
- Modify: `backend/internal/admin/dashboard.go`, to add the types and two query functions.
- Modify: `backend/internal/httpapi/admin_money.go`, to replace `dashboardFrom` with `dashboardWindow` and fill the new fields.
- Test: `backend/internal/admin/dashboard_test.go` (create if missing) and `backend/internal/httpapi/admin_money_test.go`.

**Interfaces (produces):**

```go
// package admin
type Totals struct {
	CashInKobo    int64 `json:"cash_in_kobo"`
	CashOutKobo   int64 `json:"cash_out_kobo"`
	EstProfitKobo int64 `json:"est_profit_kobo"`
}
type SeriesPoint struct {
	At time.Time `json:"at"` // bucket start, Lagos offset
	Totals
}
type Series struct {
	Bucket string        `json:"bucket"` // hour|day|week|month
	Points []SeriesPoint `json:"points"`
}
// Dashboard gains:
//   Series   Series  `json:"series"`
//   Previous *Totals `json:"previous"`
func MoneyTotals(ctx context.Context, q db.Querier, from, to time.Time) (Totals, error)
// MoneySeries buckets [start, end] inclusive, both already bucket-aligned in Lagos.
func MoneySeries(ctx context.Context, q db.Querier, start, end time.Time, bucket string) (Series, error)
// FirstMoneyActivity is the earliest succeeded-payment settled_at or completed-order created_at.
func FirstMoneyActivity(ctx context.Context, q db.Querier) (t time.Time, ok bool, err error)

// package httpapi
type dashWindow struct {
	from       time.Time  // totals start (unchanged meaning)
	bucket     string
	start, end time.Time  // first and last bucket starts, Lagos-aligned
	prevFrom   *time.Time // nil for "all"
}
func dashboardWindow(period string, now time.Time, first func() (time.Time, bool, error)) (dashWindow, bool, error)
```

**Approach:**
- **`MoneySeries`** is one SQL query:
  - `generate_series(start, end, '1 <bucket>')`, left-joined to the payments and orders sums;
  - each sum grouped by `date_trunc(<bucket>, ts, 'Africa/Lagos')` (PostgreSQL 16+ three-argument form);
  - `COALESCE(…, 0)` for empty buckets.
- **Week buckets** start on Monday, as `date_trunc('week')` does.

- [ ] **Step 1: Write the failing tests.**
  - `TestMoneySeriesBucketsByLagosDay`: seed one succeeded payment at `2026-12-06T23:30Z`, net ₦1,000.00 (`paid_kobo` 100000, fees 0), and one COMPLETED order on `2026-12-05T10:00Z` with cost $1.0000 at `fx_kobo_per_usd` 150000, `credits` 2 and `credit_value_kobo` 100000. Call `MoneySeries` with day buckets from 2026-12-01 to 2026-12-07, Lagos. Assert:
    - `len(Points) == 7`;
    - the Dec 7 point has `CashInKobo == 100000`;
    - the Dec 6 point has `CashInKobo == 0`;
    - the Dec 5 point has `CashOutKobo == 150000` and `EstProfitKobo == 2*100000 − 150000`;
    - every other point is all zeros;
    - the `At` values are consecutive Lagos midnights.
  - `TestMoneyTotalsWindow`: the same seed. `MoneyTotals(from = Dec 6 00:00 Lagos, to = Dec 8)` returns cash in 100000 and cash out 0.
  - `TestFirstMoneyActivity`: an empty DB gives `ok == false`; after the seed it gives the order's `created_at`.
  - `TestDashboardWindow` (httpapi, table-driven, `now = 2026-12-14T09:20:00+01:00`):

    | Period | Bucket | start | end | prevFrom |
    |---|---|---|---|---|
    | `today` | hour | 00:00 Lagos | 09:00 | `from − 9h20m` |
    | `7d` | day | Dec 8 00:00 | Dec 14 00:00 | `now − 14d` |
    | `30d` | day | 30 points ending Dec 14 | | |
    | `all`, first activity 100 days ago | week | | | `nil` |
    | `all`, first activity 400 days ago | month | | | |
    | `all`, no activity | day, a single point today | | | `nil` |
    | `bad` | `ok == false` | | | |

  - `TestAdminDashboardSeries` (in `admin_money_test.go`): `GET /admin/v1/dashboard?period=7d` answers 200, with `series.bucket == "day"`, 7 points, and a `previous` object with three numbers. `period=all` gives `previous == null`.

- [ ] **Step 2: Run them to watch them fail.**
  Run: `cd backend && go test ./internal/admin ./internal/httpapi -run 'MoneySeries|MoneyTotals|FirstMoney|DashboardWindow|AdminDashboardSeries' -count=1`
  Expected: build failure. `MoneySeries`, `dashboardWindow` and the rest are undefined.

- [ ] **Step 3: Implement.**
  - Add the functions and types above.
  - The handler calls `dashboardWindow`, then `GetDashboard(…, w.from)` (unchanged), `MoneySeries(…, w.start, w.end, w.bucket)`, and `MoneyTotals(…, *w.prevFrom, w.from)` when `prevFrom` is non-nil.
  - `"today"` keeps its existing `from` (Lagos midnight). `7d`/`30d` keep `now − N days` for totals; only the chart buckets are whole days.

- [ ] **Step 4: Run the tests to watch them pass,** then the whole backend suite.
  Run: `go vet ./... && go test ./... -count=1`
  Expected: 21 packages `ok`.

- [ ] **Step 5: Commit** with the message `feat(dashboard): money series by Lagos bucket and previous-period totals`.

### Task 2: TanStack Query data layer

**Files:**
- Create: `admin/lib/queryClient.ts`.
- Modify:
  - `admin/lib/hooks.ts`;
  - `admin/lib/api.ts` (401 branch);
  - `admin/components/Shell.tsx` (sign-out);
  - `admin/vitest.setup.ts`;
  - `admin/package.json` / lockfile.
- Test: `admin/lib/hooks.test.tsx` (existing cases stay), plus new cases in it and `admin/lib/queryClient.test.ts`.

**Interfaces (produces):**

```ts
// lib/queryClient.ts (imports nothing from lib/api, to avoid a cycle)
export const queryClient: QueryClient;
export function shouldRetry(failureCount: number, error: unknown): boolean; // status 0 or >= 500, and failureCount < 2

// lib/hooks.ts (same names; callers keep working)
export function useApi<T>(path: string | null, opts?: { keepPrevious?: boolean }):
  { data?: T; error?: ApiError; loading: boolean; firstLoad: boolean; reload: () => void };
  // loading = a fetch is in flight; firstLoad = no data and no error yet (skeleton time)
export function usePaged<T extends { id: number }>(path: string, key: string, limit?: number):
  { items: T[]; error?: ApiError; loading: boolean; firstLoad: boolean; hasMore: boolean; loadMore: () => void; reload: () => void };
```

- `useApi` uses `useQuery({ queryKey: ["api", path], queryFn: ({ signal }) => api(path, { signal }), enabled: path !== null, placeholderData: opts?.keepPrevious ? keepPreviousData : undefined }, queryClient)`.
- `usePaged` uses `useInfiniteQuery` with:
  - key `["api", path, "paged", key, limit]`;
  - `initialPageParam: null`;
  - `getNextPageParam`: the last item's id as `before` when the page is full.
- `vitest.setup.ts`:
  - `afterEach` runs `queryClient.clear()`;
  - set `retryDelay: 0` and `refetchOnWindowFocus: false` in the test defaults, keeping the other defaults.

- [ ] **Step 1: Install the dependency:** `cd admin && npm install --save-exact @tanstack/react-query@5.108.4`

- [ ] **Step 2: Write the failing tests.**
  - `shouldRetry`:
    - `(0, {status: 0})` and `(1, {status: 503})` give true;
    - `(2, {status: 503})` gives false;
    - `(0, {status: 401})`, `(0, {status: 404})` and `(0, {status: 409})` give false;
    - `(0, new Error())` gives false.
  - Hooks:
    - "retries a server error, then shows the data": the route answers 500 on call 1 and data on call 2. Expect the data, and two calls.
    - "keepPrevious keeps the old data while a new path loads": render with `keepPrevious`. Switch the path while the new route's answer is held behind a promise. Expect the old data to still be rendered, then the new data once released.
    - "signing out clears cached data": prime the cache via `useApi('/me')`. An API answer of 401 on another path leaves `queryClient.getQueryCache().getAll().length === 0`.
    - `firstLoad`: true until the first answer, false during a `reload()`.

- [ ] **Step 3: Run them to watch them fail.**
  Run: `npm test -- lib/`
  Expected: the new cases fail, because `queryClient` doesn't exist yet.

- [ ] **Step 4: Implement.**
  - Write the hooks as above.
  - `api.ts`: in the 401 branch, call `queryClient.clear()` before redirecting.
  - Shell sign-out: `queryClient.clear()` after `clearSession()`.

- [ ] **Step 5: Run the whole admin suite.**
  Run: `npm test`
  Expected: everything passes, including the three existing `useApi`/`usePaged` cases unchanged.

- [ ] **Step 6: Commit** with the message `feat(admin-panel): TanStack Query behind useApi and usePaged`.

### Task 3: Skeletons

**Files:**
- Create: `admin/components/Skeleton.tsx`.
- Modify:
  - `admin/app/globals.css` (shimmer and reduced motion);
  - every page that renders `<Loading />`: audit, customers, customers/view, legal, orders, orders/view, packs, payments, payments/view, pricing, review, support, and `TwoStepSection`;
  - `admin/components/ui.tsx`, which drops `Loading` once there are no callers.
- Test: `admin/components/Skeleton.test.tsx`, and one first-load case in `orders.test.tsx` and in `orders/view` (the existing orders test file).

**Interfaces (produces):**

```ts
export function Skeleton(props: { className?: string; style?: CSSProperties }): JSX.Element; // aria-hidden block
export function SkeletonGroup(props: { label?: string; children: ReactNode }): JSX.Element;  // role="status" aria-busy="true" aria-label={label ?? "Loading"}
export function ListSkeleton(props: { rows?: number; columns?: number }): JSX.Element;      // default 8 × 4
export function DetailSkeleton(): JSX.Element;
export function FormSkeleton(props: { fields?: number }): JSX.Element;                     // default 4
```

**CSS:**
- `.skeleton` is a `#161616` block with a 1.6 s linear silver shimmer.
- Under `@media (prefers-reduced-motion: reduce)` the animation is `none`.

**Rule on every page:** render the skeleton only when `firstLoad` is true. A `reload()` keeps the current content.

- [ ] **Step 1: Write the failing tests.**
  - `Skeleton.test.tsx`: `ListSkeleton` renders `role="status"` named "Loading", with 8 rows × 4 cells; `Skeleton` is `aria-hidden`.
  - Orders list: while `/orders` is held, there is a `role=status` named "Loading" and no table. After it answers, there's no status and the rows appear. After pressing Refresh (or calling `reload`), the rows stay with no skeleton.
  - Order detail: there's a skeleton while held.

- [ ] **Step 2: Run them to watch them fail.**
  Run: `npm test -- components/Skeleton "app/(panel)/orders"`
  Expected: FAIL, because `Skeleton` doesn't exist yet.

- [ ] **Step 3: Implement.** Add the components and swap every `<Loading />` for the skeleton matching that page's layout.

- [ ] **Step 4: Run the tests.**
  Run: `npm test`
  Expected: everything passes.

- [ ] **Step 5: Commit** with the message `feat(admin-panel): skeleton loading on first load`.

### Task 4: Sidebar icons

**Files:** `admin/components/Shell.tsx`, `admin/components/Shell.test.tsx`, and `admin/package.json`.

**Icons:**

| Item | lucide icon |
|---|---|
| Dashboard | `LayoutDashboard` |
| Orders | `Smartphone` |
| Customers | `Users` |
| Payments | `CreditCard` |
| Support | `MessageCircle` |
| Pricing | `Tag` |
| Packs | `Package` |
| Review & alerts | `Bell` |
| Settings | `Settings` |
| Legal pages | `FileText` |
| Audit log | `History` |

- Each icon is 18 px with `strokeWidth` 2 and `aria-hidden`.
- The current item's icon is `#E8E8E8`; the others are muted.

- [ ] **Step 1:** `npm install --save-exact lucide-react@1.85.0`
- [ ] **Step 2: Write the failing test.** "every menu link has an icon": each of the 11 nav links contains one `svg[aria-hidden="true"]`, both on desktop and in the opened phone menu.
- [ ] **Step 3:** Run `npm test -- components/Shell`. Expected: FAIL.
- [ ] **Step 4: Implement.** `NAV` entries gain `icon: LucideIcon`.
- [ ] **Step 5:** Run `npm test`. Expected: everything passes.
- [ ] **Step 6: Commit** with the message `feat(admin-panel): icons on the menu`.

### Task 5: Dashboard A

Load the `dataviz` skill before writing chart code.

**Files:**
- Create:
  - `admin/components/dashboard/MoneyChart.tsx`;
  - `admin/components/dashboard/RollingNumber.tsx`;
  - `admin/components/dashboard/DashboardSkeleton.tsx`;
  - `admin/lib/series.ts` (pure helpers).
- Modify: `admin/app/(panel)/page.tsx` and `admin/lib/types.ts` (adding `Totals`, `SeriesPoint`, `Series`, `series` and `previous` on `Dashboard`).
- Test:
  - `admin/lib/series.test.ts`;
  - `admin/components/dashboard/MoneyChart.test.tsx`;
  - `admin/components/dashboard/RollingNumber.test.tsx`;
  - `admin/app/(panel)/dashboard.test.tsx` (rewritten).

**Interfaces (produces):**

```ts
// lib/series.ts
export function profitChange(cur: number, prev: Totals | null): number | null; // null when prev null or prev.est_profit_kobo === 0
export function resample(values: number[], n: number): number[];               // linear; [] → zeros(n); n === 1 → [values.at(-1) ?? 0]
export function bucketLabel(iso: string, bucket: Series["bucket"]): string;    // hour "09:00", day "7 Dec", week "w/c 1 Dec", month "Dec 2026"

// components
export function MoneyChart(props: { series: Series; height?: number }): JSX.Element;
export function RollingNumber(props: { value: number; format: (n: number) => string; durationMs?: number }): JSX.Element;
```

**Page layout, top to bottom:**
1. Header with the period control.
2. The attention line (hidden when empty).
3. The hero: profit, the change, money in and money out.
4. `MoneyChart`.
5. The hairline stat strip: 5SIM balance, credits customers hold, active orders and success rate.
6. Two columns: best services (`AppLogo`, share bar, orders, profit) and "Needs attention".

The page calls `useApi<D>(…, { keepPrevious: true })`, and shows `DashboardSkeleton` only when `firstLoad` is true.

- [ ] **Step 1: Write the failing tests.**
  - `series.test.ts`:
    - `profitChange(121900, {est_profit_kobo: 102965,…})` gives ≈ 0.1839;
    - it returns null for a previous value of 0 and for null;
    - `resample([0,10], 3)` gives `[0,5,10]`;
    - `resample([], 4)` gives `[0,0,0,0]`;
    - `resample([7], 1)` gives `[7]`;
    - `bucketLabel` gives the four formats above.
  - `MoneyChart.test.tsx`:
    - it renders an `svg` with `role="img"`, with an aria-label summarising the period's money in and out;
    - moving the pointer over point 3 (or ArrowRight ×3 after focusing) shows a tooltip with that point's label and its ₦ in, out and profit;
    - a one-point series renders with no `NaN` in any `d` attribute;
    - an all-zero series shows "No money in during this period".
  - `RollingNumber.test.tsx`: with `matchMedia` reporting reduce, it renders the final formatted value immediately after a value change. Otherwise it reaches the final value after `durationMs` with fake timers or `requestAnimationFrame`.
  - `dashboard.test.tsx`, rewriting the six existing cases to the new layout and adding:
    - the hero shows `₦121,900` and `+18.4%` (`previous.est_profit_kobo` 102965), and there's no change figure for `period=all` (`previous: null`);
    - the attention line lists "5SIM balance is low", "2 orders to review" and "1 payment to check", each a link, and it is absent when all are clear;
    - with the 5SIM balance null, the strip says "Unavailable" and the line has no low-balance item;
    - switching from 30 days to 7 days with the answer held still shows `₦121,900`, with no skeleton;
    - there's a first-load skeleton.

- [ ] **Step 2: Run them to watch them fail.**
  Run: `npm test -- lib/series components/dashboard "app/(panel)/dashboard"`
  Expected: FAIL.

- [ ] **Step 3: Implement.**
  - **Chart:**
    - SVG `viewBox` sized by `ResizeObserver` (falling back to 900×220);
    - money in is a cubic-smoothed silver-gradient line over a faded area;
    - money out is a dashed `#6b6b6b` line;
    - 3 grid lines and 5 x-labels;
    - pointer and keyboard (`tabIndex=0`, arrows) hover with a guide line and dot;
    - a visually hidden `<table>` of the points.
  - **Period change:** interpolate from `resample(old, new.length)` to the new values over 500 ms (`requestAnimationFrame`, ease-out cubic), skipped under reduced motion.

- [ ] **Step 4: Run the tests.**
  Run: `npm test`
  Expected: everything passes.

- [ ] **Step 5: Commit** with the message `feat(admin-panel): dashboard with profit headline and money chart`.

### Task 6: Settings tabs

**Files:**
- Create:
  - `admin/lib/settingsTabs.ts` (tab ids, labels, field and secret lists, and status);
  - `admin/components/settings/SettingsTabs.tsx`.
- Modify:
  - `admin/app/(panel)/settings/page.tsx`;
  - `admin/components/SettingsSection.tsx`, only if needed so a tab's fields save as one group.
- Test: `admin/lib/settingsTabs.test.ts` and `admin/app/(panel)/settings/settings.test.tsx` (existing cases adapted to open the right tab first).

**Interfaces (produces):**

```ts
export type TabId = "5sim" | "korapay" | "google-play" | "app-sign-in" | "email" | "security";
export const TABS: { id: TabId; label: string; blurb: string; secrets: string[]; fields: string[] }[];
export type TabStatus = { tone: "green" | "amber" | "grey"; text: string };
export function tabStatus(id: TabId, secrets: SecretItem[], settings: Settings, twoStep: boolean): TabStatus;
export function tabFromQuery(v: string | null): TabId; // unknown or null → "5sim"
```

The fields and secrets per tab, and the status rules, are exactly the spec's "Settings grouping" table. Status texts:

| Tab | Texts |
|---|---|
| 5SIM | "Connected" / "Key missing" |
| Korapay | "Ready" / "Key missing" when no key / "Address missing" when the key is set but `public_api_url` is empty |
| Google Play | "Ready" / "Not set up" / "Incomplete" |
| App sign-in | "Ready" / "Client IDs missing" |
| Email | "Ready" / "Not set up" / "Incomplete" |
| Security | "Two-step on" / "Two-step off" |

**Layout:**
- A tab bar with a lucide icon, the label and a status dot per tab.
- A header with an icon, the name, the blurb and a status chip.
- Each credential uses the existing `SecretRow`, and each tab's fields use one `SettingsSection` with save label `Save <Tab> settings`.
- Security renders `TwoStepSection`.
- Clicking a tab runs `router.replace("/settings?tab=<id>")`.
- The tab bar is `overflow-x: auto` on phones.

- [ ] **Step 1: Write the failing tests.**
  - `settingsTabs.test.ts`:
    - one case per status rule above, for example: Korapay with the key set and `public_api_url: ""` gives amber "Address missing";
    - Email with nothing set gives grey "Not set up";
    - Email with only `smtp-host` set gives amber "Incomplete";
    - `tabFromQuery("nope")` gives `"5sim"`.
  - `settings.test.tsx`:
    - it opens on 5SIM by default, showing the 5SIM key row and the limits fields only;
    - clicking "Korapay" calls `navState.replace("/settings?tab=korapay")` and shows the Korapay key, "Public API address" and both fees;
    - with `?tab=security` it shows "Two-step sign-in";
    - each tab button carries its status text, as an accessible name like "Korapay, Key missing";
    - "keeps what you typed through a background refresh": type into "Korapay fee (%)", then `queryClient.invalidateQueries()`, and the typed value is still there;
    - the existing cases still pass after opening the right tab.

- [ ] **Step 2: Run them to watch them fail.**
  Run: `npm test -- lib/settingsTabs "app/(panel)/settings"`
  Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run the tests.**
  Run: `npm test`
  Expected: everything passes.

- [ ] **Step 5: Commit** with the message `feat(admin-panel): settings in tabs by service with status`.

### Task 7: Verify everything and update the docs

- [ ] **Step 1:** Run `cd admin && npm run lint && npm run typecheck && npm test && npm run build`. Expected: all pass, and `out/` is built.
- [ ] **Step 2:** Run `cd backend && go vet ./... && go test ./... -count=1`. Expected: 21 packages `ok`.
- [ ] **Step 3: Visual check.** Screenshot the dashboard and settings with headless Edge against `next dev`, with the API mocked by a local stub or against the dev backend, at 1280 px and 390 px. Compare them with the mockups and fix anything that clearly differs.
- [ ] **Step 4: Docs.**
  - `admin/README.md`: one line on TanStack Query, and a line saying skeletons replace "Loading…".
  - `docs/admin-panel-decisions.md`: the rulings from this plan.
- [ ] **Step 5: Commit** with the message `docs(admin-panel): data layer and redesign notes`.
