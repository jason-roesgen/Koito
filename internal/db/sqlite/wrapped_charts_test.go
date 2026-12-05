package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestWrappedChartCalendarCreditsAndSongFacts(t *testing.T) {
	s := repeatFixture(t)
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	local := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2024, month, day, hour, minute, 0, 0, loc)
	}
	start := local(time.January, 1, 0, 0)
	end := start.AddDate(1, 0, 0)
	sunday := local(time.January, 28, 23, 58)
	monday := local(time.January, 29, 0, 2)
	feb := local(time.February, 1, 0, 0)
	leap := local(time.February, 29, 10, 0)
	april := local(time.April, 1, 0, 0)

	recordRepeats(t, s, 1, 1, start.Add(-time.Second).Unix(), start.Unix(), sunday.Unix(), monday.Unix(), feb.Unix(), april.Unix())
	recordRepeats(t, s, 2, 1, feb.Add(time.Hour).Unix(), feb.Add(time.Hour+2*time.Minute).Unix(), leap.Unix())
	// One play by a second listener must not increase the largest single-user day.
	recordRepeats(t, s, 2, 2, feb.Add(3*time.Hour).Unix())
	// A tied last timestamp has no recorded event order. Lower track ID wins.
	recordRepeats(t, s, 3, 1, april.Unix(), end.Unix())

	report, err := s.GetWrappedYear(context.Background(), db.NewWrappedPeriod(2024, loc, end), "plays")
	require.NoError(t, err)
	require.Len(t, report.HistoricalCharts.Monthly.Periods, 12)
	months := report.HistoricalCharts.Monthly
	require.EqualValues(t, 1, months.Periods[0].Tracks[0].ID)
	require.EqualValues(t, 3, months.Periods[0].Tracks[0].Plays)
	require.EqualValues(t, 2, months.Periods[1].Tracks[0].ID)
	require.EqualValues(t, 5, months.Periods[1].Artists[0].Plays)
	require.EqualValues(t, 2, months.Periods[1].Artists[0].ID) // credited on both tracks
	require.Empty(t, months.Periods[2].Tracks)
	require.Len(t, months.TrackHighlights.LeaderChanges, 1)
	require.EqualValues(t, 1, months.TrackHighlights.LeaderChanges[0].PreviousID)
	require.EqualValues(t, 2, months.TrackHighlights.LeaderChanges[0].NewID)
	require.Equal(t, "2024-02-01", months.TrackHighlights.LeaderChanges[0].PeriodStart)
	require.Equal(t, 1, months.TrackHighlights.LongestReign.Periods)
	require.Equal(t, db.WrappedChartPeak{Rank: 1, PeriodStart: "2024-02-01"}, months.TrackHighlights.Peaks[2])
	require.Equal(t, "Long track", report.HistoricalCharts.TrackCatalog[1].Name)
	require.NotEmpty(t, report.HistoricalCharts.ArtistCatalog[2].Name)

	weeks := report.HistoricalCharts.Weekly.Periods
	require.Equal(t, "2024-01-22", weeks[3].Start)
	require.Equal(t, "2024-01-29", weeks[3].EndExclusive)
	require.EqualValues(t, 1, weeks[3].Tracks[0].Plays)
	require.EqualValues(t, 2, weeks[4].Tracks[0].ID)
	require.Equal(t, "2025-01-01", weeks[len(weeks)-1].EndExclusive)

	require.True(t, start.Equal(report.Bookends.First.PlayedAt))
	require.True(t, april.Equal(report.Bookends.Last.PlayedAt))
	require.EqualValues(t, 1, report.Bookends.Last.TrackID)
	require.EqualValues(t, 2, report.SongDetails[1].LongestRepeat.Plays)
	require.True(t, sunday.Equal(report.SongDetails[1].LongestRepeat.StartedAt))
	require.True(t, start.Add(-time.Second).Equal(*report.SongDetails[1].FirstRecordedAt))
	detail := report.SongDetails[2]
	require.Equal(t, db.WrappedSongMonth{Month: 2, Plays: 4, EstimatedSeconds: 480}, detail.Months[1])
	require.Equal(t, db.WrappedSongDay{Date: "2024-02-01", Plays: 2}, *detail.BiggestDay)
	require.Zero(t, report.Evolution.RepeatOverview.SessionCount)
	require.Zero(t, report.Evolution.DailyOverview.TotalLoops)

	timed, err := s.GetWrappedYear(context.Background(), db.NewWrappedPeriod(2024, loc, leap), "time")
	require.NoError(t, err)
	require.Len(t, timed.HistoricalCharts.Monthly.Periods, 2)
	require.True(t, timed.HistoricalCharts.Monthly.Periods[1].Partial)
	require.Equal(t, "2024-03-01", timed.HistoricalCharts.Monthly.Periods[1].EndExclusive)
	require.EqualValues(t, 4, timed.SongDetails[2].Months[1].Plays)
	require.True(t, leap.Equal(timed.Bookends.Last.PlayedAt))
}

func TestWrappedChartClimbUsesUnpublishedPosition(t *testing.T) {
	tracker := newWrappedChartTracker()
	featured := map[int32]bool{11: true}
	rows := make([]db.WrappedChartEntry, 11)
	for i := range rows {
		rows[i].ID = int32(i + 1)
	}
	tracker.add("2024-01-01", rows, featured)
	require.Equal(t, 11, tracker.highlights.Peaks[11].Rank)
	tracker.add("2024-02-01", append([]db.WrappedChartEntry{rows[10]}, rows[:10]...), featured)
	tracker.add("2024-03-01", rows[10:], featured)
	tracker.add("2024-04-01", nil, featured)
	tracker.add("2024-05-01", rows[10:], featured)
	require.Equal(t, db.WrappedChartClimb{ID: 11, FromRank: 11, ToRank: 1, PeriodStart: "2024-02-01"}, tracker.highlights.TopClimbs[0])
	require.Equal(t, db.WrappedChartPeak{Rank: 1, PeriodStart: "2024-02-01"}, tracker.highlights.Peaks[11])
	require.Equal(t, &db.WrappedChartReign{ID: 11, Periods: 2,
		FirstPeriodStart: "2024-02-01", LastPeriodStart: "2024-03-01"}, tracker.highlights.LongestReign)
	require.Len(t, tracker.highlights.LeaderChanges, 1)
}

func TestWrappedChartWeeksClipToBothYearBoundaries(t *testing.T) {
	// This leap year starts on Sunday and ends on Monday. It has a
	// one-day partial frame at both ends plus 52 full Monday-start weeks.
	history := newWrappedChartHistory(2012)
	require.Len(t, history.weeks, 54)
	require.Equal(t, "2012-01-01", history.weeks[0].start.Format(time.DateOnly))
	require.Equal(t, "2012-01-02", history.weeks[0].end.Format(time.DateOnly))
	require.Equal(t, "2012-12-31", history.weeks[53].start.Format(time.DateOnly))
	require.Equal(t, "2013-01-01", history.weeks[53].end.Format(time.DateOnly))

	history.add(time.Date(2012, 1, 1, 23, 59, 0, 0, time.UTC), 1, 60)
	history.add(time.Date(2012, 12, 31, 0, 0, 0, 0, time.UTC), 2, 60)
	require.EqualValues(t, 1, history.weeks[0].tracks[1].plays)
	require.EqualValues(t, 1, history.weeks[53].tracks[2].plays)
}
