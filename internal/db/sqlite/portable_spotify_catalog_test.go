package sqlite

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/portable"
	"github.com/stretchr/testify/require"
)

func corroboratingStream(t *testing.T) []byte {
	t.Helper()
	row := strings.NewReplacer("1000,", "30000,", `"reason_end"`, `"offline":true,"offline_timestamp":1577836800,"reason_end"`).Replace(strings.Trim(spotifyPreviewRepeat, "[]"))
	repeat := strings.Replace(row, "00:00:00", "00:02:00", 1)
	second := strings.NewReplacer(strings.Repeat("A", 22), strings.Repeat("B", 22), "Song", "Second", "00:00:00", "00:05:00").Replace(row)
	return spotifyWriterExport(t, "["+row+","+repeat+","+second+"]", 2, 3)
}

func corroboratingDestination(t *testing.T) *Sqlite {
	t.Helper()
	s := planFixture(t)
	require.NoError(t, s.Exec(`
 UPDATE artists SET musicbrainz_id='fbd01fb6-8969-431b-a486-9280f0b72308';
 UPDATE releases SET musicbrainz_id='fbd01fb6-8969-431b-a486-9280f0b72309';
 INSERT INTO artist_releases VALUES(1,1,1);
 UPDATE tracks SET musicbrainz_id='fbd01fb6-8969-431b-a486-9280f0b72310';
 INSERT INTO tracks(id,release_id,duration) VALUES(2,1,181);
 INSERT INTO track_aliases VALUES(2,'Second','fixture',1);
 INSERT INTO artist_tracks VALUES(1,2,1);
 INSERT INTO listens(track_id,user_id,listened_at,source,provenance,ingestion) VALUES
 (1,1,1577836860,'navidrome','connection','listenbrainz'),
 (2,1,1577836960,'navidrome','connection','listenbrainz');`))
	return s
}

func TestPortableSpotifyCorroboration(t *testing.T) {
	stream := corroboratingStream(t)
	for _, enabled := range []bool{false, true} {
		s := corroboratingDestination(t)
		ctx := t.Context()
		dump := func() []byte {
			var buf bytes.Buffer
			require.NoError(t, s.ExportPortableHistoryVersion(ctx, 1, &buf, portable.Version4))
			return buf.Bytes()
		}
		before := dump()
		opts := portable.RestoreOptions{ReconcileSpotify: enabled, MaxVersion: portable.Version4}
		run := func(ctx context.Context) (portable.Result, error) {
			return s.RestorePortableHistory(ctx, 1, bytes.NewReader(stream), opts)
		}
		opts.Preview = true
		result, err := run(ctx)
		require.NoError(t, err)
		require.EqualValues(t, 3, result.Inserted)
		require.Equal(t, before, dump())
		opts.Preview = false
		cancelled, cancel := context.WithCancel(ctx)
		opts.Progress = func(stage string, n int64) {
			if stage == "committing" {
				cancel()
			}
		}
		_, err = run(cancelled)
		cancel()
		require.Error(t, err)
		require.Equal(t, before, dump())
		opts.Progress = nil
		result, err = run(ctx)
		require.NoError(t, err)
		require.EqualValues(t, 3, result.Inserted)
		after := dump()
		result, err = run(ctx)
		require.NoError(t, err)
		require.EqualValues(t, 3, result.Replays)
		require.Zero(t, result.Inserted)
		require.Equal(t, after, dump())
		n, err := s.Count(`SELECT count(*) FROM listens WHERE source='spotify' AND measured_ms=30000
 AND listened_at_nanos=101000000 AND spotify_offline_ms=1577836800000 AND ingestion='spotify_import'`)
		require.NoError(t, err)
		require.Equal(t, 3, n)
		n, err = s.Count(`SELECT count(*) FROM listens WHERE source='navidrome' AND track_id=event_id AND ingestion='listenbrainz'`)
		require.NoError(t, err)
		require.Equal(t, 2, n)
		scope, err := db.NewAnalyticsScope(1, nil)
		require.NoError(t, err)
		start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(1, 0, 0)
		ranks, err := s.GetAnalyticsRankings(ctx, scope, db.AnalyticsRankingOptions{Timeframe: db.Timeframe{From: start, To: end}, RankBy: "plays", Duration: db.DurationHybrid, Limit: 10, Page: 1})
		require.NoError(t, err)
		artists, tracks, first := 2, 4, 1
		if enabled {
			artists, tracks, first = 1, 2, 3
		}
		require.Len(t, ranks.Rankings["artists"].Items, artists)
		require.Len(t, ranks.Rankings["albums"].Items, artists)
		require.Len(t, ranks.Rankings["tracks"].Items, tracks)
		if enabled {
			require.EqualValues(t, 5, ranks.Rankings["artists"].Items[0].Item.Plays)
			require.EqualValues(t, 3, ranks.Rankings["tracks"].Items[0].Item.Plays)
			oldCatalog, oldEvents := portableEvents(t, before)
			catalog, events := portableEvents(t, after)
			require.Equal(t, oldCatalog, catalog)
			for _, event := range oldEvents {
				require.Contains(t, events, event)
			}
		}
		chart, err := s.GetPersonalCharts(ctx, db.PersonalChartOptions{Kind: "songs", Frequency: "monthly", Metric: "plays", View: "standings", Location: time.UTC, Now: end, At: start, Page: 1, Limit: 100, Scope: &scope})
		require.NoError(t, err)
		require.Len(t, chart.Frames[0].Rows, tracks)
		generation, err := db.NewWrappedGeneration(scope, 2020, time.UTC, end, "", "plays", db.DurationHybrid)
		require.NoError(t, err)
		report, err := s.GetScopedWrappedYear(ctx, generation)
		require.NoError(t, err)
		require.Len(t, report.Tracks, tracks)
		require.Len(t, report.Artists, artists)
		require.Len(t, report.Albums, artists)
		require.Equal(t, "451000", *report.Duration.HybridMS)
		cert, err := s.GetScopedTrackCertifications(ctx, scope, 1, db.CertificationTime)
		require.NoError(t, err)
		require.EqualValues(t, first, cert.Plays)
		require.EqualValues(t, 180*first, cert.Seconds)
	}
}

