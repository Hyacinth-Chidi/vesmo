# Android app — decisions made during the build

Rulings taken on the owner's behalf while executing [Plan 3](superpowers/plans/2026-12-10-vesmo-android-app.md) and [vCredits, logos and flags](superpowers/plans/2026-12-10-vesmo-vcredits-logos-flags.md), each with what it costs if it turns out wrong, plus minor findings deliberately left for later. Final review: self-review (no subagents, by owner rule).

## Plan 3 — Android app

- Task 1: Ruling: Flutter 3.50 ships Material as the `material_ui` package (template default); the app imports package:material_ui instead of package:flutter/material.dart — cost: none.
- Task 1: Ruling: fonts bundled as the two variable TTFs from google/fonts (HankenGrotesk[wght], Archivo[wdth,wght]) with their OFL licence files; weights/width set via FontVariation in lib/ui/theme.dart — cost: none.
- Task 2: Ruling: the 401 path compares the access token the failed call was sent with against the current one (captured before sending), so a call that lost a race with another refresh just retries instead of refreshing twice — cost: none.
- Task 2: Ruling: VesmoApi also exposes `bool get signedIn` (session restore/guards need it) and Order gains `firstCode` — additions, no conflicts — cost: none.
- Task 2: Ruling: logout signs out locally first and treats the server call as best effort — cost: a refresh token may live on server-side until expiry if offline.
- Task 3: Ruling: auth screens take an `onDone` callback (and optional onRegister/onForgot) instead of popping/going to `next` themselves; the router (Task 4) supplies the navigation — keeps screens testable without a router — cost: none.
- Task 3: Ruling: restore() keeps the stored refresh token when offline (status 0) and deletes it only when the server refuses it — cost: none.
- Task 4: Ruling: home follows the approved dark mockup rather than the plan's earlier text — greeting + large credit balance + Top up / My numbers / History tiles when signed in; rows show "38 countries" under the name and the "from" price on the right; tests assert that layout — cost: none (owner approved the mockup).
- Task 4: Ruling: the bottom menu is the reference design's floating pill with icon tabs (tooltips/semantic labels Numbers, Orders, Wallet, Account) instead of a Material NavigationBar with text labels — cost: none.
- Task 4: Ruling: services with no stock stay tappable (the service screen explains) but are dimmed with "Out of stock"; a row shows "N waiting for a code" for the signed-in customer's active orders without an SMS — cost: one extra orders request on home.
- Task 5: Ruling: home passes the Service to /service/:slug as go_router `extra`; when opened directly (no extra) the screen looks the name up via services(q: slug) and falls back to the capitalised slug — cost: one extra request on deep links.
- Task 5: Ruling: the app re-orders countries to put out-of-stock last even if the server already does — cost: none.
- Task 5: Ruling: the confirm sheet file is created here with only title + price (Task 5's tap test needs it); Task 6 adds buying — cost: none.
- Task 6: Ruling: "Sign in to buy" pushes the sign-in screen imperatively above the sheet (MaterialPageRoute) instead of routing to /sign-in?next=, so the sheet — and its idempotency key — survives sign-in and shows "Buy for N credits" on return (spec: the sign-in gate appears at purchase) — cost: none.
- Task 6: Ruling: insufficient_credits from the server refreshes the balance so the sheet switches to the top-up state; price_changed without current_credits falls back to the API message — cost: none.
- Task 7: Ruling: order-screen tests run on a phone-sized 412x915 dp screen, not the 800x600 default — the default kept the action buttons outside the lazy ListView; Vesmo targets phones — cost if wrong: a layout bug only visible on very short screens goes untested.
- Task 7: Ruling: resume test walks inactive→hidden→paused→hidden→inactive→resumed — Flutter's AppLifecycleListener asserts on a direct paused→resumed jump — none.
- Task 7: Ruling: cancel test uses fixed pumps, not pumpAndSettle — the "Waiting for the code" spinner animates forever — none.
- Task 7: Ruling: number screen content capped at 480 dp wide and centred — keeps the SIM card card-shaped on tablets/landscape — cost if wrong: slight unused width on large screens.
- Task 7: Ruling: display names for order slugs come from a small built-in table plus title-casing (lib/names.dart) — orders carry slugs only and the API has no name lookup per order — cost if wrong: an odd slug shows a plain title-cased name.
- Task 8: Ruling: History = orders() minus active ones (max 50); Active = orders(activeOnly: true), fetched in parallel — the brief's test puts the active order only under Active — cost if wrong: an active order older than the latest 50 still shows (from the active call), which is the desired outcome.
- Task 8: Ruling: PENDING reads "Getting your number"; unknown statuses are title-cased — the brief lists four words but the backend also has PENDING — cost if wrong: wording only.
- Task 8: Ruling: guest Sign in goes to /sign-in?next=/orders — returns the person to their numbers — none.
- Task 9: Ruling: the pending Korapay payment lives in memory only (pendingPaymentProvider) — if Android kills the app during checkout the webhook still credits the account and the balance/ledger show it on next open — cost if wrong: no "credits added" snackbar after a cold restart.
- Task 9: Ruling: a failed checkPayment call keeps the payment pending and shows the banner with "Check again" plus the error — never silently drops a payment the customer may have paid — none.
- Task 9: Ruling: added formatSigned() to format.dart for ledger amounts (+500 / -302 with thousands separators) — covered by ledgerKindsInWords — none.
- Task 9: Ruling: testContainer always overrides launcherProvider (default: a no-op returning true) — no test can open a real browser — none.
- Task 9: Ruling: the verify dialog's "Verify email" opens /verify-email?next=/wallet — returns the person to the wallet afterwards — none.
- Task 10: Ruling: Panel now wraps its content in a transparent Material and clips to its rounded corners — Flutter flagged that ListTile/InkWell ripples were painted under the panel colour (invisible taps on Orders rows and Account links); fixed once in Panel, pinned by panelsShowTapRipples — cost if wrong: none visible; clipping hides anything deliberately drawn outside a panel (nothing does).
- Task 10: Ruling: added tests beyond the brief (unverifiedShowsVerifyButton, signedOutNoticeShownOnAnyTab, version shown) — the brief names the shell notice wiring but no test for it — none.
- Task 10: Ruling: removed PlaceholderScreen — every tab and route now has its real screen — none.
- Task 11: Ruling: main AndroidManifest gets INTERNET permission and url_launcher <queries> (https VIEW, mailto SENDTO); debug manifest allows cleartext — without them release builds could not reach the API and Android 11+ could not open the checkout/mail app — none.
- Task 11: Ruling: registering from the confirm sheet now goes Register → Verify email → back to the sheet (test registerFromSheetAsksForCodeThenReturns RED→GREEN) — the E2E run showed the sheet flow skipped the code screen, unlike every other register path — none.
- Task 11: Ruling: Orders rows hide the phone line when an order has no number (FAILED before a number was issued) — E2E showed a blank line; test failedOrderWithoutNumberHasNoBlankLine RED→GREEN — none.
- Task 11: Ruling: emulator, AVD and system images deleted after the run at the owner's request (disk space); further device testing on the owner's phone — none.

## vCredits, logos and flags

- Task 1: Ruling: ledger amounts read "+V 500" / "-V 302" as text (mockup), not coin widgets — keeps the history column light; the coin marks balances and prices — cost if wrong: one string change.
- Task 1: Ruling: added groupDigits() so the number beside a coin is grouped ("1,240") without the unit — none.
- Task 2: Ruling: flags only on the service screen's country rows — orders carry a country slug, not an ISO code, so Orders/SIM card keep text — cost if wrong: add iso to the order JSON later.
- Task 3: Ruling: logos are served as finished tiles (SVG with tinted square) from GET /v1/logos/{slug} and the catalogue JSON is unchanged — orders and the number screen only know the slug, so one endpoint keyed by slug serves every screen — cost if wrong: an extra request per visible app (cached in the app).
- Task 3: Ruling: uploaded SVGs are checked (root <svg>, no script/foreignObject/iframe, no on* attributes, no external href, no ENTITY) and served with CSP sandbox + nosniff — defence in depth even though app/admin render them as images — cost if wrong: an exotic but harmless SVG is rejected; owner can upload PNG instead.
- Task 3: Ruling: aliases table covers tencentqq→qq, weibo→sinaweibo, grabtaxi→grab; OpenAI, Amazon, LinkedIn, Microsoft, Yahoo are not in Simple Icons (brand removals) and need owner uploads — none.
- Task 3: Ruling: customer-facing backend messages now say vCredits ("Not enough vCredits.", "...before buying vCredits.") — none.
- Task 4: Ruling: the admin preview loads the logo through a new authed GET /admin/v1/services/{slug}/logo as a blob — nginx only proxies /admin/v1 on the admin domain and <img> can't send the bearer token — test TestAdminCanPreviewLogoWithToken RED→GREEN — none.
- Task 4: Ruling: the logo card lives on the Pricing page next to the other per-service settings — cost if wrong: move the component.
- Task 4: Ruling: admin labels keep "credits" (owner-facing pricing terms); customer copy is vCredits — cost if wrong: a wording pass in admin.
- Task 5: Ruling: logos cached per slug for the app session via FutureProvider.family (hits and misses), no disk cache — small tiles, one request per app per session — cost if wrong: re-download after each cold start.
- Task 5: Ruling: wallet history rows keep no app logo (mockup showed one) — ledger entries carry an order id but not the service — cost if wrong: add service to the ledger JSON later.
- Task 6: Ruling: dark-brand threshold lowered from luminance 0.25 to ~0.16 — the real render showed Netflix red drawn white; test pins Netflix red and PayPal navy→light (RED→GREEN) — cost if wrong: a dim brand colour on a tinted tile.
- Task 6: Ruling: profile manifest allows cleartext like debug — profile builds are for device testing against a local http backend; release stays https-only — none.

## Deferred minors

- Final: minor (deferred): GET /v1/logos/{slug} is public and uncached server-side (2 DB reads per miss) — add nginx caching at deploy.
- Final: minor (deferred): Home shows the guest header for a moment while a saved session is restoring (restoring flag unused by the UI).
- Final: minor (deferred): offline at launch leaves the person as a guest until the next launch even though the token is kept.
- Task 11: minor (deferred): 5SIM run-together country names ("Puertorico", "Sierraleone") — needs backend display names for countries.
- Task 11: minor (deferred): launch screen is Flutter's default white splash with the Flutter logo — design polish / Plan 4 icon work.
- Task 11: minor (deferred): one unexplained navigation jump during manual adb tapping (Account tab tap landed on the WhatsApp service screen); not reproducible — re-check on the owner's phone.
- Task 6: minor (deferred): 3.4 s cold start on a budget phone — measure startup (secure storage, fonts) in the polish pass.
- Task 6: minor (deferred): one tap ignored on the debug build right after a tab switch (not reproduced on the profile build) — recheck in the polish pass.
- Task 6: minor (deferred): vesmo.techfamz.com/terms and /privacy don't exist yet — needed before Play Store (Plan 4).
