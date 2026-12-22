-- +goose Up
ALTER TABLE spotify_import_plans ADD COLUMN catalog_stale INTEGER NOT NULL DEFAULT 0;
ALTER TABLE spotify_plan_groups ADD COLUMN target_flags INTEGER NOT NULL DEFAULT 0;
ALTER TABLE spotify_import_plans ADD COLUMN history_stale INTEGER NOT NULL DEFAULT 0;
ALTER TABLE spotify_import_plans ADD COLUMN first_second INTEGER NOT NULL DEFAULT 0;
ALTER TABLE spotify_import_plans ADD COLUMN last_second INTEGER NOT NULL DEFAULT -1;
CREATE INDEX spotify_plan_listening_window ON spotify_import_plans(owner, first_second, last_second);
-- Earlier decisions did not account for evidence on a manually selected track.
UPDATE spotify_import_plans SET catalog_stale=1,challenge_hash=NULL,challenge_expires=NULL;
UPDATE spotify_plan_catalog_revision SET revision=revision+1;
CREATE INDEX spotify_plan_track_title ON spotify_plan_groups(title);
CREATE INDEX spotify_plan_artist_name ON spotify_plan_groups(artist);
CREATE INDEX spotify_plan_album_name ON spotify_plan_groups(album);
CREATE INDEX spotify_plan_selected_track ON spotify_plan_groups(selected_track);
CREATE INDEX spotify_plan_suggested_track ON spotify_plan_groups(suggested_track);

-- Keep the 013 catalog epoch for atomic plan creation. Existing plans only
-- become stale when a catalog change touches a watched label or track.
-- +goose StatementBegin
CREATE TRIGGER spotify_review_tracks_update AFTER UPDATE ON tracks WHEN OLD.id IS NOT NEW.id OR OLD.release_id IS NOT NEW.release_id OR OLD.musicbrainz_id IS NOT NEW.musicbrainz_id OR OLD.duration IS NOT NEW.duration BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE (g.suggested_track=OLD.id OR g.selected_track=OLD.id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=OLD.id) OR (g.suggested_track=NEW.id OR g.selected_track=NEW.id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=NEW.id));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_tracks_delete AFTER DELETE ON tracks BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE (g.suggested_track=OLD.id OR g.selected_track=OLD.id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=OLD.id));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_track_aliases_insert AFTER INSERT ON track_aliases BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.title=NEW.alias OR (g.suggested_track=NEW.track_id OR g.selected_track=NEW.track_id));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_track_aliases_update AFTER UPDATE ON track_aliases WHEN OLD.track_id IS NOT NEW.track_id OR OLD.alias IS NOT NEW.alias OR OLD.is_primary IS NOT NEW.is_primary BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.title=OLD.alias OR (g.suggested_track=OLD.track_id OR g.selected_track=OLD.track_id) OR g.title=NEW.alias OR (g.suggested_track=NEW.track_id OR g.selected_track=NEW.track_id));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_track_aliases_delete AFTER DELETE ON track_aliases BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.title=OLD.alias OR (g.suggested_track=OLD.track_id OR g.selected_track=OLD.track_id));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_artist_tracks_insert AFTER INSERT ON artist_tracks BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE (g.suggested_track=NEW.track_id OR g.selected_track=NEW.track_id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=NEW.track_id));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_artist_tracks_update AFTER UPDATE ON artist_tracks WHEN OLD.track_id IS NOT NEW.track_id OR OLD.artist_id IS NOT NEW.artist_id OR OLD.is_primary IS NOT NEW.is_primary BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE (g.suggested_track=OLD.track_id OR g.selected_track=OLD.track_id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=OLD.track_id) OR (g.suggested_track=NEW.track_id OR g.selected_track=NEW.track_id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=NEW.track_id));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_artist_tracks_delete AFTER DELETE ON artist_tracks BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE (g.suggested_track=OLD.track_id OR g.selected_track=OLD.track_id) OR g.title IN (SELECT a.alias FROM track_aliases a WHERE a.track_id=OLD.track_id));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_artist_aliases_insert AFTER INSERT ON artist_aliases BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.artist=NEW.alias OR (g.suggested_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=NEW.artist_id) OR g.selected_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=NEW.artist_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN artist_tracks at ON at.track_id=a.track_id WHERE at.artist_id=NEW.artist_id)));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_artist_aliases_update AFTER UPDATE ON artist_aliases WHEN OLD.artist_id IS NOT NEW.artist_id OR OLD.alias IS NOT NEW.alias OR OLD.is_primary IS NOT NEW.is_primary BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.artist=OLD.alias OR (g.suggested_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=OLD.artist_id) OR g.selected_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=OLD.artist_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN artist_tracks at ON at.track_id=a.track_id WHERE at.artist_id=OLD.artist_id)) OR g.artist=NEW.alias OR (g.suggested_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=NEW.artist_id) OR g.selected_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=NEW.artist_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN artist_tracks at ON at.track_id=a.track_id WHERE at.artist_id=NEW.artist_id)));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_artist_aliases_delete AFTER DELETE ON artist_aliases BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.artist=OLD.alias OR (g.suggested_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=OLD.artist_id) OR g.selected_track IN (SELECT at.track_id FROM artist_tracks at WHERE at.artist_id=OLD.artist_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN artist_tracks at ON at.track_id=a.track_id WHERE at.artist_id=OLD.artist_id)));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_release_aliases_insert AFTER INSERT ON release_aliases BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.album=NEW.alias OR (g.suggested_track IN (SELECT t.id FROM tracks t WHERE t.release_id=NEW.release_id) OR g.selected_track IN (SELECT t.id FROM tracks t WHERE t.release_id=NEW.release_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN tracks t ON t.id=a.track_id WHERE t.release_id=NEW.release_id)));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_release_aliases_update AFTER UPDATE ON release_aliases WHEN OLD.release_id IS NOT NEW.release_id OR OLD.alias IS NOT NEW.alias OR OLD.is_primary IS NOT NEW.is_primary BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.album=OLD.alias OR (g.suggested_track IN (SELECT t.id FROM tracks t WHERE t.release_id=OLD.release_id) OR g.selected_track IN (SELECT t.id FROM tracks t WHERE t.release_id=OLD.release_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN tracks t ON t.id=a.track_id WHERE t.release_id=OLD.release_id)) OR g.album=NEW.alias OR (g.suggested_track IN (SELECT t.id FROM tracks t WHERE t.release_id=NEW.release_id) OR g.selected_track IN (SELECT t.id FROM tracks t WHERE t.release_id=NEW.release_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN tracks t ON t.id=a.track_id WHERE t.release_id=NEW.release_id)));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_review_release_aliases_delete AFTER DELETE ON release_aliases BEGIN
    UPDATE spotify_import_plans SET catalog_stale=1
    WHERE catalog_stale=0 AND id IN (SELECT g.plan FROM spotify_plan_groups g WHERE g.album=OLD.alias OR (g.suggested_track IN (SELECT t.id FROM tracks t WHERE t.release_id=OLD.release_id) OR g.selected_track IN (SELECT t.id FROM tracks t WHERE t.release_id=OLD.release_id) OR g.title IN (SELECT a.alias FROM track_aliases a JOIN tracks t ON t.id=a.track_id WHERE t.release_id=OLD.release_id)));
