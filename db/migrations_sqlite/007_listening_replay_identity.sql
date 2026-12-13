-- +goose Up
-- Rebuild keeps the ownership and measurement fields intact and detaches external keys from source.
DROP TRIGGER trg_delete_orphan_releases;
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
    replay_namespace TEXT NOT NULL DEFAULT 'legacy' CHECK (length(trim(replay_namespace))>0),
    external_key TEXT CHECK (external_key IS NULL OR (replay_namespace<>'legacy' AND length(trim(external_key))>0))
);
INSERT INTO listening_events_new
    (event_id,track_id,listened_at,user_id,client,source,provenance,ingestion,measured_ms,replay_namespace,external_key)
    SELECT event_id,track_id,listened_at,user_id,client,source,provenance,ingestion,measured_ms,
           CASE WHEN source='unknown' THEN 'legacy' ELSE source END,
           external_key
    FROM listens;

-- Preserve IDs already allocated and deleted, even if the table is empty.
INSERT INTO sqlite_sequence(name,seq)
    SELECT 'listening_events_new',seq FROM sqlite_sequence
    WHERE name='listens' AND NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name='listening_events_new');
UPDATE sqlite_sequence
    SET seq=max(seq,coalesce((SELECT seq FROM sqlite_sequence WHERE name='listens'),0))
    WHERE name='listening_events_new';

DROP TABLE listens;
ALTER TABLE listening_events_new RENAME TO listens;
CREATE INDEX idx_listens_listened_at ON listens(listened_at);
CREATE INDEX idx_listens_track_id_listened_at ON listens(track_id,listened_at);
-- The implicit final rowid (= event_id) breaks ties on an export page.
CREATE INDEX idx_listens_owner_time_track ON listens(user_id,listened_at,track_id);
CREATE UNIQUE INDEX idx_listens_external_key ON listens(user_id,replay_namespace,external_key)
    WHERE external_key IS NOT NULL;

-- +goose StatementBegin
CREATE TRIGGER trg_immutable_listen_replay_identity
BEFORE UPDATE OF user_id, replay_namespace, external_key ON listens
WHEN NEW.user_id<>OLD.user_id OR NEW.replay_namespace<>OLD.replay_namespace OR NEW.external_key IS NOT OLD.external_key
BEGIN
    SELECT RAISE(ABORT, 'listening replay identity is immutable');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER trg_delete_orphan_releases
AFTER DELETE ON artist_releases
BEGIN
    DELETE FROM releases
    WHERE id = OLD.release_id
      AND NOT EXISTS (SELECT 1 FROM artist_releases WHERE release_id = OLD.release_id)
      AND NOT EXISTS (
          SELECT 1 FROM tracks t JOIN listens l ON l.track_id = t.id
          WHERE t.release_id = OLD.release_id
      );
END;
-- +goose StatementEnd

-- +goose Down
-- Source and replay namespace can no longer be mapped back without loss.
CREATE TEMP TABLE restore_pre_007_backup (n INTEGER CONSTRAINT restore_pre_007_backup CHECK (n=0));
INSERT INTO restore_pre_007_backup VALUES (1);
