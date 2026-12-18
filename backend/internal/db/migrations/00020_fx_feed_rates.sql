-- +goose Up
-- The daily feed's rate for every currency, not only the ones Vesmo sells
-- in, so a Google Play sale in any currency can be valued in US dollars.
-- per_usd_e6: units of the currency per 1 USD × 10⁶.
CREATE TABLE fx_feed_rates (
  code text PRIMARY KEY CHECK (code ~ '^[A-Z]{3}$'),
  per_usd_e6 bigint NOT NULL CHECK (per_usd_e6 > 0),
  at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE fx_feed_rates;
