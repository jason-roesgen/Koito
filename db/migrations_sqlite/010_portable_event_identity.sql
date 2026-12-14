-- +goose Up
DROP TRIGGER trg_immutable_portable_identity;
ALTER TABLE listens ADD COLUMN portable_recording_evidence TEXT;

-- Native schema-009 identities were implicit. Preserve them unless a restored
-- row already owns that identity. Keep the restored identity in that case.
UPDATE listens AS native
SET portable_origin = CASE WHEN EXISTS (
        SELECT 1 FROM listens AS restored
        WHERE restored.user_id=native.user_id
          AND restored.portable_origin=(SELECT origin FROM portable_instance WHERE singleton=1)
          AND restored.portable_event=native.event_id
    ) THEN lower(hex(randomblob(16)))
    ELSE (SELECT origin FROM portable_instance WHERE singleton=1) END,
    portable_event = native.event_id
WHERE portable_origin IS NULL;

-- Existing rows have no trustworthy original recording evidence after a
-- correction. Assign a new observation marker without claiming a track match.
UPDATE listens SET portable_recording_evidence = lower(hex(randomblob(16)));

-- +goose StatementBegin
CREATE TRIGGER trg_immutable_portable_identity
BEFORE UPDATE OF portable_origin, portable_event, portable_recording_evidence ON listens
WHEN OLD.portable_recording_evidence IS NOT NULL AND (
    NEW.portable_origin IS NOT OLD.portable_origin OR NEW.portable_event IS NOT OLD.portable_event
    OR NEW.portable_recording_evidence IS NOT OLD.portable_recording_evidence
)
BEGIN
    SELECT RAISE(ABORT, 'portable listening identity is immutable');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER trg_allocate_portable_identity
AFTER INSERT ON listens
WHEN NEW.portable_origin IS NULL OR NEW.portable_recording_evidence IS NULL
BEGIN
    UPDATE listens
    SET portable_origin=coalesce(NEW.portable_origin,lower(hex(randomblob(16)))),
        portable_event=coalesce(NEW.portable_event,1),
        portable_recording_evidence=coalesce(NEW.portable_recording_evidence,lower(hex(randomblob(16))))
    WHERE event_id=NEW.event_id;
END;
-- +goose StatementEnd

-- +goose Down
-- Older versions cannot preserve the replay evidence of newer events.
CREATE TEMP TABLE restore_pre_010_backup (n INTEGER CONSTRAINT restore_pre_010_backup CHECK (n=0));
INSERT INTO restore_pre_010_backup VALUES (1);
