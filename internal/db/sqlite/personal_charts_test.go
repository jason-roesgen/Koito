package sqlite

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestPersonalChartsCareerUsesCompletedPeriodsAndAdjacentRanks(t *testing.T) {
	s := repeatFixture(t)
	day := func(raw string) time.Time {
		t.Helper()
		at, err := time.Parse(time.DateOnly, raw)
		require.NoError(t, err)
		return at
	}
	play := func(id int32, raw string, count int) {
		for i := range count {
			recordRepeats(t, s, id, 1, day(raw).Unix()+int64(i))
		}
	}
	play(2, "2024-01-01", 3)
	play(1, "2024-01-01", 2)
	play(1, "2024-02-01", 4)
	play(2, "2024-02-01", 2)
	play(1, "2024-04-01", 4)
	play(3, "2024-04-01", 8)
	play(1, "2024-05-01", 6)
	play(3, "2024-05-01", 5)
	play(3, "2024-06-01", 10)

	opts := db.PersonalChartOptions{Kind: "songs", Frequency: "monthly", Metric: "plays", View: "standings",
		Location: time.UTC, Now: day("2024-06-20"), Page: 1, Limit: 25, At: day("2024-01-01")}
	get := func(o db.PersonalChartOptions) *db.PersonalCharts {
		t.Helper()
		report, err := s.GetPersonalCharts(context.Background(), o)
		require.NoError(t, err)
		return report
	}
	january := get(opts)
	require.Equal(t, db.PersonalChartRow{WrappedChartEntry: db.WrappedChartEntry{ID: 1, Plays: 2, EstimatedSeconds: 480},
		Rank: 2, Movement: "new", Peak: 2, Periods: 1}, january.Frames[0].Rows[1])
	opts.At = day("2024-02-01")
	feb := get(opts).Frames[0]
	require.Equal(t, "up", feb.Rows[0].Movement)
	require.Equal(t, "down", feb.Rows[1].Movement)
	opts.At = day("2024-03-01")
	require.Empty(t, get(opts).Frames[0].Rows)
	require.Len(t, get(opts).Frames[0].Exits, 2)
	opts.At = day("2024-04-01")
	april := get(opts).Frames[0]
	require.Equal(t, "reentry", april.Rows[1].Movement)
	require.Zero(t, april.Rows[1].Previous)
	opts.At = day("2024-06-01")
	live := get(opts).Frames[0]
	require.True(t, live.Provisional)
	require.EqualValues(t, 3, live.Rows[0].ID)
	require.EqualValues(t, 2, live.Rows[0].Periods)
	opts.View, opts.Entity = "history", 1
	history := get(opts)
	require.Equal(t, &db.ChartPosition{Period: "2024-02-01", Rank: 1}, history.Career.Peak)
	require.Equal(t, &db.ChartPosition{Period: "2024-01-01", Rank: 2}, history.Career.Debut)
	require.Equal(t, 4, history.Career.Periods)
	require.Equal(t, 2, history.Career.CurrentRun)
	require.Equal(t, 2, history.Career.LongestRun)
	require.Equal(t, 1, history.Career.Reentries)
	require.Equal(t, 2, history.Career.NumberOnes)
	require.Equal(t, 1, history.Career.LongestReign)
	require.Empty(t, history.Frames[2].Rows)
	opts.From, opts.To, opts.Limit = day("2024-04-01"), day("2024-05-01"), 1
	paged := get(opts)
	require.Equal(t, 4, paged.Career.Periods)
	require.Equal(t, 2, paged.Total)
	require.Equal(t, "2024-05-01", paged.Frames[0].Start)
	opts.View = "leaders"
	require.Equal(t, 1, get(opts).Frames[0].Reign)
	opts.View, opts.Limit = "records", 100
	records := get(opts).Records
	for _, record := range records {
		require.Less(t, record.Period, "2024-06-01")
	}
	require.Contains(t, records, db.ChartRecord{Kind: "climb", ID: 1, Value: 1, Period: "2024-02-01", Rank: 1, Previous: 2})
	require.Contains(t, records, db.ChartRecord{Kind: "climb", ID: 1, Value: 1, Period: "2024-05-01", Rank: 1, Previous: 2})

	// A historical import can turn a previous debut into a re-entry.
	play(1, "2023-10-01", 1)
	opts.View, opts.At = "standings", day("2024-01-01")
	require.Equal(t, "reentry", get(opts).Frames[0].Rows[1].Movement)
}

