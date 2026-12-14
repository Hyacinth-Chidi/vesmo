# Admin panel (Plan 2): decisions and deferred items

Plan: docs/superpowers/plans/2026-12-09-vesmo-admin-panel.md. Branch `admin-panel`, 2026-12-09 to 2026-12-10. Executed natively (no subagents); the final review was a self-review.

## Decisions ("Ruling")

- Task 2: Ruling: create-next-app 16.5.1 has no --no-turbopack/--skip-git flags; used --disable-git --empty --no-agent-feedback (Turbopack default, Tailwind via @tailwindcss/turbopack, no postcss file) — cost: none.
- Task 2: Ruling: removed the template's cacheComponents/partialPrefetching (not needed for a client-only static export); next.config.ts (export in production, /admin/v1 rewrites in dev) written now instead of Task 3 — cost: none.
- Task 2: Ruling: @types/node bumped ^20 → ^26 (Vitest 5 peer range; Node 26 installed) — cost: none.
- Task 2: Ruling: tsconfig target ES2017 → ES2022 (BigInt literals for exact money parsing; all current browsers) — cost: very old browsers unsupported (admin-only app).
- Task 2: Ruling (environment bug): on Windows a lower-case drive letter in the working directory ("c:\...", as VS Code opens it) makes Vitest 5 load two copies of itself and fail every file with "failed to find the current suite"; `npm test` runs scripts/vitest.mjs, which starts Vitest from the upper-case path — cost: none.
- Task 2: Ruling: root .gitignore unchanged — admin/.gitignore from the template already ignores node_modules, .next and out — cost: none.
- Task 3: Ruling: api.ts exposes `nav.assign` (full-page redirect) so tests can observe the 401 redirect; jsdom cannot navigate — cost: none.
- Task 3: Ruling: the signed-in guard reads the session via useSyncExternalStore (false during static prerender/hydration) and only redirects in its effect; the phone menu remembers the page it was opened on so navigating closes it without setState-in-effect (React lint rule) — cost: none.
- Task 3: Ruling: next/navigation is mocked once in vitest.setup.ts (shared navState) rather than per test file — cost: none.
- Task 4: Ruling: useApi/usePaged derive `loading` from a request key instead of setting state at the start of the effect (React lint rule against setState in effects) — cost: none.
- OWNER (after the visual-companion style screen): "they are almost the same ... just continue with any one you think is professional" — Ruling: style A (clean light, indigo accent; the tokens already in globals.css); the Task 5 Step 5 look-and-feel stop is waived by the owner — cost: owner may ask for colour changes later (tokens in one file).
- Task 5: Ruling: the low-balance warning reads low_balance_usd4 from GET /settings (the dashboard response has no threshold) — cost: one extra request.
- Task 6: Ruling: list filters live in the URL via lib/url.ts withQuery (empty values dropped); orderProfitKobo lives in lib/money.ts (Next pages may not export helpers) — cost: none.
- Task 6: Ruling: suite.sh now uses a fresh worktree folder per run (a leftover wt/ folder with node_modules that Windows could not delete blocked the T4/T5 recordings) — cost: none.
- Task 7: Ruling: Field now links a plain <label htmlFor> to its child input (cloneElement + useId) with hint/error as aria-describedby, so labels are exact and screen-reader friendly; DetailRow moved into the UI kit and reused by order and customer detail — cost: none.
- Task 7: Ruling: credit adjustments accept whole numbers up to 9 digits with an optional minus and thousands commas — cost: none.
- Task 9: Ruling: added toInput(v, decimals) to lib/money.ts (exact integer → editable text) and lib/settingsForm.ts changedFields (parse + only-changed diff), reused by Task 10 — cost: none.
- Task 9: Ruling: popular-list edits stay local until "Save popular list" (PUT /popular replaces the whole list); markups are saved per service immediately — cost: none.
- Task 9: Ruling: the pack form's Play price accepts kobo (Play Console prices need not be whole naira); the Korapay price must be whole naira ≥ ₦100 (backend rule) — cost: none.
- Task 10: Ruling: settings forms stay mounted after saving (no key on updated_at) and compare against freshly loaded settings, so the "Saved." message stays visible and a second save sends only new changes; the pricing form now also reloads settings after saving — cost: none.
- Task 10: Ruling: lowBalanceUSD test uses 10 → 100000 (the plan's "5" equals the default 50000, so nothing would be sent) — cost: none.
- Task 10: Ruling: the secret Save button is disabled for an empty value; JSON key files use a textarea; all secret inputs are autocomplete="off", spellCheck off — cost: none.
- Task 11: Ruling: the "orders waiting for review" count uses GET /orders?review=1&limit=100 (shows "100+" at the cap) — no count endpoint exists — cost: none.
- Task 11: Ruling: reconcile kinds from the order reconciler (ambiguous/5SIM kinds) read "5SIM order to check", ledger mismatches read "Balance doesn't match history", unknown kinds show raw — cost: none.
- Task 12: Ruling: no separate "export" npm script — `npm run build` already writes out/ (output: 'export' in production) — cost: none.
- Task 12: Ruling: test/export.test.ts runs `npm run build` inside `npm test` (adds ~30 s) so a page that breaks the static export fails the suite — cost: slower test runs.

## Owner input during the build

- OWNER (mid-Task 4): "you forgot to use superpowers to show me the ui before building" — screen building paused; showing the visual design in the superpowers visual companion BEFORE Task 5+. The sign-in page and nav shell (Task 3) are already built and will be restyled to whatever the owner picks.
- OWNER (after the visual-companion style screen): "they are almost the same ... just continue with any one you think is professional" — Ruling: style A (clean light, indigo accent; the tokens already in globals.css); the Task 5 Step 5 look-and-feel stop is waived by the owner — cost: owner may ask for colour changes later (tokens in one file).

## Fixed in the final review

- long unbroken page titles (e.g. a customer's email) could widen the page on phones — PageHeader h1 min-w-0 + overflow-wrap:anywhere — "lets a long unbroken title wrap" RED→GREEN, suite 103/103.
- useApi showed the previous path's data (and so its action buttons) while a new path loaded — data/error now belong to their path — "does not show the previous path's data" RED→GREEN, suite 103/103.

## Deferred minor findings

- usePaged keeps a previous path's error banner visible until the new path loads successfully.
- the dashboard shows "Loading…" (not the old numbers) while switching period, after the useApi fix.
- the 360 px / 1280 px visual check was not done in a real browser (no browser tool); offered to the owner.
- orders "waiting for review" count caps at 100 (shows "100+").

## End-to-end check

- End-to-end check (HTTP level, 2026-12-10): backend on the dev DB + `next dev` proxy; signed in with a real TOTP code; all 14 admin endpoints the pages use → 200; all 11 pages → 200; logout → /me 401; dashboard showed "fivesim: no API key configured" and the stored fivesim-key alert. NOT done: the 360 px / 1280 px visual check in a real browser (no browser tool here) — offered to the owner.

## Redesign: data layer, skeletons, dashboard A, settings tabs (2026-12-14)

Design: `docs/superpowers/specs/2026-12-14-admin-dashboard-settings-redesign-design.md`
(mockups: dashboard A, settings A). Plan: `docs/superpowers/plans/2026-12-14-admin-dashboard-settings-redesign.md`.

- "Today" charts hours from midnight up to the current hour, not a fixed 24 (no false drop at the end).
- Chart colours #E8E8E8 (money in, solid) and #8A8A8A (money out, dashed). The dataviz validator
  flags them as grey (the brand is silver); separation and contrast pass, and the dash, legend and
  hidden table carry identity without colour.
- The attention line says "things to check" (reconcile items are not only payments) and lists open alerts.
- Headline money is whole naira; tables and the tooltip keep kobo. Balances show dollars to the cent.
- Tests run with reduced motion on, so figures settle at once; the motion tests opt out.
- Tests that refresh in the background wait one 0 ms tick: TanStack tells components on a timer.
- On phones the profit headline takes its own row and best services drops the share bar.
- Visual check (2026-12-14): the built panel against a local stub API, screenshotted in headless
  Edge at 1280 px and in a 390 px frame; matched the picked mockups after the phone fixes above.
