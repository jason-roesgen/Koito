-- +goose Up
-- Existing whole-second records have unknown fractional precision.
ALTER TABLE listens ADD COLUMN listened_at_nanos INTEGER CHECK (
    listened_at_nanos IS NULL OR (
        typeof(listened_at_nanos) = 'integer'
        AND listened_at_nanos BETWEEN 0 AND 999999999
        AND typeof(listened_at) = 'integer'
        AND listened_at BETWEEN -62135596800 AND 253402300799
    )
);

-- +goose Down
CREATE TEMP TABLE restore_pre_011_backup (n INTEGER CONSTRAINT restore_pre_011_backup CHECK (n=0));
INSERT INTO restore_pre_011_backup VALUES (1);
