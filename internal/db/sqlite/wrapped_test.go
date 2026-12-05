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
