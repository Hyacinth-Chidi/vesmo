-- +goose Up
-- Logos the owner uploads in the admin panel; they override the bundled set.
CREATE TABLE service_logos (
  product text PRIMARY KEY,
  content_type text NOT NULL CHECK (content_type IN ('image/png', 'image/webp', 'image/svg+xml')),
  data bytea NOT NULL CHECK (octet_length(data) BETWEEN 1 AND 262144),
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE service_logos;
