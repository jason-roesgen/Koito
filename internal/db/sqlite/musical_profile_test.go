package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestProfileHistoricalScopeAndWrappedParity(t *testing.T) {
	ctx := context.Background()
	store := repeatFixture(t)
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	first := time.Date(2024, 1, 1, 0, 0, 0, 0, loc)
	last := first.AddDate(1, 0, 0)
	require.NoError(t, store.Exec(`INSERT INTO navidrome_metadata_sync VALUES ('active',1,'{}'),('inactive',1,'{}');
		INSERT INTO navidrome_album_metadata VALUES ('active','album','{"original_release_date":"1988","release_date":"2020"}',1);
		INSERT INTO navidrome_track_metadata VALUES
		('active',1,'song','album','musicbrainz','{"genres":["Soul","Jazz"],"bpm":100}',1),
		('inactive',2,'second',NULL,'musicbrainz','{"genres":["House"]}',1)`))
	insert := `INSERT INTO listens(track_id,listened_at,user_id) VALUES (?,?,1)`
	require.NoError(t, store.Exec(insert, 1, first.Unix()-1))
	require.NoError(t, store.Exec(insert, 1, first.Unix()))
	require.NoError(t, store.Exec(insert, 2, first.Unix()))
	require.NoError(t, store.Exec(insert, 1, last.Unix()))
	p := db.ProfilePeriod{Start: first, End: last, Timezone: loc}
	report, err := store.GetMusicalProfile(ctx, db.ProfileOptions{Period: p, Source: "active", Metric: "plays", Credit: "fractional", Dimension: "genres", Category: "soul"})
	require.NoError(t, err)
	require.EqualValues(t, 2, report.Totals.Plays)
	require.EqualValues(t, 1, report.Dimensions["genres"].Coverage.Unknown.Plays)
	require.EqualValues(t, .5, report.Dimensions["genres"].Categories[0].Fraction.Plays)
	require.EqualValues(t, 36, *report.ReleaseAge.Plays)
	require.Len(t, report.Tracks, 1)
	require.EqualValues(t, 1, report.Tracks[0].ID)
	require.Len(t, report.Artists, 2)
	wrappedPeriod := db.NewWrappedPeriod(2024, loc, last)
	wrappedPeriod.MetadataSource = "active"
	wrapped, err := store.GetWrappedYear(ctx, wrappedPeriod, "plays")
	require.NoError(t, err)
	require.Equal(t, report.Dimensions, wrapped.Profile.Dimensions)
	wrappedPeriod.MetadataSource = ""
	wrapped, err = store.GetWrappedYear(ctx, wrappedPeriod, "plays")
	require.NoError(t, err)
	require.Nil(t, wrapped.Profile)
	require.EqualValues(t, 2, wrapped.Totals.Plays)
}

func BenchmarkMusicalProfileSQLite9000(b *testing.B) {
	ctx := context.Background()
	sqlite := repeatFixture(b)
	for _, statement := range []string{
		`WITH RECURSIVE seq(n) AS (VALUES(100) UNION ALL SELECT n+1 FROM seq WHERE n<9099)
		INSERT INTO tracks(id,release_id,duration) SELECT n,1,120+n%240 FROM seq`,
		`INSERT INTO navidrome_metadata_sync VALUES ('benchmark',1,'{}')`,
		`WITH RECURSIVE seq(n) AS (VALUES(0) UNION ALL SELECT n+1 FROM seq WHERE n<899)
		INSERT INTO navidrome_album_metadata SELECT 'benchmark','album-'||n,
			printf('{"original_release_date":"%d"}',1960+n%65),1 FROM seq`,
		`INSERT INTO navidrome_track_metadata SELECT 'benchmark',id,'song-'||id,'album-'||((id-100)/10),'metadata',
			printf('{"genres":["Genre %d","Shared"],"moods":["Mood %d"],"bpm":%d}',id%40,id%12,70+id%105),1
		FROM tracks WHERE id>=100 AND id%11<>0`,
		`WITH RECURSIVE seq(n) AS (VALUES(0) UNION ALL SELECT n+1 FROM seq WHERE n<249999)
		INSERT INTO listens(track_id,listened_at,user_id) SELECT 100+n%9000,1704067200+n*120,1 FROM seq`,
	} {
		require.NoError(b, sqlite.Exec(statement))
	}
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	opts := db.ProfileOptions{Period: db.ProfilePeriod{Start: start, End: start.AddDate(1, 0, 0), Timezone: time.UTC},
		Source: "benchmark", Metric: "plays", Credit: "fractional", Dimension: "genres", Category: "shared"}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		report, err := sqlite.GetMusicalProfile(ctx, opts)
		require.NoError(b, err)
		require.EqualValues(b, 250_000, report.Totals.Plays)
		require.Equal(b, 41, report.Dimensions["genres"].CategoryCount)
	}
}
