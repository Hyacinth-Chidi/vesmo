-- +goose Up
CREATE TABLE reconcile_items (
  id bigserial PRIMARY KEY,
  kind text NOT NULL,
  ref text NOT NULL,
  detail text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  resolved_at timestamptz,
  UNIQUE (kind, ref)
);

-- +goose Down
DROP TABLE reconcile_items;
