package sqlite

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/google/uuid"
)

const (
	wrappedArchiveLimit  = 32
	wrappedArchiveBytes  = 64 << 20
	wrappedSnapshotBytes = 32 << 20
)

func (s *Sqlite) CreateWrappedEdition(ctx context.Context, owner int32, name, version string, period db.WrappedPeriod, rankBy string) (*db.WrappedEdition, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM ("+wrappedSavedQuotaRows+")", owner, owner).Scan(&count); err != nil {
		return nil, err
	}
	if count >= wrappedArchiveLimit {
		return nil, db.ErrWrappedArchiveQuota
	}
	generated := time.Now().UTC()
	snapshot, err := s.readWrappedSnapshot(ctx, period, rankBy)
	if err != nil {
		return nil, err
	}
	payload, err := compressWrappedSnapshot(snapshot)
	if err != nil {
		return nil, err
	}
	edition := &db.WrappedEdition{
		ID: uuid.NewString(), Name: name, GeneratedAt: generated, ArchiveVersion: db.WrappedArchiveVersion,
		AnnualSchema: snapshot.Report.SchemaVersion, ApplicationVersion: version, Year: period.Year, Timezone: period.Timezone,
		CutoffExclusive: period.CutoffExclusive().UTC(), ObservedThrough: period.AsOf.UTC(), Complete: period.Complete,
		RankBy: rankBy, SourceScope: snapshot.Sources.Scope, Totals: snapshot.Report.Totals, StorageBytes: int64(len(payload)),
	}
	// The title is mutable. The manifest and payload are inserted only once.
	info := *edition
	info.Name = ""
	raw, err := json.Marshal(info)
	if err != nil {
		return nil, err
	}
	// The read transaction has closed. Recheck the quota in the insertion
	// statement so concurrent callers cannot each claim the last slot.
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO wrapped_editions(id,user_id,name,created_at,info,payload)
		SELECT ?,?,?,?,?,? FROM (`+wrappedSavedQuotaSQL+`)
		  WHERE editions < ? AND bytes + ? <= ?`,
		edition.ID, owner, name, generated.UnixNano(), string(raw), payload, owner, owner,
		wrappedArchiveLimit, len(payload), wrappedArchiveBytes)
	if err != nil {
		return nil, err
	}
	if err := wrappedEditionAffected(result, db.ErrWrappedArchiveQuota); err != nil {
		return nil, err
	}
	return edition, nil
}

func (s *Sqlite) readWrappedSnapshot(ctx context.Context, period db.WrappedPeriod, rankBy string) (db.WrappedArchiveSnapshot, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return db.WrappedArchiveSnapshot{}, err
	}
	defer tx.Rollback()
	report, err := readWrappedYear(ctx, tx, period, rankBy, nil, db.DurationEstimated, nil)
	if err != nil {
		return db.WrappedArchiveSnapshot{}, err
	}
	snapshot := db.NewWrappedArchiveSnapshot(report)
	if err := readWrappedSnapshotSources(ctx, tx, period, &snapshot.Sources); err != nil {
		return db.WrappedArchiveSnapshot{}, err
	}
	if err := readWrappedSnapshotMetadata(ctx, tx, period, &snapshot.Metadata, nil); err != nil {
		return db.WrappedArchiveSnapshot{}, err
	}
	return snapshot, tx.Commit()
}

func readWrappedSnapshotSources(ctx context.Context, tx *sql.Tx, period db.WrappedPeriod, sources *db.WrappedArchiveSources) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT l.client, COUNT(*), SUM(MAX(t.duration,0))
		FROM listens l JOIN tracks t ON t.id=l.track_id
		WHERE l.listened_at>=? AND l.listened_at<? GROUP BY l.client ORDER BY l.client`,
		period.Start.Unix(), period.CutoffExclusive().Unix())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var source db.WrappedSourceCount
		if err := rows.Scan(&source.Client, &source.Plays, &source.EstimatedSeconds); err != nil {
			return err
		}
		sources.Breakdown = append(sources.Breakdown, source)
	}
	return rows.Err()
}

