# Admin panel: data layer, skeletons, dashboard and settings redesign

Approved approaches on 2026-12-14. Mockups, in
`.superpowers/brainstorm/2414-1797252087/content/`:

- `dashboard-v2.html`: option **A**, "Headline and big chart", picked.
- `settings-layouts.html`: option **A**, "Tabs across the top", picked, with
  the sidebar icons.

## Why

The owner finds the admin panel unprofessional:

- **Dashboard.** Seven equal tiles with no hierarchy and no chart. The page
  jumps to "Loading…" whenever the period changes.
- **Settings.** Credentials, payment fields, limits and two-step sign-in are
  stacked on one page with no grouping.
- **Data.** Every visit to a page reloads it from scratch, and there are no
  skeletons.

They want a smooth, designer-made panel in the Vesmo style (style A silver,
iOS-like motion, no boxy containers), with charts.

## Goals

1. **TanStack Query** behind all admin data, giving caching, background
   refresh and retries.
2. **Skeletons** shaped like each page's real content, replacing every
   "Loading…".
3. **Dashboard A.**
   - Profit leads, as large silver figures with the change against the
     previous period.
   - Money in and money out sit beside it.
   - One wide chart shows money in (silver line and fill) against money out
     (dashed grey line), with a hover tooltip.
   - Below the chart, a hairline strip (no boxes) shows the 5SIM balance,
     credits customers hold, active orders and the success rate.
   - Two columns: best services (app logo, share bar, orders, profit) and
     "Needs attention" (alerts, orders to review, payments to check).
   - A slim amber line at the top lists what needs the owner, only when
     something does. Its items all come from data the dashboard already
     has:
     - the 5SIM balance below `low_balance_usd4`;
     - open alerts;
     - orders to review (`review_queue`);
     - things to check (`open_reconcile`).

     Each item links to its page.
   - On a phone it stacks as in the mockup.
4. **Settings A.**
   - Tabs: **5SIM · Korapay · Google Play · App sign-in · Email · Security**.
     Each tab has a status dot (green ready, amber something missing, grey
     off) and a header with a status chip.
   - One service per tab, one Save per tab for its fields.
   - The tab is kept in the URL (`?tab=korapay`), so reload and back work.
   - On a phone, the tabs scroll sideways.
5. **Sidebar icons** (lucide) on every menu item, on desktop and in the phone
   menu.
6. **Smooth.**
   - Switching period keeps the old figures on screen until the new ones
     arrive, then the figures roll to their new values and the chart line
     eases into its new shape.
   - All motion is skipped under `prefers-reduced-motion`.

## Non-goals

- No change to any admin action's behaviour or API, other than adding the
  dashboard series.
- No restyle of the list and detail pages beyond skeletons and icons.
- No chart library, and no charts on pages other than the dashboard.

## Anti-goals

- **No template look.** No identical shadowed card grids, no ALL-CAPS
  labels, no "→" buttons.
- **Visible state.** Nothing may flash blank or jump on refetch.
- **No data surprises.** Background refresh must never overwrite a form the
  owner is editing.

## Settings grouping

Fields are unchanged and only regrouped:

| Tab | Credentials | Settings fields |
|---|---|---|
| **5SIM** | `fivesim-api-key` (with "Test connection") | `low_balance_usd4`, `max_active_orders`, `cancel_limit_per_hour` |
| **Korapay** | `korapay-secret-key` | `public_api_url`, `korapay_fee_bp`, `google_external_fee_bp` |
| **Google Play** | `google-play-service-account` | `play_package_name`, `play_fee_bp`, `rtdn_audience`, `rtdn_service_account` |
| **App sign-in** | `google-client-ids`, `firebase-service-account` | — |
| **Email** | `smtp-host`, `smtp-user`, `smtp-pass`, `smtp-from` | `owner_alert_email` |
| **Security** | — | two-step sign-in (the existing `TwoStepSection`) |

**Tab status:**

- **5SIM:** green when the key is set; amber "Key missing" otherwise.
- **Korapay:** green when the key and `public_api_url` are set; amber
  otherwise.
- **Google Play:**
  - green when the service account, package name and both notification
    fields are set;
  - grey "Not set up" when none are set;
  - amber otherwise.
