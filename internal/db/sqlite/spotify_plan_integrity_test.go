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

func TestSpotifySelectedTargetReopensOverlapReview(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	account, err := s.CreateSpotifyAccount(ctx, 1, "Fixture")
	require.NoError(t, err)
	require.NoError(t, s.Exec(`INSERT INTO tracks(id,release_id) VALUES(2,1),(3,1);
		INSERT INTO track_aliases VALUES(2,'Song','fixture',1),(3,'Separate Song','fixture',1);
		INSERT INTO artist_tracks VALUES(1,2,1),(1,3,1);
		INSERT INTO listens(track_id,user_id,listened_at,ingestion) VALUES(1,1,1577836800,'listenbrainz')`))
	separate := strings.NewReplacer("AAAAAAAAAAAAAAAAAAAAAA", "BBBBBBBBBBBBBBBBBBBBBB", "Song", "Separate Song", ".101Z", ".102Z").Replace(spotifyPreviewRepeat)
	plan := prepareSpotifyPlanFixture(t, s, 1, account.ID, spotifyPreviewRepeat, separate)
	groups, err := s.ListSpotifyPlanGroups(ctx, 1, plan.ID, 0)
	require.NoError(t, err)
	require.Len(t, groups.Groups, 2)
	require.Equal(t, "keep", groups.Groups[1].Decision)
	group := groups.Groups[0]
	require.Zero(t, group.Flags&spotifyhistory.ReviewOverlap)
	track := int64(1)
	choose := func(plan spotifyhistory.Plan, track *int64) spotifyhistory.Plan {
		next, err := s.DecideSpotifyPlanGroup(ctx, 1, plan.ID, group.ID, spotifyhistory.Decision{Revision: plan.Revision, Action: "keep", Track: track})
		require.NoError(t, err)
		return next
	}
	pending := choose(plan, &track)
	require.EqualValues(t, 1, pending.Unresolved)
	require.EqualValues(t, 1, pending.Keep)
	groups, err = s.ListSpotifyPlanGroups(ctx, 1, plan.ID, 0)
	require.NoError(t, err)
	require.NotZero(t, groups.Groups[0].TargetFlags&spotifyhistory.ReviewOverlap)
	require.EqualValues(t, track, *groups.Groups[0].SelectedTrack)
	_, err = s.ChallengeSpotifyPlan(ctx, 1, plan.ID, pending.Revision)
	require.Error(t, err)
	accepted := choose(pending, &track)
	require.EqualValues(t, 2, accepted.Keep)
	token, err := s.ChallengeSpotifyPlan(ctx, 1, plan.ID, accepted.Revision)
	require.NoError(t, err)
	alternate := int64(2)
	revised := choose(accepted, &alternate)
	require.EqualValues(t, 2, revised.Keep)
	_, err = s.ConfirmSpotifyPlan(ctx, 1, plan.ID, token)
	require.Error(t, err)
	pending = choose(revised, &track)
	require.EqualValues(t, 1, pending.Unresolved)
	for _, item := range []struct {
		table string
		count int
	}{{"listens", 1}, {"tracks", 3}} {
		count, err := s.Count("SELECT count(*) FROM " + item.table)
		require.NoError(t, err)
		require.Equal(t, item.count, count)
	}
	accepted = choose(pending, &track)
	token, err = s.ChallengeSpotifyPlan(ctx, 1, plan.ID, accepted.Revision)
	require.NoError(t, err)
	require.NoError(t, s.Exec("INSERT INTO listens(track_id,user_id,listened_at,ingestion) VALUES(3,1,1577836800,'listenbrainz')"))
	_, err = s.ConfirmSpotifyPlan(ctx, 1, plan.ID, token)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanStale)
}

