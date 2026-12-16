-- +goose Up
-- Prices in the customer's currency. Only adds: the previous release keeps
-- running on this schema, because this release keeps writing the naira
-- columns it reads (settings.fx_kobo_per_usd and credit_value_kobo,
-- packs.korapay_kobo, the orders' naira snapshot).

-- One row per currency Korapay collects, plus USD for everyone else.
-- rate_e4: minor units per 1 USD × 10⁴. pinned_rate_e4 overrides the feed.
CREATE TABLE currencies (
  code text PRIMARY KEY,
  symbol text NOT NULL,
  digits int NOT NULL CHECK (digits IN (0, 2)),
  enabled boolean NOT NULL DEFAULT false,
  rate_e4 bigint NOT NULL DEFAULT 0 CHECK (rate_e4 >= 0),
  rate_at timestamptz,
  pinned_rate_e4 bigint CHECK (pinned_rate_e4 > 0),
  margin_bp int NOT NULL DEFAULT 500 CHECK (margin_bp BETWEEN 0 AND 5000),
  step_minor bigint NOT NULL CHECK (step_minor >= 1),
  min_minor bigint NOT NULL DEFAULT 0 CHECK (min_minor >= 0),
  updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO currencies (code, symbol, digits, enabled, rate_e4, rate_at, margin_bp, step_minor, min_minor) VALUES
  ('NGN', '₦', 2, true, 0, NULL, 500, 5000, 10000),
  ('KES', 'KSh', 2, false, 0, NULL, 500, 500, 0),
  ('GHS', 'GH₵', 2, false, 0, NULL, 500, 100, 0),
  ('ZAR', 'R', 2, false, 0, NULL, 500, 100, 0),
  ('XOF', 'CFA', 0, false, 0, NULL, 500, 50, 0),
  ('XAF', 'FCFA', 0, false, 0, NULL, 500, 50, 0),
  ('EGP', 'E£', 2, false, 0, NULL, 500, 500, 0),
  ('TZS', 'TSh', 2, false, 0, NULL, 500, 50000, 0),
  ('USD', '$', 2, true, 1000000, now(), 0, 1, 0);
-- Nigerian prices don't move at switch-over: naira keeps today's rate until
-- the owner clears the pin.
UPDATE currencies SET pinned_rate_e4 = s.fx_kobo_per_usd * 10000
  FROM settings s WHERE code = 'NGN' AND s.fx_kobo_per_usd > 0;

-- The vCredit value in millionths of a dollar. Google's external-billing fee
-- applies only inside its billing choice program, which Nigeria isn't in yet.
ALTER TABLE settings ADD COLUMN credit_value_usd6 bigint NOT NULL DEFAULT 0 CHECK (credit_value_usd6 >= 0);
UPDATE settings SET credit_value_usd6 = round(credit_value_kobo::numeric * 1000000 / fx_kobo_per_usd)
  WHERE fx_kobo_per_usd > 0;
UPDATE settings SET google_external_fee_bp = 0;

-- A pack's base price is in US cents; its naira price becomes a fixed price.
ALTER TABLE packs ADD COLUMN usd_cents bigint NOT NULL DEFAULT 0 CHECK (usd_cents >= 0);
UPDATE packs SET usd_cents = round(korapay_kobo::numeric * 100 / s.fx_kobo_per_usd)
  FROM settings s WHERE s.fx_kobo_per_usd > 0;
COMMENT ON COLUMN packs.korapay_kobo IS 'the current naira price, kept for the previous release and older apps';
CREATE TABLE pack_prices (
  pack_id bigint NOT NULL REFERENCES packs (id) ON DELETE CASCADE,
  currency text NOT NULL REFERENCES currencies (code),
  fixed_minor bigint NOT NULL CHECK (fixed_minor > 0),
  PRIMARY KEY (pack_id, currency)
);
INSERT INTO pack_prices (pack_id, currency, fixed_minor) SELECT id, 'NGN', korapay_kobo FROM packs;

-- Payments carry their currency, the rate they were priced at and their
-- dollar value. Existing payments were all naira.
ALTER TABLE payments
  ADD COLUMN currency text NOT NULL DEFAULT 'NGN' REFERENCES currencies (code),
  ADD COLUMN rate_e4 bigint CHECK (rate_e4 > 0),
  ADD COLUMN paid_usd4 bigint,
  ADD COLUMN fees_usd4 bigint;
UPDATE payments p SET rate_e4 = 10000 * COALESCE(
    (SELECT h.fx_kobo_per_usd FROM fx_history h
      WHERE h.at <= COALESCE(p.settled_at, p.created_at) ORDER BY h.at DESC LIMIT 1),
    (SELECT NULLIF(s.fx_kobo_per_usd, 0) FROM settings s));
UPDATE payments SET
    paid_usd4 = paid_kobo * 100000000 / rate_e4,
    fees_usd4 = (provider_fee_kobo + google_fee_kobo) * 100000000 / rate_e4
  WHERE paid_kobo IS NOT NULL AND rate_e4 IS NOT NULL;
COMMENT ON COLUMN payments.expected_kobo IS 'minor units of payments.currency';
COMMENT ON COLUMN payments.std_kobo IS 'minor units of payments.currency';
COMMENT ON COLUMN payments.paid_kobo IS 'minor units of payments.currency';
COMMENT ON COLUMN payments.provider_fee_kobo IS 'minor units of payments.currency';
COMMENT ON COLUMN payments.google_fee_kobo IS 'minor units of payments.currency';

-- Orders snapshot the vCredit value in dollars. The naira snapshot gets
-- defaults so the new release can leave it out.
ALTER TABLE orders
  ADD COLUMN credit_value_usd6 bigint,
  ALTER COLUMN fx_kobo_per_usd SET DEFAULT 0,
  ALTER COLUMN credit_value_kobo SET DEFAULT 0;
UPDATE orders SET credit_value_usd6 = round(credit_value_kobo::numeric * 1000000 / fx_kobo_per_usd)
  WHERE fx_kobo_per_usd > 0;

-- +goose Down
ALTER TABLE orders
  DROP COLUMN credit_value_usd6,
  ALTER COLUMN fx_kobo_per_usd DROP DEFAULT,
  ALTER COLUMN credit_value_kobo DROP DEFAULT;
ALTER TABLE payments
  DROP COLUMN fees_usd4,
  DROP COLUMN paid_usd4,
  DROP COLUMN rate_e4,
  DROP COLUMN currency;
DROP TABLE pack_prices;
ALTER TABLE packs DROP COLUMN usd_cents;
ALTER TABLE settings DROP COLUMN credit_value_usd6;
DROP TABLE currencies;
