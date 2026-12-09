-- +goose Up
ALTER TABLE settings
  ADD COLUMN public_api_url text NOT NULL DEFAULT '',
  ADD COLUMN play_package_name text NOT NULL DEFAULT '',
  ADD COLUMN rtdn_audience text NOT NULL DEFAULT '',
  ADD COLUMN rtdn_service_account text NOT NULL DEFAULT '',
  ADD COLUMN owner_alert_email text NOT NULL DEFAULT '',
  ADD COLUMN korapay_fee_bp int NOT NULL DEFAULT 200,
  ADD COLUMN google_external_fee_bp int NOT NULL DEFAULT 1100,
  ADD COLUMN play_fee_bp int NOT NULL DEFAULT 1500;

CREATE TABLE packs (
  id bigserial PRIMARY KEY,
  name text NOT NULL,
  credits bigint NOT NULL CHECK (credits > 0),
  korapay_kobo bigint NOT NULL CHECK (korapay_kobo >= 10000 AND korapay_kobo % 100 = 0),
  play_product_id text UNIQUE,
  play_kobo bigint CHECK (play_kobo > 0),
  badge text NOT NULL DEFAULT '',
  sort int NOT NULL DEFAULT 0,
  active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((play_product_id IS NULL) = (play_kobo IS NULL))
);

CREATE TABLE payments (
  id bigserial PRIMARY KEY,
  public_id uuid UNIQUE NOT NULL DEFAULT gen_random_uuid(),
  reference text UNIQUE NOT NULL,
  user_id bigint NOT NULL REFERENCES users (id),
  provider text NOT NULL CHECK (provider IN ('korapay','play')),
  pack_id bigint NOT NULL REFERENCES packs (id),
  pack_credits bigint NOT NULL,
  expected_kobo bigint NOT NULL,
  std_credits bigint NOT NULL,
  std_kobo bigint NOT NULL,
  status text NOT NULL CHECK (status IN ('pending','succeeded','failed','expired','reversed')),
  paid_kobo bigint,
  provider_fee_kobo bigint NOT NULL DEFAULT 0,
  google_fee_kobo bigint NOT NULL DEFAULT 0,
  credits_granted bigint,
  provider_ref text,
  checkout_url text,
  play_product_id text,
  play_purchase_token text UNIQUE,
  play_consumed_at timestamptz,
  ext_txn_token text,
  google_reported_at timestamptz,
  google_refund_reported_at timestamptz,
  google_report_error text,
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  settled_at timestamptz
);
CREATE INDEX payments_user_idx ON payments (user_id, id DESC);
CREATE INDEX payments_pending_idx ON payments (created_at) WHERE status = 'pending';

ALTER TABLE ledger_entries
  ADD CONSTRAINT ledger_entries_payment_fk FOREIGN KEY (payment_id) REFERENCES payments (id);

CREATE TABLE webhook_events (
  provider text NOT NULL,
  event_id text NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (provider, event_id)
);

-- +goose Down
DROP TABLE webhook_events;
ALTER TABLE ledger_entries DROP CONSTRAINT ledger_entries_payment_fk;
DROP TABLE payments;
DROP TABLE packs;
ALTER TABLE settings
  DROP COLUMN public_api_url,
  DROP COLUMN play_package_name,
  DROP COLUMN rtdn_audience,
  DROP COLUMN rtdn_service_account,
  DROP COLUMN owner_alert_email,
  DROP COLUMN korapay_fee_bp,
  DROP COLUMN google_external_fee_bp,
  DROP COLUMN play_fee_bp;
