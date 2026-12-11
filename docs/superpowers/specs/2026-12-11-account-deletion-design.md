# Account deletion — design (short)

Approved by the owner on 2026-12-11 from the mockup
`.superpowers/brainstorm/1887-1796979072/content/delete-account.html`.

**Why:** Google Play requires apps with sign-up to let people delete their
account in the app (and on the web — the site's Delete account page).

**What the person sees:** a red "Delete account" row at the bottom of the
Account tab opens a sheet. If a number is still active (CREATED/ACTIVE), the
sheet says to finish or cancel it first, with "See my numbers". Otherwise it
lists what happens (vCredit balance lost and not payable; name, email,
password, messages and codes erased; payment records kept without name or
email), asks for the password, and has a red "Delete my account" and "Keep my
account". On success the person is signed out with "Your account was deleted."

**What the server does** (`POST /v1/me/delete {password}`, rate-limited like
sign-in), in one transaction:
- wrong password → 403 `wrong_password`; active number → 409 `active_orders`
- positive balance → a new ledger kind **`forfeit`** (negative, reason
  "account deleted") so the balance becomes 0 and the books show why
- user row kept (payments and ledger reference it) but anonymised: email
  `deleted-<public_id>@deleted.invalid`, name '', password and Google id
  cleared, email unverified, `deleted_at` set
- refresh tokens, email codes and push tokens deleted; the account's
  `order_sms` rows deleted and order problem notes cleared
- the email can register again as a new account

**Approaches:** deleting the user row outright (impossible: payments and
ledger must stay by law) vs anonymising in place (chosen). Confirming with
password (chosen) vs typing "DELETE" (doesn't stop someone holding an unlocked
phone).

**Non-goals:** Google-account deletion UI (Google sign-in isn't in the app
yet; the API accepts the account email instead of a password for accounts
with no password); admin-side delete.

**Also:** the default Delete account page text and the site's FAQ answer say
it can be done in the app.
