package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/google/uuid"
)

const (
	wrappedPreviewTTL        = 10 * time.Minute
	wrappedPreviewLimit      = 4
	wrappedPreviewOwnerLimit = 2
	wrappedPreviewBytes      = 64 << 20
)

// Both archive formats share the existing per-owner storage and count limits.
const wrappedSavedQuotaRows = `
	SELECT length(payload) AS size FROM wrapped_editions WHERE user_id=?
	UNION ALL
	SELECT length(payload) FROM wrapped_personal_editions WHERE user_id=? AND saved_at IS NOT NULL`
const wrappedSavedQuotaSQL = `SELECT COUNT(*) AS editions, COALESCE(SUM(size),0) AS bytes FROM (` + wrappedSavedQuotaRows + `)`
const wrappedPreviewQuotaSQL = `
	SELECT COUNT(*) AS previews, COALESCE(SUM(length(payload)),0) AS bytes,
	COUNT(CASE WHEN user_id=? THEN 1 END) AS owner_previews
	FROM wrapped_personal_editions WHERE saved_at IS NULL`

func (s *Sqlite) StageWrappedEdition(ctx context.Context, opts db.WrappedGeneration, version string) (*db.WrappedEditionPreview, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	owner := opts.Scope.Owner()
	if err := s.pruneWrappedPreviews(ctx); err != nil {
		return nil, err
	}
	var room bool
	if err := s.db.QueryRowContext(ctx, `SELECT previews < ? AND owner_previews < ? AND bytes < ?
		FROM (`+wrappedPreviewQuotaSQL+`)`, wrappedPreviewLimit, wrappedPreviewOwnerLimit,
		wrappedPreviewBytes, owner).Scan(&room); err != nil {
		return nil, err
	}
	if !room {
		return nil, db.ErrWrappedPreviewQuota
	}
	snapshot, err := s.readPersonalWrappedSnapshot(ctx, opts)
	if err != nil {
		return nil, err
	}
	payload, err := compressWrappedSnapshot(snapshot)
	if err != nil {
		return nil, err
	}
	generated := time.Now().UTC()
	expires := generated.Add(wrappedPreviewTTL).Truncate(time.Second)
	start, end := opts.Period.Start.UTC(), opts.Period.EndExclusive.UTC()
	edition := db.WrappedEdition{
		ID: uuid.NewString(), GeneratedAt: generated, ArchiveVersion: db.WrappedPersonalArchiveVersion,
		AnnualSchema: snapshot.Report.SchemaVersion, ApplicationVersion: version, Year: opts.Period.Year, Timezone: opts.Period.Timezone,
		Start: &start, EndExclusive: &end, CutoffExclusive: opts.Period.CutoffExclusive().UTC(), ObservedThrough: opts.Period.AsOf.UTC(),
		Complete: opts.Period.Complete, RankBy: opts.RankBy, SourceScope: db.WrappedPersonalSourceScope,
		SelectedSources: snapshot.Report.Sources, DurationMode: opts.DurationMode, Duration: snapshot.Report.Duration,
		Totals: snapshot.Report.Totals, StorageBytes: int64(len(payload)),
	}
	info, err := json.Marshal(edition)
	if err != nil {
		return nil, err
	}
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO wrapped_personal_editions(id,user_id,expires_at,info,payload)
		SELECT ?,?,?,?,? FROM (`+wrappedPreviewQuotaSQL+`)
		WHERE previews < ? AND owner_previews < ? AND bytes + ? <= ?`,
		edition.ID, owner, expires.Unix(), string(info), payload,
		owner, wrappedPreviewLimit, wrappedPreviewOwnerLimit, len(payload), wrappedPreviewBytes)
	if err != nil {
		return nil, err
	}
	if err := wrappedEditionAffected(result, db.ErrWrappedPreviewQuota); err != nil {
		return nil, err
	}
	return &db.WrappedEditionPreview{Reference: edition.ID, ExpiresAt: expires, Report: snapshot.Report}, nil
}

func (s *Sqlite) readPersonalWrappedSnapshot(ctx context.Context, opts db.WrappedGeneration) (db.WrappedArchiveSnapshot, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return db.WrappedArchiveSnapshot{}, err
	}
	defer tx.Rollback()
	sourceTotals := make(map[string]*db.DurationAccumulator)
	report, err := readWrappedYear(ctx, tx, opts.Period, opts.RankBy, &opts.Scope, opts.DurationMode, sourceTotals)
	if err != nil {
		return db.WrappedArchiveSnapshot{}, err
	}
	snapshot := db.NewWrappedArchiveSnapshot(report)
	snapshot.Methodologies = report.Generation.Methodologies
	breakdown := make([]db.WrappedClassifiedSourceCount, 0, len(sourceTotals))
	for source, item := range sourceTotals {
		evidence := item.Breakdown()
		evidence.Select(opts.DurationMode)
		breakdown = append(breakdown, db.WrappedClassifiedSourceCount{Source: source, Duration: evidence})
	}
	slices.SortFunc(breakdown, func(a, b db.WrappedClassifiedSourceCount) int {
		return cmp.Compare(a.Source, b.Source)
	})
	snapshot.Sources.Scope = db.WrappedPersonalSourceScope
	snapshot.Sources.BreakdownBasis = "listening_event_source"
	snapshot.Sources.SelectedSources = report.Sources
	snapshot.Sources.ClassifiedBreakdown = &breakdown
	if err := readWrappedSnapshotMetadata(ctx, tx, opts.Period, &snapshot.Metadata, &opts.Scope); err != nil {
		return db.WrappedArchiveSnapshot{}, err
	}
	return snapshot, tx.Commit()
}

func (s *Sqlite) pruneWrappedPreviews(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM wrapped_personal_editions WHERE saved_at IS NULL AND expires_at <= unixepoch()")
	return err
}

func (s *Sqlite) SaveWrappedPersonalEdition(ctx context.Context, owner int32, reference, name string) (*db.WrappedEdition, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	// The first statement acquires the writer before evaluating expiry or
	// shared quotas. A repeat save never updates an already saved row.
	result, err := tx.ExecContext(ctx, `
		UPDATE wrapped_personal_editions SET name=?,saved_at=CAST(unixepoch('subsec')*1000 AS INTEGER)*1000000
		WHERE user_id=? AND id=? AND saved_at IS NULL AND expires_at > unixepoch()
		  AND EXISTS (SELECT 1 FROM (`+wrappedSavedQuotaSQL+`)
		              WHERE editions < ? AND bytes + length(wrapped_personal_editions.payload) <= ?)`,
		name, owner, reference, owner, owner, wrappedArchiveLimit, wrappedArchiveBytes)
	if err != nil {
		return nil, false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return nil, false, err
	}
	var storedName, info string
	var savedAt sql.NullInt64
	err = tx.QueryRowContext(ctx, `
		SELECT name,info,saved_at FROM wrapped_personal_editions
		WHERE user_id=? AND id=? AND (saved_at IS NOT NULL OR expires_at > unixepoch())`, owner, reference).
		Scan(&storedName, &info, &savedAt)
	if err != nil {
		return nil, false, err
	}
	if !savedAt.Valid {
		return nil, false, db.ErrWrappedArchiveQuota
	}
	edition, err := readPersonalWrappedEdition(storedName, info, savedAt.Int64)
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return &edition, n != 0, nil
}

func readPersonalWrappedEdition(name, info string, savedAt int64) (db.WrappedEdition, error) {
	edition, err := readWrappedEdition(name, info)
	stamp := time.Unix(0, savedAt).UTC()
	edition.SavedAt = &stamp
	return edition, err
}

func (s *Sqlite) ListWrappedPersonalEditions(ctx context.Context, owner int32) ([]db.WrappedEdition, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT name,info,saved_at FROM wrapped_personal_editions
		WHERE user_id=? AND saved_at IS NOT NULL ORDER BY saved_at DESC,id`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	editions := []db.WrappedEdition{}
	for rows.Next() {
		var name, info string
		var savedAt int64
		if err := rows.Scan(&name, &info, &savedAt); err != nil {
			return nil, err
		}
		edition, err := readPersonalWrappedEdition(name, info, savedAt)
		if err != nil {
			return nil, err
		}
		editions = append(editions, edition)
	}
	return editions, rows.Err()
}

