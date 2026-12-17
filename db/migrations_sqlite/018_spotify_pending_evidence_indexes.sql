-- +goose Up
-- Lead with the incoming evidence. Group-first indexes visit completed groups
-- even when no occurrence in those groups remains pending.
DROP INDEX spotify_pending_exported_second;
DROP INDEX spotify_pending_offline_second;
CREATE INDEX spotify_watch_second ON spotify_plan_occurrences(second)
    WHERE execution_outcome='pending';
CREATE INDEX spotify_watch_offline_second ON spotify_plan_occurrences(offline_second)
    WHERE execution_outcome='pending' AND offline_second IS NOT NULL;
CREATE INDEX spotify_watch_legacy_evidence ON spotify_plan_occurrences(evidence)
    WHERE execution_outcome='pending';
CREATE INDEX spotify_watch_replay_key ON spotify_plan_occurrences(possible_replay_key)
    WHERE execution_outcome='pending' AND possible_replay_key IS NOT NULL;
CREATE INDEX spotify_watch_origin ON spotify_plan_occurrences(portable_origin)
    WHERE execution_outcome='pending';
CREATE INDEX spotify_watch_occurrence ON spotify_plan_occurrences(occurrence_id)
    WHERE execution_outcome='pending';
CREATE INDEX spotify_watch_offline_ms ON spotify_plan_occurrences(json_extract(spotify_timestamp_evidence,'$.offline_unix_ms'))
    WHERE execution_outcome='pending' AND json_extract(spotify_timestamp_evidence,'$.offline_unix_ms') IS NOT NULL;

-- UNION ALL keeps each evidence probe independently indexable. Group, owner
-- and account checks still apply, including for candidates from other plans.
-- The catalog triggers and owner/day preparation revisions are unchanged.

