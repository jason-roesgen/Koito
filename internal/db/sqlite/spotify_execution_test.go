package sqlite

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	"github.com/gabehf/koito/internal/portable"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/stretchr/testify/require"
)

func approveExecutionFixture(t testing.TB, s *Sqlite, plan spotifyhistory.Plan, owner int32) spotifyhistory.Plan {
	t.Helper()
	ctx := t.Context()
	require.Zero(t, plan.Unresolved)
	token, err := s.ChallengeSpotifyPlan(ctx, owner, plan.ID, plan.Revision)
	require.NoError(t, err)
	plan, err = s.ConfirmSpotifyPlan(ctx, owner, plan.ID, token)
	require.NoError(t, err)
	return plan
}

func TestSpotifyExecutionLeaseCancellationAndRecovery(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	account, err := s.CreateSpotifyAccount(ctx, 1, "Generated scope")
	require.NoError(t, err)
	raw := offlineBatch(0, 96)
	plan := approveExecutionFixture(t, s, prepareSpotifyPlanFixture(t, s, 1, account.ID, raw), 1)
	status, err := s.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Equal(t, spotifyhistory.ExecutionReady, status.State)
	require.EqualValues(t, 96, status.Pending)
	_, err = s.ClaimSpotifyExecution(ctx, 2, plan.ID, plan.Revision)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanUnavailable)

	var work sync.WaitGroup
	leases := make([]string, 2)
	errs := make([]error, 2)
	for i := range leases {
		work.Go(func() { leases[i], errs[i] = s.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision) })
	}
	work.Wait()
	var lease string
	for i, err := range errs {
		if err == nil {
			require.Empty(t, lease)
			lease = leases[i]
		} else {
			require.ErrorIs(t, err, spotifyhistory.ErrPlanConflict)
		}
	}
	require.NotEmpty(t, lease)
	require.Error(t, s.AbandonSpotifyPlan(ctx, 1, plan.ID, plan.Revision))
	require.Error(t, s.RetireSpotifyExecution(ctx, 1, plan.ID, plan.Revision))
	done, err := s.commitSpotifyBatch(ctx, plan.ID, lease)
	require.NoError(t, err)
	require.False(t, done)
	require.NoError(t, s.CancelSpotifyExecution(ctx, 1, plan.ID, plan.Revision))
	done, err = s.commitSpotifyBatch(ctx, plan.ID, lease)
	require.NoError(t, err)
	require.True(t, done)
	status, err = s.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Equal(t, spotifyhistory.ExecutionPaused, status.State)
	require.EqualValues(t, 32, status.Committed)
	require.EqualValues(t, 64, status.Pending)

	resumed, err := s.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
	require.NoError(t, err)
	// Discard the successful batch response, as if the process disappeared
	// immediately after commit. Reopen the same database under a fresh store.
	_, err = s.commitSpotifyBatch(ctx, plan.ID, resumed)
	require.NoError(t, err)
	require.NoError(t, s.Exec("UPDATE spotify_executions SET lease_until=0 WHERE plan=?", plan.ID))
	var path string
	require.NoError(t, s.db.QueryRow("SELECT file FROM pragma_database_list WHERE name='main'").Scan(&path))
	require.NoError(t, s.db.Close())
	s = &Sqlite{db: eventDatabase(t, path)}
	status, err = s.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Equal(t, spotifyhistory.ExecutionPaused, status.State)
	require.EqualValues(t, 64, status.Committed)
	newLease, err := s.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
	require.NoError(t, err)
	done, err = s.commitSpotifyBatch(ctx, plan.ID, resumed)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanUnavailable)
	require.True(t, done)
	s.RunSpotifyExecution(ctx, plan.ID, newLease)
	status, err = s.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Equal(t, spotifyhistory.ExecutionCompleted, status.State)
	require.EqualValues(t, 96, status.Committed)
	require.Zero(t, status.Pending)
	count, err := s.Count("SELECT count(DISTINCT spotify_offline_ms) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 96, count)
	require.Error(t, s.Exec("UPDATE listens SET measured_ms=0 WHERE ingestion='spotify_import'"))
	require.Error(t, s.Exec("UPDATE listens SET spotify_timestamp_evidence=NULL WHERE ingestion='spotify_import'"))
	verifyEventIntegrity(t, s.db)
}

