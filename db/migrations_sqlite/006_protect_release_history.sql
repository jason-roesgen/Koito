-- +goose Up
DROP TRIGGER trg_delete_orphan_releases;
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
DROP TRIGGER trg_delete_orphan_releases;
-- +goose StatementBegin
CREATE TRIGGER trg_delete_orphan_releases
AFTER DELETE ON artist_releases
BEGIN
    DELETE FROM releases
    WHERE id = OLD.release_id
      AND NOT EXISTS (SELECT 1 FROM artist_releases WHERE release_id = OLD.release_id);
END;
-- +goose StatementEnd