func TestPersonalChartDepthMetricsAndEntityCredit(t *testing.T) {
	s := repeatFixture(t)
	ctx := context.Background()
	require.NoError(t, s.Exec(`WITH RECURSIVE seq(id) AS (VALUES(4) UNION ALL SELECT id+1 FROM seq WHERE id < 101)
		INSERT INTO tracks(id,release_id,duration) SELECT id,1,240 FROM seq`))
	o := db.PersonalChartOptions{Kind: "songs", Frequency: "weekly", Metric: "plays", View: "standings", Location: time.UTC,
		Now: time.Date(2025, 1, 9, 12, 0, 0, 0, time.UTC), At: time.Date(2024, 12, 30, 0, 0, 0, 0, time.UTC), Page: 4, Limit: 25}
	first := o.At
	for id := int32(1); id <= 101; id++ {
		recordRepeats(t, s, id, 1, first.Unix())
	}
	recordRepeats(t, s, 1, 1, first.AddDate(0, 0, 3).Unix(), first.AddDate(0, 0, 7).Unix())
	get := func() *db.PersonalCharts {
		t.Helper()
		report, err := s.GetPersonalCharts(ctx, o)
		require.NoError(t, err)
		return report
	}
	songs := get()
	require.Equal(t, "2025-01-06", songs.Frames[0].End)
	require.Equal(t, 100, songs.Total)
	require.EqualValues(t, 100, songs.Frames[0].Rows[24].ID)
	o.Metric = "time"
	require.EqualValues(t, 101, get().Frames[0].Rows[23].ID)
	require.EqualValues(t, 2, get().Frames[0].Rows[24].ID)
	o.Kind, o.Page = "artists", 1
	artists := get().Frames[0].Rows
	require.Len(t, artists, 2)
	require.EqualValues(t, 2, artists[0].ID)
	require.EqualValues(t, 3, artists[0].Plays)
	require.EqualValues(t, 2, artists[1].Plays)
	o.Kind = "albums"
	album := get().Frames[0].Rows
	require.Len(t, album, 1)
	require.EqualValues(t, 102, album[0].Plays)
	o.Kind, o.View, o.From, o.To = "songs", "race", first, first.AddDate(0, 0, 7)
	race := get()
	require.Len(t, race.Frames, 2)
	require.Len(t, race.Frames[0].Rows, 10)
	require.Len(t, race.Frames[1].Rows, 1)
	require.True(t, race.Frames[1].Provisional)
	o.View, o.Kind, o.Metric, o.At = "standings", "songs", "plays", o.From
	require.NoError(t, s.Exec("DELETE FROM listens WHERE track_id = 101"))
	require.Equal(t, 100, get().Total)
	require.NoError(t, s.Exec("DELETE FROM listens WHERE track_id = 100"))
	require.Equal(t, 99, get().Total)
}

