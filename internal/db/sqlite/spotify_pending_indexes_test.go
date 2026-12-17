package sqlite

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gabehf/koito/internal/portable"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestSpotifyPendingIndexUpgradeAndBackupRecovery(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	live := eventDatabase(t, filepath.Join(dir, "live.sqlite"))
	require.NoError(t, goose.UpTo(live, ".", 17))
	s := &Sqlite{db: live}
	require.NoError(t, s.Exec("INSERT INTO users(id,username,password) VALUES (1,'fixture','fixture')"))
	seedSpotifyPlanCatalog(t, s)
	scope, err := s.CreateSpotifyAccount(ctx, 1, "Fixture account")
	require.NoError(t, err)
	plan := approveExecutionFixture(t, s, prepareSpotifyPlanFixture(t, s, 1, scope.ID, offlineBatch(0, 65)), 1)
	lease, err := s.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
	require.NoError(t, err)
	_, err = s.commitSpotifyBatch(ctx, plan.ID, lease)
	require.NoError(t, err)
	require.NoError(t, s.CancelSpotifyExecution(ctx, 1, plan.ID, plan.Revision))
	done, err := s.commitSpotifyBatch(ctx, plan.ID, lease)
	require.NoError(t, err)
	require.True(t, done)
	paused, err := s.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Equal(t, spotifyhistory.ExecutionPaused, paused.State)
	require.EqualValues(t, 32, paused.Committed)

	backup := filepath.Join(dir, "backup.sqlite")
	require.NoError(t, s.Exec("VACUUM INTO ?", backup))
	export := func(store *Sqlite) []byte {
		t.Helper()
		var buffer bytes.Buffer
		require.NoError(t, store.ExportPortableHistoryVersion(ctx, 1, &buffer, portable.Version4))
		return buffer.Bytes()
	}
	partial := export(s)

	require.NoError(t, goose.UpTo(live, ".", 18))
	require.NoError(t, goose.UpTo(live, ".", 18))
	actual, err := s.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Equal(t, paused, actual)
	require.Equal(t, partial, export(s))
	verifyEventIntegrity(t, live)
	require.Error(t, goose.DownTo(live, ".", 17))

	recovered := &Sqlite{db: eventDatabase(t, backup)}
	version, err := goose.GetDBVersion(recovered.db)
	require.NoError(t, err)
	require.EqualValues(t, 17, version)
	actual, err = recovered.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Equal(t, paused, actual)
	require.Equal(t, partial, export(recovered))
	verifyEventIntegrity(t, recovered.db)

	for _, store := range []*Sqlite{s, recovered} {
		newLease, err := store.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
		require.NoError(t, err)
		store.RunSpotifyExecution(ctx, plan.ID, newLease)
		actual, err := store.GetSpotifyExecution(ctx, 1, plan.ID)
		require.NoError(t, err)
		require.Equal(t, spotifyhistory.ExecutionCompleted, actual.State)
		require.EqualValues(t, 65, actual.Committed)
		verifyEventIntegrity(t, store.db)
	}
	require.Equal(t, export(s), export(recovered))
}

