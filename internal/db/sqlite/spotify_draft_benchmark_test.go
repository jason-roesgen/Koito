package sqlite

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/stretchr/testify/require"
)

type generatedSpotifyFile struct {
	start     time.Time
	remaining int
	padding   string
	buffer    strings.Reader
}

func (r *generatedSpotifyFile) Read(p []byte) (int, error) {
	if r.buffer.Len() != 0 {
		return r.buffer.Read(p)
	}
	switch r.remaining {
	case 0:
		r.buffer.Reset("]")
	case -1:
		return 0, io.EOF
	default:
		r.buffer.Reset(fmt.Sprintf(`,{"ts":"%s","spotify_track_uri":"spotify:track:AAAAAAAAAAAAAAAAAAAAAA","master_metadata_track_name":"Song","master_metadata_album_artist_name":"Artist","master_metadata_album_album_name":"Studio","reason_end":"trackdone","ms_played":1234,"unknown_padding":"%s"}`,
			r.start.Format(time.RFC3339Nano), r.padding))
		r.start = r.start.Add(time.Second)
	}
	r.remaining--
	return r.buffer.Read(p)
}

func BenchmarkSpotifyArchiveDraftPreview(b *testing.B) {
	for range b.N {
		s := portableFixture(b)
		require.NoError(b, s.Exec(`INSERT INTO artists(id) VALUES(1);
			INSERT INTO artist_aliases VALUES(1,'Artist','fixture',1);
			INSERT INTO releases(id) VALUES(1);
			INSERT INTO release_aliases VALUES(1,'Studio','fixture',1);
			INSERT INTO tracks(id,release_id,duration) VALUES(1,1,180);
			INSERT INTO track_aliases VALUES(1,'Song','fixture',1);
			INSERT INTO artist_tracks VALUES(1,1,1)`))
		ctx := b.Context()
		account, err := s.CreateSpotifyAccount(ctx, 1, "Synthetic archive")
		require.NoError(b, err)
		policy := spotifyhistory.Policy{Mode: "completed"}
		var drafts spotifyhistory.Drafts
		id, err := drafts.Start(1, account.ID, policy)
		require.NoError(b, err)
		b.Cleanup(func() { _ = drafts.Delete(1, id) })
		var totalBytes int64
		const files, recordsPerFile = 100, 10000
		start := time.Now()
		// The first record is supplied with the opening bracket, leaving the
		// reader to generate the remaining comma-prefixed records on demand.
		padding := strings.Repeat("x", 950)
		for i := range files {
			instant := time.Unix(1600000000+int64(i*recordsPerFile), 123456789).UTC()
			r := &generatedSpotifyFile{remaining: recordsPerFile, start: instant, padding: padding}
			part := make([]byte, 1)
			_, err := io.ReadFull(r, part)
			require.NoError(b, err)
			result, err := drafts.Upload(ctx, 1, id, io.MultiReader(strings.NewReader("["), r))
			require.NoError(b, err)
			require.EqualValues(b, recordsPerFile, result.Records)
			totalBytes += result.Bytes
		}
		require.GreaterOrEqual(b, totalBytes, int64(1<<30))
		uploadTime := time.Since(start)
		var writes, failures, slowest atomic.Int64
		var work sync.WaitGroup
		stopped, cancel := context.WithCancel(ctx)
		defer cancel()
		work.Go(func() {
			ticker := time.NewTicker(100 * time.Millisecond)
			defer ticker.Stop()
			for i := int64(0); ; i++ {
				select {
				case <-stopped.Done():
					return
				case <-ticker.C:
				}
				begin := time.Now()
				_, err := s.InsertListen(ctx, db.SaveListenOpts{TrackID: 1, UserID: 2, Time: time.Unix(2000000000+i, 0), Ingestion: "listenbrainz"})
				if err != nil {
					failures.Add(1)
				}
				slowest.Store(max(slowest.Load(), time.Since(begin).Microseconds()))
				writes.Add(1)
			}
		})
		start = time.Now()
		err = drafts.Analyze(ctx, 1, id, func(ctx context.Context, scope string, policy spotifyhistory.Policy, records spotifyhistory.Observations) error {
			report, err := s.PreviewSpotifyObservations(ctx, 1, scope, policy, records,
				spotifyhistory.PreviewLimits{Files: spotifyhistory.DraftMaxFiles, Records: spotifyhistory.DraftMaxRecords},
				func(spotifyhistory.Progress) error { return nil })
			require.NoError(b, err)
			require.EqualValues(b, files*recordsPerFile, report.Detected)
			require.EqualValues(b, files*recordsPerFile, report.New)
			return nil
		})
		cancel()
		work.Wait()
		require.NoError(b, err)
		require.Zero(b, failures.Load())
		b.ReportMetric(float64(files), "files")
		b.ReportMetric(float64(totalBytes), "input-bytes")
		b.ReportMetric(uploadTime.Seconds(), "staging-s")
		b.ReportMetric(time.Since(start).Seconds(), "preview-s")
		b.ReportMetric(float64(writes.Load()), "parallel-writes")
		b.ReportMetric(float64(slowest.Load()), "max-write-us")
	}
}
