-- +goose Up
CREATE TABLE admins (
  id bigserial PRIMARY KEY,
  email text UNIQUE NOT NULL,
  password_hash text NOT NULL,
  totp_nonce bytea NOT NULL,
  totp_ct bytea NOT NULL,
  totp_last_step bigint NOT NULL DEFAULT 0,
  failed_logins int NOT NULL DEFAULT 0,
  locked_until timestamptz,
  disabled_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE admin_sessions (
  id bigserial PRIMARY KEY,
  admin_id bigint NOT NULL REFERENCES admins (id),
  token_hash bytea UNIQUE NOT NULL,
  ip text NOT NULL DEFAULT '',
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE audit_log (
  id bigserial PRIMARY KEY,
  admin_id bigint REFERENCES admins (id),
  action text NOT NULL,
  target text NOT NULL DEFAULT '',
  detail jsonb NOT NULL DEFAULT '{}',
  ip text NOT NULL DEFAULT '',
  at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_at_idx ON audit_log (id DESC);
CREATE TABLE alerts (
  id bigserial PRIMARY KEY,
  key text NOT NULL,
  message text NOT NULL,
  count int NOT NULL DEFAULT 1,
  first_at timestamptz NOT NULL DEFAULT now(),
  last_at timestamptz NOT NULL DEFAULT now(),
  emailed_at timestamptz,
  resolved_at timestamptz
);
CREATE UNIQUE INDEX alerts_open_key_uq ON alerts (key) WHERE resolved_at IS NULL;
CREATE TABLE fx_history (
  id bigserial PRIMARY KEY,
  fx_kobo_per_usd bigint NOT NULL,
  admin_id bigint REFERENCES admins (id),
  at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE ledger_entries
  ADD CONSTRAINT ledger_entries_admin_fk FOREIGN KEY (admin_id) REFERENCES admins (id);

-- +goose Down
ALTER TABLE ledger_entries DROP CONSTRAINT ledger_entries_admin_fk;
DROP TABLE fx_history;
DROP TABLE alerts;
DROP TABLE audit_log;
DROP TABLE admin_sessions;
DROP TABLE admins;
