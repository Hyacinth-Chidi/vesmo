# Optional two-step sign-in for admins — design

Approved by the owner on 2026-12-14.

## Why

The owner wants to create the first admin with an 8-character password and
sign in without an authenticator app, and to turn the app code on later from
the admin panel's Settings, if they choose.

## What changes

- **Password:** admin passwords are at least 8 characters (was 12); the
  maximum stays 72 (bcrypt's limit).
- **Creating an admin** (`vesmo admin create`): email and password only. No
  authenticator link. Two-step sign-in starts off.
- **Sign-in:**
  - Two-step off: email and password.
  - Two-step on: after a correct password, the API answers
    `401 code_required`, and the panel shows a 6-digit code box.
  - A correct password without a code is not counted as a failed attempt.
    Wrong passwords and wrong codes are counted (5 lock the account for
    15 minutes), as today.
- **Settings → "Two-step sign-in":**
  - Off: "Turn on" shows a QR code and the setup key. Two-step switches on
    only after the admin types a working code, so a bad scan can't lock
    anyone out.
  - On: "Turn off" asks for a current code.
  - Both are written to the audit log (`admin.two_step.on`,
    `admin.two_step.off`).
- **Lost phone:** `vesmo admin reset-totp --email …` turns two-step off and
  signs the admin out everywhere. They then sign in with the password and can
  turn it on again.

## Constraints

- The migration only relaxes and adds columns, so the previous release keeps
  running after a rollback. An old release can't sign in an admin who has
  two-step off: it always asks for a code.
- A wrong code in Settings answers 400, never 401. The panel treats a 401
  outside sign-in as "signed out".
- Codes stay single-use: the code that confirms turning on can't be reused to
  sign in.
- The QR code is drawn in the browser (`qrcode` package, SVG) from the
  `otpauth://` link. The secret never leaves the API except in that one
  setup answer.

## Approaches considered

- **Optional code box on the sign-in form** (always visible, "leave empty if
  off"). Simplest, but confusing, and it hides whether the code was needed.
- **Two steps: password, then code only when needed** (chosen). The usual
  pattern; the cost is that a correct password is revealed before the code,
  which the lockout still limits.
- **QR drawn by the backend** (Go QR library). Keeps the frontend lighter but
  adds a Go dependency for one screen; the browser library is well known.

## API

| Route | Body | Answers |
|---|---|---|
| `POST /admin/v1/login` | `email, password, code?` | 200 session · 401 `bad_login` · 401 `code_required` · 423 `locked` |
| `GET /admin/v1/me` | — | `{id, email, two_step}` |
| `POST /admin/v1/me/two-step/setup` | — | `{key, uri}` · 409 `two_step_on` |
| `POST /admin/v1/me/two-step/enable` | `code` | 200 · 400 `bad_code` · 409 `no_setup` · 423 `locked` |
| `POST /admin/v1/me/two-step/disable` | `code` | 200 · 400 `bad_code` · 409 `two_step_off` · 423 `locked` |
