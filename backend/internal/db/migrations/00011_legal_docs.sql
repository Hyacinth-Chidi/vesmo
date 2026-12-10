-- +goose Up
-- Terms, privacy and delete-account pages, edited by the owner in the admin
-- panel (Markdown). A missing row means the default shipped with the binary.
CREATE TABLE legal_docs (
  doc text PRIMARY KEY CHECK (doc IN ('terms', 'privacy', 'delete-account')),
  title text NOT NULL CHECK (length(btrim(title)) > 0),
  body text NOT NULL CHECK (length(btrim(body)) > 0 AND octet_length(body) <= 102400),
  updated_at timestamptz NOT NULL DEFAULT now(),
  updated_by bigint REFERENCES admins (id)
);

-- +goose Down
DROP TABLE legal_docs;