- **App sign-in:** green when the client IDs are set; amber otherwise.
- **Email:**
  - green when all four SMTP values and the alert email are set;
  - grey when none are set;
  - amber otherwise.
- **Security:** green "Two-step on" or grey "Two-step off".

## Dashboard data (backend)

`GET /admin/v1/dashboard?period=…` keeps every field it has today, and adds:

```json
"series": { "bucket": "hour|day|week|month",
            "points": [{ "at": "2026-12-07T00:00:00+01:00",
                         "cash_in_kobo": 0, "cash_out_kobo": 0, "est_profit_kobo": 0 }] },
"previous": { "cash_in_kobo": 0, "cash_out_kobo": 0, "est_profit_kobo": 0 }
```

**Buckets** are in Lagos time (the existing `wat` location), and include
empty buckets with zeros, so the line has no gaps.

| Period | Bucket | Points |
|---|---|---|
| `today` | hour | 24 |
| `7d` | day | 7 |
| `30d` | day | 30 |
| `all` | week (history under a year) or month | as many as the history needs |

**Each bucket** uses the same definitions as the totals:

- Money in comes from succeeded payments, by `settled_at`, net of fees.
- Money out and profit come from completed orders, by `created_at`.

**`previous`** has the same three totals for the window of equal length just
before `from`. It is `null` for `all`, and then no change figure is shown.

**Change figure:**

- Profit only: `(cur − prev) / |prev|`.
- Hidden when `prev` is 0.
- Green when up, muted red when down.

## How it's built (decided)

**Data layer.**

- `@tanstack/react-query` v5, with one `QueryClient` for the panel.
- `useApi(path, { keepPrevious? })` and `usePaged(…)` keep their names and
  return shapes, rebuilt on `useQuery` and `useInfiniteQuery`.
  - Query key: `["api", path]`.
  - `keepPrevious` (`placeholderData: keepPreviousData`) is used only by the
    dashboard. Every other page keeps today's rule that a different path never
    shows the previous path's data.
- **Retries:** at most 2, and only for network errors and 5xx. Never for 4xx,
  because a 401 already signs the panel out.
- **Refresh:** refetch on window focus. `staleTime` is 30 s.
- **Saves** keep calling `reload()`. Settings saves also refresh `/settings`
  and `/secrets`.
- **Forms** keep their local state, initialised once, so a background refetch
  never resets what the owner is typing.

**Skeletons.**

- A `Skeleton` primitive: a rounded block with a slow silver shimmer, and a
  static block under reduced motion.
- Page shapes:
  - dashboard;
  - list rows (`ListView`);
  - detail pages;
  - settings tab;
  - legal editor.
- Each page shows its skeleton only on the first load. Refetches keep the
  current content.

**Chart.**

- One hand-built SVG component, `MoneyChart`:
  - a smooth area with a silver line for money in;
  - a dashed line for money out;
  - grid lines and date labels;
  - a pointer-and-keyboard hover guide with a tooltip (date, in, out,
    profit).
- It keeps an accessible summary, and a hidden table of the points for
  screen readers.
- When the period changes, the old points are resampled to the new count and
  interpolated over about 500 ms with an ease-out.

**Rolling figures.** A `RollingNumber` animates from the old value to the new
over about 600 ms with a spring-like ease, using the existing formatters.

**Icons.** The `lucide-react` package, with exact version pins like the panel's
other new dependencies.

**Fonts and colours.** The existing tokens: silver gradient, Archivo wide for
figures, Hanken Grotesk for text.

## Constraints

- Static export (`next build` to `out/`), served by nginx. No server
  components, no new runtime outside the browser.
- All 126 existing tests stay green. New behaviour gets its own tests:
  - series and previous totals (Go);
  - the data hooks' retry, keep-previous and no-previous rules;
  - the settings tab status and URL tab;
  - the chart's tooltip;
  - skeletons on first load only.
- Phone widths down to 360 px, desktop from 1024 px.
- Bundle: only `@tanstack/react-query` and `lucide-react` are added.

## Left to the builder

- Exact skeleton shapes per page, as long as they follow the real layout.
- Chart padding, tick count and tooltip placement near the edges.
- Copy for empty states, for example "No money in during this period" on the
  chart.
