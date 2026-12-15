-- +goose Up
ALTER TABLE spotify_import_plans ADD COLUMN retired INTEGER NOT NULL DEFAULT 0 CHECK (retired IN (0,1));
DROP INDEX spotify_one_approved_plan;
CREATE UNIQUE INDEX spotify_one_approved_plan ON spotify_import_plans(owner,account)
    WHERE approved_at IS NOT NULL AND retired=0;
ALTER TABLE spotify_plan_occurrences ADD COLUMN execution_outcome TEXT NOT NULL DEFAULT 'pending'
    CHECK (execution_outcome IN ('pending','committed','replayed'));
CREATE INDEX spotify_execution_pending ON spotify_plan_occurrences(group_id,file_digest,ordinal)
    WHERE execution_outcome='pending';

CREATE TABLE spotify_executions (
    plan TEXT PRIMARY KEY REFERENCES spotify_import_plans(id) ON DELETE CASCADE,
    revision INTEGER NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('running','cancel_requested','paused','review_required','completed','failed')),
    lease TEXT, lease_until INTEGER NOT NULL DEFAULT 0,
    total INTEGER NOT NULL, excluded INTEGER NOT NULL, committed INTEGER NOT NULL DEFAULT 0,
    replayed INTEGER NOT NULL DEFAULT 0, message TEXT NOT NULL DEFAULT '',
    group_cursor INTEGER NOT NULL DEFAULT 0, file_cursor TEXT NOT NULL DEFAULT '', ordinal_cursor INTEGER NOT NULL DEFAULT 0,
    CHECK (committed + replayed <= total)
);
CREATE TABLE spotify_execution_recordings (
    plan TEXT NOT NULL REFERENCES spotify_executions(plan) ON DELETE CASCADE,
    recording TEXT NOT NULL,
    track INTEGER NOT NULL,
    PRIMARY KEY(plan,recording)
) WITHOUT ROWID;
CREATE TABLE spotify_replay_links (
    owner INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account TEXT NOT NULL,
    occurrence TEXT NOT NULL,
    origin TEXT NOT NULL,
    event INTEGER NOT NULL REFERENCES listens(event_id) ON DELETE CASCADE,
    PRIMARY KEY(owner,account,occurrence),
    UNIQUE(owner,origin)
) WITHOUT ROWID;
CREATE INDEX spotify_replay_links_event ON spotify_replay_links(event);
CREATE INDEX spotify_canonical_occurrence ON listens(user_id,replay_namespace,substr(external_key,66,32))
    WHERE ingestion='spotify_import' AND external_key IS NOT NULL;

-- Keep the reviewed time facts immutable while allowing track merges and source corrections.
-- +goose StatementBegin
CREATE TRIGGER spotify_committed_timestamp_immutable
BEFORE UPDATE OF listened_at,listened_at_nanos,measured_ms,ingestion,spotify_timestamp_evidence ON listens
WHEN OLD.spotify_timestamp_evidence IS NOT NULL AND (
    OLD.listened_at IS NOT NEW.listened_at OR OLD.listened_at_nanos IS NOT NEW.listened_at_nanos OR OLD.measured_ms IS NOT NEW.measured_ms
    OR OLD.ingestion IS NOT NEW.ingestion OR OLD.spotify_timestamp_evidence IS NOT NEW.spotify_timestamp_evidence)
BEGIN
    SELECT RAISE(ABORT,'committed Spotify evidence is immutable');
END;
-- +goose StatementEnd

-- The lease and progress tables must be kept with the rest of the database.
-- +goose Down
CREATE TEMP TABLE restore_pre_016_backup (n INTEGER CONSTRAINT restore_pre_016_backup CHECK (n=0));
INSERT INTO restore_pre_016_backup VALUES (1);
