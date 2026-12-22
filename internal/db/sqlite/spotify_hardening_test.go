package sqlite

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestSpotifyExecutionIgnoresUnrelatedScrobbles(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	require.NoError(t, s.Exec("INSERT INTO tracks(id,release_id) VALUES(2,1)"))
	scope, err := s.CreateSpotifyAccount(ctx, 1, "fixture")
	require.NoError(t, err)
	plan := approveExecutionFixture(t, s, prepareSpotifyPlanFixture(t, s, 1, scope.ID, offlineBatch(0, 33)), 1)
	lease, err := s.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
	require.NoError(t, err)
	_, err = s.commitSpotifyBatch(ctx, plan.ID, lease)
	require.NoError(t, err)
	var offline, second, completed int64
	require.NoError(t, s.db.QueryRow("SELECT offline_second,second FROM spotify_plan_occurrences WHERE execution_outcome='pending'").Scan(&offline, &second))
	require.NoError(t, s.db.QueryRow("SELECT min(offline_second) FROM spotify_plan_occurrences WHERE execution_outcome='committed'").Scan(&completed))
	require.NoError(t, s.Exec("INSERT INTO listens(track_id,user_id,listened_at,ingestion) VALUES(2,1,?,'listenbrainz'),(2,1,?,'listenbrainz'),(1,2,?,'listenbrainz'),(1,1,?,'listenbrainz')", offline, second, offline, completed))
	s.RunSpotifyExecution(ctx, plan.ID, lease)
	result, err := s.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Equal(t, spotifyhistory.ExecutionCompleted, result.State)
	require.EqualValues(t, 33, result.Committed)
	require.NoError(t, s.Exec("UPDATE tracks SET duration=180 WHERE id=1"))
	require.NoError(t, s.Exec("INSERT INTO listens(track_id,user_id,listened_at,ingestion) VALUES(1,1,?,'listenbrainz')", offline))
	for _, col := range []string{"history_stale", "catalog_stale"} {
		value, err := s.Count("SELECT "+col+" FROM spotify_import_plans WHERE id=?", plan.ID)
		require.NoError(t, err)
		require.Zero(t, value)
	}
}

func BenchmarkSpotifyRetiredInvalidation(b *testing.B) {
	for _, version := range []int64{16, 17} {
		b.Run(fmt.Sprintf("migration_%d", version), func(b *testing.B) {
			b.StopTimer()
			db := eventDatabase(b, filepath.Join(b.TempDir(), "bench.db"))
			require.NoError(b, goose.UpTo(db, ".", version))
			_, err := db.Exec(`INSERT INTO users(id,username,password) VALUES(1,'bench','test');
       INSERT INTO releases(id) VALUES(1); INSERT INTO tracks(id,release_id) VALUES(1,1);
       WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<300)
       INSERT INTO spotify_import_plans(id,owner,account,policy,minimum_ms,catalog_revision,history_revision,
         first_day,last_day,created_at,expires_at,report,input_digest,first_second,last_second,retired)
       SELECT 'plan'||i,1,'account','completed',0,0,0,0,0,0,2000000000,'{}','file'||i,1700000000,1700000000,1 FROM n;
       INSERT INTO spotify_plan_groups(plan,recording,title,artist,album,flags,selected_track,observations,decision)
       SELECT id,'track','song','artist','album',0,1,1,'keep' FROM spotify_import_plans;
       INSERT INTO spotify_plan_occurrences(group_id,file_digest,ordinal,occurrence_id,portable_origin,candidate,evidence,second,nanos,execution_outcome)
       SELECT id,'file',1,'occ','orig','candidate','evidence',1700000000,0,'committed' FROM spotify_plan_groups;`)
			require.NoError(b, err)
			stmt, err := db.Prepare("INSERT INTO listens(track_id,user_id,listened_at,ingestion) VALUES(1,1,1700000000,'listenbrainz')")
			require.NoError(b, err)
			defer stmt.Close()
			for i := 0; i < b.N; i++ {
				tx, err := db.BeginTx(b.Context(), &sql.TxOptions{})
				require.NoError(b, err)
				insert := tx.Stmt(stmt)
				b.StartTimer()
				_, err = insert.Exec()
				b.StopTimer()
				require.NoError(b, err)
				var stale int
				require.NoError(b, tx.QueryRow("SELECT count(*) FROM spotify_import_plans WHERE history_stale=1").Scan(&stale))
				if version == 16 {
					require.Equal(b, 300, stale)
				} else {
					require.Zero(b, stale)
				}
				require.NoError(b, tx.Rollback())
			}
		})
	}
}

func TestSpotifyExecutionPendingScopedOfflineConflict(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	scope, err := s.CreateSpotifyAccount(ctx, 1, "fixture")
	require.NoError(t, err)
	other, err := s.CreateSpotifyAccount(ctx, 1, "other fixture")
	require.NoError(t, err)
	plan := approveExecutionFixture(t, s, prepareSpotifyPlanFixture(t, s, 1, scope.ID, offlineBatch(0, 33)), 1)
	lease, err := s.ClaimSpotifyExecution(ctx, 1, plan.ID, plan.Revision)
	require.NoError(t, err)
	_, err = s.commitSpotifyBatch(ctx, plan.ID, lease)
	require.NoError(t, err)
	var evidence string
	require.NoError(t, s.db.QueryRow("SELECT spotify_timestamp_evidence FROM spotify_plan_occurrences WHERE execution_outcome='pending'").Scan(&evidence))
	evidence = strings.Replace(evidence, "2020-01-01T00:00:00Z", "2020-01-01T00:00:01Z", 1)
	for i, account := range []string{other.ID, scope.ID} {
		key := strings.Repeat("a", 64) + ":" + fmt.Sprintf("%032x", i+1000) + ":" + strings.Repeat("b", 64)
		require.NoError(t, s.Exec(`INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos,ingestion,replay_namespace,external_key,spotify_timestamp_evidence)
     VALUES(1,1,1577836801,0,'spotify_import',?,?,?)`, spotifyhistory.AccountPrefix+account, key, evidence))
		stale, err := s.Count("SELECT history_stale FROM spotify_import_plans WHERE id=?", plan.ID)
		require.NoError(t, err)
		require.Equal(t, i, stale)
	}
	s.RunSpotifyExecution(ctx, plan.ID, lease)
	result, err := s.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Equal(t, spotifyhistory.ExecutionReviewRequired, result.State)
	require.EqualValues(t, 32, result.Committed)
	require.EqualValues(t, 1, result.Pending)
}
