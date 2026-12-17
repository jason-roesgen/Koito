package sqlite

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/portable"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/stretchr/testify/require"
)

func planFixture(t testing.TB) *Sqlite {
	t.Helper()
	s := portableFixture(t)
	seedSpotifyPlanCatalog(t, s)
	return s
}

func seedSpotifyPlanCatalog(t testing.TB, s *Sqlite) {
	t.Helper()
	require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES(1);
		INSERT INTO artist_aliases VALUES(1,'Artist','fixture',1);
		INSERT INTO releases(id) VALUES(1);
		INSERT INTO release_aliases VALUES(1,'Studio','fixture',1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,180);
		INSERT INTO track_aliases VALUES(1,'Song','fixture',1);
		INSERT INTO artist_tracks VALUES(1,1,1)`))
}

func prepareSpotifyPlanFixture(t testing.TB, s *Sqlite, owner int32, account string, inputs ...string) spotifyhistory.Plan {
	t.Helper()
	return prepareSpotifyPlanPolicyFixture(t, s, owner, account, spotifyhistory.Policy{Mode: "completed"}, inputs...)
}

func prepareSpotifyPlanPolicyFixture(t testing.TB, s *Sqlite, owner int32, account string, policy spotifyhistory.Policy, inputs ...string) spotifyhistory.Plan {
	t.Helper()
	ctx := t.Context()
	var drafts spotifyhistory.Drafts
	id, err := drafts.Start(owner, account, policy)
	require.NoError(t, err)
	defer drafts.Delete(owner, id)
	for _, input := range inputs {
		_, err = drafts.Upload(ctx, owner, id, strings.NewReader(input))
		require.NoError(t, err)
	}
	var plan spotifyhistory.Plan
	err = drafts.Review(ctx, owner, id, func(ctx context.Context, scope string, policy spotifyhistory.Policy, files []spotifyhistory.FileReceipt, records spotifyhistory.Observations) error {
		plan, err = s.PrepareSpotifyPlan(ctx, owner, scope, policy, files, records, func(spotifyhistory.Progress) error { return nil })
		return err
	})
	require.NoError(t, err)
	return plan
}

func TestSpotifyPlanReviewConfirmAndRestart(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	account, err := s.CreateSpotifyAccount(ctx, 1, "Test archive")
	require.NoError(t, err)
	double := "[" + strings.TrimSpace(spotifyPreviewRepeat)[1:len(strings.TrimSpace(spotifyPreviewRepeat))-1] + "," +
		strings.TrimSpace(spotifyPreviewRepeat)[1:len(strings.TrimSpace(spotifyPreviewRepeat))-1] + "]"
	plan := prepareSpotifyPlanFixture(t, s, 1, account.ID, double)
	require.EqualValues(t, 2, plan.Unresolved)
	require.EqualValues(t, 1, plan.Revision)
	retried := prepareSpotifyPlanFixture(t, s, 1, account.ID, double)
	require.Equal(t, plan.ID, retried.ID)

	_, err = s.ChallengeSpotifyPlan(ctx, 1, plan.ID, plan.Revision)
	require.Error(t, err)
	_, err = s.GetSpotifyPlan(ctx, 2, plan.ID)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanUnavailable)
	_, err = s.ListSpotifyPlanFiles(ctx, 2, plan.ID)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanUnavailable)
	page, err := s.ListSpotifyPlanGroups(ctx, 1, plan.ID, 0)
	require.NoError(t, err)
	require.Len(t, page.Groups, 1)
	g := page.Groups[0]
	require.NotZero(t, g.Flags&spotifyhistory.ReviewOccurrence)
	require.EqualValues(t, 2, g.Observations)
	_, err = s.DecideSpotifyPlanGroup(ctx, 1, plan.ID, g.ID, spotifyhistory.Decision{Revision: 1, Action: "replay"})
	require.ErrorIs(t, err, spotifyhistory.ErrPlanDecision)
	plan, err = s.DecideSpotifyPlanGroup(ctx, 1, plan.ID, g.ID, spotifyhistory.Decision{Revision: 1, Action: "keep", Track: g.SuggestedTrack})
	require.NoError(t, err)
	require.Zero(t, plan.Unresolved)
	require.EqualValues(t, 2, plan.Keep)
	require.EqualValues(t, 2, plan.Revision)

	now := time.Now()
	old, err := s.challengeSpotifyPlan(ctx, 1, plan.ID, 2, now.Add(-6*time.Minute))
	require.NoError(t, err)
	_, err = s.ConfirmSpotifyPlan(ctx, 1, plan.ID, old)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanConflict)
	confirmation, err := s.ChallengeSpotifyPlan(ctx, 1, plan.ID, 2)
	require.NoError(t, err)
	_, err = s.ConfirmSpotifyPlan(ctx, 2, plan.ID, confirmation)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanUnavailable)
	invalid := confirmation
	invalid.Token = "substituted"
	_, err = s.ConfirmSpotifyPlan(ctx, 1, plan.ID, invalid)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanConflict)

	var both sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		both.Go(func() {
			_, err := s.ConfirmSpotifyPlan(ctx, 1, plan.ID, confirmation)
			results <- err
		})
	}
	both.Wait()
	close(results)
	var approvals int
	for err := range results {
		if err == nil {
			approvals++
		} else {
			require.ErrorIs(t, err, spotifyhistory.ErrPlanConflict)
		}
	}
	require.Equal(t, 1, approvals)
	require.Error(t, s.DeleteSpotifyPlan(ctx, 1, plan.ID))

	var seq int
	var name, path string
	require.NoError(t, s.db.QueryRow("PRAGMA database_list").Scan(&seq, &name, &path))
	require.NoError(t, s.db.Close())
	reopened := &Sqlite{db: eventDatabase(t, path)}
	persisted, err := reopened.GetSpotifyPlan(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.True(t, persisted.Approved)
	require.EqualValues(t, 2, persisted.Keep)
	files, err := reopened.ListSpotifyPlanFiles(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Len(t, files, 1)
	rows, err := reopened.db.Query("SELECT file_digest,ordinal,occurrence_id,portable_origin,candidate,evidence FROM spotify_plan_occurrences ORDER BY ordinal")
	require.NoError(t, err)
	defer rows.Close()
	var keys, origins []string
	for rows.Next() {
		var digest, token, origin, candidate, evidence string
		var ordinal int64
		require.NoError(t, rows.Scan(&digest, &ordinal, &token, &origin, &candidate, &evidence))
		require.Equal(t, files[0].Digest, digest)
		expectedToken, expectedOrigin := spotifyhistory.PlannedOccurrenceIdentity(account.ID, digest, ordinal)
		require.Equal(t, expectedToken, token)
		require.Equal(t, expectedOrigin, origin)
		key := candidate + ":" + token + ":" + evidence
		require.True(t, spotifyhistory.ScopedOccurrence(spotifyhistory.AccountPrefix+account.ID, key))
		keys = append(keys, key)
		origins = append(origins, origin)
	}
	require.NoError(t, rows.Err())
	require.Len(t, keys, 2)
	require.NotEqual(t, keys[0], keys[1])
	require.NotEqual(t, origins[0], origins[1])
	n, err := reopened.Count("SELECT count(*) FROM listens")
	require.NoError(t, err)
	require.Zero(t, n)
	n, err = reopened.Count("SELECT count(*) FROM tracks")
	require.NoError(t, err)
	require.Equal(t, 1, n)

	// Materialize one synthetic fixture event to exercise the planned identity
	// against portable v3. The application has no execution endpoint.
	require.NoError(t, reopened.Exec(`INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos,measured_ms,ingestion,
		replay_namespace,external_key,portable_origin,portable_event)
		SELECT 1,1,second,nanos,measured_ms,'spotify_import',?,?,?,1 FROM spotify_plan_occurrences WHERE ordinal=1`,
		spotifyhistory.AccountPrefix+account.ID, keys[0], origins[0]))
	var dump bytes.Buffer
	require.NoError(t, reopened.ExportPortableHistoryVersion(ctx, 1, &dump, portable.Version3))
	dst := portableFixture(t)
	summary, err := dst.RestorePortableHistory(ctx, 2, bytes.NewReader(dump.Bytes()), portable.RestoreOptions{})
	require.NoError(t, err)
	require.EqualValues(t, 1, summary.Inserted)
	preview, err := dst.PreviewSpotifyHistory(ctx, 2, account.ID, spotifyhistory.Policy{Mode: "completed"}, spotifyFiles(spotifyPreviewRepeat), func(spotifyhistory.Progress) error { return nil })
	require.NoError(t, err)
	require.EqualValues(t, 1, preview.Recognized)
}

func TestSpotifyPlanStalenessAndCleanup(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	account, err := s.CreateSpotifyAccount(ctx, 1, "Fixture")
	require.NoError(t, err)
	plan := prepareSpotifyPlanFixture(t, s, 1, account.ID, spotifyPreviewRepeat)
	require.EqualValues(t, 1, plan.Keep)
	token, err := s.ChallengeSpotifyPlan(ctx, 1, plan.ID, plan.Revision)
	require.NoError(t, err)
	require.NoError(t, s.Exec("INSERT INTO listens(track_id,user_id,listened_at) VALUES(1,2,1)"))
	still, err := s.GetSpotifyPlan(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.False(t, still.Stale)
	require.NoError(t, s.Exec("INSERT INTO listens(track_id,user_id,listened_at) VALUES(1,1,2000000000)"))
	still, err = s.GetSpotifyPlan(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.False(t, still.Stale)

	require.NoError(t, s.Exec("UPDATE track_aliases SET alias='Corrected'"))
	_, err = s.ConfirmSpotifyPlan(ctx, 1, plan.ID, token)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanStale)
	require.NoError(t, s.Exec("UPDATE spotify_import_plans SET expires_at=0 WHERE id=?", plan.ID))
	ids, err := s.ListSpotifyPlans(ctx, 1)
	require.NoError(t, err)
	require.Empty(t, ids)
	for _, table := range []string{"spotify_plan_files", "spotify_plan_groups", "spotify_plan_occurrences"} {
		n, err := s.Count("SELECT count(*) FROM " + table)
		require.NoError(t, err)
		require.Zero(t, n)
	}
}

func TestSpotifyPlanExactManifestRetryAcrossFileOrder(t *testing.T) {
	s := planFixture(t)
	account, err := s.CreateSpotifyAccount(t.Context(), 1, "Fixture")
	require.NoError(t, err)
	other := strings.Replace(spotifyPreviewRepeat, ".101Z", ".102Z", 1)
	first := prepareSpotifyPlanFixture(t, s, 1, account.ID, spotifyPreviewRepeat, other)
	second := prepareSpotifyPlanFixture(t, s, 1, account.ID, other, spotifyPreviewRepeat)
	require.Equal(t, first.ID, second.ID)
	require.EqualValues(t, 2, second.Keep)
	files, err := s.ListSpotifyPlanFiles(t.Context(), 1, second.ID)
	require.NoError(t, err)
	require.Len(t, files, 2)
}
