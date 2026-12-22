-- +goose Up
CREATE INDEX spotify_active_history_watch ON spotify_import_plans(owner)
    WHERE retired=0 AND history_stale=0;
CREATE INDEX spotify_pending_exported_second ON spotify_plan_occurrences(group_id,second) WHERE execution_outcome='pending';
CREATE INDEX spotify_pending_offline_second ON spotify_plan_occurrences(group_id,offline_second) WHERE execution_outcome='pending';

-- The owner/day revision updates still protect the preparation snapshot.
-- A saved plan watches only active, pending observations and their evidence.

DROP TRIGGER spotify_review_listens_insert;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_listens_insert AFTER INSERT ON listens BEGIN
    INSERT INTO spotify_plan_history_revision
      SELECT NEW.user_id,NEW.spotify_offline_ms/86400000,1 WHERE NEW.spotify_offline_ms IS NOT NULL
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
    UPDATE spotify_import_plans SET history_stale=1
    WHERE owner=NEW.user_id AND retired=0 AND history_stale=0
      AND (
        (NEW.ingestion<>'spotify_import' AND NEW.listened_at BETWEEN first_second AND last_second AND EXISTS (
          SELECT 1 FROM spotify_plan_groups g
          LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
          WHERE g.plan=spotify_import_plans.id AND g.decision NOT IN ('exclude','replay') AND NEW.track_id=coalesce(g.selected_track,m.track,g.suggested_track)
            AND (EXISTS (SELECT 1 FROM spotify_plan_occurrences WHERE group_id=g.id AND execution_outcome='pending' AND second=NEW.listened_at)
              OR EXISTS (SELECT 1 FROM spotify_plan_occurrences WHERE group_id=g.id AND execution_outcome='pending' AND offline_second=NEW.listened_at))
        ))
        OR (NEW.ingestion='spotify_import' AND EXISTS (
        SELECT 1 FROM spotify_plan_groups g
        JOIN spotify_plan_occurrences o ON o.group_id=g.id AND o.execution_outcome='pending'
        LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
        WHERE g.plan=spotify_import_plans.id AND g.decision<>'exclude'
          AND (
              (NEW.replay_namespace IN ('legacy','spotify:extended:v1') AND NEW.listened_at=o.second)
              OR (NEW.replay_namespace='spotify:extended:v1' AND NEW.external_key=o.evidence)
              OR (NEW.external_key IS NOT NULL AND NEW.replay_namespace>='spotify:account:v1:' AND NEW.replay_namespace<'spotify:account:v1;'
                AND ((NEW.listened_at=o.second AND (NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account OR NEW.track_id=coalesce(g.selected_track,m.track,g.suggested_track)))
                  OR (NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account AND (
                    NEW.external_key=o.possible_replay_key OR NEW.portable_origin=o.portable_origin
                    OR substr(NEW.external_key,66,32)=o.occurrence_id
                    OR NEW.spotify_offline_ms=json_extract(o.spotify_timestamp_evidence,'$.offline_unix_ms')))))
          )
        )));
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
      AND (
        (OLD.ingestion<>'spotify_import' AND OLD.listened_at BETWEEN first_second AND last_second AND EXISTS (
          SELECT 1 FROM spotify_plan_groups g
          LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
          WHERE g.plan=spotify_import_plans.id AND g.decision NOT IN ('exclude','replay') AND OLD.track_id=coalesce(g.selected_track,m.track,g.suggested_track)
            AND (EXISTS (SELECT 1 FROM spotify_plan_occurrences WHERE group_id=g.id AND execution_outcome='pending' AND second=OLD.listened_at)
              OR EXISTS (SELECT 1 FROM spotify_plan_occurrences WHERE group_id=g.id AND execution_outcome='pending' AND offline_second=OLD.listened_at))
        ))
        OR (OLD.ingestion='spotify_import' AND EXISTS (
        SELECT 1 FROM spotify_plan_groups g
        JOIN spotify_plan_occurrences o ON o.group_id=g.id AND o.execution_outcome='pending'
        LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
        WHERE g.plan=spotify_import_plans.id AND g.decision<>'exclude'
          AND (
              (OLD.replay_namespace IN ('legacy','spotify:extended:v1') AND OLD.listened_at=o.second)
              OR (OLD.replay_namespace='spotify:extended:v1' AND OLD.external_key=o.evidence)
              OR (OLD.external_key IS NOT NULL AND OLD.replay_namespace>='spotify:account:v1:' AND OLD.replay_namespace<'spotify:account:v1;'
                AND ((OLD.listened_at=o.second AND (OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account OR OLD.track_id=coalesce(g.selected_track,m.track,g.suggested_track)))
                  OR (OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account AND (
                    OLD.external_key=o.possible_replay_key OR OLD.portable_origin=o.portable_origin
                    OR substr(OLD.external_key,66,32)=o.occurrence_id
                    OR OLD.spotify_offline_ms=json_extract(o.spotify_timestamp_evidence,'$.offline_unix_ms')))))
          )
        )));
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
      AND (
        (OLD.ingestion<>'spotify_import' AND OLD.listened_at BETWEEN first_second AND last_second AND EXISTS (
          SELECT 1 FROM spotify_plan_groups g
          LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
          WHERE g.plan=spotify_import_plans.id AND g.decision NOT IN ('exclude','replay') AND OLD.track_id=coalesce(g.selected_track,m.track,g.suggested_track)
            AND (EXISTS (SELECT 1 FROM spotify_plan_occurrences WHERE group_id=g.id AND execution_outcome='pending' AND second=OLD.listened_at)
              OR EXISTS (SELECT 1 FROM spotify_plan_occurrences WHERE group_id=g.id AND execution_outcome='pending' AND offline_second=OLD.listened_at))
        ))
        OR (OLD.ingestion='spotify_import' AND EXISTS (
        SELECT 1 FROM spotify_plan_groups g
        JOIN spotify_plan_occurrences o ON o.group_id=g.id AND o.execution_outcome='pending'
        LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
        WHERE g.plan=spotify_import_plans.id AND g.decision<>'exclude'
          AND (
              (OLD.replay_namespace IN ('legacy','spotify:extended:v1') AND OLD.listened_at=o.second)
              OR (OLD.replay_namespace='spotify:extended:v1' AND OLD.external_key=o.evidence)
              OR (OLD.external_key IS NOT NULL AND OLD.replay_namespace>='spotify:account:v1:' AND OLD.replay_namespace<'spotify:account:v1;'
                AND ((OLD.listened_at=o.second AND (OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account OR OLD.track_id=coalesce(g.selected_track,m.track,g.suggested_track)))
                  OR (OLD.replay_namespace='spotify:account:v1:'||spotify_import_plans.account AND (
                    OLD.external_key=o.possible_replay_key OR OLD.portable_origin=o.portable_origin
                    OR substr(OLD.external_key,66,32)=o.occurrence_id
                    OR OLD.spotify_offline_ms=json_extract(o.spotify_timestamp_evidence,'$.offline_unix_ms')))))
          )
        )));
    UPDATE spotify_import_plans SET history_stale=1
    WHERE owner=NEW.user_id AND retired=0 AND history_stale=0
      AND (
        (NEW.ingestion<>'spotify_import' AND NEW.listened_at BETWEEN first_second AND last_second AND EXISTS (
          SELECT 1 FROM spotify_plan_groups g
          LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
          WHERE g.plan=spotify_import_plans.id AND g.decision NOT IN ('exclude','replay') AND NEW.track_id=coalesce(g.selected_track,m.track,g.suggested_track)
            AND (EXISTS (SELECT 1 FROM spotify_plan_occurrences WHERE group_id=g.id AND execution_outcome='pending' AND second=NEW.listened_at)
              OR EXISTS (SELECT 1 FROM spotify_plan_occurrences WHERE group_id=g.id AND execution_outcome='pending' AND offline_second=NEW.listened_at))
        ))
        OR (NEW.ingestion='spotify_import' AND EXISTS (
        SELECT 1 FROM spotify_plan_groups g
        JOIN spotify_plan_occurrences o ON o.group_id=g.id AND o.execution_outcome='pending'
        LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
        WHERE g.plan=spotify_import_plans.id AND g.decision<>'exclude'
          AND (
              (NEW.replay_namespace IN ('legacy','spotify:extended:v1') AND NEW.listened_at=o.second)
              OR (NEW.replay_namespace='spotify:extended:v1' AND NEW.external_key=o.evidence)
              OR (NEW.external_key IS NOT NULL AND NEW.replay_namespace>='spotify:account:v1:' AND NEW.replay_namespace<'spotify:account:v1;'
                AND ((NEW.listened_at=o.second AND (NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account OR NEW.track_id=coalesce(g.selected_track,m.track,g.suggested_track)))
                  OR (NEW.replay_namespace='spotify:account:v1:'||spotify_import_plans.account AND (
                    NEW.external_key=o.possible_replay_key OR NEW.portable_origin=o.portable_origin
                    OR substr(NEW.external_key,66,32)=o.occurrence_id
                    OR NEW.spotify_offline_ms=json_extract(o.spotify_timestamp_evidence,'$.offline_unix_ms')))))
          )
        )));
