-- +goose Up
-- The latest staged result is committed in the same transaction as history.
CREATE TABLE portable_restore_receipts (
    owner INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    job TEXT NOT NULL,
    inserted INTEGER NOT NULL CHECK (inserted >= 0),
    replays INTEGER NOT NULL CHECK (replays >= 0)
);

-- +goose Down
-- Use the compatible backup to keep recovery receipts alongside their history.
CREATE TEMP TABLE restore_pre_019_backup (n INTEGER CHECK (n=0));
INSERT INTO restore_pre_019_backup VALUES (1);
