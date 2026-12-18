# The website

vesmo.techfamz.com, in `vesmo/landing`. It does two jobs:

1. **A landing site** that search engines can find. It has a homepage plus
   one page per app and per country ("Virtual number for WhatsApp", "Virtual
   numbers in Kenya"), all generated from the catalogue.
2. **A web shop.** Signed-in customers can do everything the app does:
   - buy numbers and watch codes arrive;
   - top up with Korapay;
   - talk to support;
   - manage their account.

Google Play is never offered on the website. Running, testing and building
are in [`landing/README.md`](../../landing/README.md).

## How it's built

- **Next.js 16, built as a static export** to `out/`, served by nginx. No
  Node server in production.
- **Two kinds of data:**
  - **Built in at build time:** the app and country pages, the sitemap, and
    `apps.json` (every app, for the buy panel's "All apps" list). They are
    generated from `GET /v1/catalog/export` (or the file in
    `VESMO_CATALOG_FILE`). CI rebuilds the site **every day at 04:23 UTC**,
    so prices and stock on those pages are at most a day old.
  - **Fetched in the browser:** everything signed-in, live prices in the buy
    panel, packs in the visitor's currency. These go to `/v1/...` on the same
    site, and nginx proxies them to the API. No CORS.
- **Phone and desktop look different on purpose.**
  - **Visitors:** a normal landing page on a desktop (`DeskHero` and the
    sections in `components/landing/`), and a separate phone layout
    (`PhoneLanding`).
  - **Signed-in customers:** every page sits in `AppFrame`
    (`components/app/`). On a desktop that is a header with the balance and
    avatar, the buy panel on the left and the page on the right. On a phone
    it looks like the app, with its bottom menu.

## Folders

| Path | What |
|---|---|
| `app/page.tsx` | Homepage: the landing sections for visitors; the buy panel and "Your numbers" for signed-in customers |
| `app/virtual-number/[slug]/page.tsx` | App and country pages. `generateStaticParams` lists every page at build time; unknown addresses are 404s. |
| `app/numbers`, `wallet`, `support`, `account` | Signed-in pages, marked `noindex` |
| `app/terms`, `privacy`, `delete-account` | Legal pages. The text comes from `GET /v1/legal/{doc}`, edited in the admin panel. |
| `app/sitemap.ts`, `robots.ts`, `apps.json/route.ts` | Generated at build time |
| `components/landing/` | Homepage sections: hero, how it works, packs, FAQ, use cases, Android app |
| `components/seo/` | App and country page templates, breadcrumbs, structured data (JSON-LD) |
| `components/shop/` | The buy panel and its purchase logic (`useBuy.ts`) |
| `components/app/` | Signed-in views: numbers, wallet, support, account, avatar menu, phone tab bar |
| `components/sheets/` | Sign-in, create account, verify email, reset password, Google button |
| `content/apps.ts` | Hand-written text for the top 20 apps' pages; the rest use the template |
| `lib/client.ts` | The signed-in API client |
| `lib/session.tsx` | Who is signed in, for the whole page |
| `lib/korapay.ts` | Loads and opens Korapay's pop-up |
| `lib/catalog.ts`, `lib/seo.ts` | Turning the catalogue export into pages and their titles and descriptions |
| `lib/currency.ts`, `lib/priceCountry.ts` | Which currency to show, and formatting it |

## Signing in on the website

The website keeps its session differently from the app (`lib/client.ts`):

- The **refresh token is an HttpOnly cookie**, `vesmo_refresh`, set by the
  API. Page scripts can't read it, so a script injected into the page can't
  steal it. It lasts 30 days since last use.
- The **access token lives only in memory**, in one module.
- Every call carries `X-Vesmo-Client: web`, which tells the API to use the
  cookie and the 30-day lifetime.
- `localStorage` holds only a "signed in" hint. A small script in `<head>`
  (`HINT_SCRIPT`) reads it before the page paints, so a signed-in visitor
  never sees signed-out buttons flash. Pages for visitors who have no hint
  don't call the API at all.
- **Google sign-in** uses Google's own button script. The client ID comes
  from `GET /v1/web-config`. With no client ID set, the button doesn't show.
- The API accepts website sign-in renewals only from the website address set
  in the admin panel (Settings → App sign-in). Locally that is
  `http://localhost:3100`.

## Paying on the website

Korapay only. `lib/korapay.ts` loads Korapay's checkout script the first time
it's needed and opens Korapay's pop-up on the same page:

1. `POST /v1/payments/korapay` starts the payment and returns what the pop-up
   needs.
2. The customer pays in the pop-up.
3. When the pop-up reports success, or closes, the page calls
   `POST /v1/payments/{id}/check`, and the wallet shows the result.

The backend credits only after confirming the charge with Korapay itself (see
[flows.md](flows.md#7-buying-vcredits-with-korapay)).

## Security headers

The content security policy is in `deploy/nginx/vesmo-landing.conf`, not in
the Next.js code. It allows only:

- the site itself, for scripts, styles and fonts (fonts are self-hosted);
- Google's sign-in hosts;
- Korapay's checkout hosts.

There are no trackers and no font CDNs. **If you add a third-party script,
add its hosts to that policy**, or the browser will block it.

## Tests

`npm test` runs Vitest with Testing Library. API calls are stubbed with
`mockFetch`, and the catalogue comes from `test/fixtures/catalog.json`.
`npm run build` followed by `scripts/check-build.mjs` checks the export has
every page it should.
