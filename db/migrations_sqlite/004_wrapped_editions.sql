-- +goose Up
CREATE TABLE wrapped_editions (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    info TEXT NOT NULL,
    payload BLOB NOT NULL
);
CREATE INDEX idx_wrapped_editions_owner ON wrapped_editions(user_id, created_at DESC, id);

-- +goose Down
DROP TABLE wrapped_editions;
