package sqlite

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/portable"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCatalogResolvedCredits(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	require.NoError(t, s.Exec("INSERT INTO artist_releases VALUES(1,1,1)"))
	input := []int32{1, 1}
	track, err := catalog.AssociateTrack(ctx, s, catalog.AssociateTrackOpts{
		ArtistIDs: input, AlbumID: 1, TrackName: "Song", Mbzc: &mbz.MbzErrorCaller{}})
	require.NoError(t, err)
	require.EqualValues(t, 1, track.ID)
	require.Equal(t, []int32{1, 1}, input)
	require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES(2);
		INSERT INTO artist_tracks VALUES(2,1,0)`))
	_, err = s.GetTrack(ctx, db.GetTrackOpts{Title: "Song", ReleaseID: 1, ArtistIDs: input})
	require.ErrorIs(t, err, db.ErrNotFound)
	all := []int32{1, 2, 1}
	track, err = s.GetTrack(ctx, db.GetTrackOpts{Title: "Song", ReleaseID: 1, ArtistIDs: all})
	require.NoError(t, err)
	require.EqualValues(t, 1, track.ID)
	require.Equal(t, []int32{1, 2, 1}, all)
	require.NoError(t, s.Exec(`INSERT INTO tracks(id,release_id) VALUES(2,1);
		INSERT INTO track_aliases VALUES(2,'Song','fixture',1);
		INSERT INTO artist_tracks VALUES(1,2,1),(2,2,0)`))
	_, err = s.GetTrack(ctx, db.GetTrackOpts{Title: "Song", ReleaseID: 1, ArtistIDs: all})
	require.ErrorContains(t, err, "ambiguous repeated credit")
}

func TestCatalogConflictingIDs(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	old, next := uuid.New(), uuid.New()
	require.NoError(t, s.Exec("UPDATE artists SET musicbrainz_id=?", old.String()))
	for range 2 {
		artists, err := catalog.AssociateArtists(ctx, s, catalog.AssociateArtistsOpts{
			ArtistMbidMap: []catalog.ArtistMbidMap{{Artist: "Artist", Mbid: next}}, Mbzc: &mbz.MbzErrorCaller{}})
		require.NoError(t, err)
		require.Len(t, artists, 1)
		require.EqualValues(t, 2, artists[0].ID)
		require.Equal(t, next, *artists[0].MbzID)
	}
	original, err := s.GetArtist(ctx, db.GetArtistOpts{ID: 1})
	require.NoError(t, err)
	require.Equal(t, old, *original.MbzID)

	// A failed recording lookup follows Koito's established fallback contract.
	// Its in-memory ID must still agree with the stored recording.
	recording := uuid.New()
	require.NoError(t, s.Exec("UPDATE tracks SET musicbrainz_id=?", recording.String()))
	track, err := catalog.AssociateTrack(ctx, s, catalog.AssociateTrackOpts{
		ArtistIDs: []int32{1}, TrackName: "Song", AlbumID: 1, TrackMbzID: uuid.New(), Mbzc: &mbz.MbzErrorCaller{}})
	require.NoError(t, err)
	require.EqualValues(t, 1, track.ID)
	require.Equal(t, recording, *track.MbzID)
}

// Use the real minimum-policy writer, including its provider recording mappings.
func spotifyCatalogStream(t *testing.T, two bool) []byte {
	t.Helper()
	row := strings.Replace(strings.Trim(spotifyPreviewRepeat, "[]"), "1000,", "30000,", 1)
	raw := "[" + row
	if two {
		raw += "," + strings.NewReplacer(strings.Repeat("A", 22), strings.Repeat("B", 22), "00:00:00", "00:05:00").Replace(row)
	}
	want := 1
	if two {
		want++
	}
	return spotifyWriterExport(t, raw+"]", want, want)
}

func spotifyWriterExport(t *testing.T, raw string, want, events int) []byte {
	t.Helper()
	ctx := t.Context()
	s := portableFixture(t)
	a, err := s.CreateSpotifyAccount(ctx, 1, "Synthetic")
	require.NoError(t, err)
	p := prepareSpotifyPlanPolicyFixture(t, s, 1, a.ID, spotifyhistory.Policy{Mode: "minimum", MinimumMS: 30000}, raw)
	groups, err := s.ListSpotifyPlanGroups(ctx, 1, p.ID, 0)
	require.NoError(t, err)
	for _, g := range groups.Groups {
		p, err = s.DecideSpotifyPlanGroup(ctx, 1, p.ID, g.ID, spotifyhistory.Decision{Revision: p.Revision, Action: "new_recording"})
		require.NoError(t, err)
	}
	p = approveExecutionFixture(t, s, p, 1)
	lease, err := s.ClaimSpotifyExecution(ctx, 1, p.ID, p.Revision)
	require.NoError(t, err)
	s.RunSpotifyExecution(ctx, p.ID, lease)
	for table, n := range map[string]int{"artists": 1, "releases": 1, "tracks": want, "listens": events, "spotify_execution_recordings": want} {
		got, err := s.Count("SELECT count(*) FROM " + table)
		require.NoError(t, err)
		require.Equal(t, n, got, table)
	}
	var buf bytes.Buffer
	require.NoError(t, s.ExportPortableHistoryVersion(ctx, 1, &buf, portable.Version4))
	return buf.Bytes()
}

func TestPortableCatalogStatistics(t *testing.T) {
	stream := spotifyCatalogStream(t, false)
	for _, test := range []struct {
		name, change            string
		artists, albums, tracks int
	}{
		{"identical", "", 1, 1, 1},
		{"destination artist MBID", "UPDATE artists SET musicbrainz_id='fbd01fb6-8969-431b-a486-9280f0b72308'", 2, 2, 2},
		{"extra artist alias", "INSERT INTO artist_aliases VALUES(1,'Other spelling','fixture',0)", 2, 2, 2},
		{"other release", "UPDATE release_aliases SET alias='Another'", 1, 2, 2},
		{"guest credit", "UPDATE artist_aliases SET alias='Artist feat. Guest'", 2, 2, 2},
		{"remix", "UPDATE track_aliases SET alias='Song (Remix)'", 1, 1, 2},
		{"remaster", "UPDATE track_aliases SET alias='Song (Remastered)'", 1, 1, 2},
		{"edit", "UPDATE track_aliases SET alias='Song (Radio Edit)'", 1, 1, 2},
		{"alternate", "UPDATE track_aliases SET alias='Song (Live)'", 1, 1, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			dst := planFixture(t)
			require.NoError(t, dst.Exec("INSERT INTO artist_releases VALUES(1,1,1); INSERT INTO listens(track_id,user_id,listened_at,source,provenance,ingestion) VALUES(1,1,1577836860,'navidrome','connection','listenbrainz');"+test.change))
			for pass := range 2 {
				result, err := dst.RestorePortableHistory(ctx, 1, bytes.NewReader(stream), portable.RestoreOptions{})
				require.NoError(t, err)
				require.EqualValues(t, pass, result.Replays)
				require.EqualValues(t, 1-pass, result.Inserted)
			}
			scope, err := db.NewAnalyticsScope(1, []string{"spotify", "navidrome"})
			require.NoError(t, err)
			start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
			end := start.AddDate(1, 0, 0)
			rank, err := dst.GetAnalyticsRankings(ctx, scope, db.AnalyticsRankingOptions{Timeframe: db.Timeframe{From: start, To: end}, RankBy: "plays", Duration: db.DurationEstimated, Limit: 10, Page: 1})
			require.NoError(t, err)
			for k, n := range map[string]int{"artists": test.artists, "albums": test.albums, "tracks": test.tracks} {
				items := rank.Rankings[k].Items
				require.Len(t, items, n)
				require.EqualValues(t, 3-n, items[0].Item.Plays)
			}
			chart, err := dst.GetPersonalCharts(ctx, db.PersonalChartOptions{Kind: "songs", Frequency: "monthly", Metric: "plays", View: "standings", Location: time.UTC, Now: end, At: start, Page: 1, Limit: 100, Scope: &scope})
			require.NoError(t, err)
			require.Len(t, chart.Frames[0].Rows, test.tracks)
			opts, err := db.NewWrappedGeneration(scope, 2020, time.UTC, end, "", "plays", db.DurationHybrid)
			require.NoError(t, err)
			report, err := dst.GetScopedWrappedYear(ctx, opts)
			require.NoError(t, err)
			require.Len(t, report.Tracks, test.tracks)
			require.Len(t, report.Artists, test.artists)
			require.Len(t, report.Albums, test.albums)
			require.Equal(t, "210000", *report.Duration.HybridMS)
			require.Equal(t, "30000", *report.Duration.MeasuredMS)
			require.EqualValues(t, 3-test.tracks, report.Duration.EstimatedEvents)
			cert, err := dst.GetScopedTrackCertifications(ctx, scope, 1, db.CertificationTime)
			require.NoError(t, err)
			require.EqualValues(t, 3-test.tracks, cert.Plays)
			require.EqualValues(t, (3-test.tracks)*180, cert.Seconds)
			milestones, err := dst.GetScopedMilestoneHistory(ctx, scope)
			require.NoError(t, err)
			require.EqualValues(t, 2, milestones.Plays)
			require.EqualValues(t, (3-test.tracks)*3, milestones.Minutes)

			// Alternate sources across a single uninterrupted local day. A split
			// breaks adjacency and keeps both IDs below the daily threshold.
			for j := 2; j < db.DailyLoopMinimumPlays; j++ {
				source := []string{"spotify", "navidrome"}[j%2]
				require.NoError(t, dst.Exec(`INSERT INTO listens(track_id,user_id,listened_at,source,provenance)
					SELECT track_id,user_id,?,source,provenance FROM listens WHERE source=? LIMIT 1`,
					start.Unix()+int64(j)*60, source))
			}
			loops, err := dst.GetDailyLoops(ctx, db.DailyLoopOpts{Scope: &scope, Timezone: time.UTC})
			require.NoError(t, err)
			runs, err := dst.GetRepeatSessions(ctx, db.RepeatSessionOpts{Scope: &scope})
			require.NoError(t, err)
			require.Len(t, loops.Items, 2-test.tracks)
			require.Len(t, runs.Items, 2-test.tracks)
		})
	}
}

func TestPortableDistinctSpotifyKeys(t *testing.T) {
	dst := portableFixture(t)
	stream := spotifyCatalogStream(t, true)
	result, err := dst.RestorePortableHistory(t.Context(), 1, bytes.NewReader(stream), portable.RestoreOptions{})
	require.NoError(t, err)
	require.EqualValues(t, 2, result.Inserted)
	n, err := dst.Count("SELECT count(DISTINCT track_id) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 2, n)
}