func TestPersonalChartProvisionalOnlyCareerAcrossPages(t *testing.T) {
	s := repeatFixture(t)
	now := time.Date(2024, 12, 30, 12, 0, 0, 0, time.UTC)
	recordRepeats(t, s, 2, 1, now.AddDate(0, 0, -7*27).Unix())
	recordRepeats(t, s, 1, 1, now.Unix())
	o := db.PersonalChartOptions{Kind: "songs", Frequency: "weekly", Metric: "plays", View: "history", Entity: 1,
		Location: time.UTC, Now: now, Page: 1, Limit: 25}
	current, err := s.GetPersonalCharts(context.Background(), o)
	require.NoError(t, err)
	require.Equal(t, 28, current.Total)
	require.True(t, current.Frames[24].Provisional)
	require.Len(t, current.Frames[24].Rows, 1)
	require.Equal(t, db.ChartCareer{ProvisionalAppearance: true}, *current.Career)

	o.Page = 2
	older, err := s.GetPersonalCharts(context.Background(), o)
	require.NoError(t, err)
	require.Equal(t, 2, older.Page)
	require.Equal(t, current.Total, older.Total)
	require.Equal(t, current.Career, older.Career)
	require.Len(t, older.Frames, 3)
	for _, frame := range older.Frames {
		require.Empty(t, frame.Rows)
		require.False(t, frame.Provisional)
	}

	o.Entity = 3
	neverCharted, err := s.GetPersonalCharts(context.Background(), o)
	require.NoError(t, err)
	require.Equal(t, db.ChartCareer{}, *neverCharted.Career)
}

func TestPersonalChartLocalCutoffAndWeeklyBoundary(t *testing.T) {
	s := repeatFixture(t)
	local := time.FixedZone("Local", (5*60+45)*60)
	monday := time.Date(2024, 12, 30, 0, 0, 0, 0, local)
	recordRepeats(t, s, 1, 1, monday.Add(-time.Second).Unix(), monday.Unix())
	o := db.PersonalChartOptions{Kind: "songs", Frequency: "weekly", Metric: "plays", View: "standings",
		Location: local, Now: monday.Add(15 * time.Minute).UTC(), Page: 1, Limit: 25}
	report, err := s.GetPersonalCharts(context.Background(), o)
	require.NoError(t, err)
	require.Equal(t, "Local", report.Timezone)
	cutoff, err := report.AsOf.MarshalJSON()
	require.NoError(t, err)
	require.JSONEq(t, `"2024-12-30T00:15:00+05:45"`, string(cutoff))
	require.Equal(t, "2024-12-30", report.Current)
	require.Equal(t, "2024-12-23", report.First)
	require.True(t, report.Frames[0].Provisional)
	require.Len(t, report.Frames[0].Rows, 1)
	require.EqualValues(t, 1, report.Frames[0].Rows[0].Plays)
}

func TestPersonalChartCivilBoundariesAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		zone, day string
		hours     int
	}{
		{"Europe/Berlin", "2024-03-31", 23},
		{"Europe/Berlin", "2024-10-27", 25},
		{"America/Sao_Paulo", "2018-11-04", 23},
		{"UTC", "2024-02-29", 24},
	} {
		t.Run(fmt.Sprintf("%s/%s", tc.zone, tc.day), func(t *testing.T) {
			loc, err := time.LoadLocation(tc.zone)
			require.NoError(t, err)
			day, err := time.Parse(time.DateOnly, tc.day)
			require.NoError(t, err)
			start := db.ChartBoundary(day, loc)
			require.Equal(t, day, db.ChartDate(start))
			require.Equal(t, time.Duration(tc.hours)*time.Hour, db.ChartBoundary(day.AddDate(0, 0, 1), loc).Sub(start))
		})
	}
	s := repeatFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.GetPersonalCharts(ctx, db.PersonalChartOptions{})
	require.ErrorIs(t, err, context.Canceled)
}

