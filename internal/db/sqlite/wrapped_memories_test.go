package sqlite

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestWrappedMemoriesAndArtistCardsRespectHistoricalCutoff(t *testing.T) {
	s := repeatFixture(t)
	for _, statement := range []string{
		"INSERT INTO releases(id) VALUES(2)",
		"INSERT INTO release_aliases VALUES(2,'New album','test',1)",
		"INSERT INTO artists(id) VALUES(4)",
		"INSERT INTO artist_aliases VALUES(4,'New artist','test',1)",
		"INSERT INTO tracks(id,release_id,duration) VALUES(4,1,160),(5,2,210)",
		"INSERT INTO track_aliases VALUES(4,'Forgotten song','test',1),(5,'New song','test',1)",
		"INSERT INTO artist_tracks VALUES(3,4,1),(4,5,1)",
	} {
		require.NoError(t, s.Exec(statement))
	}

	stamp := func(year int, month time.Month, day int) time.Time {
		return time.Date(year, month, day, 8, 0, 0, 0, time.UTC)
	}
	seed := func(track int32, first time.Time, plays int) {
		t.Helper()
		for i := range plays {
			recordRepeats(t, s, track, 1, first.Add(time.Duration(i)*5*time.Minute).Unix())
		}
	}
	first := stamp(2022, time.March, 4)
	seed(1, first, 6)
	seed(1, stamp(2023, time.March, 4), 7)
	seed(4, stamp(2023, time.June, 7), 11)
	seed(1, stamp(2024, time.January, 4), 205)
	seed(2, stamp(2024, time.December, 4), 12)
	seed(1, stamp(2025, time.November, 7), 160)
	returned := stamp(2025, time.September, 7)
	seed(2, stamp(2025, time.January, 4), 1)
	seed(2, returned, 3) // The qualifying return itself can occur within the recap year.
	newTrack := stamp(2025, time.August, 9)
	seed(5, newTrack, 8)
	seed(1, stamp(2026, time.February, 3), 500)
	seed(3, stamp(2027, time.February, 1), 2)

	now := stamp(2026, time.March, 1)
	report, err := s.GetWrappedYear(context.Background(), db.NewWrappedPeriod(2025, time.UTC, now), "plays")
	require.NoError(t, err)
	memory := report.Memories
	require.Len(t, memory.Years, 5)
	require.Equal(t, 2022, memory.Years[0].Year)
	require.Equal(t, 2026, memory.Years[4].Year)
	require.True(t, memory.Years[4].Partial)
	require.EqualValues(t, 500, memory.Years[4].Totals.Plays)
	require.EqualValues(t, 1, memory.Years[4].TopTrack.ID)
	require.Equal(t, "Unknown album", memory.AlbumCatalog[1].Name)
	require.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), memory.LifetimeEndExclusive)

	require.Len(t, memory.FirstRecordedTracks, 1)
	require.EqualValues(t, 5, memory.FirstRecordedTracks[0].ID)
	require.Equal(t, newTrack, memory.FirstRecordedTracks[0].FirstRecordedAt)
	require.Len(t, memory.FirstRecordedArtists, 1)
	require.EqualValues(t, 4, memory.FirstRecordedArtists[0].ID)
	require.Equal(t, first, memory.FavoriteTracks[0].FirstRecordedAt)
	require.Equal(t, first, memory.FavoriteArtists[0].FirstRecordedAt)
	require.EqualValues(t, 1, memory.Evergreens[0].ID)
	require.Equal(t, 4, memory.Evergreens[0].Years)
	require.EqualValues(t, 1, memory.InRotation[0].ID)
	require.EqualValues(t, 160, memory.InRotation[0].Plays)
	require.EqualValues(t, 4, memory.Forgotten[0].ID)
	index := slices.IndexFunc(memory.Rediscovered, func(row db.WrappedMemoryFavorite) bool { return row.ID == 2 })
	require.GreaterOrEqual(t, index, 0)
	require.Equal(t, returned, *memory.Rediscovered[index].ReturnedAt)
	require.Equal(t, 246, memory.Rediscovered[index].GapDays)

	require.NotNil(t, memory.Comparison)
	require.False(t, memory.Comparison.MatchedDays)
	require.EqualValues(t, 172, memory.Comparison.Selected.Totals.Plays)
	require.EqualValues(t, 217, memory.Comparison.Previous.Totals.Plays)
	require.Equal(t, []int32{1, 2}, memory.Comparison.SharedTracks)
	require.Equal(t, []int32{2, 1}, memory.Comparison.SharedArtists)

	card := memory.ArtistCards[1] // Artist 1 shares track 1; artist 2 also has track 2.
	require.EqualValues(t, 1, card.ArtistID)
	require.Equal(t, 2, card.Rank)
	require.EqualValues(t, 378, card.LifetimePlays)
	require.EqualValues(t, 90720, card.LifetimeSeconds)
	require.Equal(t, first, *card.FirstRecordedAt)
	require.Equal(t, "2024-01", card.PeakMonth.Period)
	require.Equal(t, "2024", card.PeakYear.Period)
	require.EqualValues(t, 1, card.FavoriteTrack.ID)
	require.Equal(t, db.WrappedArtistAwards{Gold: 1}, card.CertifiedSongs[db.CertificationPlays])
	require.Equal(t, db.WrappedArtistAwards{Platinum: 1}, card.CertifiedSongs[db.CertificationTime])
}

