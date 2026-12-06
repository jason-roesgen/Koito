package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestAchievementHistoryUsesCalendarCutoffs(t *testing.T) {
	ctx := context.Background()
	store := repeatFixture(t)
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	first := time.Date(2024, 1, 1, 0, 0, 0, 0, loc)
	start, end := first.Unix(), first.AddDate(0, 1, 0)
	// Track 2 has two credited artists and holds Gold one second before the local year starts.
	require.NoError(t, store.Exec("INSERT INTO artist_tracks VALUES (1,2,0)"))
	insert := `WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < ?)
		INSERT INTO listens(track_id,listened_at,user_id) SELECT ?, ?+i-1, 1 FROM n`
	require.NoError(t, store.Exec(insert, 399, 2, start-399))
	require.NoError(t, store.Exec(insert, 600, 2, start))
	// One more listen reaches the first Diamond just outside the selected month.
	recordRepeats(t, store, 2, 1, end.Unix())
	// Track 3 has no stored duration. Its play progress is still available.
	recordRepeats(t, store, 3, 1, start)
	// Track 1 held a pre-existing Diamond and had no listens in January.
	require.NoError(t, store.Exec(insert, 1000, 1, start-2000))
	history, err := store.GetAchievementHistory(ctx, first, end, db.CertificationPlays, 1)
	require.NoError(t, err)
	require.Equal(t, db.AchievementTiers{Gold: 1, Diamond: 1}, history.HeldAtStart)
	require.Equal(t, db.AchievementTiers{Gold: 1, Platinum: 2}, history.Earned)
	require.Equal(t, 1, history.GoldRush)
	require.NotNil(t, history.First)
	require.EqualValues(t, start, history.First.Award.ReachedAt.Unix())
	require.Nil(t, history.HighestDiamond)
	require.Len(t, history.Timeline, 3)
	require.EqualValues(t, 800, history.Timeline[0].Award.Plays)
	require.Len(t, history.Upgrades["platinum"], 1)
	require.EqualValues(t, 200, history.Upgrades["platinum"][0].ElapsedSeconds)
	require.EqualValues(t, 2, len(history.Artists))
	for _, artist := range history.Artists {
		require.EqualValues(t, 1, artist.Songs)
		require.EqualValues(t, 3, artist.Events)
	}
	require.EqualValues(t, 999, history.RoadToDiamond[0].Current)
	require.EqualValues(t, 2, history.RoadToDiamond[0].TrackID)
	require.EqualValues(t, 3, history.RoadToDiamond[1].TrackID)
	require.NotEmpty(t, history.Tracks[2].Name)
	require.NotEmpty(t, history.ArtistCatalog[2].Name)

	timed, err := store.GetAchievementHistory(ctx, first, end, db.CertificationTime, 1)
	require.NoError(t, err)
	require.Equal(t, db.AchievementTiers{Gold: 1, Diamond: 1}, timed.HeldAtStart)
	require.Equal(t, db.AchievementTiers{Platinum: 1}, timed.Earned)
	require.Len(t, timed.RoadToDiamond, 1)
	require.EqualValues(t, 999*120, timed.RoadToDiamond[0].Current)

	// A year-to-date recap ending in the same second produces identical analytics.
	period := db.NewWrappedPeriod(2024, loc, end.Add(-time.Second))
	recap, err := store.GetWrappedYear(ctx, period, "time")
	require.NoError(t, err)
	for metric, wanted := range map[string]*db.AchievementHistory{"plays": history, "time": timed} {
		awards := recap.Certifications[metric]
		require.Equal(t, wanted.Earned, awards.Achievements.Earned)
		require.Equal(t, wanted.HeldAtStart, awards.Achievements.HeldAtStart)
		require.Equal(t, wanted.Upcoming, awards.Achievements.Upcoming)
		require.Equal(t, wanted.Upgrades, awards.Achievements.Upgrades)
		require.Equal(t, wanted.Earned.Gold, awards.Months[0].Gold)
		require.Equal(t, wanted.Earned.Platinum, awards.Months[0].Platinum)
	}
	// A completed past recap includes just the plays through its own year end.
	require.NoError(t, store.Exec(insert, 1000, 2, first.AddDate(1, 0, 0).Unix()))
	past, err := store.GetWrappedYear(ctx, db.NewWrappedPeriod(2024, loc, first.AddDate(2, 0, 0)), "plays")
	require.NoError(t, err)
	require.EqualValues(t, 1, past.Certifications["plays"].Achievements.HighestDiamond.Award.Multiple)
	require.EqualValues(t, 1, past.Certifications["plays"].Achievements.Earned.Diamond)
	require.EqualValues(t, end.Unix()-start, past.Certifications["plays"].Achievements.Upgrades["diamond"][0].ElapsedSeconds)
}

func TestAchievementHistoryPaginatesSimultaneousCrossings(t *testing.T) {
	ctx := context.Background()
	store := repeatFixture(t)
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	start := time.Date(2024, 3, 1, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 1, 0)
	require.Equal(t, 743*time.Hour, end.Sub(start))
	// One dated listen can cross several estimated-time thresholds.
	require.NoError(t, store.Exec("UPDATE tracks SET duration=? WHERE id=1", 20*2500*60))
	recordRepeats(t, store, 1, 1, end.Unix()-1, end.Unix())
	page, err := store.GetAchievementHistory(ctx, start, end, "time", 1)
	require.NoError(t, err)
	require.Equal(t, db.AchievementTiers{Gold: 1, Platinum: 1, Diamond: 20}, page.Earned)
	require.EqualValues(t, 20, page.HighestDiamond.Award.Multiple)
	require.Equal(t, []db.AchievementEvent{*page.HighestDiamond}, page.Diamonds)
	require.EqualValues(t, 0, page.Upgrades["platinum"][0].ElapsedSeconds)
	require.EqualValues(t, 0, page.Upgrades["diamond"][0].ElapsedSeconds)
	require.Equal(t, "gold", page.First.Award.Tier)
	require.True(t, page.NextPage)
	require.Len(t, page.Timeline, 20)
	require.EqualValues(t, 18, page.Timeline[19].Award.Multiple)
	nextPage, err := store.GetAchievementHistory(ctx, start, end, "time", 2)
	require.NoError(t, err)
	require.False(t, nextPage.NextPage)
	require.Len(t, nextPage.Timeline, 2)
	require.Equal(t, page.Earned, nextPage.Earned)
	require.EqualValues(t, 19, nextPage.Timeline[0].Award.Multiple)
}
