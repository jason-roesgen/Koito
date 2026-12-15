-- +goose Up
CREATE TABLE spotify_plan_catalog_revision (revision INTEGER NOT NULL);
INSERT INTO spotify_plan_catalog_revision VALUES (0);
CREATE TABLE spotify_plan_history_revision (
    owner INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    day INTEGER NOT NULL,
    revision INTEGER NOT NULL,
    PRIMARY KEY(owner,day)
);

CREATE TABLE spotify_import_plans (
    id TEXT PRIMARY KEY,
    owner INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account TEXT NOT NULL,
    policy TEXT NOT NULL,
    minimum_ms INTEGER NOT NULL,
    catalog_revision INTEGER NOT NULL,
    history_revision INTEGER NOT NULL,
    first_day INTEGER NOT NULL,
    last_day INTEGER NOT NULL,
    revision INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    approved_at INTEGER,
    challenge_hash TEXT,
    challenge_expires INTEGER,
    report TEXT NOT NULL,
    input_digest TEXT NOT NULL,
    UNIQUE(owner,account,policy,minimum_ms,input_digest,catalog_revision,history_revision)
);
CREATE INDEX spotify_plans_by_owner ON spotify_import_plans(owner, created_at DESC);
CREATE UNIQUE INDEX spotify_one_approved_plan ON spotify_import_plans(owner,account) WHERE approved_at IS NOT NULL;

CREATE TABLE spotify_plan_files (
    plan TEXT NOT NULL REFERENCES spotify_import_plans(id) ON DELETE CASCADE,
    digest TEXT NOT NULL,
    byte_count INTEGER NOT NULL,
    record_count INTEGER NOT NULL,
    PRIMARY KEY (plan,digest)
) WITHOUT ROWID;

CREATE TABLE spotify_plan_groups (
    id INTEGER PRIMARY KEY,
    plan TEXT NOT NULL REFERENCES spotify_import_plans(id) ON DELETE CASCADE,
    recording TEXT NOT NULL,
    title TEXT NOT NULL,
    artist TEXT NOT NULL,
    album TEXT NOT NULL,
    flags INTEGER NOT NULL,
    suggested_track INTEGER,
    selected_track INTEGER,
    observations INTEGER NOT NULL,
    decision TEXT NOT NULL CHECK (decision IN ('review','keep','new_recording','replay','exclude'))
);
CREATE INDEX spotify_plan_groups_page ON spotify_plan_groups(plan,id);
CREATE INDEX spotify_plan_groups_decision ON spotify_plan_groups(plan,decision);

CREATE TABLE spotify_plan_occurrences (
    group_id INTEGER NOT NULL REFERENCES spotify_plan_groups(id) ON DELETE CASCADE,
    file_digest TEXT NOT NULL,
    ordinal INTEGER NOT NULL,
    occurrence_id TEXT NOT NULL,
    portable_origin TEXT NOT NULL,
    candidate TEXT NOT NULL,
    evidence TEXT NOT NULL,
    second INTEGER NOT NULL,
    nanos INTEGER NOT NULL,
    measured_ms INTEGER,
    possible_replay_key TEXT,
    PRIMARY KEY(group_id,file_digest,ordinal)
) WITHOUT ROWID;

-- A global catalog revision is deliberately conservative. The history revision
-- is partitioned by owner so another listener's scrobbles do not invalidate review.
-- +goose StatementBegin
CREATE TRIGGER spotify_plan_listens_insert AFTER INSERT ON listens BEGIN
    INSERT INTO spotify_plan_history_revision VALUES (NEW.user_id,NEW.listened_at/86400,1)
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
END;
CREATE TRIGGER spotify_plan_listens_delete AFTER DELETE ON listens BEGIN
    INSERT INTO spotify_plan_history_revision
      SELECT OLD.user_id,OLD.listened_at/86400,1 WHERE EXISTS(SELECT 1 FROM users WHERE id=OLD.user_id)
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
END;
CREATE TRIGGER spotify_plan_listens_update
AFTER UPDATE OF track_id,listened_at,listened_at_nanos,measured_ms,ingestion ON listens BEGIN
    INSERT INTO spotify_plan_history_revision VALUES (OLD.user_id,OLD.listened_at/86400,1)
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
    INSERT INTO spotify_plan_history_revision VALUES (NEW.user_id,NEW.listened_at/86400,1)
      ON CONFLICT(owner,day) DO UPDATE SET revision=revision+1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_plan_tracks_insert AFTER INSERT ON tracks BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
CREATE TRIGGER spotify_plan_tracks_update AFTER UPDATE ON tracks BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
CREATE TRIGGER spotify_plan_tracks_delete AFTER DELETE ON tracks BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_plan_track_aliases_insert AFTER INSERT ON track_aliases BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
CREATE TRIGGER spotify_plan_track_aliases_update AFTER UPDATE ON track_aliases BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
CREATE TRIGGER spotify_plan_track_aliases_delete AFTER DELETE ON track_aliases BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_plan_artist_tracks_insert AFTER INSERT ON artist_tracks BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
CREATE TRIGGER spotify_plan_artist_tracks_update AFTER UPDATE ON artist_tracks BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
CREATE TRIGGER spotify_plan_artist_tracks_delete AFTER DELETE ON artist_tracks BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_plan_artist_aliases_insert AFTER INSERT ON artist_aliases BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
CREATE TRIGGER spotify_plan_artist_aliases_update AFTER UPDATE ON artist_aliases BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
CREATE TRIGGER spotify_plan_artist_aliases_delete AFTER DELETE ON artist_aliases BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER spotify_plan_release_aliases_insert AFTER INSERT ON release_aliases BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
CREATE TRIGGER spotify_plan_release_aliases_update AFTER UPDATE ON release_aliases BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
CREATE TRIGGER spotify_plan_release_aliases_delete AFTER DELETE ON release_aliases BEGIN
    UPDATE spotify_plan_catalog_revision SET revision=revision+1;
END;
-- +goose StatementEnd

-- +goose Down
-- Reverting would destroy reviewed decisions and occurrence assignments.
CREATE TEMP TABLE restore_pre_013_backup (n INTEGER CONSTRAINT restore_pre_013_backup CHECK (n=0));
INSERT INTO restore_pre_013_backup VALUES (1);
