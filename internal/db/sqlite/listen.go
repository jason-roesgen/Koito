package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/portable"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/google/uuid"
)

func (s *Sqlite) SaveListen(ctx context.Context, opts db.SaveListenOpts) error {
	_, err := s.InsertListen(ctx, opts)
	return err
}

// InsertListen reports whether the event was added or recognized as a replay.
func (s *Sqlite) InsertListen(ctx context.Context, opts db.SaveListenOpts) (bool, error) {
	if opts.TrackID == 0 {
		return false, errors.New("SaveListen: required parameter TrackID missing")
	}
	if opts.Time.IsZero() && opts.ListenedAtNanos == nil {
		opts.Time = time.Now()
	}
	if opts.ListenedAtNanos != nil && !portable.ValidPrecision(opts.Time.Unix(), *opts.ListenedAtNanos) {
		return false, errors.New("invalid precise listening timestamp")
	}
	if opts.Source == "" {
		opts.Source = "unknown"
	}
	if opts.Provenance == "" {
		opts.Provenance = "unclassified"
	}
	if opts.Ingestion == "" {
		opts.Ingestion = "unknown"
	}
	switch opts.Source {
	case "unknown":
		if opts.Provenance != "unclassified" {
			return false, errors.New("unknown source requires unclassified provenance")
		}
	case "navidrome", "spotify":
		switch opts.Provenance {
		case "user_confirmed", "connection", "import_format":
		default:
			return false, errors.New("classified listens require source provenance")
		}
	default:
		return false, errors.New("invalid listen source")
	}
	if opts.MeasuredMS != nil && *opts.MeasuredMS < 0 {
		return false, errors.New("negative measured playback duration")
	}

	if opts.ReplayNamespace == "" {
		opts.ReplayNamespace = "legacy"
	}
	if strings.TrimSpace(opts.ReplayNamespace) == "" {
		return false, errors.New("replay namespace must contain a non-whitespace character")
	}
	if opts.ExternalKey != "" && (opts.ReplayNamespace == "legacy" || strings.TrimSpace(opts.ExternalKey) == "") {
		return false, errors.New("external event key requires an identified replay namespace and a non-blank key")
	}

	const insert = `INSERT INTO listens(track_id,listened_at,user_id,client,source,provenance,ingestion,measured_ms,replay_namespace,external_key,listened_at_nanos)
		SELECT ?1,?2,?3,?4,?5,?6,?7,?8,?9,NULLIF(?10,''),?11 `
	// Match within the origin context even if the analytical source or its provenance changes.
	const keylessMatch = `track_id=?1 AND listened_at=?2 AND user_id=?3 AND replay_namespace=?9 AND external_key IS NULL AND (?11 IS NULL OR listened_at_nanos=?11)`
	predicate := `WHERE NOT EXISTS (SELECT 1 FROM listens WHERE ` + keylessMatch + `)`
	if opts.ExternalKey != "" {
		// Conflicting immutable evidence hits the unique index without replacing the original row.
		predicate = `WHERE NOT EXISTS (SELECT 1 FROM listens WHERE
			user_id=?3 AND replay_namespace=?9 AND external_key=?10 AND track_id=?1 AND listened_at=?2
			AND listened_at_nanos IS ?11 AND measured_ms IS ?8 AND client=?4 AND ingestion=?7)`
		if opts.Ingestion == "spotify_import" && spotifyhistory.ScopedOccurrence(opts.ReplayNamespace, opts.ExternalKey) {
			// Spotify occurrence identity survives catalog correction. Other
			// keyed ingestion retains the original track constraint.
			predicate = strings.Replace(predicate, " AND track_id=?1", "", 1)
		}
	}
	at := opts.Time.Unix()
	result, err := s.db.ExecContext(ctx, insert+predicate, opts.TrackID, at, opts.UserID, opts.Client,
		opts.Source, opts.Provenance, opts.Ingestion, opts.MeasuredMS, opts.ReplayNamespace, opts.ExternalKey, opts.ListenedAtNanos)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 0 || opts.ExternalKey != "" {
		return n != 0, err
	}
	// Catalog merges can leave multiple keyless candidates. Surface the ambiguity
	// without inserting or choosing an event to overwrite.
	var matches int
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM listens
		WHERE track_id=? AND listened_at=? AND user_id=? AND replay_namespace=? AND external_key IS NULL AND (?5 IS NULL OR listened_at_nanos=?5) LIMIT 2)`,
		opts.TrackID, at, opts.UserID, opts.ReplayNamespace, opts.ListenedAtNanos).Scan(&matches)
	if err == nil && matches > 1 {
		return false, db.ErrAmbiguousListen
	}
	return false, err
}

// DeleteListen resolves the legacy public key. A tie anywhere in the shared history is ambiguous.
func (s *Sqlite) DeleteListen(ctx context.Context, owner, trackID int32, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var count int
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MIN(event_id),0) FROM
        (SELECT event_id FROM listens WHERE track_id=? AND listened_at=? LIMIT 2)`, trackID, at.Unix()).Scan(&count, &id)
	if err != nil {
		return err
	}
	if count > 1 {
		return db.ErrAmbiguousListen
	}
	if count == 1 {
		result, err := tx.ExecContext(ctx, `DELETE FROM listens WHERE event_id=? AND user_id=?`, id, owner)
		if err != nil {
			return err
		}
		deleted, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if deleted == 0 {
			return db.ErrNotFound
		}
	}
	return tx.Commit()
}

