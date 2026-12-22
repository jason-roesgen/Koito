-- +goose Up
CREATE TABLE wrapped_personal_editions (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL DEFAULT '',
    saved_at INTEGER,
    expires_at INTEGER NOT NULL,
    info TEXT NOT NULL,
    payload BLOB NOT NULL,
    CHECK ((saved_at IS NULL AND name = '') OR (saved_at IS NOT NULL AND name <> ''))
);
CREATE INDEX idx_wrapped_personal_editions_owner ON wrapped_personal_editions(user_id, saved_at DESC, id);

-- +goose Down
-- If personal snapshots exist, roll back from the schema-019 backup instead.
CREATE TEMP TABLE wrapped_pre_020_backup (n INTEGER CHECK (n=0));
INSERT INTO wrapped_pre_020_backup SELECT COUNT(*) FROM wrapped_personal_editions WHERE saved_at IS NOT NULL;
DROP TABLE wrapped_pre_020_backup;
DROP TABLE wrapped_personal_editions;
