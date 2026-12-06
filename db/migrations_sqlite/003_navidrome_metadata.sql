-- +goose Up
CREATE TABLE navidrome_metadata_sync (
    source TEXT PRIMARY KEY,
    observed_at INTEGER NOT NULL,
    report TEXT NOT NULL
);

CREATE TABLE navidrome_album_metadata (
    source TEXT NOT NULL REFERENCES navidrome_metadata_sync(source) ON DELETE CASCADE,
    external_id TEXT NOT NULL,
    metadata TEXT NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (source, external_id)
);

CREATE TABLE navidrome_track_metadata (
    source TEXT NOT NULL REFERENCES navidrome_metadata_sync(source) ON DELETE CASCADE,
    track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    external_id TEXT NOT NULL,
    album_id TEXT,
    method TEXT NOT NULL,
    metadata TEXT NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (source, track_id),
    UNIQUE (source, external_id),
    FOREIGN KEY (source, album_id) REFERENCES navidrome_album_metadata(source, external_id)
);

-- +goose Down
DROP TABLE navidrome_track_metadata;
DROP TABLE navidrome_album_metadata;
DROP TABLE navidrome_metadata_sync;
