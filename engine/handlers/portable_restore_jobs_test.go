package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/portable"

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

type portableReceiptFixture struct {
	db.PortableHistoryStore
	err   error
	calls int
}

func (s *portableReceiptFixture) PortableRestoreReceipt(_ context.Context, owner int32, job string) (portable.Result, bool, error) {
	s.calls++
	return portable.Result{Inserted: 42, Replays: 2}, owner == 1 && job == "fixture", s.err
}

func portableStatus(t *testing.T, ops *PortableRestoreJobs, owner int32, want int) *portableJob {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserContextKey, &models.User{ID: owner}))
	rec := httptest.NewRecorder()
	ops.status(rec, req)
	require.Equal(t, want, rec.Code, rec.Body.String())
	if want != http.StatusOK {
		return nil
	}
	var job *portableJob
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &job))
	return job
}

func TestPortableCommittedReceiptSurvivesRecoveryFailures(t *testing.T) {
	dir := t.TempDir()
	store := &portableReceiptFixture{err: errors.New("temporary receipt lookup failure")}
	ops, err := OpenPortableRestoreJobs(store, dir, make(chan struct{}, 1))
	require.NoError(t, err)
	ops.mu.Lock()
	require.NoError(t, os.WriteFile(ops.archive(), []byte("synthetic"), 0600))
	require.NoError(t, ops.save(&portableJob{ID: "fixture", Owner: 1, State: "restoring",
		Expires: time.Now().Add(-time.Second)}))
	ops.mu.Unlock()

	require.Nil(t, portableStatus(t, ops, 2, http.StatusOK))
	require.Zero(t, store.calls)
	portableStatus(t, ops, 1, http.StatusServiceUnavailable)
	require.FileExists(t, ops.manifest())
	require.FileExists(t, ops.archive())
	ops.Close()

	// A failed startup lookup keeps the routes and the spool available.
	ops, err = OpenPortableRestoreJobs(store, dir, make(chan struct{}, 1))
	require.NoError(t, err)
	defer ops.Close()
	portableStatus(t, ops, 1, http.StatusServiceUnavailable)
	ops.mu.Lock()
	store.err = nil
	// A directory at the temp path forces terminal manifest writes to fail.
	require.NoError(t, os.Mkdir(ops.manifest()+".tmp", 0700))
	ops.mu.Unlock()
	portableStatus(t, ops, 1, http.StatusServiceUnavailable)
	require.FileExists(t, ops.archive())
	require.FileExists(t, ops.manifest())
	require.NoError(t, os.Remove(ops.manifest()+".tmp"))

	// The janitor can race with an owner reopening Settings. Both use mu.
	done := make(chan error, 1)
	go func() {
		ops.mu.Lock()
		defer ops.mu.Unlock()
		done <- ops.maintain()
	}()
	job := portableStatus(t, ops, 1, http.StatusOK)
	require.NoError(t, <-done)
	require.Equal(t, "completed", job.State)
	require.Equal(t, &portable.Result{Inserted: 42, Replays: 2}, job.Result)
	require.True(t, time.Now().Before(job.Expires))
	require.NoFileExists(t, ops.archive())
	calls := store.calls
	require.Equal(t, job, portableStatus(t, ops, 1, http.StatusOK))
	require.Nil(t, portableStatus(t, ops, 2, http.StatusOK))
	require.Equal(t, calls, store.calls)
}

func TestPortableExpiredRestoreWithoutReceiptIsRemoved(t *testing.T) {
	store := &portableReceiptFixture{}
	ops, err := OpenPortableRestoreJobs(store, t.TempDir(), make(chan struct{}, 1))
	require.NoError(t, err)
	defer ops.Close()
	ops.mu.Lock()
	require.NoError(t, os.WriteFile(ops.archive(), []byte("synthetic"), 0600))
	require.NoError(t, ops.save(&portableJob{ID: "uncommitted", Owner: 1, State: "restoring",
		Expires: time.Now().Add(-time.Second)}))
	ops.mu.Unlock()
	require.Nil(t, portableStatus(t, ops, 1, http.StatusOK))
	require.Equal(t, 1, store.calls)
	require.NoFileExists(t, ops.archive())
	require.NoFileExists(t, ops.manifest())
}
