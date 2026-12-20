package engine_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/importer"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/stretchr/testify/require"
)

func TestAnalyticsCertificationsReconcileHallAndDetails(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	owner, cookie := acceptanceSession(t, "certification-listener")
	other, outsider := acceptanceSession(t, "certification-other")
	require.NoError(t, store.Exec(`
		INSERT INTO artists(id) VALUES (1),(2),(3);
		INSERT INTO artist_aliases VALUES (1,'Primary','fixture',1),(2,'Featured','fixture',1),(3,'Album only','fixture',1);
		INSERT INTO releases(id) VALUES (1),(2);
		INSERT INTO artist_releases VALUES (3,1,1);
		INSERT INTO tracks(id,release_id,duration) VALUES (1,1,150),(2,1,0);
		INSERT INTO track_aliases VALUES (1,'Shared track','fixture',1),(2,'Merged recording','fixture',1);
		INSERT INTO artist_tracks VALUES (1,1,1),(2,1,0),(2,2,1)`))
	jan := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	feb := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC).Unix()
	mar := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC).Unix()
	insertSeries := func(n int, user int32, start int64, source, provenance, ingestion string) {
		t.Helper()
		require.NoError(t, store.Exec(`WITH RECURSIVE seq(i) AS (VALUES(0) UNION ALL SELECT i+1 FROM seq WHERE i+1<?)
			INSERT INTO listens(user_id,track_id,listened_at,source,provenance,ingestion,measured_ms)
			SELECT ?,1,?+i,?,?,?,CASE WHEN ?='spotify' THEN CASE i WHEN 0 THEN 0 WHEN 1 THEN 999999999 END END FROM seq`,
			n, user, start, source, provenance, ingestion, source))
	}
	insertSeries(199, owner, jan, "navidrome", "connection", "listenbrainz")
	insertSeries(201, owner, feb, "spotify", "import_format", "spotify_import")
	insertSeries(1000, other, mar, "spotify", "import_format", "spotify_import")
	require.NoError(t, store.Exec(`INSERT INTO listens(user_id,track_id,listened_at,replay_namespace,external_key) VALUES (?,2,?,'fixture','correction'),
		(?,1,?,'fixture','future')`, owner, feb+500, owner, time.Now().Unix()+86400))

	track := func(cookie, metric, scope string) db.TrackCertifications {
		t.Helper()
		return acceptanceReport[db.TrackCertifications](t, "certifications/track/1?metric="+metric+scope, cookie)
	}
	const nav = "&source=navidrome"
	const spotify = "&source=spotify"
	const both = nav + spotify + spotify
	const unknown = "&source=unknown"
	for _, test := range []struct {
		scope        string
		plays        int64
		tier         string
		seconds, at  int64
		wantNextPlay int64
	}{
		{nav, 199, "", 29850, 0, 200},
		{spotify, 201, "gold", 30150, feb + 199, 400},
		{both, 400, "platinum", 60000, feb + 200, 600},
		{"", 400, "platinum", 60000, feb + 200, 600},
		{unknown, 0, "", 0, 0, 200},
	} {
		for _, metric := range []string{"plays", "time"} {
			board := track(cookie, metric, test.scope)
			require.Equal(t, test.plays, board.Plays)
			if metric == "time" {
				require.Equal(t, test.seconds, board.Seconds)
			} else {
				require.Equal(t, test.wantNextPlay, board.Next.Plays)
			}
			hall := acceptanceReport[db.HallOfFame](t, "hall-of-fame?view=songs&metric="+metric+test.scope, cookie)
			for _, entity := range []string{"album/1", "artist/1", "artist/2"} {
				collection := acceptanceReport[db.ArtistCertifications](t, "certifications/"+entity+"?metric="+metric+test.scope, cookie)
				if test.tier == "" {
					require.Empty(t, collection.Tracks)
				} else {
					require.Equal(t, 1, collection.Counts[test.tier])
					require.Len(t, collection.Tracks, 1)
					require.Equal(t, board.Current, collection.Tracks[0].Current)
				}
			}
			if test.tier == "" {
				require.Nil(t, board.Current)
				require.Empty(t, hall.Songs)
			} else {
				require.Equal(t, test.tier, board.Current.Tier)
				require.Equal(t, test.at, board.Current.ReachedAt.Unix())
				require.Len(t, hall.Songs, 1)
				require.Equal(t, *board.Current, hall.Songs[0].Current)
				require.Equal(t, 2, hall.CertifiedArtists)
			}
		}
	}
	require.Equal(t, []string{"navidrome", "spotify"}, *track(cookie, "plays", both).Sources)
	require.Equal(t, "diamond", track(outsider, "time", spotify).Current.Tier)
	require.EqualValues(t, 150000, track(outsider, "time", spotify).Current.Seconds)
	albumOnly := acceptanceReport[db.ArtistCertifications](t, "certifications/artist/3?metric=plays"+both, cookie)
	require.Empty(t, albumOnly.Tracks)
	monthly := acceptanceReport[db.AchievementHistory](t, "hall-of-fame/history?month=2024-02&tz=UTC&metric=plays"+both, cookie)
	require.Len(t, monthly.Timeline, 2)
	require.EqualValues(t, 400, monthly.Timeline[0].Award.Plays)
	require.EqualValues(t, 200, monthly.Timeline[1].Award.Plays)
	require.Empty(t, acceptanceReport[db.AchievementHistory](t, "hall-of-fame/history?month=2024-01&tz=UTC&metric=plays"+spotify, cookie).Timeline)
	legacy := acceptanceResponse(t, "/apis/web/v1/track/1/certifications", cookie, "", http.StatusOK)
	require.Contains(t, string(legacy), `"plays":1400`)
	require.NotContains(t, string(legacy), `"sources"`)

	login(t)
	getApiKey(t, session)
	for _, path := range []string{"hall-of-fame", "hall-of-fame/history", "certifications/track/1", "certifications/album/1", "certifications/artist/1"} {
		acceptanceResponse(t, acceptanceAPI+path, "", "", http.StatusUnauthorized)
		acceptanceResponse(t, acceptanceAPI+path, "", apikey, http.StatusUnauthorized)
		acceptanceResponse(t, acceptanceAPI+path+"?owner_id=1", cookie, "", http.StatusBadRequest)
		acceptanceResponse(t, acceptanceAPI+path+"?duration_mode=measured", cookie, "", http.StatusBadRequest)
	}
	acceptanceResponse(t, acceptanceAPI+"certifications/track/99", cookie, "", http.StatusNotFound)

	require.NoError(t, store.SaveListen(t.Context(), db.SaveListenOpts{
		UserID: owner, TrackID: 1, Time: time.Unix(feb+300, 0), Source: db.SourceNavidrome,
		Provenance: "connection", Ingestion: "listenbrainz",
	}))
	require.EqualValues(t, 200, track(cookie, "plays", nav).Current.Plays)
	require.EqualValues(t, 30000, track(cookie, "time", nav).Current.Seconds)
	require.EqualValues(t, 201, track(cookie, "plays", spotify).Plays)
	require.EqualValues(t, 401, track(cookie, "plays", both).Plays)
	require.NoError(t, store.Exec(`CREATE TABLE certification_evidence AS
		SELECT event_id, portable_origin, portable_event, listened_at, measured_ms, replay_namespace, external_key FROM listens`))
	t.Cleanup(func() { require.NoError(t, store.Exec("DROP TABLE certification_evidence")) })
	require.NoError(t, store.Exec("UPDATE listens SET source='navidrome',provenance='user_confirmed' WHERE user_id=? AND listened_at=?", owner, feb))
	require.EqualValues(t, 201, track(cookie, "plays", nav).Plays)
	require.EqualValues(t, 200, track(cookie, "plays", spotify).Plays)
	require.EqualValues(t, 401, track(cookie, "plays", both).Plays)
	require.NoError(t, store.MergeTracks(t.Context(), 2, 1))
	require.EqualValues(t, 1, track(cookie, "plays", unknown).Plays)
	require.NoError(t, store.Exec("UPDATE tracks SET release_id=2,duration=75 WHERE id=1"))
	require.EqualValues(t, 30075, track(cookie, "time", both).Seconds)
	require.Equal(t, "gold", track(cookie, "time", both).Current.Tier)
	require.Empty(t, acceptanceReport[db.ArtistCertifications](t, "certifications/album/1?metric=plays"+both, cookie).Tracks)
	require.Len(t, acceptanceReport[db.ArtistCertifications](t, "certifications/album/2?metric=plays"+both, cookie).Tracks, 1)
	const evidence = "SELECT event_id, portable_origin, portable_event, listened_at, measured_ms, replay_namespace, external_key FROM listens"
	for _, diff := range []string{evidence + " EXCEPT SELECT * FROM certification_evidence", "SELECT * FROM certification_evidence EXCEPT " + evidence} {
		count, err := store.Count(fmt.Sprintf("SELECT COUNT(*) FROM (%s)", diff))
		require.NoError(t, err)
		require.Zero(t, count)
	}

	require.NoError(t, store.Exec(`WITH RECURSIVE tracks_fixture(i) AS (VALUES(3) UNION ALL SELECT i+1 FROM tracks_fixture WHERE i<24)
		INSERT INTO tracks(id,release_id,duration) SELECT i,2,150 FROM tracks_fixture;
		INSERT INTO track_aliases SELECT id,'Page fixture','fixture',1 FROM tracks WHERE id>=3;
		WITH RECURSIVE seq(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM seq WHERE i<200)
		INSERT INTO listens(user_id,track_id,listened_at,source,provenance)
		SELECT ?,t.id,?+seq.i,'navidrome','connection' FROM tracks t CROSS JOIN seq WHERE t.id>=3`, owner, feb))
	first := acceptanceReport[db.HallOfFame](t, "hall-of-fame?view=songs&q=Page+fixture&sort=count&page=1"+nav, cookie)
	second := acceptanceReport[db.HallOfFame](t, "hall-of-fame?view=songs&q=Page+fixture&sort=count&page=2"+nav, cookie)
	require.Equal(t, 22, first.TotalRecordCount)
	require.True(t, first.HasNextPage)
	require.EqualValues(t, 22, first.Songs[19].TrackID)
	require.EqualValues(t, 23, second.Songs[0].TrackID)
	require.False(t, second.HasNextPage)
}

