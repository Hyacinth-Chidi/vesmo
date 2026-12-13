# Vesmo website (vesmo.techfamz.com)

The public site: the home page, and the Terms, Privacy and Delete account
pages the app links to. A static Next.js export in the app's dark style.

## Pages

| Path | What |
|---|---|
| `/` | Home: what Vesmo does, how it works, live packs and popular apps, questions |
| `/terms/`, `/privacy/`, `/delete-account/` | Legal pages. **The text is edited in the admin panel** (Legal pages); the site loads the latest saved version |
| `404` | "This page doesn't exist" |

## Data it reads

All same-origin, `GET` only — nginx proxies these to the Go binary
(`deploy/nginx/vesmo-landing.conf`):

- `/v1/packs` — vCredit packs and naira prices
- `/v1/catalog/services?popular=1` — popular apps and their from-prices
- `/v1/logos/{slug}` — app logo tiles
- `/v1/legal/{terms|privacy|delete-account}` — legal page text (Markdown)

If the API is down, the home page leaves out the live blocks and legal pages
point to support@techfamz.com.

## Develop

```sh
npm install
npm run dev          # http://localhost:3100, proxies /v1 to VESMO_API (default http://127.0.0.1:8080)
npm test             # Vitest (scripts/vitest.mjs fixes the Windows drive-letter case)
npm run typecheck
npm run lint
```

## Build and check

```sh
npm run build              # → out/
node scripts/serve.mjs     # http://localhost:3300 — serves out/ and proxies the four API paths, like nginx
```

Set `NEXT_PUBLIC_PLAY_URL` at build time once the Google Play listing exists;
until then the button reads "Coming soon on Google Play".

Fonts are self-hosted from the app (`public/fonts`, OFL). No third-party
scripts, trackers or font CDNs.
