-- +goose Up
-- Account deletion keeps the user row (payments and the ledger reference it)
-- but anonymises it; a positive balance is written off with a 'forfeit' entry.
ALTER TABLE users ADD COLUMN deleted_at timestamptz;
ALTER TABLE ledger_entries DROP CONSTRAINT ledger_entries_kind_check;
ALTER TABLE ledger_entries ADD CONSTRAINT ledger_entries_kind_check
  CHECK (kind IN ('topup','bonus','purchase','refund','reversal','adjustment','forfeit'));

-- +goose Down
ALTER TABLE ledger_entries DROP CONSTRAINT ledger_entries_kind_check;
ALTER TABLE ledger_entries ADD CONSTRAINT ledger_entries_kind_check
  CHECK (kind IN ('topup','bonus','purchase','refund','reversal','adjustment'));
ALTER TABLE users DROP COLUMN deleted_at;