func TestAnalyticsCertificationsHistoricalSpotifyImport(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	login(t)
	const name = "Streaming_History_Audio_certification_fixture.json"
	file := filepath.Join(cfg.ConfigDir(), "import", name)
	t.Cleanup(func() {
		_ = os.Remove(file)
		_ = os.Remove(filepath.Join(cfg.ConfigDir(), "import_complete", name))
	})
	start := time.Date(2023, 1, 2, 0, 0, 0, 0, time.UTC)
	rows := make([]string, 200)
	for i := range rows {
		rows[i] = fmt.Sprintf(`{"ts":%q,"reason_end":"trackdone","ms_played":999000,
			"master_metadata_track_name":"Synthetic imported award","master_metadata_album_artist_name":"Synthetic import artist",
			"master_metadata_album_album_name":"Synthetic import release"}`, start.Add(time.Duration(i)*time.Minute).Format(time.RFC3339))
	}
	require.NoError(t, os.WriteFile(file, []byte("["+strings.Join(rows, ",")+"]"), 0600))
	require.NoError(t, importer.ImportSpotifyFile(t.Context(), store, &mbz.MbzErrorCaller{}, name))
	id, err := store.Count("SELECT track_id FROM track_aliases WHERE alias='Synthetic imported award'")
	require.NoError(t, err)
	// The legacy compatibility importer preserves raw client evidence but
	// requires an explicit classification. The reviewed writer establishes
	// Spotify provenance directly and is covered by its separate HTTP test.
	unknown := acceptanceReport[db.TrackCertifications](t, fmt.Sprintf("certifications/track/%d?source=unknown", id), session)
	require.EqualValues(t, 200, unknown.Plays)
	require.Zero(t, acceptanceReport[db.TrackCertifications](t, fmt.Sprintf("certifications/track/%d?source=spotify", id), session).Plays)
	selection := db.SourceSelection{Mode: "unclassified", Destination: db.SourceSpotify}
	preview, err := store.PreviewSourceSelection(t.Context(), 1, selection)
	require.NoError(t, err)
	changed, err := store.ApplySourceSelection(t.Context(), 1, selection, preview.Fingerprint)
	require.NoError(t, err)
	require.EqualValues(t, 200, changed)
	for _, filters := range []string{"source=spotify", "source=navidrome&source=spotify"} {
		result := acceptanceReport[db.TrackCertifications](t, fmt.Sprintf("certifications/track/%d?%s", id, filters), session)
		require.EqualValues(t, 200, result.Plays)
		require.Equal(t, "gold", result.Current.Tier)
		require.Equal(t, start.Add(199*time.Minute), *result.Current.ReachedAt)
	}
	navidrome := acceptanceReport[db.TrackCertifications](t, fmt.Sprintf("certifications/track/%d?source=navidrome", id), session)
	require.Zero(t, navidrome.Plays)
	require.Nil(t, navidrome.Current)
	timed := acceptanceReport[db.TrackCertifications](t, fmt.Sprintf("certifications/track/%d?source=spotify&metric=time", id), session)
	require.Zero(t, timed.Seconds)
	require.Nil(t, timed.Current) // The compatibility import recorded playback but did not supply a known catalog duration.
}
