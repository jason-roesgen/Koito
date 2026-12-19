package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/gabehf/koito/internal/db"
)

const entityInterestBuckets = 16

// Use one stream for the summary, fixed-size interest graph and civil-day activity.
func (s *Sqlite) GetAnalyticsEntity(ctx context.Context, scope db.AnalyticsScope, tf db.Timeframe) (db.AnalyticsEntityReport, error) {
	var result db.AnalyticsEntityReport
	if scope.Entity().ID <= 0 {
		return result, db.ErrAnalyticsScope
	}
	from, to := db.TimeframeToTimeRange(tf)
	filter, args, err := analyticsEventFilter(scope, from.Unix(), to.Unix())
	if err != nil {
		return result, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.listened_at,COALESCE(l.listened_at_nanos,0),t.duration,l.measured_ms
		FROM listens l JOIN tracks t ON t.id=l.track_id WHERE `+filter+`
		ORDER BY l.listened_at, COALESCE(l.listened_at_nanos,0), l.event_id`, args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()

	loc := tf.Timezone
	if loc == nil {
		loc = time.UTC
	}
	days := make(map[int64]int64)
	var duration db.DurationAccumulator
	var interests [entityInterestBuckets]int64
	var recorded, nanos, catalogSeconds int64
	var measured sql.NullInt64
	var last time.Time
	for rows.Next() {
		if err := rows.Scan(&recorded, &nanos, &catalogSeconds, &measured); err != nil {
			return result, err
		}
		last = time.Unix(recorded, nanos).UTC()
		if result.First == nil {
			first := last
			result.First = &first
		}
		var ms *int64
		if measured.Valid {
			ms = &measured.Int64
		}
		if err := duration.Add(catalogSeconds, ms); err != nil {
			return result, err
		}
		days[analyticsCivilDay(last.In(loc))]++
		span := to.Unix() - result.First.Unix() + 1
		bucket := (recorded - result.First.Unix()) * entityInterestBuckets / span
		interests[bucket]++
	}
	if err := rows.Err(); err != nil {
		return result, err
	}

	result.Entity = scope.Entity()
	result.Sources = scope.Sources()
	result.From, result.To = from.Unix(), to.Unix()
	result.Duration = duration.Breakdown()
	result.Activity = buildAnalyticsActivity(scope, to, loc, days)
	result.Interest = make([]db.InterestBucket, 0, entityInterestBuckets)
	if result.First != nil {
		result.Last = &last
		first, span := result.First.Unix(), result.To-result.First.Unix()+1
		for i, count := range interests {
			// Invert the integer bucket assignment to get exact half-open bounds.
			start := first + (int64(i)*span+entityInterestBuckets-1)/entityInterestBuckets
			end := first + (int64(i+1)*span+entityInterestBuckets-1)/entityInterestBuckets
			result.Interest = append(result.Interest, db.InterestBucket{
				BucketStart: time.Unix(start, 0).UTC(), BucketEnd: time.Unix(end, 0).UTC(), ListenCount: count,
			})
		}
	}
	return result, nil
}
