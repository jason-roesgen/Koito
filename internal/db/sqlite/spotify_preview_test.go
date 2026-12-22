package sqlite

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"

	"github.com/gabehf/koito/internal/portable"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/stretchr/testify/require"
)

const spotifyPreviewOne = `[
	{"ts":"2020-01-01T00:00:00.101Z","spotify_track_uri":"spotify:track:AAAAAAAAAAAAAAAAAAAAAA","master_metadata_track_name":"Song","master_metadata_album_artist_name":"Artist","master_metadata_album_album_name":"Studio","ms_played":1000,"reason_end":"trackdone"},
	{"ts":"2020-01-01T00:00:00.302Z","spotify_track_uri":"spotify:track:BBBBBBBBBBBBBBBBBBBBBB","master_metadata_track_name":"Song (Live)","master_metadata_album_artist_name":"Artist","master_metadata_album_album_name":"Live Album","ms_played":2000,"reason_end":"trackdone"},
	{"ts":"2020-01-01T00:00:01Z","spotify_track_uri":"spotify:track:CCCCCCCCCCCCCCCCCCCCCC","master_metadata_track_name":"Song","master_metadata_album_artist_name":"Artist","master_metadata_album_album_name":"Other Edition","ms_played":3000,"reason_end":"trackdone"},
	{"ts":"2020-01-02T00:00:00Z","spotify_track_uri":"spotify:track:AAAAAAAAAAAAAAAAAAAAAA","master_metadata_track_name":"Song","master_metadata_album_artist_name":"Artist","master_metadata_album_album_name":"Studio","ms_played":4000,"reason_end":"trackdone"},
	{"ts":"2020-01-03T00:00:00Z","spotify_track_uri":"spotify:track:AAAAAAAAAAAAAAAAAAAAAA","master_metadata_track_name":"Song","master_metadata_album_artist_name":"Artist","master_metadata_album_album_name":"Studio","ms_played":12500,"reason_end":"trackdone"},
	{"ts":"2020-01-05T00:00:00Z","episode_name":"Podcast","ms_played":9000}] `
const spotifyPreviewRepeat = `[
	{"ts":"2020-01-01T00:00:00.101Z","spotify_track_uri":"spotify:track:AAAAAAAAAAAAAAAAAAAAAA","master_metadata_track_name":"Song","master_metadata_album_artist_name":"Artist","master_metadata_album_album_name":"Studio","ms_played":1000,"reason_end":"trackdone"}]`

func spotifyFiles(files ...string) spotifyhistory.Files {
	return func(visit func(io.Reader) error) error {
		for _, file := range files {
			if err := visit(strings.NewReader(file)); err != nil {
				return err
			}
		}
		return nil
	}
}

