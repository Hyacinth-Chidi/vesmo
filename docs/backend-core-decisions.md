# Backend core: decisions and deferred items

Record of the backend-core build (plan: docs/superpowers/plans/2026-12-08-vesmo-backend-core.md), branch `vesmo-build`, 2026-12-08 to 2026-12-09. Copied from the build ledger.

## Decisions made during the build ("Ruling")

Format: what was decided — why — what it costs if wrong.

- Ruling: T1 skips tool install and `git init`; it appends its entries to the existing root .gitignore — controller already did both — none.
- Ruling: library API checks use `go doc <pkg>` on the module source after `go get` instead of Context7 — same authority (actual module source), Context7 unavailable — low.
- Ruling: if Phase 0 results are still missing when T9 is reached, stop and ask the owner (T9 gate is a spec-level dependency, not guessable) — costs waiting time only.
- Ruling: T3 User-Agent waits for the owner's answer; if no answer by T3, the client sends no custom UA (Go default) and the live check happens at T14 Step 5 — cost: possible fix round later.
- - Task 2: implementer DONE, commit 6225d93 (base 9205748). Review dispatched (review-9205748..6225d93.diff). Ruling given: ".5"/"5." invalid; overflow errors — strictness, low cost.
- Ruling: values shorter than 8 characters are rejected with exported `ErrValueTooShort` (reviewer minor #4: brief stores short values whole in last4, so Masked would return the whole secret — conflicts with spec "never returned in plain text"; spec wins) — cost if wrong: an admin can't store a <8-char secret, which no real provider key is.
- - Task 3: dispatched (base 56a0372). Ruling: client gets an optional `UserAgent string` field (empty → Go default UA, no header override); the value to use is the owner's pending decision, wired in T14 — keeps T3 unblocked, no circumvention behaviour added — cost: one config line later.
- Ruling (#2): any 5xx other than 503 whose normalised body is not a known 5SIM error string → ErrTransport — spec global rule: ambiguous outcomes must never settle an order; a gateway timeout on buy may have completed — cost if wrong: a few orders wait for reconciliation instead of failing fast.
- Ruling (#1 scope): wrap post-2xx decode/parse failures in ErrTransport for state-changing calls (BuyActivation, Cancel, Finish, Ban); also map a 2xx body that equals a known 5SIM error string to its sentinel. Read-only calls (Check, Profile, ListOrders, Countries, prices) keep plain errors — callers just retry — cost: none.
- Ruling (⚠️ select country/operator, bad country/operator, no product): stay *APIError (definite) — our params come from the catalogue, so these mean catalogue drift → FAILED+refund+alert is right — cost: customer sees "unavailable" instead of "no numbers" in a rare case.
- - Task 4: dispatched (base 02c3c48). Rulings given: doStream shares one send path with do; RateBP from json.Number without floats; missing/bad cost → error naming country/product/operator.
- Ruling (plan-signature conflict; spec anti-goal wins): `MaxCost(credits, s, markupBP) (money.USD4, bool)`; ok=false when unconfigured, markup factor 0, credits ≤ 0, or result ≤ 0. CreditPrice never returns < 1 credit. Carry-forward: T6 Rebuild skips any listing whose MaxCost is !ok; T9 Buy refuses (ErrNotListed/ErrUnavailable, no debit, no 5SIM call) if listing.MaxCost ≤ 0 as defence in depth; T14 `settings set` (and 1B admin) rejects markup ≤ −100% and min price < 1 — cost: two-value return at 2 call sites.
- Ruling: spec §9 + anti-goal win — positive amounts always succeed; only decreases are capped at ≥0; reversal may cross zero. Plan text corrected by controller (Task 7 Post rules). Fix: WHERE ... AND ($1 > 0 OR balance + $1 >= 0 OR $3) + test — cost: none.
- - Task 8: dispatched (base aad4923). Rulings: email/reset codes hashed with HMAC-SHA256(JWTSecret, purpose|userID|code) (plain SHA-256 of a 6-digit code is brute-forceable offline); new code invalidates older unused codes of same purpose; max 5 codes per purpose per user per hour → ErrTooManyAttempts; Login on unknown email still runs a dummy bcrypt compare (no timing enumeration); Google-only account (no password) Login → ErrBadCredentials; Register on existing email (incl. Google-only) → ErrEmailTaken; ResetPassword also sets email_verified_at if null; JWT HS256 only, reject other algs; Google verifier tries each configured audience.
- Ruling (#1, FINAL-REVIEW PRIORITY): reuse revoke-all should fire only for rotated tokens (replaced_by IS NOT NULL); tokens revoked by Logout/Reset/Google-link just return ErrInvalidToken — fix in final wave — cost: one WHERE clause.
- Ruling (#3, FINAL-REVIEW PRIORITY): add a daily cap per user (10 codes/day) + per-IP limits in HTTP layer (T13/1B) against slow reset-code brute force.
- Ruling (#7): T14 config must reject JWT_SECRET < 32 bytes; also add a cheap guard in auth.Service (final wave).
- Ruling: T9 gate waived by owner — build Buy with operator=any + maxPrice (assume 5SIM enforces maxPrice); flag the assumption in code comments + docs/5sim-api-reference.md UNVERIFIED list; revisit when Phase 0 runs — cost if wrong: switch Buy to specific-operator purchase (small change in one function).
- Task 9: Ruling: 5SIM state-changing calls (buy/cancel/finish/ban/reuse) use a no-keep-alive client — Go re-sends GETs on dead reused connections (RED: fake saw 3 buys for 2 calls) — cost: one extra TCP/TLS handshake per purchase.
- Task 9: Ruling: Buy detaches from the request context after the debit (context.WithoutCancel; 5SIM client's 30 s CallTimeout still bounds it) — a disconnect no longer leaves credits held in CREATED; replaces TestBuyContextCanceledDuringCallStaysCreated with TestBuyCompletesWhenCallerDisconnects — cost: none.
- Task 9: Ruling (carry to T13): same idempotency key with a different service/country → HTTP layer returns 409 `bad_request`-style conflict instead of silently returning the original order.
- Task 10: Ruling: ReportUsed refuses with ErrHasSMS once an SMS exists and needs ACTIVE (a used number can't have delivered our code) — cost: none.
- Task 10: Ruling: Done and ReportProblem return ErrNotActive for wrong-state orders (one "not allowed now" error instead of a new sentinel) — cost: HTTP maps both to 409 not_active.
- Task 10: Ruling: Cancel/Ban 5SIM errors other than "order has sms" return ErrUnavailable without local change; poller/reconciler settle what 5SIM did — cost: customer retries.
- Task 10: Ruling: cancel cooldown window measured with the DB clock (now() - 1h) since order_events.at defaults to now() — consistent clocks — cost: none.
- Task 11: Ruling: fake OnAction callback now overrides "check" too (needed to simulate 429 on check) — test-only helper — cost: none.
- Task 11: Ruling: Tick batch capped at 200 oldest-updated orders; ApplyRemote bumps updated_at so orders rotate fairly — cost: with >200 open orders some wait one extra tick.
- Task 12: Ruling: failBuy's FAILED+refund transaction extracted to markFailed so recovery refunds through identical code — cost: none.
- Task 12: Ruling: SyncRecent treats an unlinked 5SIM order as explained when ANY current CREATED order is a candidate (same product/country, ±2 min) — avoids reporting orders RecoverCreated is about to adopt — cost: a genuinely foreign order coinciding with a CREATED one is reported one run later.
- Task 12: Ruling: VerifyLedger also alerts "ledger-mismatch" (count) besides recording items — cost: none.
- Task 13: Ruling: same idempotency key for a different service/country → 409 `idempotency_conflict` (new error code beyond the table; carried from T9) — cost: app must generate a fresh key per tap (it does by design).
- Task 13: Ruling: register returns 201; login/google/refresh 200 — cost: none (app accepts 2xx).
- Task 13: Ruling: /v1/me/ledger clamps limit to 1..100 (default 50), negative before → 0, entries always [] not null (T7 minor) — cost: none.
- Task 13: Ruling: Google sign-in with no verifier configured → 503 `unavailable` (credentials are admin-managed, may be unset) — cost: none.
- Task 13: Ruling: auth.ErrInvalidEmail → 400 `bad_request` with a friendly message (not in the table) — cost: none.
- Task 13: Ruling: an unparseable order id in the path → 404 not_found (indistinguishable from another user's order) — cost: none.
- Task 14: Ruling: SMTP server given as one admin secret `smtp_host` ("host" or "host:port", default 587) instead of smtp_host+smtp_port — the secrets store rejects values < 8 chars (T2b ruling), so a bare port could not be stored — cost: none.
- Task 14: Ruling: `settings set`/`markup` reject negative markup (not just ≤ −100%) — a negative markup always sells below cost (anti-goal) — cost: owner cannot run a below-cost promo via markup.
- Task 14: Ruling: Google client IDs read per call via GoogleIDTokenVerifier.AudiencesFunc; empty → auth.ErrGoogleUnavailable → HTTP 503 unavailable — cost: none.
- Task 14: Ruling: 5SIM client keeps Go's default User-Agent (owner/5SIM decision pending) — LIVE CHECK: real /guest/prices refresh succeeded with Go's default UA (187,563 offers), so Cloudflare 1010 does not hit the Go client — cost: none so far; /user/ calls still unverified live.
- Final: Ruling: per-IP rate limiting on auth endpoints + daily per-user code cap NOT done in this plan — belongs with the admin/abuse work in Plan 1B before public launch — cost if wrong: slow reset-code brute force possible (≈25 guesses/hour/account) until 1B.
- Final: Ruling: 5SIM /user/ calls with Go's default User-Agent unverified live (guest prices worked) — verified when Phase 0 test purchase runs — cost: none until launch.

## Deferred minor findings (not fixed; for review before release)

- Task 2b: minor (deferred): Get/Set race can re-cache stale value ≤30 s (within spec bound); empty-value error not exported (1B admin API should export ErrEmptyValue); Masked updatedAt in Local not UTC; tests ignore errors in places / no rune-tail test / TestBadEncryptionKey needs DB; expired cache entries not evicted.
- Task 3: minor (deferred): rps<=0 → rate.Inf (→ T14 must validate FIVESIM_RPS>0); LastRequest returns lexicographically greatest path not latest (→ carry to T6/T9 dispatch: fix or don't rely on ordering); golang.org/x/time marked indirect (→ next implementer runs go mod tidy); backoff doubling/cap/reset + Ban path untested; TestCooldownRespectsContext weak asserts; body-read failure on 401/404/429/503 classed ErrTransport; missing order price → $0 (→ T9 note); cool-down release thundering herd; [:512] may split a rune.
- Task 3: minor (deferred): knownError also applies to Check 2xx (harmless); test name TestCancel2xxGarbageIsAmbiguousCheckIsPlain never tests Check.
- Task 4: minor (deferred): onSuccess before 2xx body read (harmless); no size cap on streamed body (consider LimitReader 64 MB); missing tests (PricesStream 429/503, non-object shapes, trailing data, invalid count, body closed); eachKey token errors lack country/product context; missing count → 0.
- Task 5: minor (deferred): exact-division boundary tests; round-trip only at 3000 bp; doc "same markup+settings for both calls"; huge MaxCost clamp sanity in client; negative MinPriceCredits (covered by ≥1 rule).
- Task 6: minor (deferred): prodErr may mask real COPY error (use os.err); cancel not deferred; `os` shadows stdlib; duplicated group-building; Listing.MarkupBP live vs credits at last Rebuild (admin must Rebuild on markup change); tests: no group straddles FETCH boundary, weak popularOnly assert, unguarded deref, untested orderings; leftover `var _ = db.Open`; shutdown logs "refresh failed: context canceled".
- Task 7: minor (deferred): History beforeID inferred int4 (use $2::bigint) — latent >2^31 ids; History limit unbounded/negative, nil slice → JSON null (T13 must clamp + return []); UPDATE-before-INSERT makes ErrInsufficient win over ErrDuplicate on a retried purchase (T9 checks idempotency key before Post — note in T9 dispatch); single-statement CTE hardening optional; WithTx tests don't assert AcquiredConns==0; test setup posts ignore errors; ErrDuplicate drops constraint name; no DB CHECK email=lower(email); TestSignRules gaps.
- Task 8: minor (deferred): concurrent refresh loser revokes winner (document "clients serialise refresh" in Flutter plan); ResetPassword bcrypt before code check (CPU amplification/timing) → check code first; Forgot timing oracle via inline SMTP; pre-hijack defence leaves push_tokens; missing security tests (password cleared on link, verify-vs-reset code, concurrent wrong guesses, other google_sub, bad sub); SMTP no timeout/ctx (Register/Forgot call inline — needs timeout); validEmail loose, name unbounded; tests ignore Register errors; Google verifier failures not logged.

## Fixed in the final review

- Final: fixed empty 5SIM price list wipes catalogue — TestRefreshEmptyPriceListKeepsCatalogue RED→GREEN, suite 15/15
- Final: fixed refresh/re-pricing collide (listings PK violation) — TestConcurrentRefreshAndRebuild RED→GREEN (pg_advisory_xact_lock), suite 15/15
- Final: fixed logout on one device signs out all devices — TestLoggedOutTokenDoesNotRevokeOtherDevices RED→GREEN, suite 15/15
- Final: fixed SMTP send can hang requests forever — TestSMTPSendTimesOutOnSilentServer RED→GREEN, suite 15/15

## Plan 1B (payments, admin API, push, alerts) — 2026-12-09

Plan: docs/superpowers/plans/2026-12-09-vesmo-payments-admin.md. Executed natively (no subagents); final review was a self-review.

### Decisions ("Ruling")

Task 1: Ruling: kept the new payments/admins foreign keys on ledger_entries; ledger tests that used made-up payment ids (9, 10) now insert real pack+payment rows (newPayment helper) — FK integrity is worth it — cost: none.
Task 1: Ruling: CLI `secrets set` for service-account names also runs secrets.ValidateServiceAccount (same rule the admin API applies in T14) — cost: none.
Task 2: Ruling: refresh and logout are NOT rate limited, and the default is burst 20 / one per 3 s (plan: 10 / one per 6 s) — Nigerian mobile carriers put many customers behind one IP (CGNAT), so a strict per-IP limit on token refresh would sign out innocent users; refresh tokens are 256-bit random and cannot be guessed — cost if wrong: slightly more login/register guesses per IP per minute (still bounded, plus per-code attempt limits).
Task 3: Ruling: payments.Service and its provider interfaces are introduced in the task that first uses them (T5/T7/T9), not in T3 — korapay types don't exist until T4, and GET /v1/packs only needs the DB — cost: none.
Task 3: Ruling: added ListPacks(ctx,q,includeInactive) now (ActivePacks wraps it) rather than in T15 — one query, avoids duplicating — cost: none.
Task 4: Ruling: Korapay 5xx/429/network/undecodable 2xx → ErrTransport (retry later); 404 → ErrNotFound; other 4xx or "status":false → *APIError; VerifySignature refuses an empty secret — cost: none.
Task 5+6: Ruling: Tasks 5 and 6 committed together (one commit) — they share httpapi/payments.go and server.go and were built back-to-back while earlier tasks recorded; splitting needs interactive staging — cost: coarser history only.
Task 5: Ruling: Check() logs a Korapay error and returns the stored state (no 5xx to the app); verifyKorapay treats Korapay 404 (customer has not paid yet) as still pending — cost: none.
Task 5: Ruling: wrong-currency success records paid/fees as 0 (amount is not naira) and puts the amount in the reconcile detail — cost: none.
Task 5: Ruling: StartKorapay also refuses when no pack is active (ErrNoPacks bubbles as 500) — cannot happen when the chosen pack is active; noted only.
Task 6: Ruling (carries plan's pre-written ruling): signature checked over raw `data` bytes, then over json.Compact(data) as fallback; header x-korapay-signature then Kora-Signature — cost: none.
Task 6: Ruling: SweepPending returns an error when any check failed (logged by worker) but still processes the rest; expiry is SQL-guarded (created_at < now()-24h AND status pending) — cost: none.
Task 7: Ruling: added payments.ErrPurchaseInvalid — Google 400/404/410 on a purchase lookup means the token is unknown; the app gets a 4xx, not a 500 — cost: none.
Task 7: Ruling: Createexternaltransaction 409 (already reported) counts as success, so a retry after a lost response does not alert — cost: none.
Task 7: Ruling: the androidpublisher service is built with context.Background() (it is cached and its token source outlives the request) and rebuilt when the service-account JSON changes (SHA-256) — cost: none.
Task 7: Ruling: ListVoided is capped at 100 pages of 1000 — cost: none at our scale.
Task 8: Ruling: a blocked account's Play purchase is refused (403) and left unconsumed, so Google auto-refunds it — cost: none.
Task 8: Ruling: Play payment insert uses ON CONFLICT DO NOTHING (no target) — the reference is derived from the token, so both unique keys collide together — cost: none.
Task 8: Ruling: unknown purchase token → 400 purchase_invalid (ErrPurchaseInvalid from T7) — cost: none.
Task 9: Ruling: RTDN dedupe row is written only AFTER successful processing (checked first, inserted last) so a failed attempt is retried by Pub/Sub; concurrent duplicates are safe because settle/Reverse are idempotent — cost: none.
Task 9: Ruling: malformed push bodies / undecodable data / other packages are acknowledged (200) so Pub/Sub does not redeliver forever — cost: a corrupt notification is dropped; PollVoided and SubmitPlay still cover purchases.
Task 9: Ruling: TestVoidedAfterSpendGoesNegative checks "cannot buy" at the ledger (ledger.Post purchase → ErrInsufficient), which is the rule orders.Buy goes through; a full orders.Buy here would need the catalogue/5SIM fakes — cost: none (orders tests already cover Buy → ErrInsufficient).
Task 9: Ruling: an RTDN for an unknown Play product alerts `play-unknown-product:<sku>` and is acknowledged — cost: none.
Task 10: Ruling: payments reversed BEFORE they were reported are still reported (status IN succeeded, reversed), then refunded on the same/next run — the transaction happened and Google requires every one reported — cost: none.
Task 10: Ruling: payments with paid_kobo = 0 (wrong currency) are not reported — cost: owner reviews them via the payment-review reconcile item.
Task 11: Ruling: the email slot is claimed atomically (UPDATE ... WHERE emailed_at IS NULL OR older than the window) before sending, and released if sending fails or no owner email is set, so concurrent alerts send one email and a failed email is retried on the next alert — cost: none.
Task 11: Ruling: DBAlerter.Alert never returns storage/email errors (logs them) — an alert must not break its caller — cost: none.
Task 12: Ruling: added FCMNotifier.Wait() (waits for background sends) for tests and graceful shutdown — cost: none.
Task 12: Ruling: Firebase project id is read from the service-account JSON's project_id (no separate setting) — cost: none.
Task 13: Ruling: admin.Login returns Session{Token, AdminID, ExpiresAt} (plan: token, id, err) so the handler can return expires_at — cost: none.
Task 13: Ruling: bcrypt cost is the exported field Service.BcryptCost (0 → 12) so httpapi tests can lower it — cost: none.
Task 13: Ruling: a disabled admin's login is ErrBadLogin (no "disabled" hint); a locked account answers 423 `locked` even with correct credentials until the 15 minutes pass — cost: none.
Task 13: Ruling: `vesmo admin ...` runs migrations first, so the first admin can be created before `serve` ever ran — cost: none.
Task 13: Ruling: otpauth URI parameters in fixed order (secret, issuer, digits, period) — url.Values sorts keys — cost: none.
Task 14: Ruling (conflict found): catalogue refresh overwrote services.popular_rank from the built-in list every 10 minutes, which would undo the admin's popular list — refresh now sets the curated rank only when inserting a new service; added catalog.SetPopular + TestRefreshKeepsAdminPopularRank — cost: a newly appearing curated service gets its built-in rank alongside the admin's list (rare; admin re-saves).
Task 14: Ruling: string settings accept "" to clear them; public_api_url must be an https origin (or http://localhost / 127.0.0.1) with no path; rtdn_audience must be https; play_package_name must look like a Java package — cost: none.
Task 14: Ruling: secret set/delete is audited after the change (secrets.Store writes outside a transaction); audit detail is only {"name"} — cost: a crash between set and audit loses one audit row.
Task 15: Ruling: Play product IDs validated as lowercase letters/digits/_/. (Play Console's rule); duplicates and DB check violations map to 400 with a readable message; PUT /packs/{id} replaces all fields — cost: none.
Task 16: Ruling: admin read models (admin/queries.go: ListOrders, GetOrder, ListUsers, GetUser, ListPayments, GetPayment, Adjust, SetBlocked) were written before their tests; they are tested through the HTTP tests, whose RED was shown at route level (404) — process deviation, cost: weaker proof that each query branch is exercised.
Task 16: Ruling: ListPayments/GetPayment were written here (needed for the customer detail) rather than in T17 — cost: none.
Task 16: Ruling: admin-side errors use adminFail (404 for unknown ids, 409 insufficient_credits for a negative adjustment, 409 not_active for refund on a non-COMPLETED order) — cost: none.
Task 16: Ruling: AdminRefund records the admin id and reason on the ledger refund entry; a ledger duplicate maps to ErrNotActive — cost: none.
Task 17: Ruling: dashboard "today" starts at midnight West Africa Time (fixed UTC+1, no tzdata needed); 7d/30d are rolling; an unknown period → 400 — cost: none.
Task 17: Ruling: cash out and estimated profit use per-order integer division (cost·fx/10000 truncated per order) — at most 1 kobo per order — cost: negligible.
Task 17: Ruling: admin payment recheck surfaces provider errors as 502 provider_error with the message (admin-only) — cost: none.
Task 17: Ruling: GET /admin/v1/dashboard always answers 200; a failing 5SIM balance call sets fivesim_balance_usd4 null + fivesim_error — cost: none.
Task 18: Ruling: owner alerts read owner_alert_email from settings on each alert; orders, payments and the reconciler share one DBAlerter; FCMNotifier replaces LogNotifier and serve waits for in-flight pushes on shutdown — cost: none.

### Fixed in the final review

- Korapay fee could be credited as overpayment (amount_paid may include a customer-borne fee) — Initialize now sends merchant_bears_cost=true — TestInitializeMerchantBearsCost RED→GREEN, suite: see Task 18 run.
- unlimited Korapay checkout starts per customer (abuse/flagging risk) — max 10 per hour → 429 too_many_attempts — TestStartKorapayLimitedPerHour RED→GREEN, suite: see Task 18 run.

### Deferred minor findings

- Play payments stuck `pending` (state 2) with no RTDN have no sweeper; they show in admin payments (status=pending) for manual recheck.
- the sweeper re-queries an abandoned Korapay checkout every 5 minutes for 24 h (Korapay answers 404 until the customer pays); bounded by the 10/hour start cap.
- the admin API answers on any host the binary serves (api.* too); it is protected by password + TOTP + sessions, and nginx can restrict /admin/v1 to the admin host.
- the code appears in the push notification title (spec §8.3 asks for it), so it can show on a locked screen.
- Play Console permission names in the README ("View financial data", "Manage orders") should be checked against Play Console wording at setup.

### Still open (owner)

- Live Korapay sandbox payment (needs a Korapay test secret key): confirms the webhook signature header and the meaning of amount_paid.
- VAT treatment for purchases reported to Google (reported as ₦0 tax for now).
- Real fee rates (Korapay, Google billing-choice service fee, Play fee) to replace the placeholder defaults.
