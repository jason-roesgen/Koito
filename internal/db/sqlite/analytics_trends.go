package sqlite

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/gabehf/koito/internal/db"
)

func (s *Sqlite) GetAnalyticsTrends(ctx context.Context, scope db.AnalyticsScope, tf db.Timeframe, step string) (db.AnalyticsTrends, error) {
	var result db.AnalyticsTrends
	from, to := db.TimeframeToTimeRange(tf)
	loc := tf.Timezone
	if loc == nil {
		loc = time.UTC
	}
	result.Sources, result.Timezone, result.Step = scope.Sources(), loc.String(), step
	result.From, result.To = from.Unix(), to.Unix()
	result.FromDate, result.ToDate = from.In(loc).Format(time.DateOnly), to.In(loc).Format(time.DateOnly)
	result.CalendarDays = max(1, (analyticsCivilDay(to.In(loc))-analyticsCivilDay(from.In(loc)))/86400+1)
	filter, args, err := analyticsEventFilter(scope, result.From, result.To)
	if err != nil {
		return result, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `SELECT l.listened_at,t.duration,l.measured_ms
		FROM listens l JOIN tracks t ON t.id=l.track_id WHERE `+filter, args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()

	buckets := make(map[string]*db.DurationAccumulator)
	var total db.DurationAccumulator
	for rows.Next() {
		var recorded, seconds int64
		var measured sql.NullInt64
		if err := rows.Scan(&recorded, &seconds, &measured); err != nil {
			return result, err
		}
		var ms *int64
		if measured.Valid {
			ms = &measured.Int64
		}
		key := trendBucketStart(time.Unix(recorded, 0).In(loc), step)
		bucket := buckets[key]
		if bucket == nil {
			bucket = new(db.DurationAccumulator)
			buckets[key] = bucket
		}
		if err := bucket.Add(seconds, ms); err != nil {
			return result, err
		}
		if err := total.Add(seconds, ms); err != nil {
			return result, err
		}
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	if err := rows.Close(); err != nil {
		return result, err
	}

	result.Duration = total.Breakdown()
	result.Buckets = make([]db.AnalyticsTrendBucket, 0, len(buckets))
	keys := make([]string, 0, len(buckets))
	for key := range buckets {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		result.Buckets = append(result.Buckets, db.AnalyticsTrendBucket{Start: key, Duration: buckets[key].Breakdown()})
	}

	if result.Duration.Events > 0 {
		// Group the selected history once through the cutoff. Roll up each
		// track's first and last occurrence using the current catalog credits.
		filter, args, err := analyticsEventFilter(scope, -1<<63, result.To)
		if err != nil {
			return result, err
		}
		err = tx.QueryRowContext(ctx, `
			WITH bounds AS (SELECT ?1 AS start), firsts AS MATERIALIZED (
				SELECT l.track_id, MIN(l.listened_at) AS first, MAX(l.listened_at) AS last
				FROM listens l WHERE `+filter+` GROUP BY l.track_id
			), albums AS (
				SELECT t.release_id, MIN(f.first) AS first, MAX(f.last) AS last
				FROM firsts f JOIN tracks t ON t.id=f.track_id GROUP BY t.release_id
			), artists AS (
				SELECT a.artist_id, MIN(f.first) AS first, MAX(f.last) AS last
				FROM firsts f JOIN artist_tracks a ON a.track_id=f.track_id GROUP BY a.artist_id
			)
			SELECT (SELECT COUNT(*) FROM firsts WHERE last>=(SELECT start FROM bounds)),
				(SELECT COUNT(*) FROM albums WHERE last>=(SELECT start FROM bounds)),
				(SELECT COUNT(*) FROM artists WHERE last>=(SELECT start FROM bounds)),
				(SELECT COUNT(*) FROM firsts WHERE first>=(SELECT start FROM bounds)),
				(SELECT COUNT(*) FROM albums WHERE first>=(SELECT start FROM bounds)),
				(SELECT COUNT(*) FROM artists WHERE first>=(SELECT start FROM bounds))`,
			append([]any{result.From}, args...)...).Scan(
			&result.Unique.Tracks, &result.Unique.Albums, &result.Unique.Artists,
			&result.FirstRecorded.Tracks, &result.FirstRecorded.Albums, &result.FirstRecorded.Artists)
		if err != nil {
			return result, err
		}
	}
	return result, tx.Commit()
}

func trendBucketStart(at time.Time, step string) string {
	key := time.Unix(analyticsCivilDay(at), 0).UTC()
	switch step {
	case "week":
		key = key.AddDate(0, 0, -(int(key.Weekday())+6)%7)
	case "month":
		key = key.AddDate(0, 0, 1-key.Day())
	case "year":
		key = key.AddDate(0, 0, 1-key.YearDay())
	}
	return key.Format(time.DateOnly)
}