func (s *Sqlite) WrappedPersonalEditionYear(ctx context.Context, owner int32, id string) (int, error) {
	var year int
	err := s.db.QueryRowContext(ctx, `SELECT json_extract(info, '$.year') FROM wrapped_personal_editions
  WHERE user_id=? AND id=? AND (saved_at IS NOT NULL OR expires_at > unixepoch())`, owner, id).Scan(&year)
	return year, err
}

func (s *Sqlite) GetWrappedPersonalEdition(ctx context.Context, owner int32, id string) (*db.WrappedEditionDetail, error) {
	var name, info string
	var savedAt int64
	var payload []byte
	err := s.db.QueryRowContext(ctx, `
		SELECT name,info,saved_at,payload FROM wrapped_personal_editions
		WHERE user_id=? AND id=? AND saved_at IS NOT NULL`, owner, id).Scan(&name, &info, &savedAt, &payload)
	if err != nil {
		return nil, err
	}
	edition, err := readPersonalWrappedEdition(name, info, savedAt)
	if err != nil {
		return nil, err
	}
	return decodeWrappedEdition(edition, payload)
}

func (s *Sqlite) GetWrappedEditionPreview(ctx context.Context, owner int32, id string) (*db.WrappedEditionPreview, error) {
	var expires int64
	var payload []byte
	err := s.db.QueryRowContext(ctx, `
  SELECT expires_at,payload FROM wrapped_personal_editions
  WHERE user_id=? AND id=? AND saved_at IS NULL AND expires_at > unixepoch()`,
		owner, id).Scan(&expires, &payload)
	if err != nil {
		return nil, err
	}
	detail, err := decodeWrappedEdition(db.WrappedEdition{}, payload)
	if err != nil {
		return nil, err
	}
	var preview db.WrappedEditionPreview
	if err := json.Unmarshal(detail.Snapshot, &preview); err != nil {
		return nil, err
	}
	if preview.Report == nil {
		return nil, errors.New("missing Wrapped preview report")
	}
	preview.Reference = id
	preview.ExpiresAt = time.Unix(expires, 0).UTC()
	return &preview, nil
}

func (s *Sqlite) DiscardWrappedEditionPreview(ctx context.Context, owner int32, id string) error {
	result, err := s.db.ExecContext(ctx, `
		DELETE FROM wrapped_personal_editions WHERE user_id=? AND id=? AND saved_at IS NULL`, owner, id)
	if err != nil {
		return err
	}
	return wrappedEditionAffected(result, sql.ErrNoRows)
}

func (s *Sqlite) DeleteWrappedPersonalEdition(ctx context.Context, owner int32, id string) error {
	result, err := s.db.ExecContext(ctx, `
		DELETE FROM wrapped_personal_editions WHERE user_id=? AND id=? AND saved_at IS NOT NULL`, owner, id)
	if err != nil {
		return err
	}
	return wrappedEditionAffected(result, sql.ErrNoRows)
}
