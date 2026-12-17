package handlers

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPortableJobExpiryAndExclusiveSpool(t *testing.T) {
	dir := t.TempDir()
	ops, err := OpenPortableRestoreJobs(nil, dir, make(chan struct{}, 1))
	require.NoError(t, err)
	defer ops.Close()
	other, err := OpenPortableRestoreJobs(nil, dir, make(chan struct{}, 1))
	require.Error(t, err)
	require.Nil(t, other)

	ops.mu.Lock()
	defer ops.mu.Unlock()
	require.NoError(t, os.WriteFile(ops.archive(), []byte("synthetic"), 0600))
	require.NoError(t, ops.save(&portableJob{ID: "fixture", Owner: 1, State: "review", Revision: "expired",
		Expires: time.Now().Add(-time.Second)}))
	ops.expire()
	require.Equal(t, "staged", ops.job.State)
	require.Empty(t, ops.job.Revision)
	require.FileExists(t, ops.archive())
	update := *ops.job
	update.Expires = time.Now().Add(-time.Second)
	require.NoError(t, ops.save(&update))
	ops.expire()
	require.Nil(t, ops.job)
	require.NoFileExists(t, ops.archive())
	require.NoFileExists(t, ops.manifest())
}
