# Landing site and admin restyle — design

Approved by the owner on 2026-12-10 ("good proceed") from the mockup
`.superpowers/brainstorm/8963-1796908188/content/landing-admin.html`.

## Intent

Vesmo needs a public home at **vesmo.techfamz.com**: it explains the product,
shows real prices, and hosts the pages Google Play and the app require —
**/terms**, **/privacy** (the app's Account tab already links to both) and
**/delete-account** (Google Play requires a web way to ask for account
deletion for apps with sign-up). The admin panel and the site must look like
the app: one brand across all three.

## Goals

- A landing page in the app's dark style that shows the product in seconds:
  the brushed-silver SIM card with a WhatsApp code arriving digit by digit
  (the page's single animation; respects reduced motion).
- Real data: packs (`GET /v1/packs`) and popular apps with their from-prices
  (`GET /v1/catalog/services?popular=1`) and logos (`GET /v1/logos/{slug}`),
  fetched same-origin through nginx. The page still reads well if the API is
  down (those blocks hide; no error walls).
- Terms, Privacy and Delete account pages in one reading layout (contents
  list on wide screens), drafted from what Vesmo really does. **The owner
  edits all three in the admin panel with a text editor** (owner, 2026-12-10):
  the site always shows the latest saved text.
- The admin panel restyled to the app's tokens and fonts, with the V coin on
  vCredit amounts and app logos in order tables. No admin behaviour changes.

## Non-goals

- In-app or API account deletion (needed before Play submission — separate
  work; the page explains how to ask by email for now).
- Play Store listing, app icon, deployment/TLS (Plan 4).
- Final legal wording: drafts are marked for the owner and a lawyer.

## Anti-goals

- Template look: no ALL-CAPS eyebrows, no "→" buttons, no identical
  shadowed card grids, no stock illustrations.
- Any third-party script, tracker or font CDN on the public site.

## Constraints

- Colours: black `#000`, panel `#161616`, raised `#1E1E1E`, line `#2A2A2A`,
  text `#F5F5F5`, muted `#8A8A8A`, faint `#5C5C5C`, success `#3DD68C`,
  danger `#E5484D`, warning `#F5A524`; silver gradient
  `#CFCFCF → #F4F4F4 → #BDBDBD → #E8E8E8`, ink `#141414`.
- Fonts: Hanken Grotesk (UI) and Archivo wide (numbers, codes), self-hosted
  from the app's variable TTFs with their OFL files.
- Copy says vCredits with the V coin; naira only for pack prices.
- Google Play button reads "Coming soon on Google Play" until a store URL is
  set in the site config.
- Legal text is stored by the backend as Markdown (no raw HTML is ever
  rendered). Defaults ship with the backend; the owner replaces the
  "[registered business name]" / "[business address]" placeholders in the
  editor. Every save is audited and sets "Last updated".

Legal editing approaches considered: a WYSIWYG editor storing HTML (familiar,
but stored HTML must be sanitised everywhere it is shown) versus a toolbar
Markdown editor with live preview (chosen: same feel of buttons, but the text
can never carry scripts or styles).

## Approaches considered

1. **Static Next.js export in `landing/`, same stack as `admin/`** — chosen:
   same tooling, tests and nginx pattern the project already runs; static
   files, fast, no server.
2. Hand-written HTML/CSS files — fewer dependencies, but no component reuse
   or tests, and legal pages would duplicate layout.
3. Pages served by the Go binary — mixes marketing into the API and couples
   deploys.

## Decided

- Routes: `/`, `/terms/`, `/privacy/`, `/delete-account/`, `404`.
- Legal API: `GET /v1/legal/{terms|privacy|delete-account}` →
  `{doc, title, body, updated_at}` (saved row, else the shipped default);
  `GET /admin/v1/legal`, `PUT /admin/v1/legal/{doc}` `{title, body}`
  (body ≤ 100 KB, audited `legal.update`).
- Admin "Legal pages" screen: a tab per document, a Markdown editor with a
  toolbar (Heading, Bold, Italic, List, Link) and a live preview, Save.
- Rendering on both sides with `react-markdown` (raw HTML disabled); the
  site builds its contents list from the `##` headings.
- nginx for `vesmo.techfamz.com` serves `landing/out` and proxies only
  `GET /v1/packs`, `/v1/catalog/services`, `/v1/logos/`, `/v1/legal/` to the Go binary;
  the admin host also proxies `/v1/logos/` so tables can use `<img>`.
- Admin: swap tokens and fonts in `globals.css`, pill buttons, dark inputs,
  dark status badges; a `VCoin` component; `AppLogo` (`<img src=/v1/logos/…>`
  with letter fallback) in order lists.

## Left to the builder

- Exact section spacing, FAQ answers, legal section wording within the facts
  above; how the hero degrades on narrow screens.