func TestPortableSpotifyConservativeMatching(t *testing.T) {
	stream := corroboratingStream(t)
	for _, test := range []struct{ name, sql string }{
		{"homonym", "UPDATE track_aliases SET alias='Unrelated'"},
		{"one shared title even with repeated plays", "UPDATE track_aliases SET alias='Other' WHERE track_id=2"},
		{"competing artist", `INSERT INTO artists(id,musicbrainz_id) VALUES(2,'fbd01fb6-8969-431b-a486-9280f0b72318'); INSERT INTO artist_aliases VALUES(2,'Artist','fixture',1)`},
		{"extra artist alias", "INSERT INTO artist_aliases VALUES(1,'Alternate','fixture',0)"},
		{"different roles", "UPDATE artist_tracks SET is_primary=0 WHERE track_id=2"},
		{"alternate edition", "UPDATE release_aliases SET alias='Studio (Deluxe)'"},
		{"remix", "UPDATE track_aliases SET alias='Second (Remix)' WHERE track_id=2"},
		{"ambiguous title", "INSERT INTO tracks(id,release_id) VALUES(3,1); INSERT INTO track_aliases VALUES(3,'Second','fixture',1)"},
		{"competing release", "INSERT INTO releases(id) VALUES(2); INSERT INTO artist_releases VALUES(1,2,1); INSERT INTO release_aliases VALUES(2,'Studio','fixture',1)"},
		{"contrary artist tag", `INSERT INTO navidrome_metadata_sync VALUES('a',1,'{}'); INSERT INTO navidrome_track_metadata VALUES('a',2,'x',NULL,'matched','{"artists":[{"musicBrainzId":"fbd01fb6-8969-431b-a486-9280f0b72318"}]}',1)`},
		{"version tag", `INSERT INTO navidrome_metadata_sync VALUES('a',1,'{}'); INSERT INTO navidrome_track_metadata VALUES('a',2,'x',NULL,'matched','{"version":"Edit"}',1)`},
		{"split external editions", `INSERT INTO navidrome_metadata_sync VALUES('a',1,'{}');
			INSERT INTO navidrome_album_metadata VALUES ('a','first','{}',1),('a','second','{}',1);
			INSERT INTO navidrome_track_metadata VALUES('a',1,'x','first','matched','{}',1),
				('a',2,'y','second','matched','{}',1)`},
		{"other owner", "SELECT 1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := corroboratingDestination(t)
			require.NoError(t, s.Exec(test.sql))
			owner := int32(1)
			if test.name == "other owner" {
				owner = 2
			}
			_, err := s.RestorePortableHistory(t.Context(), owner, bytes.NewReader(stream), portable.RestoreOptions{ReconcileSpotify: true})
			require.NoError(t, err)
			n, err := s.Count("SELECT count(*) FROM listens l JOIN artist_tracks a USING(track_id) WHERE l.source='spotify' AND a.artist_id=1")
			require.NoError(t, err)
			require.Zero(t, n)
		})
	}
}

