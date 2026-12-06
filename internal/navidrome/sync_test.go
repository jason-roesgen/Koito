package navidrome

import (
	"context"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestMetadataIdentityAndCoverage(t *testing.T) {
	const recording = "67bf20da-6650-48f8-a751-c247b8db8079"
	inv := Inventory{Songs: []wireSong{
		{ID: "a", Title: "Song", Artist: "Band", Album: "Album", AlbumID: "album", MBID: recording,
			ISRC: []string{"US-ABC-01-12345", "USABC0112345"}, Genres: []namedGenre{{"Rock"}, {" rock "}, {"Unknown"}},
			Moods: []string{"N/A"}, BPM: 120},
		{ID: "b", Title: "Song", Artist: "Band", Album: "Album", AlbumID: "album", Version: "Remix", Duration: 180},
		{ID: "c", Title: "Second", Artist: "Band", Album: "Album", AlbumID: "album", Duration: 180},
		{ID: "d", Title: "Second", Artist: "Band", Album: "Album", AlbumID: "album", Duration: 181},
	}, Albums: map[string]wireAlbum{"album": {
		Name: "Album", SongCount: 4, ReleaseDate: releaseDate{2020, 2, 29}, OriginalReleaseDate: releaseDate{1999, 0, 0},
		ReleaseTypes: []string{"Album"},
	}}}
	catalog := db.MetadataCatalog{Tracks: []db.MetadataIdentity{
		{ID: 1, Title: "Song", Artist: "Band", Album: "Album", RecordingMBID: recording, Duration: 181},
		{ID: 2, Title: "Second", Artist: "Band", Album: "Album", Duration: 180},
	}, Weights: map[int64]db.MetadataWeight{1: {Plays: 2, Seconds: 362}, 2: {Plays: 3, Seconds: 540}}}
	plan, report := inv.Plan("fixture", catalog, time.Now())
	require.Equal(t, 1, report.Matched)
	require.Equal(t, 1, report.Unmatched)
	require.Equal(t, 2, report.Ambiguous)
	require.EqualValues(t, 5, report.TotalPlays)
	require.EqualValues(t, 902, report.TotalSeconds)
	require.Equal(t, &Coverage{Tracks: 1, Plays: 2, Seconds: 362, Generic: 1}, report.Fields["genre"])
	require.Equal(t, &Coverage{Generic: 1}, report.Fields["mood"])
	require.Equal(t, 1, report.Fields["album_tracklist"].Tracks)
	require.Equal(t, "musicbrainz", plan.Tracks[0].Method)
	require.Contains(t, plan.Tracks[0].JSON, `"isrc":["USABC0112345"]`)
	require.Contains(t, plan.Albums[0].JSON, `"release_date":"2020-02-29"`)
	require.Contains(t, plan.Albums[0].JSON, `"original_release_date":"1999"`)

	copySong := inv.Songs[0]
	copySong.ID = "another-edition"
	inv.Songs = append(inv.Songs, copySong)
	_, report = inv.Plan("fixture", catalog, time.Now())
	require.Zero(t, report.Matched)
	require.Equal(t, 4, report.Ambiguous)
}

func TestMetadataRejectsChangedExternalIdentity(t *testing.T) {
	cat := db.MetadataCatalog{Tracks: []db.MetadataIdentity{{ID: 1, Title: "Song", Artist: "Band", Album: "Album", Duration: 120}},
		Previous: map[string]db.MetadataLink{"id": {TrackID: 1, Method: "metadata", JSON: `{"isrc":["USABC0112345"]}`}}}
	inv := Inventory{Songs: []wireSong{{ID: "id", Title: "Song", Artist: "Band", Album: "Album", Duration: 120, ISRC: []string{"USABC0190000"}}}}
	_, report := inv.Plan("fixture", cat, time.Now())
	require.Equal(t, 1, report.Ambiguous)
	inv.Songs[0].ISRC = []string{"USABC0112345"}
	_, report = inv.Plan("fixture", cat, time.Now())
	require.Equal(t, 1, report.Matched)
}

func TestInventoryAbortsOnRepeatedPage(t *testing.T) {
	_, err := Fetch(context.Background(), func(_ context.Context, q url.Values) ([]byte, error) {
		require.Equal(t, "test-folder", q.Get("musicFolderId"))
		return fmt.Appendf(nil, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[{"id":"same"}]}}}`), nil
	}, "test-folder")
	require.ErrorContains(t, err, "duplicate")
}
