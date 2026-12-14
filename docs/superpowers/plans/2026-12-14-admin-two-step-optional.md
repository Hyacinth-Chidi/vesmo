# Optional two-step sign-in — implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans (owner prefers native execution).

**Goal:** 8-character admin passwords; authenticator code optional, turned on and off from Settings.

**Architecture:** `admin.Service` owns the rules (create, login, set up / enable / disable, reset). The HTTP layer maps errors to codes. The admin panel's login page gains a code step, and Settings gains a two-step section.

**Tech stack:** Go + pgx + goose (backend), Next.js 16 + vitest (admin), `qrcode` 1.5.4.

**Spec:** `docs/superpowers/specs/2026-12-14-admin-two-step-optional-design.md`

## Global constraints

- `minPassword = 8`, `maxPassword = 72`.
- Migration `00014_admin_two_step.sql`: drop NOT NULL on `admins.totp_nonce` and `admins.totp_ct`; add `totp_pending_nonce bytea`, `totp_pending_ct bytea`.
- Two-step is on exactly when `totp_ct IS NOT NULL`.
- Codes: ±1 step window, step must be newer than `totp_last_step`, then stored.
- Wrong codes (login, enable, disable) count toward the 5-failure, 15-minute lock.

## Review focus

1. A wrong code in Settings must never answer 401 (the panel would sign out).
2. Code replay: the confirming code can't sign in again.
3. Rollback: the old release must still start on the migrated database.
4. Turning on with no pending setup, or twice, gives a clear 409, not a 500.
5. The lockout also limits guessing codes in Settings with a stolen session.

## Task 1: Backend service and migration

**Files:** `backend/internal/db/migrations/00014_admin_two_step.sql`, `backend/internal/admin/service.go`, `backend/internal/admin/service_test.go`.

**Produces:**
- `Create(ctx, email, password) error`
- `Login(ctx, email, password, code, ip) (Session, error)`, which also returns `ErrCodeRequired`
- `TwoStepOn(ctx, adminID) (bool, error)`
- `SetUpTwoStep(ctx, adminID) (key, uri string, err error)`, which also returns `ErrTwoStepOn`
- `EnableTwoStep(ctx, adminID, code) error`, which also returns `ErrBadCode`, `ErrNoSetup` and `ErrLocked`
- `DisableTwoStep(ctx, adminID, code) error`, which also returns `ErrBadCode`, `ErrTwoStepOff` and `ErrLocked`
- `ResetTOTP(ctx, email) error`, which turns two-step off and revokes sessions

**Tests:**
- `TestCreateRules`: 8 characters accepted, 7 refused.
- `TestLoginWithoutTwoStep`
- `TestLoginCodeRequired`: not counted as a failure.
- `TestTurnOnTwoStep`: setup, a wrong code is refused, a right code enables it, the same code can't sign in, the next step can.
- `TestEnableWithoutSetup`
- `TestSetUpTwice`
- `TestTurnOffTwoStep`
- `TestTwoStepCodeGuessesLock`
- `TestResetTOTPTurnsOff`
- The existing login, replay and lockout tests run with two-step on.

## Task 2: HTTP routes and CLI

**Files:** `backend/internal/httpapi/admin.go`, `backend/internal/httpapi/admin_test.go`, `backend/cmd/vesmo/cli.go`, `backend/cmd/vesmo/main_test.go`, `backend/cmd/vesmo/serve_1b_test.go`.

- Routes and codes: see the spec's API table.
- Audit: `admin.two_step.on` and `admin.two_step.off`.

**Tests:**
- `TestAdminLoginWithoutCode`
- `TestAdminLoginCodeRequired`
- `TestAdminTwoStepFlow`: setup, enable and disable, with 400 `bad_code`, 409s and audit rows.
- `admin create` prints no `otpauth` link.
- `reset-totp` says two-step is off.

## Task 3: Admin panel

**Files:**
- `admin/app/login/page.tsx` and its test
- `admin/components/TwoStepSection.tsx` and its test
- `admin/app/(panel)/settings/page.tsx`
- `admin/lib/types.ts`
- `admin/package.json`, which adds `qrcode@1.5.4` and `@types/qrcode@1.5.6`

**Tests:**
- Login: sign-in without a code; `code_required` shows the code box and resends with the code.
- Two-step section, off: setup shows the QR and the key; a wrong code shows an error and does not sign out; a right code shows "On".
- Two-step section, on: turning off needs a code.

## Task 4: Docs

- `backend/README.md`: the admin CLI lines and the password minimum.
- `admin/README.md`: describe sign-in if it mentions the code.
