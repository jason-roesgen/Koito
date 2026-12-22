package sqlite

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/stretchr/testify/require"
)

func BenchmarkSpotifyReviewedPlanCatalog(b *testing.B) {
	for range b.N {
		s := portableFixture(b)
		const series = "WITH RECURSIVE nums(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM nums WHERE n<4000) "
		require.NoError(b, s.Exec(series+"INSERT INTO artists(id) SELECT n FROM nums"))
		require.NoError(b, s.Exec(series+"INSERT INTO artist_aliases SELECT n,'Artist '||n,'fixture',1 FROM nums"))
		require.NoError(b, s.Exec(series+"INSERT INTO releases(id) SELECT n FROM nums"))
		require.NoError(b, s.Exec(series+"INSERT INTO release_aliases SELECT n,'Album '||n,'fixture',1 FROM nums"))
		require.NoError(b, s.Exec(series+"INSERT INTO tracks(id,release_id) SELECT n,n FROM nums"))
		require.NoError(b, s.Exec(series+"INSERT INTO track_aliases SELECT n,'Song '||n,'fixture',1 FROM nums"))
		require.NoError(b, s.Exec(series+"INSERT INTO artist_tracks SELECT n,n,1 FROM nums"))
		require.NoError(b, s.Exec(series+"INSERT INTO tracks(id,release_id) SELECT n+4000,n FROM nums WHERE n%10=0"))
		require.NoError(b, s.Exec(series+"INSERT INTO track_aliases SELECT n+4000,'Song '||n,'fixture',1 FROM nums WHERE n%10=0"))
		require.NoError(b, s.Exec(series+"INSERT INTO artist_tracks SELECT n,n+4000,1 FROM nums WHERE n%10=0"))
		ctx := b.Context()
		account, err := s.CreateSpotifyAccount(ctx, 1, "Synthetic catalog")
		require.NoError(b, err)
		var drafts spotifyhistory.Drafts
		id, err := drafts.Start(1, account.ID, spotifyhistory.Policy{Mode: "completed"})
		require.NoError(b, err)
		b.Cleanup(func() { _ = drafts.Delete(1, id) })
		var bytes int64
		for file := range 8 {
			var raw strings.Builder
			raw.WriteByte('[')
			for n := 1; n <= 4000; n++ {
				if n > 1 {
					raw.WriteByte(',')
				}
				fmt.Fprintf(&raw, `{"ts":"%s","spotify_track_uri":"spotify:track:%022d","master_metadata_track_name":"Song %d","master_metadata_album_artist_name":"Artist %d","master_metadata_album_album_name":"Album %d","reason_end":"trackdone","ms_played":178000}`,
					time.Unix(1600000000+int64(file*4000+n), 0).UTC().Format(time.RFC3339), n, n, n, n)
			}
			raw.WriteByte(']')
			receipt, err := drafts.Upload(ctx, 1, id, strings.NewReader(raw.String()))
			require.NoError(b, err)
			bytes += receipt.Bytes
		}
		start := time.Now()
		var plan spotifyhistory.Plan
		err = drafts.Review(ctx, 1, id, func(ctx context.Context, account string, policy spotifyhistory.Policy, files []spotifyhistory.FileReceipt, records spotifyhistory.Observations) error {
			plan, err = s.PrepareSpotifyPlan(ctx, 1, account, policy, files, records, func(spotifyhistory.Progress) error { return nil })
			return err
		})
		require.NoError(b, err)
		require.EqualValues(b, 32000, plan.Report.Detected)
		require.EqualValues(b, 3200, plan.Unresolved)
		require.EqualValues(b, 400, plan.Report.Recordings.Ambiguous)
		b.ReportMetric(float64(bytes), "input-bytes")
		b.ReportMetric(time.Since(start).Seconds(), "plan-s")
		b.ReportMetric(4000, "recordings")
		b.ReportMetric(400, "ambiguous-recordings")
	}
}