func TestSpotifyExecutionBatchRollbackAndPortableReplay(t *testing.T) {
	src, dst := planFixture(t), portableFixture(t)
	ctx := t.Context()
	scope, err := src.CreateSpotifyAccount(ctx, 1, "Generated scope")
	require.NoError(t, err)
	raw := strings.ReplaceAll(offlineBatch(0, 34), "\"Song\"", "\"New recording\"")
	plan := prepareSpotifyPlanFixture(t, src, 1, scope.ID, raw)
	groups, err := src.ListSpotifyPlanGroups(ctx, 1, plan.ID, 0)
	require.NoError(t, err)
	require.Len(t, groups.Groups, 1)
	plan, err = src.DecideSpotifyPlanGroup(ctx, 1, plan.ID, groups.Groups[0].ID, spotifyhistory.Decision{Revision: plan.Revision, Action: "new_recording"})
	require.NoError(t, err)
	plan = approveExecutionFixture(t, src, plan, 1)
	require.NoError(t, src.Exec(`CREATE TRIGGER fixture_batch_failure BEFORE INSERT ON listens WHEN (SELECT count(*) FROM listens)=4
		BEGIN SELECT RAISE(ABORT,'injected batch rollback'); END`))
	lease, err := src.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
	require.NoError(t, err)
	src.RunSpotifyExecution(ctx, plan.ID, lease)
	status, err := src.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Equal(t, spotifyhistory.ExecutionFailed, status.State)
	require.EqualValues(t, 34, status.Pending)
	require.Zero(t, status.Committed)
	for table, count := range map[string]int{"listens": 0, "tracks": 1, "spotify_execution_recordings": 0} {
		n, err := src.Count("SELECT count(*) FROM " + table)
		require.NoError(t, err)
		require.Equal(t, count, n)
	}
	require.NoError(t, src.Exec("DROP TRIGGER fixture_batch_failure"))
	lease, err = src.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
	require.NoError(t, err)
	_, err = src.commitSpotifyBatch(ctx, plan.ID, lease)
	require.NoError(t, err)
	duration, err := src.Count("SELECT duration FROM tracks WHERE id=2")
	require.NoError(t, err)
	require.Zero(t, duration)
	var export bytes.Buffer
	require.NoError(t, src.ExportPortableHistoryVersion(ctx, 1, &export, portable.Version4))
	restored, err := dst.RestorePortableHistory(ctx, 2, bytes.NewReader(export.Bytes()), portable.RestoreOptions{})
	require.NoError(t, err)
	require.EqualValues(t, 32, restored.Inserted)
	src.RunSpotifyExecution(ctx, plan.ID, lease)
	status, err = src.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Equal(t, spotifyhistory.ExecutionCompleted, status.State)
	require.EqualValues(t, 34, status.Committed)
	export.Reset()
	require.NoError(t, src.ExportPortableHistoryVersion(ctx, 1, &export, portable.Version4))
	restored, err = dst.RestorePortableHistory(ctx, 2, bytes.NewReader(export.Bytes()), portable.RestoreOptions{})
	require.NoError(t, err)
	require.EqualValues(t, 2, restored.Inserted)
	require.EqualValues(t, 32, restored.Replays)
}