func TestSpotifyPrecisionChangesAcrossPortableRestore(t *testing.T) {
	for _, tt := range []struct {
		name, original, revised string
		nanos                   any
	}{
		{"fractional to whole", " .101Z", " Z", int32(101000000)},
		{"whole to fractional", " Z", " .101Z", int32(0)},
		{"unknown to explicit", " Z", " .101Z", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src, dst := planFixture(t), portableFixture(t)
			ctx := t.Context()
			scope, err := src.CreateSpotifyAccount(ctx, 1, "Fixture")
			require.NoError(t, err)
			eventJSON := strings.Replace(spotifyPreviewRepeat, ".101Z", strings.TrimSpace(tt.original), 1)
			var ev spotifyhistory.Event
			require.NoError(t, spotifyhistory.ReadFile(ctx, strings.NewReader(eventJSON), func(e spotifyhistory.Event) error { ev = e; return nil }))
			token, origin := spotifyhistory.PlannedOccurrenceIdentity(scope.ID, strings.Repeat("1", 64), 1)
			key := ev.ReplayCandidate() + ":" + token + ":" + ev.Fingerprint()
			require.NoError(t, src.Exec(`INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos,ingestion,measured_ms,replay_namespace,external_key,portable_origin,portable_event)
				VALUES(1,1,?,?, 'spotify_import',1000,?,?,?,1)`, ev.Time.Unix(), tt.nanos, spotifyhistory.AccountPrefix+scope.ID, key, origin))
			var dump bytes.Buffer
			require.NoError(t, src.ExportPortableHistoryVersion(ctx, 1, &dump, portable.Version3))
			_, err = dst.RestorePortableHistory(ctx, 2, bytes.NewReader(dump.Bytes()), portable.RestoreOptions{})
			require.NoError(t, err)
			require.NoError(t, dst.Exec(`UPDATE listens SET source='navidrome',provenance='user_confirmed'; UPDATE track_aliases SET alias='Corrected'`))
			plan := prepareSpotifyPlanFixture(t, dst, 2, scope.ID, strings.Replace(spotifyPreviewRepeat, ".101Z", strings.TrimSpace(tt.revised), 1))
			require.EqualValues(t, 1, plan.Unresolved)
			require.Zero(t, plan.Keep)
			if tt.nanos != nil {
				exact := prepareSpotifyPlanFixture(t, dst, 2, scope.ID, eventJSON)
				require.EqualValues(t, 1, exact.Report.Recognized)
				require.EqualValues(t, 1, exact.Unresolved)
				retry := prepareSpotifyPlanFixture(t, dst, 2, scope.ID, eventJSON)
				require.Equal(t, exact.ID, retry.ID)
			}
			// The explicit fractional case remains distinct from a second
			// nonzero, precisely recorded fractional event.
			if tt.name == "fractional to whole" {
				require.NoError(t, dst.Exec("UPDATE track_aliases SET alias='Song'"))
				different := prepareSpotifyPlanFixture(t, dst, 2, scope.ID, strings.Replace(spotifyPreviewRepeat, ".101Z", ".302Z", 1))
				require.EqualValues(t, 1, different.Keep)
			}
		})
	}
}

