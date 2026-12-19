package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/db"
)

// analyticsEventFilter supplies the same event predicate to each aggregate.
// The l alias denotes listens, before joining or grouping catalog entities.
func analyticsEventFilter(scope db.AnalyticsScope, start, end int64) (string, []any, error) {
	if scope.Owner() <= 0 {
		return "", nil, db.ErrAnalyticsScope
	}
	filter := "l.user_id=? AND l.listened_at BETWEEN ? AND ?"
	args := []any{scope.Owner(), start, end}
	sources := scope.Sources()
	if len(sources) > 0 {
		filter += " AND l.source IN (?" + strings.Repeat(",?", len(sources)-1) + ")"
		for _, source := range sources {
			args = append(args, source)
		}
	}
	entity := scope.Entity()
	switch entity.Kind {
	case "track":
		filter += " AND l.track_id=?"
	case "album":
		filter += " AND l.track_id IN (SELECT id FROM tracks WHERE release_id=?)"
	case "artist":
		filter += " AND l.track_id IN (SELECT track_id FROM artist_tracks WHERE artist_id=?)"
	}
	if entity.ID > 0 {
		args = append(args, entity.ID)
	}
	return filter, args, nil
}

func (s *Sqlite) GetAnalyticsOverview(ctx context.Context, scope db.AnalyticsScope, tf db.Timeframe) (db.AnalyticsOverview, error) {
	var result db.AnalyticsOverview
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

	// Aggregate events per track before expanding artist credits, so
	// collaborations do not multiply plays, seconds or coverage.
	// Sum measured values in base-1e9 limbs. SQLite can accumulate
	// billions of events per limb without a floating-point conversion.
	var measuredLo, measuredMid, measuredHi, estimatedEvents, fallbackEvents, fallbackSeconds int64
	err = tx.QueryRowContext(ctx, scopedTrackDurations(filter)+`
		SELECT COALESCE(SUM(st.plays),0), COUNT(*), COUNT(DISTINCT t.release_id),
			(SELECT COUNT(DISTINCT a.artist_id) FROM selected_tracks st JOIN artist_tracks a ON a.track_id=st.track_id),
			COALESCE(SUM(st.plays * CASE WHEN t.duration>0 THEN t.duration ELSE 0 END),0),
			COALESCE(SUM(st.measured),0),
			COALESCE(SUM(st.measured_lo),0), COALESCE(SUM(st.measured_mid),0), COALESCE(SUM(st.measured_hi),0),
			COALESCE(SUM(CASE WHEN t.duration>0 THEN st.plays ELSE 0 END),0),
			COALESCE(SUM(CASE WHEN t.duration>0 THEN st.plays-st.measured ELSE 0 END),0),
			COALESCE(SUM(CASE WHEN t.duration>0 THEN (st.plays-st.measured)*t.duration ELSE 0 END),0)
		FROM selected_tracks st JOIN tracks t ON t.id=st.track_id`, args...).Scan(
		&result.Plays, &result.Tracks, &result.Albums, &result.Artists, &result.EstimatedSeconds, &result.MeasuredEvents,
		&measuredLo, &measuredMid, &measuredHi, &estimatedEvents, &fallbackEvents, &fallbackSeconds)
	if err != nil {
		return result, err
	}
	measured := exactMeasuredMS(measuredLo, measuredMid, measuredHi)
	result.Duration = db.NewDurationBreakdown(result.Plays, result.MeasuredEvents, estimatedEvents, fallbackEvents, result.EstimatedSeconds, fallbackSeconds, measured)
	if result.Plays > 0 {
		result.ActiveDays, result.LongestStreak, err = analyticsActiveDays(ctx, tx, filter, args, tf.Timezone)
		if err != nil {
			return result, err
		}
	}
	if result.ActiveDays > 0 {
		result.AvgDailyPlays = float64(result.Plays) / float64(result.ActiveDays)
	}
	if result.Artists > 0 {
		result.TracksPerArtist = float64(result.Tracks) / float64(result.Artists)
		result.AlbumsPerArtist = float64(result.Albums) / float64(result.Artists)
	}
	result.MinutesListened = result.EstimatedSeconds / 60
	result.Sources = scope.Sources()
	return result, tx.Commit()
}

func analyticsDayCounts(ctx context.Context, tx *sql.Tx, filter string, args []any, loc *time.Location) (map[int64]int64, error) {
	if loc == nil {
		loc = time.UTC
	}
	rows, err := tx.QueryContext(ctx, "SELECT l.listened_at FROM listens l WHERE "+filter, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// Use UTC midnights as identifiers for local civil days. Their spacing
	// stays constant across DST and fractional timezone offsets.
	days := make(map[int64]int64)
	for rows.Next() {
		var second int64
		if err := rows.Scan(&second); err != nil {
			return nil, err
		}
		days[analyticsCivilDay(time.Unix(second, 0).In(loc))]++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return days, nil
}

func analyticsCivilDay(at time.Time) int64 {
	y, m, d := at.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix()
}

func analyticsActiveDays(ctx context.Context, tx *sql.Tx, filter string, args []any, loc *time.Location) (int, int, error) {
	days, err := analyticsDayCounts(ctx, tx, filter, args, loc)
	if err != nil {
		return 0, 0, err
	}

	longest := 0
	const day = 86400
	for start := range days {
		if days[start-day] != 0 {
			continue
		}
		streak := 1
		for at := start + day; days[at] != 0; at += day {
			streak++
		}
		longest = max(longest, streak)
	}
	return len(days), longest, nil
}

// The portable installation ID already survives ordinary updates and backup
// restores. Only expose a purpose-specific key for the authenticated account.
func (s *Sqlite) GetAnalyticsPreferenceKey(ctx context.Context, owner int32) (string, error) {
	var instance, username string
	err := s.db.QueryRowContext(ctx, `SELECT p.origin,u.username FROM portable_instance p CROSS JOIN users u
		WHERE p.singleton=1 AND u.id=?`, owner).Scan(&instance, &username)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("koito:analytics-preferences:v1:%s:%d:%s", instance, owner, username)))
	return hex.EncodeToString(sum[:]), nil
}

// Accumulate exact playback per track before applying catalog attribution rules.
func scopedTrackDurations(filter string) string {
	return `WITH selected_tracks AS MATERIALIZED (
			SELECT l.track_id, COUNT(*) AS plays, COUNT(l.measured_ms) AS measured,
				SUM(l.measured_ms % 1000000000) AS measured_lo,
				SUM(l.measured_ms / 1000000000 % 1000000000) AS measured_mid,
				SUM(l.measured_ms / 1000000000 / 1000000000) AS measured_hi
			FROM listens l WHERE ` + filter + ` GROUP BY l.track_id
		)`
}

func exactMeasuredMS(measuredLo, measuredMid, measuredHi int64) *big.Int {
	base := big.NewInt(1000000000)
	measured := big.NewInt(measuredHi)
	measured.Mul(measured, base).Add(measured, big.NewInt(measuredMid))
	measured.Mul(measured, base).Add(measured, big.NewInt(measuredLo))
	return measured
}