END;
-- +goose StatementEnd

-- Keep existing catalog match and correction rules, excluding retired plans.

DROP TRIGGER spotify_review_tracks_update;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_tracks_update AFTER UPDATE ON tracks WHEN OLD.id IS NOT NEW.id OR OLD.release_id IS NOT NEW.release_id OR OLD.musicbrainz_id IS NOT NEW.musicbrainz_id OR OLD.duration IS NOT NEW.duration BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE (g.suggested_track=OLD.id OR g.selected_track=OLD.id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=OLD.id) OR (g.suggested_track=NEW.id OR g.selected_track=NEW.id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=NEW.id));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_tracks_delete;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_tracks_delete AFTER DELETE ON tracks BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE (g.suggested_track=OLD.id OR g.selected_track=OLD.id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=OLD.id));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_track_aliases_insert;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_track_aliases_insert AFTER INSERT ON track_aliases BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.title=NEW.alias OR (g.suggested_track=NEW.track_id OR g.selected_track=NEW.track_id));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_track_aliases_update;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_track_aliases_update AFTER UPDATE ON track_aliases WHEN OLD.track_id IS NOT NEW.track_id OR OLD.alias IS NOT NEW.alias OR OLD.is_primary IS NOT NEW.is_primary BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.title=OLD.alias OR (g.suggested_track=OLD.track_id OR g.selected_track=OLD.track_id) OR g.title=NEW.alias OR (g.suggested_track=NEW.track_id OR g.selected_track=NEW.track_id));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_track_aliases_delete;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_track_aliases_delete AFTER DELETE ON track_aliases BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.title=OLD.alias OR (g.suggested_track=OLD.track_id OR g.selected_track=OLD.track_id));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_artist_tracks_insert;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_artist_tracks_insert AFTER INSERT ON artist_tracks BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE (g.suggested_track=NEW.track_id OR g.selected_track=NEW.track_id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=NEW.track_id));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_artist_tracks_update;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_artist_tracks_update AFTER UPDATE ON artist_tracks WHEN OLD.track_id IS NOT NEW.track_id OR OLD.artist_id IS NOT NEW.artist_id OR OLD.is_primary IS NOT NEW.is_primary BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE (g.suggested_track=OLD.track_id OR g.selected_track=OLD.track_id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=OLD.track_id) OR (g.suggested_track=NEW.track_id OR g.selected_track=NEW.track_id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=NEW.track_id));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_artist_tracks_delete;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_artist_tracks_delete AFTER DELETE ON artist_tracks BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE (g.suggested_track=OLD.track_id OR g.selected_track=OLD.track_id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=OLD.track_id));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_artist_aliases_insert;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_artist_aliases_insert AFTER INSERT ON artist_aliases BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.artist=NEW.alias OR (g.suggested_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=NEW.artist_id) OR g.selected_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=NEW.artist_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN artist_tracks at ON at.track_id=a.track_id WHERE at.artist_id=NEW.artist_id)));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_artist_aliases_update;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_artist_aliases_update AFTER UPDATE ON artist_aliases WHEN OLD.artist_id IS NOT NEW.artist_id OR OLD.alias IS NOT NEW.alias OR OLD.is_primary IS NOT NEW.is_primary BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.artist=OLD.alias OR (g.suggested_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=OLD.artist_id) OR g.selected_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=OLD.artist_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN artist_tracks at ON at.track_id=a.track_id WHERE at.artist_id=OLD.artist_id)) OR g.artist=NEW.alias OR (g.suggested_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=NEW.artist_id) OR g.selected_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=NEW.artist_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN artist_tracks at ON at.track_id=a.track_id WHERE at.artist_id=NEW.artist_id)));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_artist_aliases_delete;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_artist_aliases_delete AFTER DELETE ON artist_aliases BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.artist=OLD.alias OR (g.suggested_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=OLD.artist_id) OR g.selected_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=OLD.artist_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN artist_tracks at ON at.track_id=a.track_id WHERE at.artist_id=OLD.artist_id)));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_release_aliases_insert;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_release_aliases_insert AFTER INSERT ON release_aliases BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.album=NEW.alias OR (g.suggested_track IN (SELECT t.id FROM tracks t WHERE t.release_id=NEW.release_id) OR g.selected_track IN (SELECT t.id FROM tracks t WHERE t.release_id=NEW.release_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN tracks t ON t.id=a.track_id WHERE t.release_id=NEW.release_id)));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_release_aliases_update;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_release_aliases_update AFTER UPDATE ON release_aliases WHEN OLD.release_id IS NOT NEW.release_id OR OLD.alias IS NOT NEW.alias OR OLD.is_primary IS NOT NEW.is_primary BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.album=OLD.alias OR (g.suggested_track IN (SELECT t.id FROM tracks t WHERE t.release_id=OLD.release_id) OR g.selected_track IN (SELECT t.id FROM tracks t WHERE t.release_id=OLD.release_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN tracks t ON t.id=a.track_id WHERE t.release_id=OLD.release_id)) OR g.album=NEW.alias OR (g.suggested_track IN (SELECT t.id FROM tracks t WHERE t.release_id=NEW.release_id) OR g.selected_track IN (SELECT t.id FROM tracks t WHERE t.release_id=NEW.release_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN tracks t ON t.id=a.track_id WHERE t.release_id=NEW.release_id)));
END;
-- +goose StatementEnd

DROP TRIGGER spotify_review_release_aliases_delete;
-- +goose StatementBegin
CREATE TRIGGER spotify_review_release_aliases_delete AFTER DELETE ON release_aliases BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE retired=0 AND catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.album=OLD.alias OR (g.suggested_track IN (SELECT t.id FROM tracks t WHERE t.release_id=OLD.release_id) OR g.selected_track IN (SELECT t.id FROM tracks t WHERE t.release_id=OLD.release_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN tracks t ON t.id=a.track_id WHERE t.release_id=OLD.release_id)));
END;
-- +goose StatementEnd

-- +goose Down
-- Use the compatible backup. Older triggers do not preserve these review rules.
CREATE TEMP TABLE restore_pre_017_backup (n INTEGER CONSTRAINT restore_pre_017_backup CHECK (n=0));
INSERT INTO restore_pre_017_backup VALUES (1);
