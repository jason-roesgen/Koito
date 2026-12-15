package sqlite

import (
	"encoding/json"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/stretchr/testify/require"
)

func BenchmarkSpotifyExecutionMultiRecording(b *testing.B) {
	const tracks = 120
	const observations = 9600
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		store := planFixture(b)
		ctx := b.Context()
		for recording := range tracks {
			id := recording + 2
			require.NoError(b, store.Exec("INSERT INTO tracks(id,release_id,duration) VALUES(?,1,180)", id))
			require.NoError(b, store.Exec("INSERT INTO track_aliases VALUES(?,?,'fixture',1)", id, fmt.Sprintf("Synthetic %03d", recording)))
			require.NoError(b, store.Exec("INSERT INTO artist_tracks VALUES(1,?,1)", id))
		}
		scope, err := store.CreateSpotifyAccount(ctx, 1, "Benchmark scope")
		require.NoError(b, err)
		records := make([]map[string]any, 0, observations)
		for j := range observations {
			recording := j % tracks
			records = append(records, map[string]any{
				"ts":      time.Unix(1577836800+int64((j/tracks)*120), 0).UTC().Format(time.RFC3339),
				"offline": true, "offline_timestamp": 1577664000000 + int64(j)*180000,
				"spotify_track_uri":                 fmt.Sprintf("spotify:track:%022d", recording),
				"master_metadata_track_name":        fmt.Sprintf("Synthetic %03d", recording),
				"master_metadata_album_artist_name": "Artist", "master_metadata_album_album_name": "Studio",
				"ms_played": 170000, "reason_end": "trackdone",
			})
		}
		payload, err := json.Marshal(records)
		require.NoError(b, err)
		plan := approveExecutionFixture(b, store, prepareSpotifyPlanFixture(b, store, 1, scope.ID, string(payload)), 1)
		databaseBytes := func() int64 {
			b.Helper()
			var size int64
			require.NoError(b, store.db.QueryRow("SELECT page_count*page_size FROM pragma_page_count(),pragma_page_size()").Scan(&size))
			return size
		}
		before := databaseBytes()
		lease, err := store.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
		require.NoError(b, err)
		var batchTimes []time.Duration
		start := time.Now()
		b.StartTimer()
		for {
			begin := time.Now()
			done, err := store.commitSpotifyBatch(ctx, plan.ID, lease)
			require.NoError(b, err)
			batchTimes = append(batchTimes, time.Since(begin))
			if done {
				break
			}
		}
		wall := time.Since(start)
		b.StopTimer()
		sort.Slice(batchTimes, func(a, c int) bool { return batchTimes[a] < batchTimes[c] })
		b.ReportMetric(float64(observations)/wall.Seconds(), "events/s")
		b.ReportMetric(float64(batchTimes[len(batchTimes)/2].Microseconds())/1000, "p50-batch-ms")
		b.ReportMetric(float64(batchTimes[len(batchTimes)*95/100].Microseconds())/1000, "p95-batch-ms")
		b.ReportMetric(float64(batchTimes[len(batchTimes)-1].Microseconds())/1000, "max-batch-ms")
		b.ReportMetric(float64(databaseBytes()-before)/(1<<20), "DB-growth-MiB")
		status, err := store.GetSpotifyExecution(ctx, 1, plan.ID)
		require.NoError(b, err)
		require.Equal(b, spotifyhistory.ExecutionCompleted, status.State)
		require.EqualValues(b, observations, status.Committed)
	}
}