func readWrappedSnapshotMetadata(ctx context.Context, tx *sql.Tx, period db.WrappedPeriod, metadata *db.WrappedArchiveMetadata, scope *db.AnalyticsScope) error {
	if period.MetadataSource != "" {
		var observed int64
		err := tx.QueryRowContext(ctx, "SELECT observed_at FROM navidrome_metadata_sync WHERE source=?", period.MetadataSource).Scan(&observed)
		if err == nil {
			stamp := time.Unix(observed, 0).UTC()
			metadata.ObservedAt = &stamp
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	filter, args, err := evolutionEventFilter(scope, period.Start.Unix(), period.CutoffExclusive().Unix())
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT t.id, MAX(t.duration,0), COALESCE(m.external_id,''), COALESCE(m.album_id,''), m.metadata
		FROM (SELECT DISTINCT l.track_id FROM listens l WHERE `+filter+`) l
		JOIN tracks t ON t.id=l.track_id
		LEFT JOIN navidrome_track_metadata m ON m.track_id=t.id AND m.source=?`,
		append(args, period.MetadataSource)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	ids := map[string]bool{}
	for rows.Next() {
		var id int32
		var track db.WrappedArchiveTrackMetadata
		var raw []byte
		if err := rows.Scan(&id, &track.DurationSeconds, &track.Recording, &track.Edition, &raw); err != nil {
			return err
		}
		if len(raw) > 0 {
			track.Tags = raw
		}
		if track.Edition != "" {
			ids[track.Edition] = true
		}
		metadata.Tracks[id] = track
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	keys := make([]string, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	raw, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	editions, err := tx.QueryContext(ctx, `
		SELECT external_id, metadata FROM navidrome_album_metadata
		WHERE source=? AND external_id IN (SELECT value FROM json_each(?))`, period.MetadataSource, string(raw))
	if err != nil {
		return err
	}
	defer editions.Close()
	for editions.Next() {
		var id string
		var data []byte
		if err := editions.Scan(&id, &data); err != nil {
			return err
		}
		metadata.Editions[id] = data
	}
	return editions.Err()
}

func compressWrappedSnapshot(snapshot db.WrappedArchiveSnapshot) ([]byte, error) {
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return nil, err
	}
	if len(raw) > wrappedSnapshotBytes {
		return nil, db.ErrWrappedEditionSize
	}
	var out bytes.Buffer
	writer, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(raw); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func readWrappedEdition(name, info string) (db.WrappedEdition, error) {
	var edition db.WrappedEdition
	err := json.Unmarshal([]byte(info), &edition)
	edition.Name = name
	return edition, err
}

func (s *Sqlite) ListWrappedEditions(ctx context.Context, owner int32) ([]db.WrappedEdition, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT name,info FROM wrapped_editions WHERE user_id=? ORDER BY created_at DESC,id`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	editions := []db.WrappedEdition{}
	for rows.Next() {
		var name, info string
		if err := rows.Scan(&name, &info); err != nil {
			return nil, err
		}
		edition, err := readWrappedEdition(name, info)
		if err != nil {
			return nil, err
		}
		editions = append(editions, edition)
	}
	return editions, rows.Err()
}

func (s *Sqlite) WrappedEditionYear(ctx context.Context, owner int32, id string) (int, error) {
	var year int
	err := s.db.QueryRowContext(ctx, `SELECT json_extract(info, '$.year') FROM wrapped_editions WHERE user_id=? AND id=?`, owner, id).Scan(&year)
	return year, err
}

func (s *Sqlite) GetWrappedEdition(ctx context.Context, owner int32, id string) (*db.WrappedEditionDetail, error) {
	var name, info string
	var payload []byte
	err := s.db.QueryRowContext(ctx, `SELECT name,info,payload FROM wrapped_editions WHERE user_id=? AND id=?`, owner, id).
		Scan(&name, &info, &payload)
	if err != nil {
		return nil, err
	}
	edition, err := readWrappedEdition(name, info)
	if err != nil {
		return nil, err
	}
	return decodeWrappedEdition(edition, payload)
}

func decodeWrappedEdition(edition db.WrappedEdition, payload []byte) (*db.WrappedEditionDetail, error) {
	reader, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	raw, err := io.ReadAll(io.LimitReader(reader, wrappedSnapshotBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > wrappedSnapshotBytes || !json.Valid(raw) {
		return nil, errors.New("invalid Wrapped archive payload")
	}
	return &db.WrappedEditionDetail{Edition: edition, Snapshot: raw}, nil
}

func (s *Sqlite) RenameWrappedEdition(ctx context.Context, owner int32, id, name string) error {
	result, err := s.db.ExecContext(ctx, "UPDATE wrapped_editions SET name=? WHERE user_id=? AND id=?", name, owner, id)
	if err != nil {
		return err
	}
	return wrappedEditionAffected(result, sql.ErrNoRows)
}

func (s *Sqlite) DeleteWrappedEdition(ctx context.Context, owner int32, id string) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM wrapped_editions WHERE user_id=? AND id=?", owner, id)
	if err != nil {
		return err
	}
	return wrappedEditionAffected(result, sql.ErrNoRows)
}

func wrappedEditionAffected(result sql.Result, missing error) error {
	affected, err := result.RowsAffected()
	if err == nil && affected == 0 {
		return missing
	}
	return err
}
