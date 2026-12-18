-- +goose Up
-- korapay_in_app: off hides Korapay in the Android app; the website keeps it.
ALTER TABLE settings ADD COLUMN korapay_in_app boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE settings DROP COLUMN korapay_in_app;
