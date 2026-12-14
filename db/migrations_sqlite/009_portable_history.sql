-- +goose Up
CREATE TABLE portable_instance (
    singleton INTEGER PRIMARY KEY CHECK (singleton=1),
    origin TEXT NOT NULL UNIQUE
);
INSERT INTO portable_instance VALUES (1, lower(hex(randomblob(16))));

ALTER TABLE listens ADD COLUMN portable_origin TEXT;
ALTER TABLE listens ADD COLUMN portable_event INTEGER;
CREATE UNIQUE INDEX idx_listens_portable_identity ON listens(user_id,portable_origin,portable_event)
    WHERE portable_origin IS NOT NULL;

-- +goose StatementBegin
CREATE TRIGGER trg_immutable_portable_identity
BEFORE UPDATE OF portable_origin, portable_event ON listens
WHEN NEW.portable_origin IS NOT OLD.portable_origin OR NEW.portable_event IS NOT OLD.portable_event
BEGIN
    SELECT RAISE(ABORT, 'portable listening identity is immutable');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER trg_valid_portable_identity
BEFORE INSERT ON listens
WHEN (NEW.portable_origin IS NULL) <> (NEW.portable_event IS NULL)
  OR (NEW.portable_origin IS NOT NULL AND
      (length(NEW.portable_origin)<>32 OR NEW.portable_origin GLOB '*[^0-9a-f]*' OR NEW.portable_event<=0))
BEGIN
    SELECT RAISE(ABORT, 'invalid portable listening identity');
END;
-- +goose StatementEnd

-- +goose Down
-- Older versions cannot retain identities for imported independent events.
CREATE TEMP TABLE restore_pre_009_backup (n INTEGER CONSTRAINT restore_pre_009_backup CHECK (n=0));
INSERT INTO restore_pre_009_backup VALUES (1);