func TestPersonalChartsScopedSeriesAndDuration(t *testing.T) {
	s := repeatFixture(t)
	ctx := t.Context()
	day := func(raw string) time.Time {
		t.Helper()
		date, err := time.Parse(time.DateOnly, raw)
		require.NoError(t, err)
		return date
	}
	require.NoError(t, s.Exec(`INSERT INTO releases(id) VALUES(2);
		UPDATE tracks SET release_id=2 WHERE id=2;
		INSERT INTO listens(event_id,user_id,track_id,listened_at,source,provenance,measured_ms,replay_namespace,external_key)
		VALUES
			(101,1,1,unixepoch('2024-01-01'),'navidrome','connection',NULL,'chart-test','a'),
			(102,1,1,unixepoch('2024-01-01'),'navidrome','connection',NULL,'chart-test','b'),
			(103,1,1,unixepoch('2024-01-01'),'spotify','import_format',1000,'chart-test','c'),
			(104,1,2,unixepoch('2024-01-01'),'spotify','import_format',0,'chart-test','d'),
			(105,1,2,unixepoch('2024-01-01'),'spotify','import_format',300013,'chart-test','e'),
			(106,1,2,unixepoch('2024-01-01'),'spotify','import_format',NULL,'chart-test','f'),
			(107,1,3,unixepoch('2024-01-01'),'unknown','unclassified',NULL,'chart-test','g'),
			(108,1,2,unixepoch('2024-02-29'),'navidrome','connection',0,'chart-test','h'),
			(109,1,1,unixepoch('2024-04-01'),'navidrome','connection',NULL,'chart-test','i'),
			(110,1,1,unixepoch('2024-05-01'),'navidrome','connection',NULL,'chart-test','j'),
			(111,2,3,unixepoch('2024-01-01'),'spotify','import_format',900000,'chart-test','k'),
			(112,1,3,unixepoch('2024-05-10'),'navidrome','connection',NULL,'chart-test','l')`))
	scope := func(owner int32, sources ...string) *db.AnalyticsScope {
		t.Helper()
		result, err := db.NewAnalyticsScope(owner, sources)
		require.NoError(t, err)
		return &result
	}
	both := scope(1, "spotify", "navidrome", "spotify")
	opts := db.PersonalChartOptions{Kind: "songs", Frequency: "monthly", Metric: "plays", View: "standings",
		Location: time.UTC, Now: day("2024-05-05"), At: day("2024-01-01"), Page: 1, Limit: 100, Scope: both}
	get := func(o db.PersonalChartOptions) *db.PersonalCharts {
		t.Helper()
		report, err := s.GetPersonalCharts(ctx, o)
		require.NoError(t, err)
		return report
	}
	combined := get(opts)
	require.Equal(t, []string{"navidrome", "spotify"}, *combined.Sources)
	rows := combined.Frames[0].Rows
	require.Len(t, rows, 2)
	require.EqualValues(t, 1, rows[0].ID)
	require.EqualValues(t, 2, rows[1].ID)
	require.EqualValues(t, 3, rows[0].Plays)
	require.EqualValues(t, 3, rows[1].Plays)
	opts.Duration = db.DurationMeasured
	require.Equal(t, combined, get(opts))
	opts.Metric = "time"
	measured := get(opts).Frames[0].Rows
	require.EqualValues(t, 2, measured[0].ID)
	require.Equal(t, "300013", *measured[0].Duration.SelectedMS)
	require.EqualValues(t, 2, measured[0].Duration.MeasuredEvents)
	require.Equal(t, "1000", *measured[1].Duration.SelectedMS)
	opts.Duration = db.DurationHybrid
	hybrid := get(opts).Frames[0].Rows
	require.EqualValues(t, 1, hybrid[0].ID)
	require.Equal(t, "481000", *hybrid[0].Duration.SelectedMS)
	require.Equal(t, "420013", *hybrid[1].Duration.SelectedMS)
	full, err := s.GetAnalyticsRankings(ctx, *both, db.AnalyticsRankingOptions{
		Timeframe: db.Timeframe{Year: 2024, Month: 1}, Kind: "tracks", RankBy: "time", Duration: db.DurationHybrid, Limit: 25, Page: 1,
	})
	require.NoError(t, err)
	for i, row := range full.Rankings["tracks"].Items {
		require.Equal(t, row.Item.ID, hybrid[i].ID)
		require.Equal(t, row.Item.Duration, *hybrid[i].Duration)
	}

	opts.Duration, opts.At = db.DurationMeasured, day("2024-02-01")
	require.Equal(t, "0", *get(opts).Frames[0].Rows[0].Duration.SelectedMS)
	opts.Scope, opts.At = scope(1, "unknown"), day("2024-01-01")
	require.Empty(t, get(opts).Frames[0].Rows)
	opts.Scope = scope(2, "spotify")
	require.EqualValues(t, 3, get(opts).Frames[0].Rows[0].ID)

	opts.Scope, opts.Metric, opts.Kind = both, "plays", "artists"
	credits := get(opts).Frames[0].Rows
	require.EqualValues(t, 6, credits[0].Plays) // Artist 2 has full contributions from both tracks.
	require.EqualValues(t, 3, credits[1].Plays)
	opts.Kind, opts.Frequency = "albums", "yearly"
	year := get(opts).Frames[0]
	require.Equal(t, "2025-01-01", year.End)
	require.True(t, year.Provisional)
	require.EqualValues(t, 5, year.Rows[0].Plays)
	require.EqualValues(t, 4, year.Rows[1].Plays)
	opts.Kind, opts.Frequency = "songs", "weekly"
	require.Equal(t, "2024-01-08", get(opts).Frames[0].End)

	opts.Frequency, opts.View, opts.Entity = "monthly", "history", 1
	history := get(opts)
	require.Equal(t, 2, history.Career.Periods)
	require.Equal(t, 2, history.Career.NumberOnes)
	require.Equal(t, 1, history.Career.LongestReign)
	require.Equal(t, 1, history.Career.Reentries)
	require.True(t, history.Career.ProvisionalAppearance)
	require.Empty(t, history.Frames[2].Rows)
	opts.Scope = scope(1, "spotify")
	require.Equal(t, 1, get(opts).Career.Periods)
	require.False(t, get(opts).Career.ProvisionalAppearance)
	opts.View, opts.Scope, opts.At = "standings", both, day("2024-02-01")
	require.Equal(t, "exit", get(opts).Frames[0].Exits[0].Movement)
	opts.View, opts.From, opts.To = "race", day("2024-01-01"), day("2024-04-01")
	race := get(opts)
	require.Len(t, race.Frames, 4)
	require.Empty(t, race.Frames[2].Rows)
	require.EqualValues(t, 1, race.Frames[3].Rows[0].ID)
	opts.View = "leaders"
	leaders := get(opts)
	require.Empty(t, leaders.Frames[2].Rows)
	require.Equal(t, 1, leaders.Frames[3].Reign)
	opts.View = "records"
	for _, record := range get(opts).Records {
		require.Less(t, record.Period, "2024-05-01")
	}
	opts.View, opts.Scope, opts.At = "standings", scope(1, "spotify"), day("2023-12-01")
	before := get(opts)
	require.Empty(t, before.Frames[0].Rows)
	require.Equal(t, "2024-01-01", before.First)

	require.NoError(t, s.Exec("UPDATE listens SET source='unknown',provenance='unclassified' WHERE event_id=103; UPDATE tracks SET release_id=1 WHERE id=2"))
	opts.Scope, opts.Kind, opts.At = both, "albums", day("2024-01-01")
	corrected := get(opts).Frames[0].Rows
	require.Len(t, corrected, 1)
	require.EqualValues(t, 5, corrected[0].Plays)
	require.Equal(t, 1, func() int {
		count, err := s.Count("SELECT COUNT(*) FROM listens WHERE event_id=103 AND external_key='c' AND measured_ms=1000")
		require.NoError(t, err)
		return count
	}())
}

func TestPersonalChartsSkippedDateBoundary(t *testing.T) {
	loc, err := time.LoadLocation("Pacific/Apia")
	require.NoError(t, err)
	day := time.Date(2011, 12, 30, 0, 0, 0, 0, time.UTC)
	require.Equal(t, db.ChartBoundary(day, loc), db.ChartBoundary(day.AddDate(0, 0, 1), loc))
}