func TestSpotifyPendingEvidenceSeekParity(t *testing.T) {
	s := planFixture(t)
	scope, err := s.CreateSpotifyAccount(t.Context(), 1, "Fixture scope")
	require.NoError(t, err)
	require.NoError(t, s.Exec("INSERT INTO tracks(id,release_id) VALUES(2,1)"))
	plan := prepareSpotifyPlanFixture(t, s, 1, scope.ID, offlineBatch(0, 1))
	var second, offline int64
	var occurrence, origin, evidence string
	require.NoError(t, s.db.QueryRow(`SELECT second,offline_second,occurrence_id,portable_origin,evidence
        FROM spotify_plan_occurrences`).Scan(&second, &offline, &occurrence, &origin, &evidence))
	replayKey := strings.Repeat("a", 64) + ":" + strings.Repeat("b", 32) + ":" + strings.Repeat("c", 64)
	occurrenceKey := strings.Repeat("a", 64) + ":" + occurrence + ":" + strings.Repeat("c", 64)
	require.NoError(t, s.Exec("UPDATE spotify_plan_occurrences SET possible_replay_key=?", replayKey))
	scoped := spotifyhistory.AccountPrefix + scope.ID
	other := spotifyhistory.AccountPrefix + strings.Repeat("d", 32)

	cases := []struct {
		name, ingestion, namespace string
		track, owner, second       int64
		externalKey, origin        any
		stale                      bool
	}{
		{"selected time", "listenbrainz", "legacy", 1, 1, second, nil, nil, true},
		{"selected offline", "listenbrainz", "legacy", 1, 1, offline, nil, nil, true},
		{"unrelated recording", "listenbrainz", "legacy", 2, 1, second, nil, nil, false},
		{"unrelated owner", "listenbrainz", "legacy", 1, 2, second, nil, nil, false},
		{"legacy time", "spotify_import", "legacy", 2, 1, second, nil, nil, true},
		{"legacy evidence", "spotify_import", "spotify:extended:v1", 2, 1, second + 1, evidence, nil, true},
		{"same scope, other track at exported time", "spotify_import", scoped, 2, 1, second, replayKey + "x", nil, true},
		{"other scope, selected track at exported time", "spotify_import", other, 1, 1, second, replayKey + "x", nil, true},
		{"other scope, unrelated track at exported time", "spotify_import", other, 2, 1, second, replayKey + "x", nil, false},
		{"scoped replay key", "spotify_import", scoped, 2, 1, second + 1, replayKey, nil, true},
		{"scoped occurrence", "spotify_import", scoped, 2, 1, second + 1, occurrenceKey, nil, true},
		{"scoped origin", "spotify_import", scoped, 2, 1, second + 1, replayKey + "x", origin, true},
		{"other scope", "spotify_import", other, 2, 1, second + 1, occurrenceKey, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := s.db.BeginTx(t.Context(), nil)
			require.NoError(t, err)
			defer tx.Rollback()
			check := func() {
				t.Helper()
				var stale bool
				require.NoError(t, tx.QueryRow("SELECT history_stale FROM spotify_import_plans WHERE id=?", plan.ID).Scan(&stale))
				require.Equal(t, tc.stale, stale)
			}
			result, err := tx.Exec(`INSERT INTO listens(track_id,user_id,listened_at,ingestion,replay_namespace,external_key,
                    portable_origin,portable_event) VALUES(?,?,?,?,?,?,coalesce(?,lower(hex(randomblob(16)))),1)`,
				tc.track, tc.owner, tc.second, tc.ingestion, tc.namespace, tc.externalKey, tc.origin)
			require.NoError(t, err)
			check()
			id, err := result.LastInsertId()
			require.NoError(t, err)
			// Moving the event away still invalidates through the OLD evidence.
			_, err = tx.Exec("UPDATE spotify_import_plans SET history_stale=0;")
			require.NoError(t, err)
			_, err = tx.Exec("UPDATE listens SET track_id=2,listened_at=listened_at+100 WHERE event_id=?", id)
			require.NoError(t, err)
			check()
			// Moving it back checks the NEW evidence. Then verify DELETE separately.
			_, err = tx.Exec("UPDATE spotify_import_plans SET history_stale=0")
			require.NoError(t, err)
			_, err = tx.Exec("UPDATE listens SET track_id=?,listened_at=? WHERE event_id=?", tc.track, tc.second, id)
			require.NoError(t, err)
			check()
			_, err = tx.Exec("UPDATE spotify_import_plans SET history_stale=0")
			require.NoError(t, err)
			_, err = tx.Exec("DELETE FROM listens WHERE event_id=?", id)
			require.NoError(t, err)
			check()
		})
	}
	require.NoError(t, s.Exec("DELETE FROM tracks WHERE id=1"))
	var catalogStale bool
	require.NoError(t, s.db.QueryRow("SELECT catalog_stale FROM spotify_import_plans WHERE id=?", plan.ID).Scan(&catalogStale))
	require.True(t, catalogStale)
}
