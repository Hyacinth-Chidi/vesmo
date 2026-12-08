-- +goose Up
CREATE TABLE settings (
  id int PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  fx_kobo_per_usd bigint NOT NULL DEFAULT 0,
  default_markup_bp bigint NOT NULL DEFAULT 3000,
  credit_value_kobo bigint NOT NULL DEFAULT 0,
  min_price_credits bigint NOT NULL DEFAULT 10,
  min_success_rate_bp int NOT NULL DEFAULT 0,
  max_active_orders int NOT NULL DEFAULT 3,
  cancel_limit_per_hour int NOT NULL DEFAULT 5,
  low_balance_usd4 bigint NOT NULL DEFAULT 50000,
  updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO settings DEFAULT VALUES;

-- +goose Down
DROP TABLE settings;
