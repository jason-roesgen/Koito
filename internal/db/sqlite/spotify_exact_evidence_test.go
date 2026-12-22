package sqlite

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gabehf/koito/internal/portable"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/stretchr/testify/require"
)

func TestSpotifyExecutionExactImmutableEvidence(t *testing.T) {
	for _, tc := range []struct {
		name                              string
		old, offline, altered, alteredKey bool
		accepts                           bool
	}{
		{name: "exact corrected destination", offline: true, accepts: true},
		{name: "contradictory offline instant", offline: true, altered: true},
		{name: "contradictory fingerprint", offline: true, alteredKey: true},
		{name: "older portable with known precision", old: true, accepts: true},
		{name: "older portable missing validated offline evidence", old: true, offline: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := planFixture(t)
			ctx := t.Context()
			account, err := s.CreateSpotifyAccount(ctx, 1, "fixture")
			require.NoError(t, err)
			raw := offlineSample("")
			if tc.offline {
				raw = offlineBatch(0, 1)
			}
			var ev spotifyhistory.Event
			require.NoError(t, spotifyhistory.ReadFile(ctx, strings.NewReader(raw), func(e spotifyhistory.Event) error { ev = e; return nil }))
			var stored any
			if !tc.old {
				evidence := ev.TimestampEvidence
				if tc.altered {
					var other spotifyhistory.Event
					require.NoError(t, spotifyhistory.ReadFile(ctx, strings.NewReader(offlineBatch(1, 2)), func(e spotifyhistory.Event) error { other = e; return nil }))
					evidence = other.TimestampEvidence
				}
				data, err := json.Marshal(evidence)
				require.NoError(t, err)
				stored = string(data)
			}
			file := spotifyTokenHash(raw)
			token, origin := spotifyhistory.PlannedOccurrenceIdentity(account.ID, file, 1)
			namespace := spotifyhistory.AccountPrefix + account.ID
			key := ev.ReplayCandidate() + ":" + token + ":" + ev.Fingerprint()
			storedKey := key
			if tc.alteredKey {
				storedKey = key[:98] + strings.Repeat("f", 64)
			}
			require.NoError(t, s.Exec(`INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos,ingestion,measured_ms,replay_namespace,external_key,portable_origin,portable_event,spotify_timestamp_evidence)
       VALUES(1,1,?,0,'spotify_import',?,?,?,?,1,?)`, ev.Time.Unix(), ev.MeasuredMS, namespace, storedKey, origin, stored))
			require.NoError(t, s.Exec("UPDATE listens SET source='navidrome',provenance='user_confirmed'; UPDATE track_aliases SET alias='Corrected'"))
			if tc.old {
				var dump bytes.Buffer
				require.NoError(t, s.ExportPortableHistoryVersion(ctx, 1, &dump, portable.Version3))
				s = portableFixture(t)
				_, err = s.RestorePortableHistory(ctx, 1, bytes.NewReader(dump.Bytes()), portable.RestoreOptions{})
				require.NoError(t, err)
			}
			plan := prepareSpotifyPlanFixture(t, s, 1, account.ID, raw)
			groups, err := s.ListSpotifyPlanGroups(ctx, 1, plan.ID, 0)
			require.NoError(t, err)
			require.Len(t, groups.Groups, 1)
			track := int64(1)
			for i := 0; i < 2 && plan.Unresolved != 0; i++ {
				plan, err = s.DecideSpotifyPlanGroup(ctx, 1, plan.ID, groups.Groups[0].ID, spotifyhistory.Decision{Revision: plan.Revision, Action: "keep", Track: &track})
				require.NoError(t, err)
			}
			plan = approveExecutionFixture(t, s, plan, 1)
			lease, err := s.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
			require.NoError(t, err)
			s.RunSpotifyExecution(ctx, plan.ID, lease)
			result, err := s.GetSpotifyExecution(ctx, 1, plan.ID)
			require.NoError(t, err)
			if tc.accepts {
				require.Equal(t, spotifyhistory.ExecutionCompleted, result.State)
				require.EqualValues(t, 1, result.Replayed)
			} else {
				require.Equal(t, spotifyhistory.ExecutionReviewRequired, result.State)
				require.EqualValues(t, 1, result.Pending)
				require.Zero(t, result.Replayed)
			}
			count, err := s.Count("SELECT count(*) FROM listens WHERE source='navidrome'")
			require.NoError(t, err)
			require.Equal(t, 1, count)
		})
	}
}
