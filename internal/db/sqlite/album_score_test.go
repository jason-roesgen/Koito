package sqlite

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestAlbumScoreWindowsAndExistingRankings(t *testing.T) {
	ctx := context.Background()
	store := repeatFixture(t)
	require.NoError(t, store.Exec(`
		INSERT INTO releases(id) VALUES (2),(3),(4),(5);
		INSERT INTO release_aliases VALUES(1,'Scored','test',1),(2,'Missing','test',1),(3,'Equal score','test',1),(4,'Also equal','test',1),(5,'Fewer plays','test',1);
		INSERT INTO tracks(id,release_id,duration) VALUES(4,2,600),(5,3,0),(6,3,0),(7,4,0),(8,4,0),(9,5,0);
		INSERT INTO navidrome_metadata_sync VALUES ('active',1,'{}'),('inactive',1,'{}');
		INSERT INTO navidrome_album_metadata VALUES
			('active','A','{"tracklist_verified":true,"declared_tracks":3,"tracks":[{"id":"one"},{"id":"two"},{"id":"unheard"}]}',1),
			('active','C','{"tracklist_verified":true,"declared_tracks":3,"tracks":[{"id":"five"},{"id":"six"},{"id":"unheard-c"}]}',1),
			('active','D','{"tracklist_verified":true,"declared_tracks":3,"tracks":[{"id":"seven"},{"id":"eight"},{"id":"unheard-d"}]}',1),
			('active','E','{"tracklist_verified":true,"declared_tracks":1,"tracks":[{"id":"nine"}]}',1),
			('inactive','other','{"tracklist_verified":true,"declared_tracks":1,"tracks":[{"id":"four"}]}',1);
		INSERT INTO navidrome_track_metadata VALUES
			('active',1,'one','A','matched','{}',1),('active',2,'two','A','matched','{}',1),
			('active',5,'five','C','matched','{}',1),('active',6,'six','C','matched','{}',1),
			('active',7,'seven','D','matched','{}',1),('active',8,'eight','D','matched','{}',1),
			('active',9,'nine','E','matched','{}',1),
			('inactive',4,'four','other','matched','{}',1);`))

	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	first := time.Date(2024, 1, 1, 0, 0, 0, 0, loc)
	last := first.AddDate(1, 0, 0)
	start := first.Unix()
	recordRepeats(t, store, 1, 1, start-1, start, start+1, start+2, last.Unix())
	recordRepeats(t, store, 2, 1, start, start+2, start+3)
	recordRepeats(t, store, 4, 1, start, start+1, start+2, start+3, start+4, start+5, start+6)
	for _, id := range []int32{5, 6, 7, 8} {
		recordRepeats(t, store, id, 1, start, start+1, start+2)
	}
	recordRepeats(t, store, 9, 1, start)

	period := db.NewWrappedPeriod(2024, loc, last)
	withoutMetadata, err := store.GetWrappedYear(ctx, period, "plays")
	require.NoError(t, err)
	require.Nil(t, withoutMetadata.AlbumScores)
	period.MetadataSource = "active"
	report, err := store.GetWrappedYear(ctx, period, "plays")
	require.NoError(t, err)
	require.Equal(t, withoutMetadata.Albums, report.Albums)
	require.Equal(t, withoutMetadata.Totals, report.Totals)
	require.NotNil(t, report.AlbumScores)
	require.Equal(t, 4, report.AlbumScores.EligibleAlbums)
	require.EqualValues(t, 2, report.Albums[0].ID)
	require.EqualValues(t, 5, report.AlbumScores.Top[0].AlbumID)
	require.EqualValues(t, 1, report.AlbumScores.Top[1].AlbumID)
	require.EqualValues(t, 3, report.AlbumScores.Top[2].AlbumID)
	require.EqualValues(t, 4, report.AlbumScores.Top[3].AlbumID)
	firstAlbum := report.AlbumScores.Top[1]
	require.Equal(t, "Scored", firstAlbum.Name)
	require.EqualValues(t, 6, firstAlbum.Plays)
	require.Equal(t, 3, firstAlbum.Tracks)
	require.Equal(t, 2, firstAlbum.Played)
	byTime, err := store.GetWrappedYear(ctx, period, "time")
	require.NoError(t, err)
	require.Equal(t, report.AlbumScores, byTime.AlbumScores)
	allTime, err := store.GetAlbumScore(ctx, 1, "active", last.Unix()-1)
	require.NoError(t, err)
	require.NotNil(t, allTime)
	require.EqualValues(t, 7, allTime.Plays)
	noMatch, err := store.GetAlbumScore(ctx, 2, "active", last.Unix())
	require.NoError(t, err)
	require.Nil(t, noMatch)
	_, err = store.GetAlbumScore(ctx, 999, "active", last.Unix())
	require.ErrorIs(t, err, sql.ErrNoRows)
}

func TestAlbumScoreRejectsUncertainEditions(t *testing.T) {
	for _, test := range []struct{ name, mutation string }{
		{"missing played track", "DELETE FROM navidrome_track_metadata WHERE track_id=2"},
		{"unverified", `UPDATE navidrome_album_metadata SET metadata=json_set(metadata,'$.tracklist_verified',json('false'))`},
		{"missing tracklist member", `UPDATE navidrome_album_metadata SET metadata=json_set(metadata,'$.tracks[1].id','different')`},
		{"duplicate tracklist id", `UPDATE navidrome_album_metadata SET metadata=json_set(metadata,'$.tracks[1].id','one')`},
		{"wrong edition count", `UPDATE navidrome_album_metadata SET metadata=json_set(metadata,'$.declared_tracks',3)`},
		{"conflicting unplayed edition", `INSERT INTO navidrome_album_metadata VALUES ('active','B','{}',1);
			INSERT INTO navidrome_track_metadata VALUES ('active',3,'different','B','matched','{}',1)`},
		{"shared edition", `INSERT INTO releases(id) VALUES (2);
			INSERT INTO tracks(id,release_id,duration) VALUES (4,2,0);
			INSERT INTO navidrome_track_metadata VALUES ('active',4,'different','A','matched','{}',1)`},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := repeatFixture(t)
			require.NoError(t, store.Exec(`
				INSERT INTO navidrome_metadata_sync VALUES ('active',1,'{}');
				INSERT INTO navidrome_album_metadata VALUES
					('active','A','{"tracklist_verified":true,"declared_tracks":2,"tracks":[{"id":"one"},{"id":"two"}]}',1);
				INSERT INTO navidrome_track_metadata VALUES
					('active',1,'one','A','matched','{}',1),('active',2,'two','A','matched','{}',1);`))
			recordRepeats(t, store, 1, 1, 1000)
			recordRepeats(t, store, 2, 1, 1000)
			require.NoError(t, store.Exec(test.mutation))
			score, err := store.GetAlbumScore(context.Background(), 1, "active", 1000)
			require.NoError(t, err)
			require.Nil(t, score)
		})
	}
}
