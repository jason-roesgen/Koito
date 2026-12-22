-- +goose Up
CREATE TABLE spotify_import_accounts (
    owner INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    id TEXT NOT NULL CHECK (length(id)=32 AND id NOT GLOB '*[^0-9a-f]*'),
    label TEXT NOT NULL CHECK (length(label) BETWEEN 1 AND 80),
    PRIMARY KEY (owner,id)
) WITHOUT ROWID;

-- +goose Down
DROP TABLE spotify_import_accounts;