func TestSpotifyExecutionExplicitReplaySurvivesPortableRestore(t *testing.T) {
	src, dst := planFixture(t), portableFixture(t)
	ctx := t.Context()
	scope, err := src.CreateSpotifyAccount(ctx, 1, "Generated scope")
	require.NoError(t, err)
	run := func(store *Sqlite, owner int32, plan spotifyhistory.Plan) spotifyhistory.Execution {
		plan = approveExecutionFixture(t, store, plan, owner)
		lease, err := store.ClaimSpotifyExecution(ctx, owner, plan.ID, plan.Revision)
		require.NoError(t, err)
		store.RunSpotifyExecution(ctx, plan.ID, lease)
		status, err := store.GetSpotifyExecution(ctx, owner, plan.ID)
		require.NoError(t, err)
		require.Equal(t, spotifyhistory.ExecutionCompleted, status.State)
		return status
	}
	original := offlineBatch(0, 1)
	first := run(src, 1, prepareSpotifyPlanFixture(t, src, 1, scope.ID, original))
	require.EqualValues(t, 1, first.Committed)
	changed := original + "\n"
	review := func(store *Sqlite, owner int32, raw string, action string) spotifyhistory.Plan {
		t.Helper()
		plan := prepareSpotifyPlanFixture(t, store, owner, scope.ID, raw)
		page, err := store.ListSpotifyPlanGroups(ctx, owner, plan.ID, 0)
		require.NoError(t, err)
		require.Len(t, page.Groups, 1)
		require.NotZero(t, page.Groups[0].Flags&spotifyhistory.ReviewPossibleReplay)
		decision := spotifyhistory.Decision{Revision: plan.Revision, Action: action}
		if action == "keep" {
			track := int64(1)
			decision.Track = &track
		}
		plan, err = store.DecideSpotifyPlanGroup(ctx, owner, plan.ID, page.Groups[0].ID, decision)
		require.NoError(t, err)
		if plan.Unresolved > 0 {
			decision.Revision = plan.Revision
			plan, err = store.DecideSpotifyPlanGroup(ctx, owner, plan.ID, page.Groups[0].ID, decision)
			require.NoError(t, err)
		}
		return plan
	}
	linked := run(src, 1, review(src, 1, changed, "replay"))
	require.Zero(t, linked.Committed)
	require.EqualValues(t, 1, linked.Replayed)
	var dump bytes.Buffer
	require.NoError(t, src.ExportPortableHistoryVersion(ctx, 1, &dump, portable.Version4))
	require.Contains(t, dump.String(), "spotify_replay_links")
	_, err = dst.RestorePortableHistory(ctx, 2, bytes.NewReader(dump.Bytes()), portable.RestoreOptions{})
	require.NoError(t, err)
	require.NoError(t, dst.Exec("UPDATE listens SET source='navidrome',provenance='user_confirmed'; UPDATE track_aliases SET alias='Corrected'"))
	retry := run(dst, 2, review(dst, 2, changed, "keep"))
	require.EqualValues(t, 1, retry.Replayed)
	require.Zero(t, retry.Committed)
	count, err := dst.Count("SELECT count(*) FROM listens WHERE user_id=2 AND source='navidrome'")
	require.NoError(t, err)
	require.Equal(t, 1, count)
	var export bytes.Buffer
	require.NoError(t, dst.ExportPortableHistoryVersion(ctx, 2, &export, portable.Version4))
	require.Contains(t, export.String(), "spotify_replay_links")
}

func TestSpotifyExecutionStalePartialRequiresReplacement(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	scope, err := s.CreateSpotifyAccount(ctx, 1, "Generated scope")
	require.NoError(t, err)
	raw := offlineBatch(0, 33)
	plan := approveExecutionFixture(t, s, prepareSpotifyPlanFixture(t, s, 1, scope.ID, raw), 1)
	lease, err := s.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
	require.NoError(t, err)
	_, err = s.commitSpotifyBatch(ctx, plan.ID, lease)
	require.NoError(t, err)
	var pendingOffline int64
	require.NoError(t, s.db.QueryRow("SELECT offline_second FROM spotify_plan_occurrences WHERE execution_outcome='pending'").Scan(&pendingOffline))
	require.NoError(t, s.Exec("INSERT INTO listens(track_id,user_id,listened_at,ingestion) VALUES(1,1,?,'listenbrainz')", pendingOffline))
	s.RunSpotifyExecution(ctx, plan.ID, lease)
	status, err := s.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Equal(t, spotifyhistory.ExecutionReviewRequired, status.State)
	require.EqualValues(t, 32, status.Committed)
	require.EqualValues(t, 1, status.Pending)
	require.NoError(t, s.RetireSpotifyExecution(ctx, 1, plan.ID, plan.Revision))
	_, err = s.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanStale)
	replacement := prepareSpotifyPlanFixture(t, s, 1, scope.ID, raw)
	require.NotEqual(t, plan.ID, replacement.ID)
	require.NotZero(t, replacement.Unresolved)
}