func (s *Sqlite) DeleteListenByID(ctx context.Context, owner int32, eventID int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM listens WHERE event_id=? AND user_id=?`, eventID, owner)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return db.ErrNotFound
	}
	return err
}

// listenRow is an intermediate scan target used to decouple the main rows
// query from the per-row artistsForTrack sub-query. With MaxOpenConns(1),
// both the count query and the artistsForTrack call would deadlock if
// executed while the outer *sql.Rows is still holding the only connection.
type listenRow struct {
	source     string
	nanos      int64
	eventID    int64
	listenedAt int64
	trackID    int32
	title      string
}

func (s *Sqlite) GetListensPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[*models.Listen], error) {
	if opts.Limit == 0 {
		opts.Limit = defaultItemsPerPage
	}
	offset := (opts.Page - 1) * opts.Limit
	t1, t2 := db.TimeframeToTimeRange(opts.Timeframe)

	// Count queries run first, before any main rows query is opened, so
	// they never compete with an open *sql.Rows for the single connection.
	var count int64
	switch {
	case opts.TrackID > 0:
		s.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM listens WHERE listened_at BETWEEN ? AND ? AND track_id = ?`,
			t1.Unix(), t2.Unix(), opts.TrackID).Scan(&count)
	case opts.AlbumID > 0:
		s.db.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM listens l JOIN tracks t ON l.track_id = t.id
			WHERE l.listened_at BETWEEN ? AND ? AND t.release_id = ?`,
			t1.Unix(), t2.Unix(), opts.AlbumID).Scan(&count)
	case opts.ArtistID > 0:
		s.db.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM listens l JOIN artist_tracks at2 ON l.track_id = at2.track_id
			WHERE l.listened_at BETWEEN ? AND ? AND at2.artist_id = ?`,
			t1.Unix(), t2.Unix(), opts.ArtistID).Scan(&count)
	default:
		s.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM listens WHERE listened_at BETWEEN ? AND ?`,
			t1.Unix(), t2.Unix()).Scan(&count)
	}

	// Open and fully drain the main rows query, then close before any
	// sub-queries so the connection is free for artistsForTrack.
	var rows *sql.Rows
	var err error
	switch {
	case opts.TrackID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT l.event_id, l.listened_at, l.track_id, t.title
			FROM listens l
			JOIN tracks_with_title t ON l.track_id = t.id
			WHERE l.listened_at BETWEEN ? AND ? AND t.id = ?
			ORDER BY l.listened_at DESC, coalesce(l.listened_at_nanos,0) DESC, l.event_id DESC LIMIT ? OFFSET ?`,
			t1.Unix(), t2.Unix(), opts.TrackID, opts.Limit, offset,
		)
	case opts.AlbumID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT l.event_id, l.listened_at, l.track_id, t.title
			FROM listens l
			JOIN tracks_with_title t ON l.track_id = t.id
			WHERE l.listened_at BETWEEN ? AND ? AND t.release_id = ?
			ORDER BY l.listened_at DESC, coalesce(l.listened_at_nanos,0) DESC, l.event_id DESC LIMIT ? OFFSET ?`,
			t1.Unix(), t2.Unix(), opts.AlbumID, opts.Limit, offset,
		)
	case opts.ArtistID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT l.event_id, l.listened_at, l.track_id, t.title
			FROM listens l
			JOIN tracks_with_title t ON l.track_id = t.id
			JOIN artist_tracks at2 ON t.id = at2.track_id
			WHERE l.listened_at BETWEEN ? AND ? AND at2.artist_id = ?
			ORDER BY l.listened_at DESC, coalesce(l.listened_at_nanos,0) DESC, l.event_id DESC LIMIT ? OFFSET ?`,
			t1.Unix(), t2.Unix(), opts.ArtistID, opts.Limit, offset,
		)
	default:
		rows, err = s.db.QueryContext(ctx, `
			SELECT l.event_id, l.listened_at, l.track_id, t.title
			FROM listens l
			JOIN tracks_with_title t ON l.track_id = t.id
			WHERE l.listened_at BETWEEN ? AND ?
			ORDER BY l.listened_at DESC, coalesce(l.listened_at_nanos,0) DESC, l.event_id DESC LIMIT ? OFFSET ?`,
			t1.Unix(), t2.Unix(), opts.Limit, offset,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("GetListensPaginated: %w", err)
	}

	var raw []listenRow
	for rows.Next() {
		var r listenRow
		if err := rows.Scan(&r.eventID, &r.listenedAt, &r.trackID, &r.title); err != nil {
			rows.Close()
			return nil, err
		}
		raw = append(raw, r)
	}
	// Explicitly close before calling artistsForTrack so the connection is free.
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	listens, err := s.hydrateListenRows(ctx, raw)
	if err != nil {
		return nil, err
	}

	return &db.PaginatedResponse[*models.Listen]{
		Items:        listens,
		TotalCount:   count,
		ItemsPerPage: int32(opts.Limit),
		HasNextPage:  int64(offset+len(listens)) < count,
		CurrentPage:  int32(opts.Page),
	}, nil
}