func TestSpotifyPreviewOwnerScopedMatchingAndMultiplicity(t *testing.T) {
	s := portableFixture(t)
	require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES(1);
		INSERT INTO artist_aliases VALUES(1,'Artist','fixture',1);
		INSERT INTO releases(id) VALUES(1); INSERT INTO release_aliases VALUES(1,'Studio','fixture',1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,180);
		INSERT INTO track_aliases VALUES(1,'Song','fixture',1); INSERT INTO artist_tracks VALUES(1,1,1);
		INSERT INTO listens(track_id,user_id,listened_at,ingestion,source,provenance,measured_ms)
		VALUES(1,1,1577836800,'listenbrainz','spotify','user_confirmed',NULL),(1,1,1577923200,'spotify_import','unknown','unclassified',4000);`))
	var fingerprint string
	require.NoError(t, spotifyhistory.ReadFile(t.Context(), strings.NewReader(spotifyPreviewOne), func(e spotifyhistory.Event) error {
		if e.MeasuredMS != nil && *e.MeasuredMS == 12500 {
			explicitlyNotSkipped := false
			e.Skipped = &explicitlyNotSkipped
			fingerprint = e.Fingerprint()
		}
		return nil
	}))
	require.NoError(t, s.Exec(`INSERT INTO listens(track_id,user_id,listened_at,ingestion,replay_namespace,external_key,measured_ms)
		VALUES(1,1,1578009600,'spotify_import',?,?,12500)`, spotifyhistory.ReplayNamespace, fingerprint))
	before := portableDump(t, s, 1)
	next := func(s *Sqlite, owner int32) spotifyhistory.Report {
		account, err := s.CreateSpotifyAccount(t.Context(), owner, "Synthetic account")
		require.NoError(t, err)
		var updates []spotifyhistory.Progress
		result, err := s.PreviewSpotifyHistory(t.Context(), owner, account.ID, spotifyhistory.Policy{Mode: "completed"}, spotifyFiles(spotifyPreviewOne, spotifyPreviewRepeat), func(p spotifyhistory.Progress) error { updates = append(updates, p); return nil })
		require.NoError(t, err)
		require.Equal(t, spotifyhistory.Progress{Eligible: 6}, updates[0])
		require.EqualValues(t, 6, updates[len(updates)-1].Analyzed)
		return result
	}
	first := next(s, 1)
	require.EqualValues(t, 2, first.Files)
	require.EqualValues(t, 7, first.Detected)
	require.EqualValues(t, 6, first.Eligible)
	require.EqualValues(t, 1, first.Excluded["unsupported_media"])
	require.EqualValues(t, 23500, first.MeasuredMS)
	require.EqualValues(t, 1, first.Repeated)
	require.EqualValues(t, 1, first.New)
	require.Zero(t, first.Recognized)
	require.EqualValues(t, 4, first.Review)
	require.EqualValues(t, 2, first.LegacyMatches)
	require.EqualValues(t, 1, first.CrossSource)
	require.EqualValues(t, 2, first.SameSecond)
	require.Equal(t, spotifyhistory.RecordingCounts{Matched: 1, Unmatched: 1, Ambiguous: 1}, first.Recordings)
	other := next(s, 2)
	require.Zero(t, other.CrossSource)
	require.Zero(t, other.LegacyMatches)
	require.Zero(t, other.Recognized)
	require.EqualValues(t, 3, other.New)
	restored := portableFixture(t)
	_, err := restored.RestorePortableHistory(t.Context(), 1, bytes.NewReader(before), portable.RestoreOptions{})
	require.NoError(t, err)
	require.Equal(t, first, next(restored, 1), "v2-restored, previously keyed observation with missing skipped evidence stays in review")
	require.Equal(t, before, portableDump(t, s, 1))
	n, err := s.Count("SELECT count(*) FROM tracks")
	require.NoError(t, err)
	require.Equal(t, 1, n)
}

func TestSpotifyPreviewCancelMalformedAndReuse(t *testing.T) {
	s := portableFixture(t)
	account, err := s.CreateSpotifyAccount(t.Context(), 1, "Synthetic account")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	_, err = s.PreviewSpotifyHistory(ctx, 1, account.ID, spotifyhistory.Policy{Mode: "positive"}, spotifyFiles(spotifyPreviewRepeat), func(spotifyhistory.Progress) error {
		cancel()
		return context.Canceled
	})
	require.ErrorIs(t, err, context.Canceled)
	_, err = s.PreviewSpotifyHistory(t.Context(), 1, account.ID, spotifyhistory.Policy{Mode: "positive"}, spotifyFiles(spotifyPreviewRepeat, `[{"ts":null}`), func(spotifyhistory.Progress) error { return errors.New("must not analyze invalid history") })
	require.ErrorIs(t, err, spotifyhistory.ErrMalformed)
	result, err := s.PreviewSpotifyHistory(t.Context(), 1, account.ID, spotifyhistory.Policy{Mode: "minimum", MinimumMS: 1001}, spotifyFiles(spotifyPreviewRepeat), func(spotifyhistory.Progress) error { return nil })
	require.NoError(t, err)
	require.EqualValues(t, 1, result.Excluded["below_minimum"])
	require.Zero(t, result.Eligible)
	count, err := s.Count("SELECT count(*) FROM listens")
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestSpotifyScopedReplayAndDriftAfterPortableRestore(t *testing.T) {
	src, dst := portableFixture(t), portableFixture(t)
	ctx := t.Context()
	require.NoError(t, src.Exec(`INSERT INTO artists(id) VALUES(1);
        INSERT INTO artist_aliases VALUES(1,'Artist','fixture',1);
        INSERT INTO releases(id) VALUES(1);
        INSERT INTO release_aliases VALUES(1,'Studio','fixture',1);
        INSERT INTO tracks(id,release_id,duration) VALUES(1,1,180);
        INSERT INTO track_aliases VALUES(1,'Song','fixture',1);
        INSERT INTO artist_tracks VALUES(1,1,1)`))
	account, err := src.CreateSpotifyAccount(ctx, 1, "Synthetic primary")
	require.NoError(t, err)
	alternate, err := src.CreateSpotifyAccount(ctx, 1, "Synthetic alternate")
	require.NoError(t, err)
	exact := strings.Replace(spotifyPreviewRepeat, `"reason_end":"trackdone"`, `"reason_end":"trackdone","reason_start":"clickrow","skipped":false`, 1)
	var event spotifyhistory.Event
	require.NoError(t, spotifyhistory.ReadFile(ctx, strings.NewReader(exact), func(e spotifyhistory.Event) error {
		event = e
		return nil
	}))
	key := event.ReplayCandidate() + ":" + account.ID + ":" + event.Fingerprint()
	require.NoError(t, src.Exec(`INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos,ingestion,replay_namespace,external_key,measured_ms)
        VALUES(1,1,?,?,'spotify_import',?,?,?)`, event.Time.Unix(), event.Time.Nanosecond(), spotifyhistory.AccountPrefix+account.ID, key, event.MeasuredMS))
	var portableFile bytes.Buffer
	require.NoError(t, src.ExportPortableHistoryVersion(ctx, 1, &portableFile, portable.Version3))
	restored, err := dst.RestorePortableHistory(ctx, 1, bytes.NewReader(portableFile.Bytes()), portable.RestoreOptions{})
	require.NoError(t, err)
	require.EqualValues(t, 1, restored.Inserted)
	// An installation configured independently can rediscover the portable scope.
	scopes, err := dst.ListSpotifyAccounts(ctx, 1)
	require.NoError(t, err)
	require.Len(t, scopes, 1)
	require.Equal(t, account.ID, scopes[0].ID)
	scopes, err = dst.ListSpotifyAccounts(ctx, 2)
	require.NoError(t, err)
	require.Empty(t, scopes)
	require.NoError(t, dst.Exec(`UPDATE listens SET source='navidrome',provenance='user_confirmed';
        UPDATE track_aliases SET alias='Corrected title'`))
	preview := func(s *Sqlite, id, mode string, files ...string) spotifyhistory.Report {
		t.Helper()
		report, err := s.PreviewSpotifyHistory(ctx, 1, id, spotifyhistory.Policy{Mode: mode}, spotifyFiles(files...), func(spotifyhistory.Progress) error { return nil })
		require.NoError(t, err)
		require.Equal(t, report.Eligible, report.New+report.Recognized+report.Review+report.Repeated)
		return report
	}
	for _, s := range []*Sqlite{src, dst} {
		require.EqualValues(t, 1, preview(s, account.ID, "positive", exact).Recognized)
		for _, changed := range []string{
			strings.Replace(exact, `,"skipped":false`, "", 1),
			strings.Replace(exact, `"skipped":false`, `"skipped":true`, 1),
			strings.Replace(exact, `"clickrow"`, `"autoplay"`, 1),
			strings.Replace(exact, `"trackdone"`, `"endplay"`, 1),
			strings.Replace(exact, `"ms_played":1000,`, "", 1),
		} {
			result := preview(s, account.ID, "completed", changed)
			if strings.Contains(changed, `"endplay"`) {
				result = preview(s, account.ID, "positive", changed)
			}
			require.Zero(t, result.New)
			require.EqualValues(t, 1, result.Review)
		}
		overlap := preview(s, account.ID, "positive", exact, spotifyPreviewRepeat)
		require.EqualValues(t, 2, overlap.Review)
		require.Equal(t, overlap, preview(s, account.ID, "positive", spotifyPreviewRepeat, exact))
		double := "[" + strings.TrimSpace(exact)[1:len(strings.TrimSpace(exact))-1] + "," + strings.TrimSpace(exact)[1:len(strings.TrimSpace(exact))-1] + "]"
		multiple := preview(s, account.ID, "positive", double, exact)
		require.EqualValues(t, 2, multiple.Review)
		require.EqualValues(t, 1, multiple.Repeated)
		require.Zero(t, multiple.Recognized)
		differentInstant := strings.Replace(exact, ".101Z", ".101000001Z", 1)
		require.EqualValues(t, 1, preview(s, account.ID, "positive", differentInstant).New)
	}
	require.EqualValues(t, 1, preview(src, alternate.ID, "positive", exact).New)
	_, err = src.PreviewSpotifyHistory(ctx, 2, account.ID, spotifyhistory.Policy{Mode: "positive"}, spotifyFiles(exact), nil)
	require.ErrorIs(t, err, spotifyhistory.ErrAccount)
}

func TestSpotifyCompetingRecordingURIsNeedReview(t *testing.T) {
	s := portableFixture(t)
	require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES(1);
        INSERT INTO artist_aliases VALUES(1,'Artist','fixture',1);
        INSERT INTO releases(id) VALUES(1);
        INSERT INTO release_aliases VALUES(1,'Studio','fixture',1);
        INSERT INTO tracks(id,release_id,duration) VALUES(1,1,180);
        INSERT INTO track_aliases VALUES(1,'Song','fixture',1);
        INSERT INTO artist_tracks VALUES(1,1,1)`))
	account, err := s.CreateSpotifyAccount(t.Context(), 1, "Fixture")
	require.NoError(t, err)
	second := strings.NewReplacer("AAAAAAAAAAAAAAAAAAAAAA", "BBBBBBBBBBBBBBBBBBBBBB", ".101Z", ".102Z").Replace(spotifyPreviewRepeat)
	report, err := s.PreviewSpotifyHistory(t.Context(), 1, account.ID, spotifyhistory.Policy{Mode: "positive"},
		spotifyFiles(spotifyPreviewRepeat, second), func(spotifyhistory.Progress) error { return nil })
	require.NoError(t, err)
	require.Zero(t, report.New)
	require.EqualValues(t, 2, report.Review)
	require.EqualValues(t, 2, report.Recordings.Ambiguous)
	require.EqualValues(t, 2, report.SameSecond)
}

