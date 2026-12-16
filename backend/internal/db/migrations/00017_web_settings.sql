-- +goose Up
-- Settings for Vesmo on the web. website_url is where website sign-ins must
-- come from; google_web_client_id is the Google sign-in ID for the website;
-- korapay_public_key opens Korapay's pop-up checkout there. None is secret.
ALTER TABLE settings
  ADD COLUMN website_url text NOT NULL DEFAULT 'https://vesmo.techfamz.com',
  ADD COLUMN google_web_client_id text NOT NULL DEFAULT '',
  ADD COLUMN korapay_public_key text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE settings
  DROP COLUMN website_url,
  DROP COLUMN google_web_client_id,
  DROP COLUMN korapay_public_key;
