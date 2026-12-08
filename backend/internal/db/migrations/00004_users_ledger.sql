-- +goose Up
CREATE TABLE users (
  id bigserial PRIMARY KEY,
  public_id uuid UNIQUE NOT NULL DEFAULT gen_random_uuid(),
  email text UNIQUE NOT NULL,
  email_verified_at timestamptz,
  password_hash text,
  google_sub text UNIQUE,
  name text NOT NULL DEFAULT '',
  balance bigint NOT NULL DEFAULT 0,
  blocked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE ledger_entries (
  id bigserial PRIMARY KEY,
  user_id bigint NOT NULL REFERENCES users (id),
  kind text NOT NULL CHECK (kind IN ('topup','bonus','purchase','refund','reversal','adjustment')),
  amount bigint NOT NULL CHECK (amount <> 0),
  order_id bigint,
  payment_id bigint,
  admin_id bigint,
  reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ledger_purchase_order_uq ON ledger_entries (order_id) WHERE kind = 'purchase';
CREATE UNIQUE INDEX ledger_refund_order_uq ON ledger_entries (order_id) WHERE kind = 'refund';
CREATE UNIQUE INDEX ledger_topup_payment_uq ON ledger_entries (payment_id) WHERE kind = 'topup';
CREATE UNIQUE INDEX ledger_reversal_payment_uq ON ledger_entries (payment_id) WHERE kind = 'reversal';
CREATE INDEX ledger_user_idx ON ledger_entries (user_id, id DESC);

-- +goose Down
DROP TABLE ledger_entries;
DROP TABLE users;
