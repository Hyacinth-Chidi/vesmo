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