func TestSpotifyApprovedPlanAbandonAndReplace(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	scope, err := s.CreateSpotifyAccount(ctx, 1, "Fixture")
	require.NoError(t, err)
	plan := prepareSpotifyPlanFixture(t, s, 1, scope.ID, spotifyPreviewRepeat)
	token, err := s.ChallengeSpotifyPlan(ctx, 1, plan.ID, plan.Revision)
	require.NoError(t, err)
	// A normal new-track scrobble, including unrelated catalog inserts.
	require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES(2);
		INSERT INTO artist_aliases VALUES(2,'Unrelated artist','fixture',1);
		INSERT INTO releases(id) VALUES(2); INSERT INTO release_aliases VALUES(2,'Other album','fixture',1);
		INSERT INTO tracks(id,release_id) VALUES(2,2); INSERT INTO track_aliases VALUES(2,'Unrelated song','fixture',1);
		INSERT INTO artist_tracks VALUES(2,2,1); INSERT INTO listens(track_id,user_id,listened_at,ingestion) VALUES(2,1,1577836900,'listenbrainz')`))
	approved, err := s.ConfirmSpotifyPlan(ctx, 1, plan.ID, token)
	require.NoError(t, err)
	require.False(t, approved.Stale)
	retry := prepareSpotifyPlanFixture(t, s, 1, scope.ID, spotifyPreviewRepeat)
	require.Equal(t, approved.ID, retry.ID)
	// An actual new matching recording makes the prior approval stale.
	require.NoError(t, s.Exec(`INSERT INTO tracks(id,release_id) VALUES(3,1); INSERT INTO track_aliases VALUES(3,'Song','fixture',1); INSERT INTO artist_tracks VALUES(1,3,1)`))
	stale, err := s.GetSpotifyPlan(ctx, 1, approved.ID)
	require.NoError(t, err)
	require.True(t, stale.Stale)
	require.Error(t, s.AbandonSpotifyPlan(ctx, 2, plan.ID, plan.Revision))
	require.Error(t, s.AbandonSpotifyPlan(ctx, 1, plan.ID, plan.Revision+1))
	require.NoError(t, s.AbandonSpotifyPlan(ctx, 1, plan.ID, plan.Revision))
	_, err = s.GetSpotifyPlan(ctx, 1, plan.ID)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanUnavailable)
	_, err = s.ConfirmSpotifyPlan(ctx, 1, plan.ID, token)
	require.Error(t, err)
	replacement := prepareSpotifyPlanFixture(t, s, 1, scope.ID, spotifyPreviewRepeat)
	require.NotEqual(t, plan.ID, replacement.ID)
	require.EqualValues(t, 1, replacement.Unresolved)
	groups, err := s.ListSpotifyPlanGroups(ctx, 1, replacement.ID, 0)
	require.NoError(t, err)
	track := int64(1)
	reviewed, err := s.DecideSpotifyPlanGroup(ctx, 1, replacement.ID, groups.Groups[0].ID, spotifyhistory.Decision{Revision: 1, Action: "keep", Track: &track})
	require.NoError(t, err)
	token, err = s.ChallengeSpotifyPlan(ctx, 1, replacement.ID, reviewed.Revision)
	require.NoError(t, err)
	approved, err = s.ConfirmSpotifyPlan(ctx, 1, replacement.ID, token)
	require.NoError(t, err)
	require.True(t, approved.Approved)
	n, err := s.Count("SELECT count(*) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 1, n)
}

func TestSpotifyAbandonDoesNotRaceAheadOfConfirmation(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	scope, err := s.CreateSpotifyAccount(ctx, 1, "Fixture")
	require.NoError(t, err)
	plan := prepareSpotifyPlanFixture(t, s, 1, scope.ID, spotifyPreviewRepeat)
	token, err := s.ChallengeSpotifyPlan(ctx, 1, plan.ID, plan.Revision)
	require.NoError(t, err)
	var work sync.WaitGroup
	var confirmErr, abandonErr error
	work.Go(func() { _, confirmErr = s.ConfirmSpotifyPlan(ctx, 1, plan.ID, token) })
	work.Go(func() { abandonErr = s.AbandonSpotifyPlan(ctx, 1, plan.ID, plan.Revision) })
	work.Wait()
	if abandonErr == nil {
		_, err = s.GetSpotifyPlan(ctx, 1, plan.ID)
		require.ErrorIs(t, err, spotifyhistory.ErrPlanUnavailable)
	} else {
		require.NoError(t, confirmErr)
		current, err := s.GetSpotifyPlan(ctx, 1, plan.ID)
		require.NoError(t, err)
		require.True(t, current.Approved)
	}
}

func TestSpotifyManualTargetReopensRelatedRecording(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	account, err := s.CreateSpotifyAccount(ctx, 1, "Fixture")
	require.NoError(t, err)
	other := strings.NewReplacer("AAAAAAAAAAAAAAAAAAAAAA", "BBBBBBBBBBBBBBBBBBBBBB", "Song", "Other Song", ".101Z", ".102Z").Replace(spotifyPreviewRepeat)
	plan := prepareSpotifyPlanFixture(t, s, 1, account.ID, spotifyPreviewRepeat, other)
	require.EqualValues(t, 1, plan.Keep)
	groups, err := s.ListSpotifyPlanGroups(ctx, 1, plan.ID, 0)
	require.NoError(t, err)
	require.Len(t, groups.Groups, 2)
	require.Equal(t, "Other Song", groups.Groups[0].Title)
	track := int64(1)
	plan, err = s.DecideSpotifyPlanGroup(ctx, 1, plan.ID, groups.Groups[0].ID, spotifyhistory.Decision{Revision: plan.Revision, Action: "keep", Track: &track})
	require.NoError(t, err)
	require.EqualValues(t, 2, plan.Unresolved)
	require.Zero(t, plan.Keep)
	for _, group := range groups.Groups {
		plan, err = s.DecideSpotifyPlanGroup(ctx, 1, plan.ID, group.ID, spotifyhistory.Decision{Revision: plan.Revision, Action: "keep", Track: &track})
		require.NoError(t, err)
	}
	require.EqualValues(t, 2, plan.Keep)
	require.Zero(t, plan.Unresolved)
}