DROP TRIGGER spotify_review_listens_insert;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_listens_insert AFTER INSERT ON listens BEGIN
    INSERT INTO spotify_plan_history_revision
      SELECT NEW.user_id,NEW.spotify_offline_ms/86400000,1 WHERE NEW.spotify_offline_ms IS NOT NULL
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
    UPDATE spotify_import_plans SET history_stale=1
    WHERE owner=NEW.user_id AND retired=0 AND history_stale=0
      AND EXISTS (
        SELECT 1 FROM (
          SELECT group_id,'time' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND second=NEW.listened_at
            AND (NEW.ingestion<>'spotify_import' OR NEW.replay_namespace IN ('legacy','spotify:extended:v1')
                   OR (NEW.external_key IS NOT NULL AND NEW.replay_namespace>='spotify:account:v1:' AND NEW.replay_namespace<'spotify:account:v1;'))
          UNION ALL
          SELECT group_id,'time' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND offline_second=NEW.listened_at
            AND NEW.ingestion<>'spotify_import'
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND evidence=NEW.external_key
            AND NEW.ingestion='spotify_import' AND NEW.replay_namespace='spotify:extended:v1'
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND possible_replay_key=NEW.external_key
            AND NEW.ingestion='spotify_import' AND NEW.external_key IS NOT NULL AND NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND portable_origin=NEW.portable_origin
            AND NEW.ingestion='spotify_import' AND NEW.external_key IS NOT NULL AND NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND occurrence_id=substr(NEW.external_key,66,32)
            AND NEW.ingestion='spotify_import' AND NEW.external_key IS NOT NULL AND NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND json_extract(spotify_timestamp_evidence,'$.offline_unix_ms')=NEW.spotify_offline_ms
            AND NEW.ingestion='spotify_import' AND NEW.external_key IS NOT NULL AND NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
        ) candidate
        CROSS JOIN spotify_plan_groups g ON g.id=candidate.group_id
        LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
        WHERE g.plan=spotify_import_plans.id AND g.decision<>'exclude'
          AND CASE
            WHEN NEW.ingestion<>'spotify_import' THEN
              NEW.listened_at BETWEEN first_second AND last_second AND g.decision<>'replay'
              AND NEW.track_id=coalesce(g.selected_track,m.track,g.suggested_track)
            WHEN candidate.match='identity' OR NEW.replay_namespace IN ('legacy','spotify:extended:v1') THEN 1
            ELSE NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
              OR NEW.track_id=coalesce(g.selected_track,m.track,g.suggested_track)
          END
      );
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_listens_delete;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_listens_delete AFTER DELETE ON listens BEGIN
    INSERT INTO spotify_plan_history_revision
      SELECT OLD.user_id,OLD.spotify_offline_ms/86400000,1 WHERE OLD.spotify_offline_ms IS NOT NULL
        AND EXISTS(SELECT 1 FROM users WHERE id=OLD.user_id)
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
    UPDATE spotify_import_plans SET history_stale=1
    WHERE owner=OLD.user_id AND retired=0 AND history_stale=0
      AND EXISTS (
        SELECT 1 FROM (
          SELECT group_id,'time' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND second=OLD.listened_at
            AND (OLD.ingestion<>'spotify_import' OR OLD.replay_namespace IN ('legacy','spotify:extended:v1')
                   OR (OLD.external_key IS NOT NULL AND OLD.replay_namespace>='spotify:account:v1:' AND OLD.replay_namespace<'spotify:account:v1;'))
          UNION ALL
          SELECT group_id,'time' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND offline_second=OLD.listened_at
            AND OLD.ingestion<>'spotify_import'
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND evidence=OLD.external_key
            AND OLD.ingestion='spotify_import' AND OLD.replay_namespace='spotify:extended:v1'
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND possible_replay_key=OLD.external_key
            AND OLD.ingestion='spotify_import' AND OLD.external_key IS NOT NULL AND OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND portable_origin=OLD.portable_origin
            AND OLD.ingestion='spotify_import' AND OLD.external_key IS NOT NULL AND OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND occurrence_id=substr(OLD.external_key,66,32)
            AND OLD.ingestion='spotify_import' AND OLD.external_key IS NOT NULL AND OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND json_extract(spotify_timestamp_evidence,'$.offline_unix_ms')=OLD.spotify_offline_ms
            AND OLD.ingestion='spotify_import' AND OLD.external_key IS NOT NULL AND OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
        ) candidate
        CROSS JOIN spotify_plan_groups g ON g.id=candidate.group_id
        LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
        WHERE g.plan=spotify_import_plans.id AND g.decision<>'exclude'
          AND CASE
            WHEN OLD.ingestion<>'spotify_import' THEN
              OLD.listened_at BETWEEN first_second AND last_second AND g.decision<>'replay'
              AND OLD.track_id=coalesce(g.selected_track,m.track,g.suggested_track)
            WHEN candidate.match='identity' OR OLD.replay_namespace IN ('legacy','spotify:extended:v1') THEN 1
            ELSE OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
              OR OLD.track_id=coalesce(g.selected_track,m.track,g.suggested_track)
          END
      );
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_listens_update;
-- +goose StatementBegin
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
    WHERE owner=OLD.user_id AND retired=0 AND history_stale=0
      AND EXISTS (
        SELECT 1 FROM (
          SELECT group_id,'time' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND second=OLD.listened_at
            AND (OLD.ingestion<>'spotify_import' OR OLD.replay_namespace IN ('legacy','spotify:extended:v1')
                   OR (OLD.external_key IS NOT NULL AND OLD.replay_namespace>='spotify:account:v1:' AND OLD.replay_namespace<'spotify:account:v1;'))
          UNION ALL
          SELECT group_id,'time' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND offline_second=OLD.listened_at
            AND OLD.ingestion<>'spotify_import'
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND evidence=OLD.external_key
            AND OLD.ingestion='spotify_import' AND OLD.replay_namespace='spotify:extended:v1'
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND possible_replay_key=OLD.external_key
            AND OLD.ingestion='spotify_import' AND OLD.external_key IS NOT NULL AND OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND portable_origin=OLD.portable_origin
            AND OLD.ingestion='spotify_import' AND OLD.external_key IS NOT NULL AND OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND occurrence_id=substr(OLD.external_key,66,32)
            AND OLD.ingestion='spotify_import' AND OLD.external_key IS NOT NULL AND OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND json_extract(spotify_timestamp_evidence,'$.offline_unix_ms')=OLD.spotify_offline_ms
            AND OLD.ingestion='spotify_import' AND OLD.external_key IS NOT NULL AND OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
        ) candidate
        CROSS JOIN spotify_plan_groups g ON g.id=candidate.group_id
        LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
        WHERE g.plan=spotify_import_plans.id AND g.decision<>'exclude'
          AND CASE
            WHEN OLD.ingestion<>'spotify_import' THEN
              OLD.listened_at BETWEEN first_second AND last_second AND g.decision<>'replay'
              AND OLD.track_id=coalesce(g.selected_track,m.track,g.suggested_track)
            WHEN candidate.match='identity' OR OLD.replay_namespace IN ('legacy','spotify:extended:v1') THEN 1
            ELSE OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
              OR OLD.track_id=coalesce(g.selected_track,m.track,g.suggested_track)
          END
      );
    UPDATE spotify_import_plans SET history_stale=1
    WHERE owner=NEW.user_id AND retired=0 AND history_stale=0
      AND EXISTS (
        SELECT 1 FROM (
          SELECT group_id,'time' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND second=NEW.listened_at
            AND (NEW.ingestion<>'spotify_import' OR NEW.replay_namespace IN ('legacy','spotify:extended:v1')
                   OR (NEW.external_key IS NOT NULL AND NEW.replay_namespace>='spotify:account:v1:' AND NEW.replay_namespace<'spotify:account:v1;'))
          UNION ALL
          SELECT group_id,'time' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND offline_second=NEW.listened_at
            AND NEW.ingestion<>'spotify_import'
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND evidence=NEW.external_key
            AND NEW.ingestion='spotify_import' AND NEW.replay_namespace='spotify:extended:v1'
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND possible_replay_key=NEW.external_key
            AND NEW.ingestion='spotify_import' AND NEW.external_key IS NOT NULL AND NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND portable_origin=NEW.portable_origin
            AND NEW.ingestion='spotify_import' AND NEW.external_key IS NOT NULL AND NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND occurrence_id=substr(NEW.external_key,66,32)
            AND NEW.ingestion='spotify_import' AND NEW.external_key IS NOT NULL AND NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
          UNION ALL
          SELECT group_id,'identity' AS match FROM spotify_plan_occurrences
          WHERE execution_outcome='pending' AND json_extract(spotify_timestamp_evidence,'$.offline_unix_ms')=NEW.spotify_offline_ms
            AND NEW.ingestion='spotify_import' AND NEW.external_key IS NOT NULL AND NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
        ) candidate
        CROSS JOIN spotify_plan_groups g ON g.id=candidate.group_id
        LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
        WHERE g.plan=spotify_import_plans.id AND g.decision<>'exclude'
          AND CASE
            WHEN NEW.ingestion<>'spotify_import' THEN
              NEW.listened_at BETWEEN first_second AND last_second AND g.decision<>'replay'
              AND NEW.track_id=coalesce(g.selected_track,m.track,g.suggested_track)
            WHEN candidate.match='identity' OR NEW.replay_namespace IN ('legacy','spotify:extended:v1') THEN 1
            ELSE NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
              OR NEW.track_id=coalesce(g.selected_track,m.track,g.suggested_track)
          END
      );
END;
-- +goose StatementEnd

-- +goose Down
-- Restore the compatible backup to roll back the trigger and index changes.
CREATE TEMP TABLE restore_pre_018_backup (n INTEGER CONSTRAINT restore_pre_018_backup CHECK (n=0));
INSERT INTO restore_pre_018_backup VALUES (1);
