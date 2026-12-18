-- +goose Up
-- What Google really collected for each Google Play sale, from its Orders
-- API, in the buyer's currency (micros: millionths of the major unit).
-- play_test marks licence-tester purchases, which Google doesn't charge.
ALTER TABLE payments
  ADD COLUMN play_test boolean NOT NULL DEFAULT false,
  ADD COLUMN play_currency text,
  ADD COLUMN play_total_micros bigint,
  ADD COLUMN play_tax_micros bigint,
  ADD COLUMN play_payout_micros bigint,
  ADD COLUMN play_order_at timestamptz;
CREATE INDEX payments_play_order_idx ON payments (settled_at)
  WHERE provider = 'play' AND status = 'succeeded' AND play_order_at IS NULL;

-- +goose Down
DROP INDEX payments_play_order_idx;
ALTER TABLE payments
  DROP COLUMN play_order_at,
  DROP COLUMN play_payout_micros,
  DROP COLUMN play_tax_micros,
  DROP COLUMN play_total_micros,
  DROP COLUMN play_currency,
  DROP COLUMN play_test;
