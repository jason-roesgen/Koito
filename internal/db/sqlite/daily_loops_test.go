package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func recordDailyPlays(t *testing.T, s *Sqlite, track, user int32, start time.Time, count int) {
	t.Helper()
	for i := range count {
		recordRepeats(t, s, track, user, start.Add(time.Duration(i)*time.Minute).Unix())
	}
}

func TestDailyLoopsCalendarDaysAndThreshold(t *testing.T) {
	s := repeatFixture(t)
	ctx := context.Background()
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)

	empty, err := s.GetDailyLoops(ctx, db.DailyLoopOpts{Timezone: loc, Page: 1})
	require.NoError(t, err)
	require.NotNil(t, empty.Items)
	require.Empty(t, empty.Items)
	require.Equal(t, db.DailyLoopOverview{}, empty.Overview)

	at := func(day, hour, minute int) time.Time {
		return time.Date(2024, time.March, day, hour, minute, 0, 0, loc)
	}
	// 20 morning plays and 30 evening plays on a 23-hour DST day.
	recordDailyPlays(t, s, 1, 1, at(31, 7, 0), 20)
	recordDailyPlays(t, s, 2, 1, at(31, 12, 0), 1)
	recordDailyPlays(t, s, 1, 1, at(31, 20, 0), 30)
	recordDailyPlays(t, s, 2, 1, at(30, 7, 0), 49)
	// Both sets of plays occur on March 30 UTC, but are on different Berlin days.
	recordDailyPlays(t, s, 3, 1, at(30, 23, 30), 25)
	recordDailyPlays(t, s, 3, 1, at(31, 0, 0), 25)
	// Different listeners do not combine to qualify.
	recordDailyPlays(t, s, 2, 1, at(29, 7, 0), 30)
	recordDailyPlays(t, s, 2, 2, at(29, 9, 0), 30)

	page, err := s.GetDailyLoops(ctx, db.DailyLoopOpts{Timezone: loc, Page: 1})
	require.NoError(t, err)
	require.Equal(t, "Europe/Berlin", page.Timezone)
	require.Equal(t, 50, page.MinimumPlays)
	require.Len(t, page.Items, 1)
	require.Equal(t, "2024-03-31", page.Items[0].Date)
	require.EqualValues(t, 50, page.Items[0].PlayCount)
	require.Equal(t, "Long track", page.Items[0].Track.Title)
	require.NotEmpty(t, page.Items[0].Track.Artists)
	require.EqualValues(t, 20, page.Items[0].Hours[7])
	require.EqualValues(t, 30, page.Items[0].Hours[20])
	require.Zero(t, page.Items[0].Hours[2])
	require.Equal(t, at(31, 7, 0), page.Items[0].FirstPlay)
	require.Equal(t, at(31, 20, 29), page.Items[0].LastPlay)

	utc, err := s.GetDailyLoops(ctx, db.DailyLoopOpts{Timezone: time.UTC, Page: 1})
	require.NoError(t, err)
	require.Len(t, utc.Items, 2)
	require.Equal(t, "2024-03-30", utc.Items[1].Date)
	require.EqualValues(t, 3, utc.Items[1].Track.ID)
}

func TestDailyLoopsFiltersAndAllTimeRecord(t *testing.T) {
	s := repeatFixture(t)
	ctx := context.Background()
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)

	// Two distinct UTC hours both fall in local hour 02:00.
	first := time.Date(2024, time.October, 27, 0, 0, 0, 0, time.UTC)
	recordDailyPlays(t, s, 1, 1, first, 28)
	recordDailyPlays(t, s, 1, 1, first.Add(time.Hour), 30)
	recordDailyPlays(t, s, 1, 1, first.Add(-24*time.Hour), 53)
	recordDailyPlays(t, s, 2, 1, first.Add(24*time.Hour), 51)
	require.NoError(t, s.Exec("INSERT INTO track_aliases VALUES(2,'Another title','test',0)"))

	got, err := s.GetDailyLoops(ctx, db.DailyLoopOpts{
		Timezone: loc, Query: "another title", From: "2024-10-28", To: "2024-10-28",
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, got.TotalCount)
	require.EqualValues(t, 2, got.Items[0].Track.ID)
	require.EqualValues(t, 3, got.Overview.TotalLoops)
	require.Equal(t, 2, got.Overview.UniqueSongs)
	require.NotNil(t, got.Overview.Record)
	record := got.Overview.Record
	require.Equal(t, "2024-10-27", record.Date)
	require.EqualValues(t, 58, record.PlayCount)
	require.EqualValues(t, 58, record.Hours[2])
	require.Equal(t, first.In(loc), record.FirstPlay)
	require.Equal(t, first.Add(89*time.Minute).In(loc), record.LastPlay)
	require.Equal(t, "Long track", record.Track.Title)

	none, err := s.GetDailyLoops(ctx, db.DailyLoopOpts{Timezone: loc, Query: "no such track"})
	require.NoError(t, err)
	require.Empty(t, none.Items)
	require.Equal(t, got.Overview, none.Overview)

	for _, sort := range []string{"plays", "date"} {
		page, err := s.GetDailyLoops(ctx, db.DailyLoopOpts{Timezone: loc, Sort: sort, Order: "asc", To: "2024-10-27"})
		require.NoError(t, err)
		require.Len(t, page.Items, 2)
		require.Equal(t, "2024-10-26", page.Items[0].Date)
		require.Equal(t, got.Overview, page.Overview)
	}
}

func TestDailyLoopsPagination(t *testing.T) {
	s := repeatFixture(t)
	ctx := context.Background()
	for i := range 21 {
		start := time.Date(2024, time.January, i+1, 12, 0, 0, 0, time.UTC)
		recordDailyPlays(t, s, 1, 1, start, 50)
	}
	first, err := s.GetDailyLoops(ctx, db.DailyLoopOpts{Timezone: time.UTC, Page: 1})
	require.NoError(t, err)
	require.Len(t, first.Items, 20)
	require.True(t, first.HasNextPage)
	require.EqualValues(t, 21, first.TotalCount)
	require.Equal(t, "2024-01-21", first.Items[0].Date)
	last, err := s.GetDailyLoops(ctx, db.DailyLoopOpts{Timezone: time.UTC, Page: 99})
	require.NoError(t, err)
	require.Len(t, last.Items, 1)
	require.EqualValues(t, 2, last.CurrentPage)
	require.False(t, last.HasNextPage)
	require.Equal(t, "2024-01-01", last.Items[0].Date)
}
