-- +goose Up
CREATE TABLE orders (
  id bigserial PRIMARY KEY,
  public_id uuid UNIQUE NOT NULL DEFAULT gen_random_uuid(),
  user_id bigint NOT NULL REFERENCES users (id),
  product text NOT NULL,
  country text NOT NULL,
  credits bigint NOT NULL,
  max_cost_usd4 bigint NOT NULL,
  cost_usd4 bigint,
  fx_kobo_per_usd bigint NOT NULL,
  credit_value_kobo bigint NOT NULL,
  status text NOT NULL CHECK (status IN ('CREATED','ACTIVE','COMPLETED','REFUNDED','FAILED')),
  fivesim_id bigint UNIQUE,
  phone text,
  operator text,
  expires_at timestamptz,
  finished_at timestamptz,
  needs_review boolean NOT NULL DEFAULT false,
  problem_note text,
  idempotency_key text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (user_id, idempotency_key)
);
CREATE INDEX orders_open_idx ON orders (status) WHERE status IN ('CREATED','ACTIVE');
CREATE INDEX orders_user_idx ON orders (user_id, id DESC);

CREATE TABLE order_sms (
  id bigserial PRIMARY KEY,
  order_id bigint NOT NULL REFERENCES orders (id),
  sender text,
  text text NOT NULL,
  code text,
  received_at timestamptz NOT NULL,
  UNIQUE (order_id, received_at, text)
);

CREATE TABLE order_events (
  id bigserial PRIMARY KEY,
  order_id bigint NOT NULL REFERENCES orders (id),
  from_status text,
  to_status text NOT NULL,
  note text NOT NULL DEFAULT '',
  at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX order_events_order_idx ON order_events (order_id, id);

ALTER TABLE ledger_entries
  ADD CONSTRAINT ledger_entries_order_fk FOREIGN KEY (order_id) REFERENCES orders (id);

-- +goose Down
ALTER TABLE ledger_entries DROP CONSTRAINT ledger_entries_order_fk;
DROP TABLE order_events;
DROP TABLE order_sms;
DROP TABLE orders;
