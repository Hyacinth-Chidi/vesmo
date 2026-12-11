# Landing site, legal editor and admin restyle — decisions

Rulings taken on the owner's behalf while executing [the plan](superpowers/plans/2026-12-10-landing-and-admin-restyle.md), each with its cost if wrong, plus deferred minors. Final review: self-review (no subagents, by owner rule).

## Rulings

- Ruling: legal text stored as Markdown edited with a toolbar editor + preview, rendered with react-markdown (no raw HTML) — owner asked for a text editor; Markdown cannot carry scripts — cost if wrong: owner wants richer formatting (tables/colours) later.
- Task 1: Ruling: AppLogo and Flag built in Task 1 (the steps section shows logos and two flags); flags are two hand-drawn SVGs (UK, Nigeria) instead of a flag library — the site needs only those two — cost if wrong: add a flag set later.
- Task 1: Ruling: copy says "card or bank transfer through Korapay" (mockup said USSD) — USSD support not confirmed — none.
- Task 1: Ruling: tests set __NEXT_TRAILING_SLASH to mirror next.config's trailingSlash so Link hrefs are checked as built ("/terms/") — none.
- Task 1: Ruling: facts row keeps "1,600+ apps / 150+ countries" as static copy — matches the live catalogue today (1,655 services) — cost if wrong: stale numbers if 5SIM shrinks; make live later.
- Task 2: Ruling: the prices section is one client component that fetches packs and the popular list (top 5 in stock) and shows "Popular apps from V {cheapest}" plus a note that packs are bought in the app's Wallet — the site sells nothing itself — none.
- Task 3: Ruling: privacy draft states IPs sit in web-server access logs for up to 14 days — Plan 4 must configure nginx logrotate to keep ≤14 days — cost if wrong: the policy overstates deletion.
- Task 3: Ruling: FOUND BUG (from the logos plan): the global 64 KB request cap made the promised 256 KB logo uploads fail for any real image; fixed with per-route limits (logo uploads 256 KB, legal pages 2×100 KB + 4 KB for JSON escaping) — tests TestAdminLogoUploadAcceptsRealSizedFile and TestAdminSavesLongLegalDoc RED→GREEN. nginx admin client_max_body_size (64k) must rise to 300k in Task 7 — none.
- Task 3: Ruling: GET /v1/legal/{doc} returns the saved row or the shipped default with updated_at 2026-12-10 and edited=false; public responses cached 5 minutes — cost if wrong: an edit takes up to 5 minutes to show.
- Task 4: Ruling: legal pages load the text in the browser (client fetch of /v1/legal/{doc}) so the owner's edits show without rebuilding the site; a "# " heading in the text renders as a section heading (h2) so the page keeps one h1 — cost if wrong: crawlers that don't run JavaScript see an empty page (Google's crawler runs it).
- Task 4: Ruling: the opening "**The short version:**" paragraph gets the panel callout style automatically — none.
- Task 5: Ruling: unsaved-changes warning uses the browser's confirm dialog — simplest reliable prompt — cost if wrong: looks plain; swap for ConfirmAction later.
- Task 5: Ruling: "Legal pages" sits in the admin menu after Settings; the page reminds the owner to replace the two placeholders and get a lawyer's read — none.
- Task 6: Ruling: admin text red is #FF6B6F (the app's #E5484D lightened) for small-text contrast on charcoal; buttons with red backgrounds keep #E5484D — cost if wrong: a slightly different red than the app.
- Task 6: Ruling: the V coin appears on vCredit amounts in tables and tiles (orders "Price", payments "vCredits", customer balance, dashboard tile); sentences keep "credits" wording (earlier ruling) — none.
- Task 6: Ruling: signed-in visual check of the admin panel skipped — creating a dev preview admin account was denied by the permission system; checked the sign-in page visually and the rest through the 113 tests — owner to look after signing in.
- Task 6: Ruling: admin dev server also proxies /v1/logos/ (as nginx will) so order rows show logos in development — none.
- Task 7: Ruling: FOUND BUG (logos plan): admin CSP img-src lacked blob:, so the logo preview would be blocked in production — added blob:; admin nginx body limit raised 64k → 300k for logo uploads and long legal pages; admin host proxies /v1/logos/ for table logos — none.
- Task 7: Ruling: added a styled 404 page (test RED→GREEN) and scripts/serve.mjs to check the exported site with nginx-like routing locally — none.

## Deferred minors

- Final: minor (deferred): nginx landing regex also exposes the public /v1/catalog/services/{slug}/countries reads (already public on the API host) — tighten if wanted.
- Final: minor (deferred): legal pages render in the browser; if search-engine indexing of legal text matters, prerender them at build time later.
- Final: minor (deferred): admin signed-in screens not visually checked (preview-admin creation denied) — owner to look after signing in.
- Final: minor (deferred): in-app and API account deletion still to build before Play submission (the page asks people to email for now).

## Logo (owner picked D1, the split V)

- Ruling: icons and the launch screen are generated with flutter_launcher_icons 0.14.0 and flutter_native_splash 2.4.8 from `brand/png/`; the adaptive foreground already sits in the safe zone, so the tool's extra 16% inset is set to 0 — cost if wrong: the V looks slightly large on launchers with very round masks.
- Ruling: the SIM card in the app keeps the "vesmo" text (a silver mark would vanish on the silver card); the guest home header, website header, admin sidebar and sign-in show the mark — none.
- Ruling: the wordmark is plain text in Hanken Grotesk ExtraBold (not outlined artwork), so it stays crisp and editable — cost if wrong: outline it for print later.
- Deferred: the icon and launch screen were build-checked but not yet seen on the owner's phone (it was disconnected).

## Logo update (2026-12-11): owner picked A, the SIM card with the V in its chip

- Ruling: the owner's SIM card image was redrawn as clean vector art (same proportions: tall card, large corner radius, clipped top-right corner, chip frame) without its rough stamp texture — the texture turns to noise at icon sizes — cost if wrong: add the texture back for marketing artwork only.
- Ruling: the inline mark uses a square viewBox (14 14 72 72) around the card so existing square size props keep working — none.
- Ruling: the split-V files moved to brand/archive/ rather than deleted — none.
