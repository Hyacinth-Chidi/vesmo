# Landing site and admin restyle — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans (owner: native, no subagents). Steps use checkbox (`- [ ]`) syntax.

**Goal:** vesmo.techfamz.com (home, terms, privacy, delete account) and the admin panel in the app's dark style.

**Architecture:** `landing/` is a static Next.js export built like `admin/` (same versions, Tailwind 4, Vitest via `scripts/vitest.mjs`). It fetches packs, popular apps and logos same-origin (nginx proxies three public API paths; Next proxies them in dev). The admin panel keeps its screens and swaps tokens, fonts and a few components.

**Tech Stack:** Next.js 16.5.1 static export, React 19.3, Tailwind 4.3, Vitest 5, Testing Library.

**Spec:** `docs/superpowers/specs/2026-12-10-landing-and-admin-restyle-design.md`

## Global Constraints

- Tokens exactly as the spec's Constraints list; fonts self-hosted from `app/assets/fonts` (variable TTFs + OFL files) — no font or script CDNs.
- Customer copy: vCredits + V coin; naira only on pack prices. No ALL-CAPS eyebrows, no "→" in buttons, no "A · B" meta strings.
- One animation: hero code digits (reduced motion → static).
- Legal text comes from the backend (owner-edited Markdown, raw HTML never rendered).
- Support email `support@techfamz.com`; operator "Techfamz".

## Review Focus

1. API down or slow: packs/popular blocks hide or show a quiet fallback; the page never shows an error wall or layout jump.
2. Narrow phones (360 px): hero stacks, no horizontal scroll, SIM card and code card don't overlap the text.
3. Keyboard and screen readers: nav, FAQ (`<details>`), contents links focusable with visible focus; coin has an accessible name.
4. Legal text with odd Markdown (very long lines, nested lists, a pasted HTML table) stays readable and never renders HTML; a legal page with the API down shows the support email.
5. Store link unset vs set: "Coming soon" is not a link; when set it opens the Play listing.
6. Admin: existing 106 tests stay green; dark inputs/selects remain readable (contrast) and ConfirmAction dialogs keep their focus behaviour.

---

### Task 1: Landing scaffold and home page
**Files:** `landing/` (package.json, next.config.ts, tsconfig, eslint, vitest config/setup, `scripts/vitest.mjs`, `app/globals.css`, `app/layout.tsx`, `app/page.tsx`, `app/fonts/*`, `components/{SiteNav,SiteFooter,VCoin,PlayButton,Hero}.tsx`, `lib/site.ts`), tests.
- Produces: `site` config `{ operator, supportEmail, playUrl? }`; `VCoin({size})`; `PlayButton()`.
- Tests: home shows "A number for every app that needs to text you."; Play button text "Coming soon" and not a link when `playUrl` unset, a link to it when set; footer links Terms `/terms/`, Privacy `/privacy/`, Delete account `/delete-account/`, `mailto:support@techfamz.com`; steps "Pick the app", "Choose a country", "Copy the code".
- Commit: `feat(landing): home page in the app's style`

### Task 2: Live packs and popular apps
**Files:** `landing/lib/api.ts`, `landing/components/{Packs,PopularApps,AppLogo}.tsx`, tests (+ `test/mockFetch.ts`).
- Produces: `getPacks()`, `getPopular()` (same-origin `/v1/...`), `AppLogo({slug,name})` = `<img src="/v1/logos/{slug}">` with letter tile on error.
- Tests: packs render "V 500"-style amounts with "₦3,000"; popular apps render names, logos (img src) and from-prices with the coin; fetch failure hides the blocks without error text; "from V {min}" uses the cheapest popular price.
- Commit: `feat(landing): live packs and popular apps`

### Task 3: Legal documents in the backend
**Files:** `backend/internal/legal/` (`legal.go`, `defaults/{terms,privacy,delete-account}.md`), migration `00011_legal_docs.sql`, `httpapi/legal.go` + test.
- Produces: `GET /v1/legal/{doc}` → `{doc,title,body,updated_at}` (row or shipped default; unknown doc → 404); `GET /admin/v1/legal` → `{docs:[…]}`; `PUT /admin/v1/legal/{doc}` `{title,body}` → saved doc; audited `legal.update`.
- Default content facts: data = email, name, password hash, Google sign-in id, balance/ledger, orders (number, app, country, SMS text), Korapay references (no card data), push tokens; IPs only for rate limits (memory) and admin audit; processors 5SIM (numbers; no personal data sent), Korapay, email provider, Google; vCredits not exchangeable for money; refunds as vCredits; NDPA 2023 rights; 18+; placeholders "[registered business name]" and "[business address]".
- Tests: default served before any save; save then GET returns it with a newer updated_at; unknown doc 404; empty title/body or body over 100 KB → 400; non-admin 401; audit written.
- Commit: `feat(backend): editable legal documents`

### Task 4: Legal pages on the site
**Files:** `landing/components/LegalPage.tsx`, `landing/app/{terms,privacy,delete-account}/page.tsx`, tests.
- Produces: `LegalPage({doc})` fetches `/v1/legal/{doc}`, renders Markdown (react-markdown, no raw HTML) with a contents list from `##` headings and "Last updated {date}".
- Tests: renders title, body headings and contents links; raw `<script>` in the body is shown as text, not run; API failure shows "This page couldn't load. Email support@techfamz.com." 
- Commit: `feat(landing): terms, privacy and delete-account pages`

### Task 5: Admin legal editor
**Files:** `admin/app/(panel)/legal/page.tsx`, `admin/components/MarkdownEditor.tsx`, Shell nav item "Legal pages", tests.
- Produces: tabs Terms / Privacy / Delete account; title input; textarea with toolbar buttons (Heading, Bold, Italic, List, Link) that wrap the selection; live preview; Save (PUT) with "Saved." / error; unsaved-changes warning when switching tabs.
- Tests: loads docs; Bold wraps the selected text in `**`; Save sends `{title, body}` to `/admin/v1/legal/privacy`; preview shows a heading typed as `## Data`.
- Commit: `feat(admin): edit legal pages with a text editor`

### Task 6: Admin restyle
**Files:** `admin/app/globals.css`, `admin/app/layout.tsx`, `admin/app/fonts/*`, `admin/components/{Shell,ui,VCoin,AppLogo}.tsx`, order list/detail pages, tests.
- Produces: dark tokens; `.btn-primary` white pill; `VCoin`; `AppLogo` in Orders list rows.
- Tests: all existing pass; orders list row has `img[src="/v1/logos/whatsapp"]`; a vCredit amount renders the coin (`aria-label="vCredits"`).
- Commit: `feat(admin): the app's dark style, V coin and app logos`

### Task 7: Serve, check, document
**Files:** `docs/deploy/nginx-landing.conf` (proxies /v1/packs, /v1/catalog/services, /v1/logos/, /v1/legal/), `docs/deploy/nginx-admin.conf` (+ `/v1/logos/`), `landing/README.md`, `landing/scripts/serve.mjs` (static + /v1 proxy for local checks).
- Steps: build both; serve with the local backend; headless screenshots at 1280 and 360 widths of home, terms, admin dashboard/orders; fix what looks wrong; all suites green.
- Commit: `feat(landing): nginx config, README and verified build`
