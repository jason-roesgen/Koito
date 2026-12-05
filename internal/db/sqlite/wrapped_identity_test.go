package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestWrappedIdentityLocalDaysAndRecordedHistory(t *testing.T) {
	s := repeatFixture(t)
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	at := func(year int, month time.Month, day, hour, minute int) int64 {
		return time.Date(year, month, day, hour, minute, 0, 0, loc).Unix()
	}
	recordRepeats(t, s, 1, 1, at(2023, time.January, 1, 9, 0), at(2024, time.January, 1, 18, 0), at(2024, time.February, 29, 22, 0))
	for _, day := range []struct {
		month time.Month
		date  int
	}{{time.February, 28}, {time.February, 29}, {time.March, 1}} {
		recordRepeats(t, s, 2, 1, at(2024, day.month, day.date, 9, 0), at(2024, day.month, day.date, 9, 2), at(2024, day.month, day.date, 9, 4))
	}
	recordRepeats(t, s, 3, 1, at(2024, time.March, 2, 16, 0))
	report, err := s.GetWrappedYear(context.Background(), db.NewWrappedPeriod(2024, loc, time.Unix(at(2025, time.January, 1, 12, 0), 0)), "time")
	require.NoError(t, err)
	value := report.Identity
	require.Len(t, value.Days, 366)
	require.EqualValues(t, 2, value.FirstPlays)
	require.EqualValues(t, 10, value.RepeatPlays)
	require.InDelta(t, 13.0/14, value.ReturningArtistShare, .00001)
	require.InDelta(t, 11.0/12, value.LeadingArtistShare, .00001)
	require.InDelta(t, 144.0/86, value.EffectiveTracks, .00001)
	require.EqualValues(t, 9, value.RepeatSessionPlays)
	require.EqualValues(t, 9, value.Dayparts[0].Plays)
	require.EqualValues(t, 2, value.Dayparts[0].TopTrack.ID)
	require.Equal(t, "Interruption", value.TrackCatalog[2].Name)
	require.EqualValues(t, 1, value.Dayparts[1].Plays)
	require.Nil(t, value.Dayparts[1].TopTrack)
	require.EqualValues(t, 1, value.HourlyPlays[22])
	require.EqualValues(t, 4, value.LongestStreak.Days)
	require.Equal(t, "2024-02-28", value.LongestStreak.Start)
	require.Equal(t, "2024-02-29", value.MostPlayedDay.Date)
	require.Equal(t, "2024-02-29", value.LongestListeningDay.Date)
	require.Equal(t, 2, value.BusiestMonth.Month)
	require.Equal(t, 2, value.MostObsessiveMonth.Month)
	require.Equal(t, 2, value.MostObsessiveMonth.ObsessionDays)
	require.Equal(t, []db.WrappedObsession{{TrackID: 2, Start: "2024-02-28", End: "2024-03-01", Days: 3, Plays: 9}}, value.Obsessions)
	require.EqualValues(t, 2, value.MostDays[0].ID)
	require.Nil(t, value.Dominant)
}

func TestWrappedEmergingUsesCompletedDates(t *testing.T) {
	s := repeatFixture(t)
	now := time.Date(2024, 12, 5, 12, 0, 0, 0, time.UTC)
	for j := range 5 {
		recordRepeats(t, s, 1, 1, now.AddDate(0, 0, -j-1).Unix())
		recordRepeats(t, s, 2, 1, now.Add(time.Duration(-j)*time.Minute).Unix())
	}
	for j := range 2 {
		recordRepeats(t, s, 1, 1, now.AddDate(0, 0, -91-j).Unix())
	}
	report, err := s.GetWrappedYear(context.Background(), db.NewWrappedPeriod(2024, time.UTC, now), "plays")
	require.NoError(t, err)
	require.Equal(t, 90, report.Identity.EmergingWindowDays)
	require.Equal(t, []db.WrappedEmergingTrack{{ID: 1, Recent: 5, Previous: 2}}, report.Identity.Emerging)
}
