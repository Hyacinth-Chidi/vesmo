# Account deletion — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans (owner: native, no subagents).

**Goal:** People can delete their Vesmo account from the app's Account tab.
**Spec:** `docs/superpowers/specs/2026-12-11-account-deletion-design.md`

## Global Constraints
- Copy exactly as in the mockup; vCredits with the V coin; danger red `#E5484D` button.
- One transaction on the server; nothing partial if any step fails.

## Review Focus
1. Wrong password many times → rate-limited like sign-in.
2. Negative balance (after a reversal) → no forfeit entry; deletion still works.
3. Deleting twice / with an old access token → no crash, clear error.
4. Network failure mid-delete → the app stays signed in and shows the error.

### Task 1: Backend
**Files:** migration `00012_account_deletion.sql` (users.deleted_at, ledger kind `forfeit`), `internal/ledger/ledger.go` (KindForfeit: negative, needs reason), `internal/auth/delete.go`, `httpapi` route + tests.
- Tests: wrong password 403 and nothing changes; active order 409; success anonymises user, zeroes balance with one forfeit entry, deletes sessions/codes/push tokens/SMS, old refresh token fails, old email can register again; negative balance → no forfeit; no-password account confirms with email; rate limited.
- Commit: `feat(backend): delete account`

### Task 2: App
**Files:** `lib/api/*` (`deleteAccount(password)`), `lib/state/session.dart` (`deleteAccount`), `lib/ui/screens/delete_account_sheet.dart`, `account_screen.dart`, fake API, tests.
- Tests: row opens sheet with balance shown; active number shows the warning and "See my numbers" → /orders; button disabled until a password is typed; wrong password shows "That password isn't right."; success signs out, shows "Your account was deleted.", guest buttons appear.
- Commit: `feat(app): delete account from the Account tab`

### Task 3: Words
**Files:** `backend/internal/legal/defaults/delete-account.md`, `landing/app/page.tsx` FAQ.
- Commit: `docs: delete account in the app`
