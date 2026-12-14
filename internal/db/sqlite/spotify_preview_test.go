package sqlite

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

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
		VALUES(1,1,1577836800,'listenbrainz','navidrome','connection',NULL),(1,1,1577923200,'spotify_import','unknown','unclassified',4000);`))
	var fingerprint string
	require.NoError(t, spotifyhistory.ReadFile(t.Context(), strings.NewReader(spotifyPreviewOne), func(e spotifyhistory.Event) error {
		if e.MeasuredMS != nil && *e.MeasuredMS == 12500 {
			fingerprint = e.Fingerprint()
		}
		return nil
	}))
	require.NoError(t, s.Exec(`INSERT INTO listens(track_id,user_id,listened_at,ingestion,replay_namespace,external_key,measured_ms)
		VALUES(1,1,1578009600,'spotify_import',?,?,12500)`, spotifyhistory.ReplayNamespace, fingerprint))
	before := portableDump(t, s, 1)
	next := func(owner int32) spotifyhistory.Report {
		var updates []spotifyhistory.Progress
		result, err := s.PreviewSpotifyHistory(t.Context(), owner, spotifyhistory.Policy{Mode: "completed"}, spotifyFiles(spotifyPreviewOne, spotifyPreviewRepeat), func(p spotifyhistory.Progress) error { updates = append(updates, p); return nil })
		require.NoError(t, err)
		require.Equal(t, spotifyhistory.Progress{Eligible: 6}, updates[0])
		require.EqualValues(t, 6, updates[len(updates)-1].Analyzed)
		return result
	}
	first := next(1)
	require.EqualValues(t, 2, first.Files)
	require.EqualValues(t, 7, first.Detected)
	require.EqualValues(t, 6, first.Eligible)
	require.EqualValues(t, 1, first.Excluded["unsupported_media"])
	require.EqualValues(t, 23500, first.MeasuredMS)
	require.EqualValues(t, 1, first.Repeated)
	require.EqualValues(t, 1, first.New)
	require.EqualValues(t, 1, first.Recognized)
	require.EqualValues(t, 3, first.Review)
	require.EqualValues(t, 1, first.LegacyMatches)
	require.EqualValues(t, 1, first.CrossSource)
	require.EqualValues(t, 2, first.SameSecond)
	require.Equal(t, spotifyhistory.RecordingCounts{Matched: 1, Unmatched: 1, Ambiguous: 1}, first.Recordings)
	other := next(2)
	require.Zero(t, other.CrossSource)
	require.Zero(t, other.LegacyMatches)
	require.Zero(t, other.Recognized)
	require.EqualValues(t, 3, other.New)
	require.Equal(t, before, portableDump(t, s, 1))
	n, err := s.Count("SELECT count(*) FROM tracks")
	require.NoError(t, err)
	require.Equal(t, 1, n)
}

func TestSpotifyPreviewCancelMalformedAndReuse(t *testing.T) {
	s := portableFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	_, err := s.PreviewSpotifyHistory(ctx, 1, spotifyhistory.Policy{Mode: "positive"}, spotifyFiles(spotifyPreviewRepeat), func(spotifyhistory.Progress) error {
		cancel()
		return context.Canceled
	})
	require.ErrorIs(t, err, context.Canceled)
	_, err = s.PreviewSpotifyHistory(t.Context(), 1, spotifyhistory.Policy{Mode: "positive"}, spotifyFiles(spotifyPreviewRepeat, `[{"ts":null}`), func(spotifyhistory.Progress) error { return errors.New("must not analyze invalid history") })
	require.ErrorIs(t, err, spotifyhistory.ErrMalformed)
	result, err := s.PreviewSpotifyHistory(t.Context(), 1, spotifyhistory.Policy{Mode: "minimum", MinimumMS: 1001}, spotifyFiles(spotifyPreviewRepeat), func(spotifyhistory.Progress) error { return nil })
	require.NoError(t, err)
	require.EqualValues(t, 1, result.Excluded["below_minimum"])
	require.Zero(t, result.Eligible)
	count, err := s.Count("SELECT count(*) FROM listens")
	require.NoError(t, err)
	require.Zero(t, count)
}