func TestWrappedComparisonMatchesCompletedLocalCalendarDays(t *testing.T) {
	s := repeatFixture(t)
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	date := func(year int, month time.Month, day, hour int) time.Time {
		return time.Date(year, month, day, hour, 0, 0, 0, loc)
	}
	now := date(2024, time.March, 1, 12)
	recordRepeats(t, s, 1, 1, date(2023, time.March, 1, 22).Unix(), date(2023, time.March, 2, 0).Unix())
	recordRepeats(t, s, 1, 1, date(2024, time.February, 29, 22).Unix(), now.Unix(), now.Add(time.Second).Unix())
	report, err := s.GetWrappedYear(context.Background(), db.NewWrappedPeriod(2024, loc, now), "time")
	require.NoError(t, err)
	comparison := report.Memories.Comparison
	require.NotNil(t, comparison)
	require.True(t, comparison.MatchedDays)
	require.Equal(t, "2024-03-01", comparison.Selected.EndExclusive)
	require.Equal(t, "2023-03-02", comparison.Previous.EndExclusive)
	require.EqualValues(t, 1, comparison.Selected.Totals.Plays)
	require.EqualValues(t, 1, comparison.Previous.Totals.Plays)
	require.EqualValues(t, 2, report.Memories.Years[1].Totals.Plays)
	require.EqualValues(t, 4, report.Memories.ArtistCards[0].LifetimePlays)
	require.True(t, now.Add(time.Second).Equal(report.Memories.LifetimeEndExclusive))
}

func BenchmarkWrappedMemoriesHistory(b *testing.B) {
	s := hallFixture(b)
	for _, statement := range []string{
		`WITH RECURSIVE ids(id) AS (VALUES(100) UNION ALL SELECT id+1 FROM ids WHERE id<599)
			INSERT INTO tracks(id,release_id,duration) SELECT id,1,150+id%210 FROM ids`,
		`INSERT INTO artist_tracks SELECT 1+id%3,id,1 FROM tracks`,
		`WITH RECURSIVE seq(n) AS (VALUES(0) UNION ALL SELECT n+1 FROM seq WHERE n<119999)
			INSERT INTO listens(track_id,listened_at,user_id) SELECT 100+n%500,1577836800+n*900,1 FROM seq`,
	} {
		require.NoError(b, s.Exec(statement))
	}

	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	period := db.NewWrappedPeriod(2022, time.UTC, now)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := s.GetWrappedYear(context.Background(), period, "plays"); err != nil {
			b.Fatal(err)
		}
	}
}
