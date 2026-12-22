package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/gabehf/koito/internal/db"
)

func (s *Sqlite) GetHourlyListening(ctx context.Context, timeframe db.Timeframe) ([]db.HourlyListeningBucket, error) {
	from, to := db.TimeframeToTimeRange(timeframe)
	loc := timeframe.Timezone
	if loc == nil {
		loc = time.UTC
	}
	buckets := make([]db.HourlyListeningBucket, 24)
	for hour := range buckets {
		buckets[hour].Hour = hour
	}

	// Stream timestamps rather than applying a fixed UTC offset in SQL: offsets
	// can change within the range, and some zones have half/quarter-hour offsets.
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.listened_at, t.duration
		FROM listens l JOIN tracks t ON t.id = l.track_id
		WHERE l.listened_at BETWEEN ? AND ?`, from.Unix(), to.Unix())
	if err != nil {
		return nil, fmt.Errorf("GetHourlyListening: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var unix, duration int64
		if err := rows.Scan(&unix, &duration); err != nil {
			return nil, err
		}
		hour := time.Unix(unix, 0).In(loc).Hour()
		buckets[hour].Plays++
		if duration > 0 {
			buckets[hour].Seconds += duration
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return buckets, nil
}

func (s *Sqlite) GetAnalyticsHourly(ctx context.Context, scope db.AnalyticsScope, tf db.Timeframe) (db.AnalyticsHourly, error) {
	var result db.AnalyticsHourly
	from, to := db.TimeframeToTimeRange(tf)
	filter, args, err := analyticsEventFilter(scope, from.Unix(), to.Unix())
	if err != nil {
		return result, err
	}
	loc := tf.Timezone
	if loc == nil {
		loc = time.UTC
	}

	// The offset can change within a period. Interpret each recorded timestamp
	// with IANA timezone rules, keeping only 24 accumulators in memory.
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.listened_at,t.duration,l.measured_ms
		FROM listens l JOIN tracks t ON t.id=l.track_id WHERE `+filter, args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	var hours [24]db.DurationAccumulator
	var second, seconds int64
	var measured sql.NullInt64
	for rows.Next() {
		if err := rows.Scan(&second, &seconds, &measured); err != nil {
			return result, err
		}
		var ms *int64
		if measured.Valid {
			ms = &measured.Int64
		}
		hour := time.Unix(second, 0).In(loc).Hour()
		if err := hours[hour].Add(seconds, ms); err != nil {
			return result, err
		}
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	result.Timezone = loc.String()
	result.Sources = scope.Sources()
	for hour := range hours {
		breakdown := hours[hour].Breakdown()
		result.Hours[hour] = db.AnalyticsHour{Hour: hour, Plays: breakdown.Events, Duration: breakdown}
	}
	return result, nil
}
