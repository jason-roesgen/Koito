-- +goose Up
ALTER TABLE api_keys ADD COLUMN listening_source TEXT NOT NULL DEFAULT 'unknown'
    CHECK (listening_source IN ('unknown', 'navidrome'));

-- +goose Down
ALTER TABLE api_keys DROP COLUMN listening_source;