func TestSpotifyPersistedRecordingConflictAndCorrectedRetry(t *testing.T) {
	ctx := t.Context()
	src, dst := portableFixture(t), portableFixture(t)
	require.NoError(t, src.Exec(`INSERT INTO artists(id) VALUES(1);
		INSERT INTO artist_aliases VALUES(1,'Artist','fixture',1);
		INSERT INTO releases(id) VALUES(1);
		INSERT INTO release_aliases VALUES(1,'Studio','fixture',1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,180),(2,1,200);
		INSERT INTO track_aliases VALUES(1,'Song','fixture',1),(2,'Corrected','fixture',1);
		INSERT INTO artist_tracks VALUES(1,1,1),(1,2,1)`))
	account, err := src.CreateSpotifyAccount(ctx, 1, "Fixture")
	require.NoError(t, err)
	var event spotifyhistory.Event
	require.NoError(t, spotifyhistory.ReadFile(ctx, strings.NewReader(spotifyPreviewRepeat), func(e spotifyhistory.Event) error {
		event = e
		return nil
	}))
	nanos := int32(event.Time.Nanosecond())
	opts := db.SaveListenOpts{TrackID: 1, UserID: 1, Time: event.Time, ListenedAtNanos: &nanos, MeasuredMS: event.MeasuredMS,
		Ingestion: "spotify_import", Source: "spotify", Provenance: "import_format",
		ReplayNamespace: spotifyhistory.AccountPrefix + account.ID, ExternalKey: event.ReplayCandidate() + ":" + account.ID + ":" + event.Fingerprint()}
	added, err := src.InsertListen(ctx, opts)
	require.NoError(t, err)
	require.True(t, added)
	alternate := strings.Replace(spotifyPreviewRepeat, "AAAAAAAAAAAAAAAAAAAAAA", "BBBBBBBBBBBBBBBBBBBBBB", 1)
	report, err := src.PreviewSpotifyHistory(ctx, 1, account.ID, spotifyhistory.Policy{Mode: "positive"}, spotifyFiles(alternate), func(spotifyhistory.Progress) error { return nil })
	require.NoError(t, err)
	require.Zero(t, report.New)
	require.EqualValues(t, 1, report.Review)

	var data bytes.Buffer
	require.NoError(t, src.ExportPortableHistoryVersion(ctx, 1, &data, portable.Version3))
	result, err := dst.RestorePortableHistory(ctx, 2, &data, portable.RestoreOptions{})
	require.NoError(t, err)
	require.EqualValues(t, 1, result.Inserted)
	opts.UserID = 2
	// The restore only transfers referenced catalog rows.
	require.NoError(t, dst.db.QueryRow("SELECT track_id FROM listens WHERE user_id=2").Scan(&opts.TrackID))
	require.NoError(t, dst.Exec(`INSERT INTO tracks(id,release_id,duration) SELECT 100,release_id,200 FROM tracks WHERE id=?`, opts.TrackID))
	require.NoError(t, dst.Exec(`UPDATE listens SET track_id=100,source='navidrome',provenance='user_confirmed' WHERE user_id=2`))
	added, err = dst.InsertListen(ctx, opts)
	require.NoError(t, err)
	require.False(t, added)
	var track int32
	var source string
	require.NoError(t, dst.db.QueryRow("SELECT track_id,source FROM listens WHERE user_id=2").Scan(&track, &source))
	require.EqualValues(t, 100, track)
	require.Equal(t, "navidrome", source)
	report, err = dst.PreviewSpotifyHistory(ctx, 2, account.ID, spotifyhistory.Policy{Mode: "positive"}, spotifyFiles(alternate), func(spotifyhistory.Progress) error { return nil })
	require.NoError(t, err)
	require.Zero(t, report.New)
	require.EqualValues(t, 1, report.Review)
	opts.Time = opts.Time.Add(time.Second)
	_, err = dst.InsertListen(ctx, opts)
	require.Error(t, err)
}
