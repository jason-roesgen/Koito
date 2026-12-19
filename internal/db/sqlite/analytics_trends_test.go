package sqlite

import (
	"fmt"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestAnalyticsTrendsCalendarAndDuration(t *testing.T) {
	s := repeatFixture(t)
	require.NoError(t, s.Exec(`
		INSERT INTO releases(id) VALUES (2);
		UPDATE tracks SET release_id=2 WHERE id=3;
		INSERT INTO listens(event_id,user_id,track_id,listened_at,source,provenance,measured_ms,replay_namespace,external_key)
		VALUES (101,1,1,unixepoch('2023-12-31 22:59:59'),'navidrome','connection',NULL,'fixture','prior'),
		       (102,1,1,unixepoch('2023-12-31 23:00:00'),'spotify','import_format',300013,'fixture','year'),
		       (103,1,2,unixepoch('2024-02-28 23:00:00'),'spotify','import_format',0,'fixture','leap'),
		       (104,1,2,unixepoch('2024-02-28 23:00:00'),'navidrome','connection',NULL,'fixture','same'),
		       (105,1,1,unixepoch('2024-10-27 00:01:00'),'spotify','import_format',1007,'fixture','dst1'),
		       (106,1,1,unixepoch('2024-10-27 01:01:00'),'navidrome','connection',NULL,'fixture','dst2'),
		       (107,1,3,unixepoch('2024-10-27 01:01:00'),'unknown','unclassified',NULL,'fixture','unknown'),
		       (108,2,3,unixepoch('2024-10-27 01:01:00'),'spotify','import_format',555,'fixture','other'),
		       (109,1,3,unixepoch('2024-12-31 23:00:00'),'spotify','import_format',999,'fixture','future');
	`))
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	ctx := t.Context()
	tf := db.Timeframe{Year: 2024, Timezone: loc}
	scope, err := db.NewAnalyticsScope(1, []string{"navidrome", "spotify", "spotify"})
	require.NoError(t, err)
	for step, want := range map[string][]string{
		"day": {"2024-01-01", "2024-02-29", "2024-10-27"}, "week": {"2024-01-01", "2024-02-26", "2024-10-21"},
		"month": {"2024-01-01", "2024-02-01", "2024-10-01"}, "year": {"2024-01-01"},
	} {
		report, err := s.GetAnalyticsTrends(ctx, scope, tf, step)
		require.NoError(t, err)
		require.EqualValues(t, 366, report.CalendarDays)
		require.EqualValues(t, 5, report.Duration.Events)
		require.EqualValues(t, 3, report.Duration.MeasuredEvents)
		require.Equal(t, "301020", *report.Duration.MeasuredMS)
		require.Equal(t, "661020", *report.Duration.HybridMS)
		require.Equal(t, db.AnalyticsTrendEntities{Tracks: 2, Albums: 1, Artists: 2}, report.Unique)
		require.Equal(t, db.AnalyticsTrendEntities{Tracks: 1}, report.FirstRecorded)
		var starts []string
		var playSum int64
		for _, b := range report.Buckets {
			starts = append(starts, b.Start)
			playSum += b.Duration.Events
		}
		require.Equal(t, want, starts)
		require.Equal(t, report.Duration.Events, playSum)
		if step == "day" {
			require.Equal(t, "0", *report.Buckets[1].Duration.MeasuredMS)
		}
		overview, err := s.GetAnalyticsOverview(ctx, scope, tf)
		require.NoError(t, err)
		history, err := s.GetAnalyticsHistory(ctx, scope, db.AnalyticsHistoryOptions{GetItemsOpts: db.GetItemsOpts{Timeframe: tf, Limit: 1}})
		require.NoError(t, err)
		require.Equal(t, overview.Duration, report.Duration)
		require.Equal(t, history.TotalCount, playSum)
	}
	unknown, err := db.NewAnalyticsScope(1, []string{"unknown"})
	require.NoError(t, err)
	report, err := s.GetAnalyticsTrends(ctx, unknown, tf, "day")
	require.NoError(t, err)
	require.EqualValues(t, 1, report.Duration.Events)
	require.Nil(t, report.Duration.MeasuredMS)
	require.Nil(t, report.Duration.HybridMS)
	require.Equal(t, db.AnalyticsTrendEntities{Tracks: 1, Albums: 1, Artists: 1}, report.FirstRecorded)
	other, err := db.NewAnalyticsScope(2, nil)
	require.NoError(t, err)
	report, err = s.GetAnalyticsTrends(ctx, other, tf, "year")
	require.NoError(t, err)
	require.EqualValues(t, 1, report.Duration.Events)
	require.Equal(t, "555", *report.Duration.MeasuredMS)
	report, err = s.GetAnalyticsTrends(ctx, scope, db.Timeframe{Year: 2022, Timezone: loc}, "month")
	require.NoError(t, err)
	require.Empty(t, report.Buckets)
	require.Nil(t, report.Duration.SelectedMS)

	require.NoError(t, s.Exec("UPDATE tracks SET release_id=2 WHERE id=2; UPDATE listens SET source='unknown',provenance='unclassified' WHERE event_id=104"))
	report, err = s.GetAnalyticsTrends(ctx, scope, tf, "year")
	require.NoError(t, err)
	require.EqualValues(t, 4, report.Duration.Events)
	require.Equal(t, db.AnalyticsTrendEntities{Tracks: 1, Albums: 1}, report.FirstRecorded)
}

func TestAnalyticsEvolutionSelectedSequenceAndLocalDay(t *testing.T) {
	s := repeatFixture(t)
	ctx := t.Context()
	spotify, err := db.NewAnalyticsScope(1, []string{"spotify"})
	require.NoError(t, err)
	combined, err := db.NewAnalyticsScope(1, []string{"spotify", "navidrome"})
	require.NoError(t, err)
	require.NoError(t, s.Exec(`
		INSERT INTO listens(user_id,track_id,listened_at,source,provenance,replay_namespace,external_key)
		VALUES (1,1,1000,'spotify','import_format','fixture','a'),
		       (1,1,1240,'spotify','import_format','fixture','b'),
		       (1,1,1480,'spotify','import_format','fixture','c'),
		       (1,2,1120,'navidrome','connection','fixture','d'),
		       (1,2,1240,'navidrome','connection','fixture','e'),
		       (2,2,1240,'spotify','import_format','fixture','f')`))
	repeat, err := s.GetRepeatSessions(ctx, db.RepeatSessionOpts{Scope: &spotify})
	require.NoError(t, err)
	require.Len(t, repeat.Items, 1)
	require.EqualValues(t, 3, repeat.Items[0].PlayCount)
	require.EqualValues(t, 480, repeat.Items[0].ElapsedSeconds)
	from := int64(1001)
	filtered, err := s.GetRepeatSessions(ctx, db.RepeatSessionOpts{Scope: &spotify, From: &from})
	require.NoError(t, err)
	require.Empty(t, filtered.Items)
	require.Equal(t, repeat.Overview, filtered.Overview)
	union, err := s.GetRepeatSessions(ctx, db.RepeatSessionOpts{Scope: &combined, Query: "Long track"})
	require.NoError(t, err)
	require.Empty(t, union.Items) // The interruption and same-second ambiguity both survive search.

	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	start := time.Date(2024, 10, 27, 0, 0, 0, 0, loc).Unix()
	for i := range 51 {
		source, provenance := "spotify", "import_format"
		if i >= 26 {
			source, provenance = "navidrome", "connection"
		}
		recorded := start + int64(i*1800)
		if i == 49 {
			recorded = start + 2*3600 // Same recorded second across sources.
		}
		require.NoError(t, s.Exec(`INSERT INTO listens(user_id,track_id,listened_at,source,provenance,replay_namespace,external_key)
			VALUES (1,3,?,?,?,'fixture',?)`, recorded, source, provenance, fmt.Sprintf("daily-%d", i)))
	}
	loops, err := s.GetDailyLoops(ctx, db.DailyLoopOpts{Scope: &combined, Timezone: loc, From: "2024-10-27", To: "2024-10-27"})
	require.NoError(t, err)
	require.Len(t, loops.Items, 1)
	require.EqualValues(t, 50, loops.Items[0].PlayCount)
	require.EqualValues(t, 5, loops.Items[0].Hours[2])
	loops, err = s.GetDailyLoops(ctx, db.DailyLoopOpts{Scope: &spotify, Timezone: loc})
	require.NoError(t, err)
	require.Empty(t, loops.Items)
}
