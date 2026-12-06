package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestWrappedYearCalendarAndRankings(t *testing.T) {
	ctx := context.Background()
	s := repeatFixture(t)
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, loc)
	end := start.AddDate(1, 0, 0)
	spring := time.Date(2024, 3, 31, 0, 0, 0, 0, loc)
	recordRepeats(t, s, 1, 1, start.Add(-time.Second).Unix(), start.Unix(), end.Add(-time.Second).Unix(), end.Unix())
	recordRepeats(t, s, 2, 1, spring.Unix(), spring.Add(time.Hour).Unix(), spring.Add(22*time.Hour).Unix())
	recordRepeats(t, s, 3, 1, spring.Add(2*time.Hour).Unix())

	period := db.NewWrappedPeriod(2024, loc, end)
	plays, err := s.GetWrappedYear(ctx, period, "plays")
	require.NoError(t, err)
	require.True(t, plays.Period.Complete)
	require.Equal(t, start, plays.Period.Start)
	require.Equal(t, end, plays.Period.EndExclusive)
	require.Equal(t, db.WrappedTotals{Plays: 6, EstimatedSeconds: 840, PlaysWithKnownDuration: 5, ActiveDays: 3,
		UniqueTracks: 3, UniqueArtists: 3, UniqueAlbums: 1}, plays.Totals)
	require.Len(t, plays.Tracks, 3)
	require.Equal(t, "Interruption", plays.Tracks[0].Name)
	require.EqualValues(t, 3, plays.Tracks[0].Plays)
	require.Len(t, plays.Albums, 1)
	require.EqualValues(t, 6, plays.Albums[0].Plays)
	require.Len(t, plays.Artists, 3)
	require.EqualValues(t, 5, plays.Artists[0].Plays) // All credits count for artist rankings.

	byTime, err := s.GetWrappedYear(ctx, period, "time")
	require.NoError(t, err)
	require.Equal(t, plays.Totals, byTime.Totals)
	require.Len(t, byTime.Tracks, 2) // Unknown durations don't qualify for time rankings.
	require.Equal(t, "Long track", byTime.Tracks[0].Name)
	require.EqualValues(t, 480, byTime.Tracks[0].EstimatedSeconds)
}

func TestWrappedYearPreviewAndEmptyHistory(t *testing.T) {
	ctx := context.Background()
	s := repeatFixture(t)
	now := time.Date(2026, 12, 5, 9, 38, 0, 0, time.UTC)
	recordRepeats(t, s, 1, 1, now.Unix(), now.Add(time.Second).Unix())
	preview, err := s.GetWrappedYear(ctx, db.NewWrappedPeriod(2026, time.UTC, now), "plays")
	require.NoError(t, err)
	require.False(t, preview.Period.Complete)
	require.Equal(t, now, preview.Period.AsOf)
	require.EqualValues(t, 1, preview.Totals.Plays)

	empty, err := s.GetWrappedYear(ctx, db.NewWrappedPeriod(2020, time.UTC, now), "time")
	require.NoError(t, err)
	require.True(t, empty.Period.Complete)
	require.Equal(t, "unknown", empty.HistoryCoverage)
	require.Zero(t, empty.Totals)
	require.NotNil(t, empty.Tracks)
	require.NotNil(t, empty.Artists)
	require.NotNil(t, empty.Albums)
}

func TestWrappedEvolutionAndAwardCrossings(t *testing.T) {
	s := repeatFixture(t)
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, loc)
	feb := start.AddDate(0, 1, 0)
	duringFallback := time.Date(2024, 10, 27, 0, 0, 0, 0, time.UTC).Unix()

	// A 2023 run carries into 2024. The 200th play is Jan 1 locally,
	// while the earliest timed Gold belongs to 2023.
	for i := 199; i > 0; i-- {
		recordRepeats(t, s, 1, 1, start.Unix()-int64(i*240))
	}
	recordRepeats(t, s, 1, 1, start.Unix(), start.Unix()+240, start.Unix()+480)
	for i := range 423 {
		recordRepeats(t, s, 1, 1, feb.Unix()+int64(i*3600))
	}
	for i := range 25 {
		recordRepeats(t, s, 3, 2, duringFallback+int64(i*60), duringFallback+3600+int64(i*60))
	}

	report, err := s.GetWrappedYear(context.Background(), db.NewWrappedPeriod(2024, loc, start.AddDate(1, 0, 0)), "plays")
	require.NoError(t, err)
	evolution := report.Evolution
	require.Equal(t, db.RepeatSessionMinimumPlays, evolution.RepeatMinimumPlays)
	require.Equal(t, db.DailyLoopMinimumPlays, evolution.DailyMinimumPlays)
	require.EqualValues(t, 3, evolution.RepeatOverview.SessionCount)
	require.EqualValues(t, 25, evolution.RepeatOverview.LongestSession.PlayCount)
	require.Len(t, evolution.TopRepeatSessions, 3)
	require.EqualValues(t, 3, evolution.TopRepeatSessions[2].PlayCount)
	require.True(t, start.Equal(evolution.TopRepeatSessions[2].StartedAt))
	require.Nil(t, evolution.TopRepeatSessions[1].EstimatedSeconds)
	var foundFallback bool
	for _, loop := range evolution.TopDailyLoops {
		if loop.Date == "2024-10-27" {
			foundFallback = true
			require.EqualValues(t, 50, loop.PlayCount)
			require.EqualValues(t, 50, loop.Hours[2])
		}
	}
	require.True(t, foundFallback, "both fall-back hours contribute to the same calendar day")

	plays, timed := report.Certifications[db.CertificationPlays], report.Certifications[db.CertificationTime]
	require.Equal(t, db.WrappedAwardMonth{Month: 1, Gold: 1}, plays.Months[0])
	require.Equal(t, db.WrappedAwardMonth{Month: 2, Gold: 1, Platinum: 1}, plays.Months[1])
	require.Equal(t, db.WrappedAwardMonth{Month: 1}, timed.Months[0])
	require.Equal(t, db.WrappedAwardMonth{Month: 2, Platinum: 1, Diamond: 1}, timed.Months[1])
	require.Empty(t, timed.Fastest["gold"])
	require.Len(t, plays.Fastest["gold"], 1)
	first := plays.Fastest["gold"][0]
	require.Equal(t, "Long track", first.Title)
	require.EqualValues(t, 199*240, first.ElapsedSeconds)
	require.True(t, start.Equal(*first.Award.ReachedAt))
	require.EqualValues(t, 200, first.Award.Plays)
	detail := report.SongDetails[1]
	require.EqualValues(t, 3, detail.Awards[db.CertificationPlays].Count)
	require.EqualValues(t, 2, detail.Awards[db.CertificationTime].Count)
	require.Equal(t, "diamond", detail.Awards[db.CertificationTime].Latest.Tier)
}
