# Account deletion — decisions

From executing [the plan](superpowers/plans/2026-12-11-account-deletion.md). Final review: self-review (no subagents, by owner rule).

## Rulings

- Task 1: Ruling: new ledger kind 'forfeit' (negative, needs a reason, no admin) writes off a positive balance on deletion; negative balances are left as they are — cost if wrong: admin reports that group by kind show a new value.
- Task 1: Ruling: a second delete with an old access token answers 401 signed_out "This account was deleted." — access tokens stay valid up to 15 minutes after deletion but the account holds nothing (balance 0, no sessions) — cost if wrong: a 15-minute window where the old token can read the empty account.
- Task 1: Ruling: accounts with no password (future Google sign-in) confirm with their account email — none.
- Task 2: Ruling: after deletion the session sets the existing notice ("Your account was deleted."), so the shell's snackbar shows it on whichever tab is open — none.
- Task 2: Ruling: if the server answers active_orders (a number started on another device after the sheet opened), the sheet switches to the "finish it first" state — none.

## Deferred minors

- Final: minor (deferred): admin customer list shows deleted accounts as deleted-<id>@deleted.invalid with no "deleted" badge.
- Final: minor (deferred): access tokens issued before deletion stay valid for up to 15 minutes (the account is empty).