func TestSpotifyExecutionChangedEligibilityKeepsExactOccurrences(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	scope, err := s.CreateSpotifyAccount(ctx, 1, "Generated scope")
	require.NoError(t, err)
	older := strings.Trim(offlineBatch(0, 1), "[]")
	newer := strings.Replace(strings.Trim(offlineBatch(1, 2), "[]"), "1000,", "100,", 1)
	raw := "[" + older + "," + newer + "]"
	run := func(plan spotifyhistory.Plan) spotifyhistory.Execution {
		plan = approveExecutionFixture(t, s, plan, 1)
		lease, err := s.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
		require.NoError(t, err)
		s.RunSpotifyExecution(ctx, plan.ID, lease)
		status, err := s.GetSpotifyExecution(ctx, 1, plan.ID)
		require.NoError(t, err)
		require.Equal(t, spotifyhistory.ExecutionCompleted, status.State)
		return status
	}
	first := run(prepareSpotifyPlanPolicyFixture(t, s, 1, scope.ID, spotifyhistory.Policy{Mode: "minimum", MinimumMS: 500}, raw))
	require.EqualValues(t, 1, first.Committed)
	require.EqualValues(t, 1, first.Excluded)
	plan := prepareSpotifyPlanFixture(t, s, 1, scope.ID, raw)
	groups, err := s.ListSpotifyPlanGroups(ctx, 1, plan.ID, 0)
	require.NoError(t, err)
	for _, group := range groups.Groups {
		for i := 0; i < 2; i++ {
			track := int64(1)
			plan, err = s.DecideSpotifyPlanGroup(ctx, 1, plan.ID, group.ID, spotifyhistory.Decision{Revision: plan.Revision, Action: "keep", Track: &track})
			require.NoError(t, err)
		}
	}
	final := run(plan)
	require.EqualValues(t, 1, final.Committed)
	require.EqualValues(t, 1, final.Replayed)
	require.Zero(t, final.Excluded)
}

func TestSpotifyExecutionExcludedGroupNeedsNewPlan(t *testing.T) {
	s := portableFixture(t)
	ctx := t.Context()
	scope, err := s.CreateSpotifyAccount(ctx, 1, "Synthetic scope")
	require.NoError(t, err)
	first := strings.Replace(strings.Trim(spotifyPreviewRepeat, "[]"), "1000,", "30000,", 1)
	second := strings.NewReplacer(strings.Repeat("A", 22), strings.Repeat("B", 22),
		"Song", "Other", "00:00:00", "00:05:00").Replace(first)
	raw := "[" + first + "," + second + "]"
	policy := spotifyhistory.Policy{Mode: "minimum", MinimumMS: 30000}
	prepare := func() spotifyhistory.Plan {
		return prepareSpotifyPlanPolicyFixture(t, s, 1, scope.ID, policy, raw)
	}
	run := func(plan spotifyhistory.Plan, deferred string) spotifyhistory.Execution {
		page, err := s.ListSpotifyPlanGroups(ctx, 1, plan.ID, 0)
		require.NoError(t, err)
		require.Len(t, page.Groups, 2)
		for _, group := range page.Groups {
			action := "new_recording"
			if group.Title == "Other" {
				action = deferred
			} else if group.Flags&spotifyhistory.ReviewPossibleReplay != 0 {
				action = "replay"
			}
			plan, err = s.DecideSpotifyPlanGroup(ctx, 1, plan.ID, group.ID,
				spotifyhistory.Decision{Revision: plan.Revision, Action: action})
			require.NoError(t, err)
		}
		plan = approveExecutionFixture(t, s, plan, 1)
		lease, err := s.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
		require.NoError(t, err)
		s.RunSpotifyExecution(ctx, plan.ID, lease)
		status, err := s.GetSpotifyExecution(ctx, 1, plan.ID)
		require.NoError(t, err)
		require.Equal(t, spotifyhistory.ExecutionCompleted, status.State)
		return status
	}
	initial := prepare()
	_, err = s.ChallengeSpotifyPlan(ctx, 1, initial.ID, initial.Revision)
	require.Error(t, err)
	partial := run(initial, "exclude")
	require.EqualValues(t, 1, partial.Committed)
	require.EqualValues(t, 1, partial.Excluded)
	require.Zero(t, partial.Pending)
	next := prepare()
	require.NotEqual(t, initial.ID, next.ID)
	var unchanged int
	err = s.db.QueryRow(`SELECT count(*) FROM spotify_plan_occurrences a
		JOIN spotify_plan_groups ga ON ga.id=a.group_id
		JOIN spotify_plan_occurrences b USING(file_digest,ordinal,occurrence_id,portable_origin)
		JOIN spotify_plan_groups gb ON gb.id=b.group_id WHERE ga.plan=? AND gb.plan=?`,
		initial.ID, next.ID).Scan(&unchanged)
	require.NoError(t, err)
	require.Equal(t, 2, unchanged)
	final := run(next, "new_recording")
	require.EqualValues(t, 1, final.Committed)
	require.EqualValues(t, 1, final.Replayed)
}