END;
-- +goose StatementEnd

-- Keep the 013 owner/day revision for the analysis snapshot. Saved plans
-- depend only on history in their exact staged range.
-- +goose StatementBegin
CREATE TRIGGER spotify_review_listens_insert AFTER INSERT ON listens BEGIN
    UPDATE spotify_import_plans SET history_stale=1
    WHERE owner=NEW.user_id AND history_stale=0 AND NEW.listened_at BETWEEN first_second AND last_second;
END;
CREATE TRIGGER spotify_review_listens_delete AFTER DELETE ON listens BEGIN
    UPDATE spotify_import_plans SET history_stale=1
    WHERE owner=OLD.user_id AND history_stale=0 AND OLD.listened_at BETWEEN first_second AND last_second;
END;
CREATE TRIGGER spotify_review_listens_update
AFTER UPDATE OF track_id,listened_at,listened_at_nanos,measured_ms,ingestion ON listens
WHEN OLD.track_id IS NOT NEW.track_id OR OLD.listened_at IS NOT NEW.listened_at
    OR OLD.listened_at_nanos IS NOT NEW.listened_at_nanos OR OLD.measured_ms IS NOT NEW.measured_ms
    OR OLD.ingestion IS NOT NEW.ingestion BEGIN
    UPDATE spotify_import_plans SET history_stale=1
    WHERE owner=OLD.user_id AND history_stale=0 AND
        (OLD.listened_at BETWEEN first_second AND last_second OR NEW.listened_at BETWEEN first_second AND last_second);
END;
-- +goose StatementEnd

-- +goose Down
-- Earlier code cannot enforce the new review rules.
CREATE TEMP TABLE restore_pre_014_backup (n INTEGER CONSTRAINT restore_pre_014_backup CHECK (n=0));
INSERT INTO restore_pre_014_backup VALUES (1);