func (s *Sqlite) hydrateListenRows(ctx context.Context, raw []listenRow) ([]*models.Listen, error) {
	listens := make([]*models.Listen, 0, len(raw))
	for _, r := range raw {
		l := &models.Listen{
			EventID: r.eventID,
			Source:  r.source,
			Time:    time.Unix(r.listenedAt, r.nanos).UTC(),
			Track: models.SimpleTrack{
				ID:    r.trackID,
				Title: r.title,
			},
		}
		var err error
		l.Track.Artists, err = s.artistsForTrack(ctx, r.trackID)
		if err != nil {
			return nil, err
		}
		imgid, err := s.imageForTrack(ctx, l.Track.ID)
		if err != nil {
			return nil, err
		}
		l.Track.Image = catalog.BuildImageList(imgid)
		listens = append(listens, l)
	}

	return listens, nil
}

func (s *Sqlite) imageForTrack(ctx context.Context, trackId int32) (*uuid.UUID, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT r.image
		FROM releases r
		JOIN tracks t ON r.id = t.release_id
		WHERE t.id = ? AND r.image IS NOT NULL`,
		trackId,
	)
	var imageid *uuid.UUID
	err := row.Scan(&imageid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("imageForTrack: %w", err)
	}
	return imageid, nil
}

func (s *Sqlite) GetFirstListenUnix(ctx context.Context) (int64, error) {
	row := s.db.QueryRow(`
		SELECT listened_at FROM listens ORDER BY listened_at ASC LIMIT 1;`)
	var unix int64
	err := row.Scan(&unix)
	if err != nil {
		return 0, fmt.Errorf("GetFirstListenUnix: %w", err)
	}

	return unix, nil
}
