-- +goose Up
-- This child table has no inbound references. Keep FK enforcement and Goose's transaction.
CREATE TABLE listening_events_new (
    event_id INTEGER PRIMARY KEY AUTOINCREMENT,
    track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    listened_at INTEGER NOT NULL,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL DEFAULT 'unknown' CHECK (source IN ('unknown','navidrome','spotify')),
    provenance TEXT NOT NULL DEFAULT 'unclassified' CHECK (
        (source='unknown' AND provenance='unclassified') OR
        (source<>'unknown' AND provenance IN ('user_confirmed','connection','import_format'))
    ),
    ingestion TEXT NOT NULL DEFAULT 'unknown',
    measured_ms INTEGER CHECK (measured_ms IS NULL OR (typeof(measured_ms)='integer' AND measured_ms>=0)),
    external_key TEXT CHECK (external_key IS NULL OR (source<>'unknown' AND length(trim(external_key))>0))
);
INSERT INTO listening_events_new(event_id,track_id,listened_at,user_id,client)
    SELECT rowid,track_id,listened_at,user_id,client FROM listens;

DROP TABLE listens;
ALTER TABLE listening_events_new RENAME TO listens;
CREATE INDEX idx_listens_listened_at ON listens(listened_at);
CREATE INDEX idx_listens_track_id_listened_at ON listens(track_id,listened_at);
-- The implicit final rowid (= event_id) breaks ties on an export page.
CREATE INDEX idx_listens_owner_time_track ON listens(user_id,listened_at,track_id);
CREATE UNIQUE INDEX idx_listens_external_key ON listens(user_id,source,external_key)
    WHERE external_key IS NOT NULL;

-- +goose Down
-- Deliberately abort rather than dropping provenance, measurements or independent events.
CREATE TEMP TABLE restore_pre_005_backup (n INTEGER CONSTRAINT restore_pre_005_backup CHECK (n=0));
INSERT INTO restore_pre_005_backup VALUES (1);
