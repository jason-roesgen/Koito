package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

func (s *Sqlite) GetAnalyticsHistory(ctx context.Context, scope db.AnalyticsScope, opts db.AnalyticsHistoryOptions) (db.AnalyticsHistory, error) {
	var result db.AnalyticsHistory
	var entity db.AnalyticsEntity
	switch {
	case opts.TrackID > 0:
		entity = db.AnalyticsEntity{Kind: "track", ID: int32(opts.TrackID)}
	case opts.AlbumID > 0:
		entity = db.AnalyticsEntity{Kind: "album", ID: int32(opts.AlbumID)}
	case opts.ArtistID > 0:
		entity = db.AnalyticsEntity{Kind: "artist", ID: int32(opts.ArtistID)}
	}
	if entity.Kind != "" {
		var err error
		if scope.Entity().ID > 0 && scope.Entity() != entity {
			return result, db.ErrAnalyticsScope
		}
		scope, err = scope.WithEntity(entity)
		if err != nil {
			return result, err
		}
	}
	start, end := db.TimeframeToTimeRange(opts.Timeframe)
	filter, args, err := analyticsEventFilter(scope, start.Unix(), end.Unix())
	if err != nil {
		return result, err
	}

	direction := " DESC"
	if opts.OldestFirst {
		direction = " ASC"
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	var count int64
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM listens l WHERE "+filter, args...).Scan(&count); err != nil {
		return result, err
	}
	limit := max(1, min(500, opts.Limit))
	page := max(1, min(int64(opts.Page), (count+int64(limit)-1)/int64(limit)))
	offset := (page - 1) * int64(limit)
	// Page event rows first, then resolve catalog titles for that bounded page.
	rows, err := tx.QueryContext(ctx, `
		WITH selected AS MATERIALIZED (
			SELECT l.event_id,l.listened_at,COALESCE(l.listened_at_nanos,0) AS nanos,l.track_id,l.source
			FROM listens l WHERE `+filter+`
			ORDER BY l.listened_at`+direction+`,nanos`+direction+`,l.event_id`+direction+` LIMIT ? OFFSET ?
		)
		SELECT p.event_id,p.listened_at,p.nanos,p.track_id,p.source,COALESCE((SELECT a.alias FROM track_aliases a WHERE a.track_id=p.track_id AND a.is_primary=1 ORDER BY a.alias LIMIT 1),'')
		FROM selected p
		ORDER BY p.listened_at`+direction+`,p.nanos`+direction+`,p.event_id`+direction, append(args, limit, offset)...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	raw := make([]listenRow, 0, limit)
	for rows.Next() {
		var row listenRow
		if err := rows.Scan(&row.eventID, &row.listenedAt, &row.nanos, &row.trackID, &row.source, &row.title); err != nil {
			return result, err
		}
		raw = append(raw, row)
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	listens, err := s.hydrateListenRows(ctx, raw)
	if err != nil {
		return result, err
	}
	result.PaginatedResponse = &db.PaginatedResponse[*models.Listen]{Items: listens, TotalCount: count, ItemsPerPage: int32(limit), CurrentPage: int32(page), HasNextPage: offset+int64(len(listens)) < count}
	result.Sources = scope.Sources()
	return result, nil
}

func (s *Sqlite) GetAnalyticsActivity(ctx context.Context, scope db.AnalyticsScope, tf db.Timeframe) (db.AnalyticsActivity, error) {
	var result db.AnalyticsActivity
	start, end := db.TimeframeToTimeRange(tf)
	filter, args, err := analyticsEventFilter(scope, start.Unix(), end.Unix())
	if err != nil {
		return result, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	days, err := analyticsDayCounts(ctx, tx, filter, args, tf.Timezone)
	if err != nil {
		return result, err
	}
	return buildAnalyticsActivity(scope, end, tf.Timezone, days), tx.Commit()
}

func buildAnalyticsActivity(scope db.AnalyticsScope, end time.Time, timezone *time.Location, days map[int64]int64) db.AnalyticsActivity {
	result := db.AnalyticsActivity{Activity: make([]db.AnalyticsDay, 0, 252), Sources: scope.Sources()}
	for _, count := range days {
		result.Total += count
	}
	loc := timezone
	if loc == nil {
		loc = time.UTC
	}
	last := time.Unix(analyticsCivilDay(end.In(loc)), 0).UTC()
	result.EndDate = last.Format(time.DateOnly)
	current := last.Unix()
	if days[current] == 0 {
		current -= 86400
	}
	for ; days[current] > 0; current -= 86400 {
		result.Streak++
	}
	for at := last.AddDate(0, 0, -251); !at.After(last); at = at.AddDate(0, 0, 1) {
		result.Activity = append(result.Activity, db.AnalyticsDay{Date: at.Format(time.DateOnly), Listens: days[at.Unix()]})
	}
	return result
}
