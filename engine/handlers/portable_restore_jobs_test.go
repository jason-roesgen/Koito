package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/portable"

	"github.com/go-chi/chi/v5"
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

type portableAnalysisStore struct {
	db.PortableHistoryStore
	session *portableAnalysisSession
}

func (s *portableAnalysisStore) OpenPortableRestore(context.Context) (db.PortableRestoreSession, error) {
	return s.session, nil
}

type portableAnalysisSession struct {
	rolledBack chan struct{}
	finish     chan struct{}
	closed     bool
}

func (s *portableAnalysisSession) Close() error {
	s.closed = true
	return nil
}

func (s *portableAnalysisSession) RestorePortableHistory(ctx context.Context, _ int32, _ io.Reader, _ portable.RestoreOptions) (portable.Result, error) {
	// Hold the worker after a successful preview rollback, before publication.
	close(s.rolledBack)
	select {
	case <-ctx.Done():
	case <-s.finish:
	}
	return portable.Result{Preview: true, Inserted: 1}, nil
}

func TestPortableLateAnalysisCancellation(t *testing.T) {
	for _, cancelFirst := range []bool{true, false} {
		name := "publication wins"
		if cancelFirst {
			name = "cancellation wins"
		}
		t.Run(name, func(t *testing.T) {
			session := &portableAnalysisSession{rolledBack: make(chan struct{}), finish: make(chan struct{})}
			jobs, err := OpenPortableRestoreJobs(&portableAnalysisStore{session: session}, t.TempDir(), make(chan struct{}, 1))
			require.NoError(t, err)
			defer jobs.Close()

			const digest = "synthetic"
			require.NoError(t, os.WriteFile(jobs.archive(), []byte("synthetic"), 0600))
			jobs.mu.Lock()
			err = jobs.save(&portableJob{ID: "fixture", Owner: 1, State: "staged", Digest: digest, Expires: time.Now().Add(time.Hour)})
			jobs.mu.Unlock()
			require.NoError(t, err)
			router := chi.NewRouter()
			jobs.Routes(router)
			action := func(name, revision string) int {
				req := httptest.NewRequest(http.MethodPost, "/fixture/"+name, nil)
				req.Header.Set("X-Koito-Portable-Restore", "1")
				req.Header.Set("X-Koito-History-Preview", revision)
				req.Header.Set("X-Koito-History-Digest", digest)
				req = req.WithContext(context.WithValue(req.Context(), middleware.UserContextKey, &models.User{ID: 1}))
				res := httptest.NewRecorder()
				router.ServeHTTP(res, req)
				return res.Code
			}
			require.Equal(t, http.StatusAccepted, action("analyze", ""))
			select {
			case <-session.rolledBack:
			case <-time.After(time.Second):
				t.Fatal("analysis did not reach rollback")
			}
			jobs.mu.Lock()
			done := jobs.active
			jobs.mu.Unlock()

			if cancelFirst {
				require.Equal(t, http.StatusAccepted, action("cancel", ""))
			} else {
				close(session.finish)
			}
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("analysis did not finalize")
			}

			job := portableStatus(t, jobs, 1, http.StatusOK)
			if cancelFirst {
				require.Equal(t, "cancelled", job.State)
				require.Empty(t, job.Revision)
				require.Nil(t, job.Result)
				require.True(t, session.closed)
				require.NoFileExists(t, jobs.archive())
				require.Equal(t, http.StatusConflict, action("apply", job.Revision))
			} else {
				require.Equal(t, "review", job.State)
				require.NotEmpty(t, job.Revision)
				require.NotNil(t, job.Result)
				require.FileExists(t, jobs.archive())
				require.False(t, session.closed)
				require.Equal(t, http.StatusConflict, action("cancel", ""))
				require.Equal(t, job, portableStatus(t, jobs, 1, http.StatusOK))
			}
		})
	}
}
