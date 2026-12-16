-- +goose Up
-- Which client a refresh token belongs to: the app keeps sessions for 60 days
-- since last use, the website for 30. Existing tokens are the app's.
ALTER TABLE refresh_tokens ADD COLUMN client text NOT NULL DEFAULT 'app' CHECK (client IN ('app', 'web'));

-- +goose Down
ALTER TABLE refresh_tokens DROP COLUMN client;
