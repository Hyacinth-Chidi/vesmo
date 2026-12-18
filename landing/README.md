# Vesmo website (vesmo.techfamz.com)

The website and the shop. Visitors read the landing page and one page per
app and per country; customers sign in and buy numbers, top up, talk to
support and manage their account, all on this site. A static Next.js export
in the app's dark style.

How it works inside (data, sign-in, payments):
[`docs/how-it-works/website.md`](../docs/how-it-works/website.md).

## Pages

| Path | What |
|---|---|
| `/` | Landing page for visitors; the buy panel and Your numbers for signed-in customers |
| `/virtual-number/{app or country}/` | One page per app and per country with numbers in stock, built from the catalog (prices as of the last build) |
| `/numbers/`, `/wallet/`, `/support/`, `/account/` | Signed-in pages (not indexed by search engines) |
| `/terms/`, `/privacy/`, `/delete-account/` | Legal pages. **The text is edited in the admin panel** (Legal pages); the site loads the latest saved version |
| `/sitemap.xml`, `/robots.txt` | For search engines |
| `404` | "This page doesn't exist" |

Hand-written text for the top 20 apps' pages is in `content/apps.ts`; every
other app page uses the template in `components/seo/AppPageView.tsx`.

## Data

- **At build time** the site reads the catalog from `VESMO_CATALOG_FILE`
  (a JSON file) when set, otherwise from `$VESMO_API/v1/catalog/export`
  (`VESMO_API` defaults to `https://api.vesmo.techfamz.com`). The tests use
  `test/fixtures/catalog.json`.
- **In the browser** everything goes to `/v1/` on the same origin; nginx
  proxies it to the Go binary (`deploy/nginx/vesmo-landing.conf`). Sign-in
  keeps one HttpOnly cookie, `vesmo_refresh`, for 30 days since last use.

## Develop

```sh
npm install
npm run dev          # http://localhost:3100, proxies /v1 to VESMO_API (default http://127.0.0.1:8080)
```

To sign in locally, set the admin panel's Settings → App sign-in → **Website
address** to `http://localhost:3100` on your local backend: website sign-ins
only work from that address.

```sh
npm test             # Vitest (scripts/vitest.mjs fixes the Windows drive-letter case)
npm run typecheck
npm run lint
```

## Build and check

```sh
VESMO_CATALOG_FILE=test/fixtures/catalog.json npm run build   # → out/, then scripts/check-build.mjs
node scripts/serve.mjs     # http://localhost:3300 — serves out/ and proxies /v1/ like nginx
```

Set `NEXT_PUBLIC_PLAY_URL` at build time once the Google Play listing exists;
until then the button reads "Coming soon on Google Play".

Fonts are self-hosted from the app (`public/fonts`, OFL). No trackers or
font CDNs. The only third-party scripts are Google's sign-in button and
Korapay's checkout pop-up; the security policy in
`deploy/nginx/vesmo-landing.conf` lists their hosts.
