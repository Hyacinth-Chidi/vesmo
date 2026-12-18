# The admin panel

The owner's control room at admin.vesmo.techfamz.com, in `vesmo/admin`. It
reads and changes everything through the backend's admin API
(`/admin/v1`). Running, testing and building are in
[`admin/README.md`](../../admin/README.md).

## How it's built

- **Next.js 16 (App Router), built as a static export.** `npm run build`
  writes plain files to `out/`. nginx serves them, and proxies
  `/admin/v1/` on the same host to the Go binary. There is no Node process
  in production, and no CORS, because every call goes to the same site.
- **No dynamic URLs.** A static export can't serve `/orders/123`, so detail
  pages use a query string: `/orders/view/?id=123`, read with
  `useSearchParams`.
- **In development** (`npm run dev`), Next rewrites `/admin/v1/*` to
  `VESMO_API`, so the same code works locally.
- **Styling:** Tailwind CSS 4 with the silver-on-black Vesmo look. Icons
  are `lucide-react`. The dashboard chart is hand-drawn SVG
  (`components/dashboard/MoneyChart.tsx`), with no chart library.

## Sign-in and session

- `app/login/page.tsx` signs in with email and password. If that admin has
  two-step sign-in on, the API answers `code_required` and the page asks for
  the 6-digit code from the authenticator app.
- The session token is kept in `sessionStorage` (`lib/session.ts`), so it
  belongs to that browser tab: closing the tab signs out. Sessions also end
  after 12 hours on the server.
- `lib/api.ts` sends `Authorization: Bearer <token>` on every call. Any 401
  clears the session and sends the admin back to sign-in, keeping the page
  they were on so they return to it afterwards.

## Data: one pattern for every page

- **All reads go through `useApi(path)` or `usePaged(path, key)`**
  (`lib/hooks.ts`). Both run on one TanStack Query client
  (`lib/queryClient.ts`): data is fresh for 30 seconds, refetched when the
  tab regains focus, and retried only after network or server errors.
- **Writes** call `api(path, { method, body })` directly, then invalidate
  the queries they affect.
- **Loading:** a page shows a skeleton (`components/Skeleton.tsx`) on its
  first load only. A refresh keeps the current content on screen.
- **Money** is integers, as in the API: kobo, USD4, basis points, credits.
  `lib/money.ts` formats them; never do arithmetic on formatted strings.
- **Types** for the API's JSON are in `lib/types.ts`. Keep them in step with
  the backend's handlers.

## The pages

The sidebar (`components/Shell.tsx`) lists them in this order.

| Page | Path | What the owner does there |
|---|---|---|
| Dashboard | `/` | Earnings (the markup on delivered numbers), top-ups, orders, the 5SIM balance, and a chart over a chosen period. Dollar figures carry a naira equivalent. Open alerts show at the top. |
| Orders | `/orders`, `/orders/view/?id=` | Every number sold, filterable. One order shows its SMS, its status history, and its 5SIM order. Actions: re-check with 5SIM, refund. |
| Customers | `/customers`, `/customers/view/?id=` | Accounts, balances and history. Actions: add or remove credits with a reason, block, unblock. |
| Payments | `/payments`, `/payments/view/?id=` | Korapay and Google Play payments. For Google sales, what the buyer paid and what Google pays out. Actions: re-check with the provider, reverse. |
| Support | `/support` | Customer conversations: reply, close, reopen. The sidebar shows how many are waiting. |
| Pricing | `/pricing` | The credit value (dollars per vCredit), the default markup, per-app markups, which apps are "popular", and app logos. |
| Packs | `/packs` | vCredit packs: credits, US dollar price, fixed prices in other currencies, Google Play product ID, order and visibility. For Play products it shows the lowest Play Console price that still covers Google's fee. |
| Review & alerts | `/review` | Orders flagged for a human, reconciler findings, and alerts. Each can be resolved. |
| Settings | `/settings` | Tabs (`lib/settingsTabs.ts`): 5SIM, Korapay, Currencies, Google Play, App sign-in, Email, Security. Each tab holds its provider keys and its settings. Security is where an admin turns two-step sign-in on or off. |
| Legal pages | `/legal` | Edit the terms, privacy and delete-account text in Markdown. The website and app show the latest saved version. |
| Audit log | `/audit` | Who changed what, and when. |

## Provider keys in Settings

A key is never sent back to the browser: the API returns only its last four
characters (`••••abcd`) and when it was last changed. The owner can replace or remove it. The 5SIM key has a
**Test** button (`POST /admin/v1/secrets/fivesim-api-key/test`) that checks
it against 5SIM and shows the balance. Changes take effect on the server
within 30 seconds.

## Adding a page

1. Add the folder under `app/(panel)/`. The `(panel)` group wraps it in the
   sidebar shell and the sign-in check.
2. Read data with `useApi` or `usePaged`; show `Skeleton` while loading.
3. Add the route to `NAV` in `components/Shell.tsx`.
4. Add a test next to it (Vitest with Testing Library; `fetch` is stubbed).
   `npm test` also checks the static export builds.