func TestPortableSpotifyGuardedChildren(t *testing.T) {
	// Two qualifying tracks plus two different provider keys sharing a third
	// description. A release match cannot choose one of the latter by file order.
	row := strings.Replace(strings.Trim(spotifyPreviewRepeat, "[]"), "1000,", "30000,", 1)
	rows := []string{row}
	for i, title := range []string{"Second", "Third", "Third", "Alternate"} {
		rows = append(rows, strings.NewReplacer(strings.Repeat("A", 22), strings.Repeat(string(rune('B'+i)), 22),
			"Song", title, "00:00:00", []string{"00:01:00", "00:02:00", "00:03:00", "00:04:00"}[i]).Replace(row))
	}
	stream := spotifyWriterExport(t, "["+strings.Join(rows, ",")+"]", 5, 5)
	s := corroboratingDestination(t)
	require.NoError(t, s.Exec(`
 INSERT INTO tracks(id,release_id,duration) VALUES(3,1,183),(4,1,184);
 INSERT INTO track_aliases VALUES(3,'Third','test',1),(4,'Alternate (Live)','test',1);
 INSERT INTO artist_tracks VALUES(1,3,1),(1,4,1);
 INSERT INTO listens(track_id,user_id,listened_at) VALUES(3,1,1577837060),(4,1,1577837160);`))
	for i := range 2 {
		result, err := s.RestorePortableHistory(t.Context(), 1, bytes.NewReader(stream), portable.RestoreOptions{ReconcileSpotify: true})
		require.NoError(t, err)
		require.EqualValues(t, 5*i, result.Replays)
	}
	for q, want := range map[string]int{
		"SELECT count(DISTINCT track_id) FROM listens WHERE source='spotify'":       5,
		"SELECT count(*) FROM listens WHERE source='spotify' AND track_id IN (1,2)": 2,
		"SELECT count(*) FROM listens WHERE source='spotify' AND track_id IN (3,4)": 0,
		"SELECT count(*) FROM artists":                                              1,
		"SELECT count(*) FROM releases":                                             1,
	} {
		got, err := s.Count(q)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
}

func TestPortableSpotifyChangedEvidence(t *testing.T) {
	stream := corroboratingStream(t)
	s := corroboratingDestination(t)
	opts := portable.RestoreOptions{ReconcileSpotify: true}
	ctx := t.Context()
	catalog, events := portableEvents(t, stream)
	encode := func() []byte {
		var buf bytes.Buffer
		writer, err := portable.NewEncoderVersion(&buf, portable.Version4)
		require.NoError(t, err)
		for _, c := range catalog {
			require.NoError(t, writer.Write(c))
		}
		for _, e := range events {
			require.NoError(t, writer.Write(e))
		}
		require.NoError(t, writer.Close())
		return buf.Bytes()
	}
	conflict := "fbd01fb6-8969-431b-a486-9280f0b72328"
	catalog[0].MBID = &conflict
	_, err := s.RestorePortableHistory(ctx, 1, bytes.NewReader(encode()), opts)
	require.ErrorIs(t, err, portable.ErrConflict)
	catalog[0].MBID = nil
	_, err = s.RestorePortableHistory(ctx, 1, bytes.NewReader(stream), opts)
	require.NoError(t, err)
	*events[0].MeasuredMS++
	_, err = s.RestorePortableHistory(ctx, 1, bytes.NewReader(encode()), opts)
	require.ErrorIs(t, err, portable.ErrConflict)
}

func TestPortableSpotifySingleTitle(t *testing.T) {
	stream := spotifyCatalogStream(t, false)
	for _, test := range []struct {
		name, change string
		reuse        bool
	}{
		{"untagged exact projection", "", true},
		{"destination identifier alone", "UPDATE artists SET musicbrainz_id='fbd01fb6-8969-431b-a486-9280f0b72308'", false},
		{"untagged homonym", "UPDATE track_aliases SET alias='Another'", false},
		{"competing tagged and untagged", `INSERT INTO artists(id,musicbrainz_id) VALUES(2,'fbd01fb6-8969-431b-a486-9280f0b72318'); INSERT INTO artist_aliases VALUES(2,'Artist','fixture',1)`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := planFixture(t)
			require.NoError(t, s.Exec(`INSERT INTO artist_releases VALUES(1,1,1);
				INSERT INTO listens(track_id,user_id,listened_at) VALUES(1,1,1577836860);`+test.change))
			_, err := s.RestorePortableHistory(t.Context(), 1, bytes.NewReader(stream), portable.RestoreOptions{ReconcileSpotify: true})
			require.NoError(t, err)
			n, err := s.Count("SELECT count(*) FROM listens JOIN artist_tracks USING(track_id) WHERE source='spotify' AND artist_id=1")
			require.NoError(t, err)
			require.Equal(t, test.reuse, n == 1)
		})
	}
}
