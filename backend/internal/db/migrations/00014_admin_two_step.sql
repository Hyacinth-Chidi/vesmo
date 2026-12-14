-- +goose Up
-- Two-step sign-in becomes optional: it is on when totp_ct is set. A setup in
-- progress waits in totp_pending_* until the admin confirms it with a code.
-- Only relaxes and adds, so the previous release still runs (it just can't
-- sign in an admin whose two-step is off).
ALTER TABLE admins
  ALTER COLUMN totp_nonce DROP NOT NULL,
  ALTER COLUMN totp_ct DROP NOT NULL,
  ADD COLUMN totp_pending_nonce bytea,
  ADD COLUMN totp_pending_ct bytea;

-- +goose Down
-- NOT NULL is not restored: admins with two-step off have no secret.
ALTER TABLE admins
  DROP COLUMN totp_pending_ct,
  DROP COLUMN totp_pending_nonce;
