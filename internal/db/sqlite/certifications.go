package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/gabehf/koito/internal/db"
)

func (s *Sqlite) GetTrackCertifications(ctx context.Context, id int32, metric string) (*db.TrackCertifications, error) {
	return s.getTrackCertifications(ctx, id, metric, nil)
}

func (s *Sqlite) GetScopedTrackCertifications(ctx context.Context, scope db.AnalyticsScope, id int32, metric string) (*db.TrackCertifications, error) {
	return s.getTrackCertifications(ctx, id, metric, &scope)
}

func certificationEventFilter(scope *db.AnalyticsScope, cutoff int64) (string, []any, error) {
	if scope != nil {
		return analyticsEventFilter(*scope, -1<<63, cutoff)
	}
	return "l.listened_at <= ?", []any{cutoff}, nil
}

func (s *Sqlite) getTrackCertifications(ctx context.Context, id int32, metric string, scope *db.AnalyticsScope) (*db.TrackCertifications, error) {
	var title string
	var duration int64
	// A single read transaction keeps the duration and the list of listens in sync.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, "SELECT title, duration FROM tracks_with_title WHERE id = ? ORDER BY title LIMIT 1", id).Scan(&title, &duration); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, db.ErrNotFound
		}
		return nil, err
	}
	track := newTrackCertification(id, title, metric)
	filter, args, err := certificationEventFilter(scope, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT l.listened_at FROM listens l WHERE l.track_id=? AND `+filter+` ORDER BY l.listened_at`, append([]any{id}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var unix int64
		if err := rows.Scan(&unix); err != nil {
			return nil, err
		}
		addCertificationListen(track, time.Unix(unix, 0), duration, metric)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return track, tx.Commit()
}

func (s *Sqlite) GetArtistCertifications(ctx context.Context, id int32, metric string) (*db.ArtistCertifications, error) {
	return s.getCollectionCertifications(ctx, db.AnalyticsEntity{Kind: "artist", ID: id}, metric, nil)
}

func (s *Sqlite) GetScopedCollectionCertifications(ctx context.Context, scope db.AnalyticsScope, entity db.AnalyticsEntity, metric string) (*db.ArtistCertifications, error) {
	return s.getCollectionCertifications(ctx, entity, metric, &scope)
}

func (s *Sqlite) getCollectionCertifications(ctx context.Context, entity db.AnalyticsEntity, metric string, scope *db.AnalyticsScope) (*db.ArtistCertifications, error) {
	existsSQL := "SELECT 1 FROM artists WHERE id=?"
	membership := "SELECT track_id FROM artist_tracks WHERE artist_id=?"
	if entity.Kind == "album" {
		existsSQL = "SELECT 1 FROM releases WHERE id=?"
		membership = "SELECT id FROM tracks WHERE release_id=?"
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, existsSQL, entity.ID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, db.ErrNotFound
		}
		return nil, err
	}
	filter, args, err := certificationEventFilter(scope, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	board := &db.ArtistCertifications{Counts: map[string]int{"gold": 0, "platinum": 0, "diamond": 0}, Tracks: []*db.TrackCertifications{}}
	// Resolve one title per track and keep each membership independent.
	rows, err := tx.QueryContext(ctx, `
		WITH credited AS MATERIALIZED (
			SELECT t.id, t.duration, (SELECT MIN(alias) FROM track_aliases WHERE track_id=t.id AND is_primary=1) AS title
			FROM tracks t WHERE t.id IN (`+membership+`)
		)
		SELECT t.id, t.title, l.listened_at, t.duration
		FROM credited t JOIN listens l ON l.track_id=t.id
		WHERE t.title IS NOT NULL AND `+filter+`
		ORDER BY t.id, l.listened_at`, append([]any{entity.ID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var track *db.TrackCertifications
	finish := func() {
		if track != nil && track.Current != nil {
			board.Tracks = append(board.Tracks, track)
			board.Counts[track.Current.Tier]++
		}
	}
	for rows.Next() {
		var trackID int32
		var title string
		var unix, duration int64
		if err := rows.Scan(&trackID, &title, &unix, &duration); err != nil {
			return nil, err
		}
		if track == nil || track.TrackID != trackID {
			finish()
			track = newTrackCertification(trackID, title, metric)
		}
		addCertificationListen(track, time.Unix(unix, 0), duration, metric)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	finish()
	return board, tx.Commit()
}

func newTrackCertification(id int32, title, metric string) *db.TrackCertifications {
	if metric == db.CertificationTime {
		return db.NewTrackTimeCertifications(id, title)
	}
	return db.NewTrackCertifications(id, title)
}

func addCertificationListen(track *db.TrackCertifications, at time.Time, duration int64, metric string) {
	if metric == db.CertificationTime {
		track.AddTimedListen(at, duration)
		return
	}
	track.AddListen(at)
}

func (s *Sqlite) GetMilestoneHistory(ctx context.Context) (*db.MilestoneHistory, error) {
	return s.milestoneHistory(ctx, "l.listened_at <= ?", []any{time.Now().Unix()})
}

func (s *Sqlite) GetScopedMilestoneHistory(ctx context.Context, scope db.AnalyticsScope) (*db.MilestoneHistory, error) {
	filter, args, err := certificationEventFilter(&scope, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	return s.milestoneHistory(ctx, filter, args)
}

func (s *Sqlite) milestoneHistory(ctx context.Context, filter string, args []any) (*db.MilestoneHistory, error) {
	dates := func(targets []int64) []db.MilestoneDate {
		result := make([]db.MilestoneDate, len(targets))
		for i, target := range targets {
			result[i].Target = target
		}
		return result
	}
	history := &db.MilestoneHistory{
		PlayMilestones:   dates([]int64{1, 100, 500, 1000, 5000, 10000, 25000, 50000, 100000, 250000, 500000, 1000000}),
		MinuteMilestones: dates([]int64{60, 600, 3000, 6000, 30000, 60000, 150000, 300000, 600000}),
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.listened_at, t.duration FROM listens l JOIN tracks t ON t.id = l.track_id
		WHERE `+filter+` ORDER BY l.listened_at, l.track_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var seconds int64
	playIndex, minuteIndex := 0, 0
	for rows.Next() {
		var unix, duration int64
		if err := rows.Scan(&unix, &duration); err != nil {
			return nil, err
		}
		at := time.Unix(unix, 0).UTC()
		history.Plays++
		if duration > 0 {
			seconds += duration
		}
		for playIndex < len(history.PlayMilestones) && history.Plays >= history.PlayMilestones[playIndex].Target {
			history.PlayMilestones[playIndex].ReachedAt = &at
			playIndex++
		}
		for minuteIndex < len(history.MinuteMilestones) && seconds >= history.MinuteMilestones[minuteIndex].Target*60 {
			history.MinuteMilestones[minuteIndex].ReachedAt = &at
			minuteIndex++
		}
	}
	history.Minutes = seconds / 60
	return history, rows.Err()
}
