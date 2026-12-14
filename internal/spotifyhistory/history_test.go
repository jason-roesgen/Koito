package spotifyhistory

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExtendedHistoryEligibilityAndEvidence(t *testing.T) {
	const file = `[
	{"ts":"2020-02-29T01:01:01.123456789Z","master_metadata_track_name":"Song }","master_metadata_album_artist_name":"Synthetic","reason_end":"trackdone","ms_played":null},
	{"ts":"2020-02-29T01:01:01.123456789Z","master_metadata_track_name":"Song }","master_metadata_album_artist_name":"Synthetic","reason_end":"trackdone","ms_played":0},
	{"ts":"2020-02-29T01:01:01.456Z","master_metadata_track_name":"Song }","master_metadata_album_artist_name":"Synthetic","reason_end":"fwdbtn","skipped":true,"ms_played":12345,"ip_addr":"fictional privacy fixture"},
	{"ts":"2020-02-29T01:01:01Z","episode_name":"Speech","ms_played":3000},
	{"ts":"2020-02-29T01:01:01Z","master_metadata_track_name":"Chapter","master_metadata_album_artist_name":"Synthetic","audiobook_uri":"test"},
	{"ts":"2020-02-29T01:01:01Z","master_metadata_track_name":"Song","master_metadata_album_artist_name":"Synthetic","ms_played":-1},
	{"ts":"not a date","ms_played":12},
	{"ts":"2020-02-29T01:01:01Z","ms_played":12}]`
	var events []Event
	require.NoError(t, ReadFile(t.Context(), strings.NewReader(file), func(e Event) error { events = append(events, e); return nil }))
	require.Len(t, events, 8)
	require.Equal(t, 123456789, events[0].Time.Nanosecond())
	require.Nil(t, events[0].MeasuredMS)
	require.Zero(t, *events[1].MeasuredMS)
	require.True(t, *events[2].Skipped)
	require.EqualValues(t, 12345, *events[2].MeasuredMS)
	require.NotEqual(t, events[0].Fingerprint(), events[1].Fingerprint())
	require.Empty(t, (Policy{Mode: "completed"}).Exclusion(events[0]))
	require.Empty(t, (Policy{Mode: "completed"}).Exclusion(events[1]))
	require.Equal(t, "not_completed", (Policy{Mode: "completed"}).Exclusion(events[2]))
	require.Equal(t, "missing_duration", (Policy{Mode: "positive"}).Exclusion(events[0]))
	require.Equal(t, "zero_duration", (Policy{Mode: "positive"}).Exclusion(events[1]))
	require.Empty(t, (Policy{Mode: "minimum", MinimumMS: 12345}).Exclusion(events[2]))
	require.Equal(t, "below_minimum", (Policy{Mode: "minimum", MinimumMS: 12346}).Exclusion(events[2]))
	for i, want := range []string{"unsupported_media", "unsupported_media", "invalid_duration", "invalid_timestamp", "missing_metadata"} {
		require.Equal(t, want, events[i+3].Invalid)
	}
}

func TestExtendedHistoryFramingLimitsAndCancellation(t *testing.T) {
	visit := func(Event) error { return nil }
	for _, raw := range []string{`[{"ts":null},]`, `[{"ts":null}]` + "{}", `[{"ts":null}`} {
		require.ErrorIs(t, ReadFile(t.Context(), strings.NewReader(raw), visit), ErrMalformed)
	}
	require.ErrorIs(t, ReadFile(t.Context(), strings.NewReader(`[{"endTime":"2020-01-01","msPlayed":123}]`), visit), ErrFormat)
	require.ErrorIs(t, ReadFile(t.Context(), strings.NewReader(`[{"ts":"`+strings.Repeat("a", maxRecordBytes)+`"}]`), visit), ErrLimit)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, ReadFile(ctx, strings.NewReader(`[{"ts":null}]`), visit), context.Canceled)
}
