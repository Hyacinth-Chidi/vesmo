-- +goose Up
-- A Google Play pack carries only its product ID now: its price is set in Play
-- Console, and every Play sale is recorded in US dollars. play_kobo stays,
-- unused, so the previous release still runs after a rollback; a later
-- release drops it.
-- +goose StatementBegin
DO $$
DECLARE
  c text;
BEGIN
  FOR c IN SELECT conname FROM pg_constraint
            WHERE conrelid = 'packs'::regclass AND contype = 'c'
              AND pg_get_constraintdef(oid) LIKE '%play_kobo IS NULL%'
  LOOP
    EXECUTE format('ALTER TABLE packs DROP CONSTRAINT %I', c);
  END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE packs ADD CONSTRAINT packs_play_product_and_price
  CHECK ((play_product_id IS NULL) = (play_kobo IS NULL)) NOT VALID;
