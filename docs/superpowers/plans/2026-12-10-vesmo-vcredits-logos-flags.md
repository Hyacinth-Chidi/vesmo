# vCredits, app logos and country flags — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans (owner: native, no subagents). Steps use checkbox (`- [ ]`) syntax.

**Goal:** Customers see their balance and prices in **vCredits** with a silver **V** coin, every app with its real logo where one exists, and every country with its flag.

**Architecture:** The app renames credits in copy and draws a `VCoin` widget next to amounts. Flags come from the bundled `country_flags` package using the ISO code the API already returns. Logos come from one backend endpoint, `GET /v1/logos/{slug}`: an admin-uploaded image if there is one, otherwise a Simple Icons logo drawn by the backend as a ready-made tile (brand colour on a dark tint), otherwise 404. The app fetches that endpoint through `VesmoApi.logo(slug)`, caches results in memory, and falls back to today's letter tile. The admin panel gets upload/remove on the Pricing page's service list.

**Tech Stack:** Flutter (`flutter_svg` ^2.5.1, `country_flags` ^4.1.2), Go (embed, new migration), Next.js admin.

**Spec:** owner decisions 2026-12-10 (conversation): name "vCredits", symbol V shown as the silver coin (mockup option A, `.superpowers/brainstorm/8963-1796908188/content/vcredits-logos-flags.html`); logos = Simple Icons (CC0) + letter tile + admin uploads; flags bundled. Base spec §11 still governs everything else.

## Global Constraints

- Customer copy says "vCredits" (singular "vCredit"); the V coin replaces the word next to bare prices. API field names stay `credits` (no API break).
- Coin look: brushed-silver gradient `#CFCFCF → #F4F4F4 → #BDBDBD → #E8E8E8` (the SIM card's), ink `#141414`, Archivo wide extra-bold "V".
- Simple Icons 16.40.0, CC0-1.0; ship its DISCLAIMER (logos are trademarks of their owners). Never hotlink 5SIM images.
- Uploads: PNG, WebP or SVG, at most 256 KB, owner-only via admin API, audited. An upload overrides the bundled logo for that slug.
- Logo tiles near-black brands (luminance < 0.25) draw in `#F5F5F5` so they stay visible on black.

## Review Focus

1. A slug with no logo must cost one 404 per app session, not one per rebuild — the app caches misses.
2. An uploaded SVG is rendered as an image only (admin `<img>`, Flutter `SvgPicture`) — never inlined into HTML.
3. Wrong uploads: a PNG named `.svg`, a 5 MB file, text pretending to be an image → 400 with a plain message.
4. Countries whose ISO is empty or unknown (5SIM has a few) show a neutral circle, never an error.
5. Amounts of 1 read "1 vCredit"; negative ledger amounts keep the minus sign before the V.

---

### Task 1: vCredits and the V coin in the app
**Files:** `app/lib/format.dart`, `app/lib/ui/widgets/v_coin.dart` (new), every screen that shows credits, their tests.
- Produces: `formatCredits(int) → "1,240 vCredits" / "1 vCredit"`; `formatSigned` unchanged (`+500`); `VCoin({double size})`; `VAmount(int amount, {double size, TextStyle? style})` = coin + grouped number.
- Tests: format (`1 vCredit`, `1,240 vCredits`); home balance shows `VCoin` + `1,240` + `vCredits`; service rows and home rows show `VCoin` + price; confirm sheet "Buy for 302 vCredits", "You need 302 more vCredits"; wallet "Buy vCredits", packs `V 500`, ledger "vCredits bought"; order screen refunded copy.
- Commit: `feat(app): vCredits with the silver V coin`

### Task 2: Country flags
**Files:** `app/lib/ui/widgets/flag.dart` (new), `service_screen.dart`, `test/service_test.dart`.
- Produces: `Flag(iso, {size = 28})` — circular `CountryFlag.fromCountryCode`, neutral circle when iso is empty/unknown.
- Tests: `countryRowsShowFlags` (a `Flag` with iso `us` in the USA row), `missingIsoShowsNeutralCircle`.
- Commit: `feat(app): round country flags`

### Task 3: Backend logos
**Files:** `backend/internal/logos/` (new: `logos.go`, `simpleicons.json.gz`, `gen/main.go`, `LICENSE-simple-icons.md`), migration `00010_service_logos.sql`, `httpapi/catalog.go` (endpoint), `httpapi/admin.go` (upload/remove + logo source in admin services), customer copy "credits" → "vCredits" in `server.go`.
- Produces: `GET /v1/logos/{slug}` → 200 `image/svg+xml|image/png|image/webp` with `Cache-Control: public, max-age=3600`, or 404 `no_logo`; `PUT /admin/v1/services/{slug}/logo` (raw body, Content-Type = image type) → `{logo_source:"upload"}`; `DELETE` → back to bundled; admin services rows gain `logo_source: "upload"|"bundled"|null`.
- Matching: normalise (lowercase alnum) the 5SIM slug, the name, the name without "(…)", and the text inside "(…)" against Simple Icons slug, title and aliases; small alias table for known 5SIM spellings.
- Tests: bundled match (whatsapp → svg containing `#25D366`), dark brand drawn light (x → `#F5F5F5`), no match → 404, upload overrides and delete restores, bad type/size/magic → 400, audit row written, admin list logo_source.
- Commit: `feat(backend): app logos from Simple Icons with admin uploads`

### Task 4: Admin logo upload
**Files:** `admin/app/(panel)/pricing/page.tsx` (service list rows), `admin/lib/api.ts`, tests.
- Produces: each service row shows its logo (or "No logo"), an "Upload logo" file button (PNG/WebP/SVG ≤ 256 KB, checked before sending) and "Remove upload" when the source is an upload.
- Tests: upload sends PUT with the file and its type; too-large file shows the error without sending; remove sends DELETE.
- Commit: `feat(admin): upload and remove app logos`

### Task 5: Logos in the app
**Files:** `app/lib/api/*` (`logo(slug) → Future<Logo?>`, `Logo{bytes, isSvg}`), `app/lib/state/logos.dart` (in-memory cache incl. misses), `service_avatar.dart`, fake API, tests.
- Tests: http client maps 200 svg/png and 404 → null; avatar shows `SvgPicture` for svg, `Image` for png, letter tile for null; a miss is fetched once across rebuilds.
- Commit: `feat(app): real app logos with letter-tile fallback`

### Task 6: On the owner's phone
- Build debug APK with `VESMO_API=http://<PC LAN IP>:8080` (backend `HTTP_ADDR=0.0.0.0:8080` for the session), install over USB (`adb`), walk home/service/wallet/orders, screenshots to the workspace. Run all suites. Commit nothing new unless fixes.
