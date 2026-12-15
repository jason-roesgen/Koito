package spotifyhistory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSpotifyDraftScopeExactBytesAndCleanup(t *testing.T) {
	var drafts Drafts
	scope := "00000000000000000000000000000001"
	policy := Policy{Mode: "minimum", MinimumMS: 1200}
	id, err := drafts.Start(1, scope, policy)
	require.NoError(t, err)
	t.Cleanup(func() { _ = drafts.Delete(1, id) })
	const input = `[
	{"ts":"2020-01-01T01:00:00.000000001+01:00","spotify_track_uri":"spotify:track:AAAAAAAAAAAAAAAAAAAAAA","master_metadata_track_name":"Song","master_metadata_album_artist_name":"Artist","ms_played":1234,"ip_addr":"synthetic-private-field"}]
`
	_, err = drafts.Upload(t.Context(), 2, id, strings.NewReader(input))
	require.ErrorIs(t, err, ErrDraftUnavailable)
	receipt, err := drafts.Upload(t.Context(), 1, id, strings.NewReader(input))
	require.NoError(t, err)
	hash := sha256.Sum256([]byte(input))
	require.Equal(t, hex.EncodeToString(hash[:]), receipt.Digest)
	require.EqualValues(t, len(input), receipt.Bytes)
	duplicate, err := drafts.Upload(t.Context(), 1, id, strings.NewReader(input))
	require.NoError(t, err)
	require.True(t, duplicate.Repeated)
	drafts.draft.inputBytes = DraftMaxInputBytes
	drafts.draft.spoolBytes = DraftMaxSpoolBytes
	retry, err := drafts.Upload(t.Context(), 1, id, strings.NewReader(input))
	require.NoError(t, err)
	require.True(t, retry.Repeated)
	_, err = drafts.Upload(t.Context(), 1, id, strings.NewReader(input+" "))
	require.ErrorIs(t, err, ErrLimit)

	_, err = drafts.Upload(t.Context(), 1, id, strings.NewReader(input+"x"))
	require.ErrorIs(t, err, ErrMalformed)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = drafts.Upload(ctx, 1, id, strings.NewReader(input))
	require.ErrorIs(t, err, context.Canceled)

	file := drafts.draft.files[0].spool
	diskBytes := make([]byte, 1024)
	n, err := file.ReadAt(diskBytes, 0)
	require.Error(t, err)
	require.NotContains(t, string(diskBytes[:n]), "synthetic-private-field")
	scanned := 0
	require.NoError(t, drafts.Analyze(t.Context(), 1, id, func(ctx context.Context, account string, selected Policy, records Observations) error {
		require.Equal(t, scope, account)
		require.Equal(t, policy, selected)
		return records(func(file ObservationFile) error {
			return file(func(event Event) error {
				scanned++
				require.Equal(t, "2020-01-01T00:00:00.000000001Z", event.Time.Format(time.RFC3339Nano))
				require.EqualValues(t, 1234, *event.MeasuredMS)
				require.True(t, event.timestampValid)
				return nil
			})
		})
	}))
	require.Equal(t, 1, scanned)
	require.NoError(t, drafts.Delete(1, id))
	_, err = file.Stat()
	require.Error(t, err)
	_, err = drafts.Upload(t.Context(), 1, id, strings.NewReader(input))
	require.ErrorIs(t, err, ErrDraftUnavailable)
}

func TestSpotifyDraftRawLimit(t *testing.T) {
	var drafts Drafts
	id, err := drafts.Start(1, "00000000000000000000000000000001", Policy{Mode: "completed"})
	require.NoError(t, err)
	defer drafts.Delete(1, id)
	input := "[]" + strings.Repeat(" ", DraftMaxFileBytes)
	_, err = drafts.Upload(t.Context(), 1, id, strings.NewReader(input))
	require.ErrorIs(t, err, ErrLimit)
	require.Empty(t, drafts.draft.files)
}

func TestSpotifyDraftExpiryClosesSpool(t *testing.T) {
	var drafts Drafts
	id, err := drafts.Start(1, "00000000000000000000000000000001", Policy{Mode: "completed"})
	require.NoError(t, err)
	_, err = drafts.Upload(t.Context(), 1, id, strings.NewReader("[]"))
	require.NoError(t, err)
	drafts.mu.Lock()
	file := drafts.draft.files[0].spool
	drafts.draft.expires = time.Now().Add(-time.Second)
	drafts.draft.timer.Reset(time.Millisecond)
	drafts.mu.Unlock()
	require.Eventually(t, func() bool {
		drafts.mu.Lock()
		defer drafts.mu.Unlock()
		return drafts.draft == nil
	}, time.Second, time.Millisecond)
	_, err = file.Stat()
	require.Error(t, err)
}
