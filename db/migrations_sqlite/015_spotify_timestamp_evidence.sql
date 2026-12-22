-- +goose Up
ALTER TABLE listens ADD COLUMN spotify_timestamp_evidence TEXT
    CHECK (spotify_timestamp_evidence IS NULL OR (ingestion='spotify_import' AND json_valid(spotify_timestamp_evidence)));
ALTER TABLE listens ADD COLUMN spotify_offline_ms INTEGER GENERATED ALWAYS AS
    (json_extract(spotify_timestamp_evidence,'$.offline_unix_ms')) VIRTUAL;
CREATE INDEX spotify_listen_offline_lookup ON listens(user_id,replay_namespace,spotify_offline_ms)
    WHERE spotify_offline_ms IS NOT NULL;
ALTER TABLE spotify_plan_occurrences ADD COLUMN spotify_timestamp_evidence TEXT
    CHECK (spotify_timestamp_evidence IS NULL OR json_valid(spotify_timestamp_evidence));
ALTER TABLE spotify_plan_occurrences ADD COLUMN offline_second INTEGER GENERATED ALWAYS AS
    (json_extract(spotify_timestamp_evidence,'$.offline_unix_ms') / 1000) VIRTUAL;

-- Earlier approvals did not account for offline replay and overlap evidence.
UPDATE spotify_import_plans SET catalog_stale=1,challenge_hash=NULL,challenge_expires=NULL;
UPDATE spotify_plan_catalog_revision SET revision=revision+1;

DROP TRIGGER spotify_review_listens_insert;
DROP TRIGGER spotify_review_listens_delete;
DROP TRIGGER spotify_review_listens_update;

-- Restrict invalidation to actual observation seconds even when the exported
-- and offline dates are far apart.
-- +goose StatementBegin
CREATE TRIGGER spotify_review_listens_insert AFTER INSERT ON listens BEGIN
    INSERT INTO spotify_plan_history_revision
      SELECT NEW.user_id,NEW.spotify_offline_ms/86400000,1 WHERE NEW.spotify_offline_ms IS NOT NULL
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
    UPDATE spotify_import_plans SET history_stale=1
    WHERE owner=NEW.user_id AND history_stale=0 AND
        (NEW.listened_at BETWEEN first_second AND last_second OR NEW.spotify_offline_ms/1000 BETWEEN first_second AND last_second)
        AND EXISTS (SELECT 1 FROM spotify_plan_groups g JOIN spotify_plan_occurrences o ON o.group_id=g.id
            WHERE g.plan=spotify_import_plans.id AND
                (o.second IN (NEW.listened_at, NEW.spotify_offline_ms/1000) OR o.offline_second IN (NEW.listened_at, NEW.spotify_offline_ms/1000)));
END;
CREATE TRIGGER spotify_review_listens_delete AFTER DELETE ON listens BEGIN
    INSERT INTO spotify_plan_history_revision
      SELECT OLD.user_id,OLD.spotify_offline_ms/86400000,1 WHERE OLD.spotify_offline_ms IS NOT NULL
        AND EXISTS(SELECT 1 FROM users WHERE id=OLD.user_id)
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
    UPDATE spotify_import_plans SET history_stale=1
    WHERE owner=OLD.user_id AND history_stale=0 AND
        (OLD.listened_at BETWEEN first_second AND last_second OR OLD.spotify_offline_ms/1000 BETWEEN first_second AND last_second)
        AND EXISTS (SELECT 1 FROM spotify_plan_groups g JOIN spotify_plan_occurrences o ON o.group_id=g.id
            WHERE g.plan=spotify_import_plans.id AND
                (o.second IN (OLD.listened_at, OLD.spotify_offline_ms/1000) OR o.offline_second IN (OLD.listened_at, OLD.spotify_offline_ms/1000)));
END;
CREATE TRIGGER spotify_review_listens_update
AFTER UPDATE OF user_id,track_id,listened_at,listened_at_nanos,measured_ms,ingestion,replay_namespace,external_key,spotify_timestamp_evidence ON listens
WHEN OLD.user_id IS NOT NEW.user_id OR OLD.track_id IS NOT NEW.track_id OR OLD.listened_at IS NOT NEW.listened_at
    OR OLD.listened_at_nanos IS NOT NEW.listened_at_nanos OR OLD.measured_ms IS NOT NEW.measured_ms OR OLD.ingestion IS NOT NEW.ingestion
    OR OLD.replay_namespace IS NOT NEW.replay_namespace OR OLD.external_key IS NOT NEW.external_key
    OR OLD.spotify_timestamp_evidence IS NOT NEW.spotify_timestamp_evidence BEGIN
    INSERT INTO spotify_plan_history_revision
      SELECT OLD.user_id,OLD.spotify_offline_ms/86400000,1 WHERE OLD.spotify_offline_ms IS NOT NULL
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
    INSERT INTO spotify_plan_history_revision
      SELECT NEW.user_id,NEW.spotify_offline_ms/86400000,1 WHERE NEW.spotify_offline_ms IS NOT NULL
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
    INSERT INTO spotify_plan_history_revision
      SELECT OLD.user_id,OLD.listened_at/86400,1 WHERE OLD.external_key IS NOT NEW.external_key OR OLD.replay_namespace IS NOT NEW.replay_namespace
        OR OLD.user_id IS NOT NEW.user_id OR OLD.spotify_timestamp_evidence IS NOT NEW.spotify_timestamp_evidence
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
    INSERT INTO spotify_plan_history_revision
      SELECT NEW.user_id,NEW.listened_at/86400,1 WHERE OLD.external_key IS NOT NEW.external_key OR OLD.replay_namespace IS NOT NEW.replay_namespace
        OR OLD.user_id IS NOT NEW.user_id OR OLD.spotify_timestamp_evidence IS NOT NEW.spotify_timestamp_evidence
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
    UPDATE spotify_import_plans SET history_stale=1
    WHERE history_stale=0 AND EXISTS (
        SELECT 1 FROM spotify_plan_groups g JOIN spotify_plan_occurrences o ON o.group_id=g.id
        WHERE g.plan=spotify_import_plans.id AND (
            (owner=OLD.user_id AND (o.second IN (OLD.listened_at, OLD.spotify_offline_ms/1000) OR o.offline_second IN (OLD.listened_at, OLD.spotify_offline_ms/1000)))
         OR (owner=NEW.user_id AND (o.second IN (NEW.listened_at, NEW.spotify_offline_ms/1000) OR o.offline_second IN (NEW.listened_at, NEW.spotify_offline_ms/1000)))));
END;
-- +goose StatementEnd

-- +goose Down
-- Restore a pre-migration backup. Earlier versions cannot preserve evidence.
CREATE TEMP TABLE restore_pre_015_backup (n INTEGER CONSTRAINT restore_pre_015_backup CHECK (n=0));
INSERT INTO restore_pre_015_backup VALUES (1);
