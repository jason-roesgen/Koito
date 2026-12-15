package spotifyhistory

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSpotifyOfflineTimestampInterpretation(t *testing.T) {
	for _, tc := range []struct {
		raw, status, literal string
		ms                   int64
	}{
		{"", "missing", "", 0}, {"null", "null", "", 0}, {"0", "zero", "0", 0},
		{"1577664000", "seconds", "1577664000", 1577664000000},
		{"1577664000001", "milliseconds", "1577664000001", 1577664000001},
		{"-1", "negative", "-1", 0}, {"100000000000", "out_of_range", "100000000000", 0},
		{"9223372036854775808", "overflow", "9223372036854775808", 0},
		{"1.5", "malformed", "1.5", 0}, {`"private string"`, "malformed", "", 0},
	} {
		t.Run(tc.status+"/"+tc.raw, func(t *testing.T) {
			row := "\x5b{\x22ts\x22:\x222020-01-01T01:00:00.000+01:00\x22,\x22master_metadata_track_name\x22:\x22Synthetic\x22,\x22master_metadata_album_artist_name\x22:\x22Test\x22,\x22reason_end\x22:\x22trackdone\x22"
			if tc.raw != "" {
				row += ",\x22offline\x22:true,\x22offline_timestamp\x22:" + tc.raw
			}
			require.NoError(t, ReadFile(t.Context(), strings.NewReader(row+"}]"), func(e Event) error {
				require.Empty(t, Policy{Mode: "completed"}.Exclusion(e))
				evidence := e.TimestampEvidence
				require.Equal(t, "2020-01-01T01:00:00.000+01:00", evidence.ExportedAt)
				require.Equal(t, tc.status, evidence.Status)
				require.Equal(t, tc.literal, evidence.Raw)
				require.True(t, evidence.ValidFor(e.Time.Unix(), 0))
				if tc.ms == 0 {
					require.Nil(t, evidence.OfflineMS)
				} else {
					require.Equal(t, tc.ms, *evidence.OfflineMS)
				}
				return nil
			}))
		})
	}
}
