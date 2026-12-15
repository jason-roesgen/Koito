package sqlite

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/portable"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

const offlineFirst = int64(1577664000000)

func offlineSample(raw string) string {
	row := strings.TrimSpace(spotifyPreviewRepeat)
	row = strings.Replace(row, ".101Z", "Z", 1)
	row = strings.TrimSuffix(row, "}]")
	if raw == "" {
		return row + "}]"
	}
	return row + ",\"offline\":true,\"offline_timestamp\":" + raw + "}]"
}

func offlineBatch(start, end int) string {
	records := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		records = append(records, strings.Trim(offlineSample(fmt.Sprint(offlineFirst+int64(i)*181263)), "[]"))
	}
	return "[" + strings.Join(records, ",") + "]"
}

func TestSpotifyOfflineMigrationInvalidatesOldChallenge(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "previous.sqlite"))
	require.NoError(t, goose.UpTo(raw, ".", 14))
	s := &Sqlite{db: raw}
	ctx := t.Context()
	require.NoError(t, s.Exec("INSERT INTO users(id,username,password) VALUES(1,'fixture','fixture')"))
	scope, err := s.CreateSpotifyAccount(ctx, 1, "Synthetic scope")
	require.NoError(t, err)
	require.NoError(t, s.Exec(`INSERT INTO spotify_import_plans
		(id,owner,account,policy,minimum_ms,catalog_revision,history_revision,first_day,last_day,created_at,expires_at,report,input_digest)
		VALUES('before',1,?,'completed',0,0,0,0,0,0,?,'{}','fixture')`, scope.ID, time.Now().Add(time.Hour).Unix()))
	token, err := s.ChallengeSpotifyPlan(ctx, 1, "before", 1)
	require.NoError(t, err)
	require.NoError(t, goose.Up(raw, "."))
	require.NoError(t, goose.Up(raw, "."))
	verifyEventIntegrity(t, raw)
	current, err := s.GetSpotifyPlan(ctx, 1, "before")
	require.NoError(t, err)
	require.True(t, current.Stale)
	_, err = s.ConfirmSpotifyPlan(ctx, 1, "before", token)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanStale)
	cleared, err := s.Count("SELECT count(*) FROM spotify_import_plans WHERE id='before' AND challenge_hash IS NULL AND challenge_expires IS NULL")
	require.NoError(t, err)
	require.Equal(t, 1, cleared)
}

func TestSpotifyOfflineMultiplicityAndExactFileIdentity(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	scope, err := s.CreateSpotifyAccount(ctx, 1, "Synthetic scope")
	require.NoError(t, err)

	one := prepareSpotifyPlanFixture(t, s, 1, scope.ID, offlineBatch(0, 96))
	require.EqualValues(t, 96, one.Keep)
	require.EqualValues(t, 96, one.Report.New)
	require.Zero(t, one.Report.Repeated)
	require.Zero(t, one.Unresolved)

	first, second := offlineBatch(0, 48), offlineBatch(48, 96)
	split := prepareSpotifyPlanFixture(t, s, 1, scope.ID, first, second)
	require.EqualValues(t, 96, split.Keep)
	require.Zero(t, split.Report.Repeated)
	require.Equal(t, split.ID, prepareSpotifyPlanFixture(t, s, 1, scope.ID, second, first).ID)
	count, err := s.Count("SELECT count(DISTINCT o.occurrence_id) FROM spotify_plan_occurrences o JOIN spotify_plan_groups g ON g.id=o.group_id WHERE g.plan=?", split.ID)
	require.NoError(t, err)
	require.Equal(t, 96, count)
	groups, err := s.ListSpotifyPlanGroups(ctx, 1, split.ID, 0)
	require.NoError(t, err)
	require.Len(t, groups.Groups[0].TimestampSamples, 3)
	require.NotNil(t, groups.Groups[0].TimestampSamples[0].OfflineMS)
	_, err = s.ListSpotifyPlanGroups(ctx, 2, split.ID, 0)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanUnavailable)

	reorderedRows := "[" + strings.Trim(second, "[]") + "," + strings.Trim(first, "[]") + "]"
	reordered := prepareSpotifyPlanFixture(t, s, 1, scope.ID, reorderedRows)
	require.NotEqual(t, one.ID, reordered.ID)
	require.EqualValues(t, 96, reordered.Keep)
	require.Zero(t, reordered.Report.Repeated)
	// Only an exact file and ordinal support the same occurrence seed.
	var originalSeed, reorderedSeed string
	const seedQuery = `SELECT o.occurrence_id FROM spotify_plan_occurrences o JOIN spotify_plan_groups g ON o.group_id=g.id
		WHERE g.plan=? AND json_extract(o.spotify_timestamp_evidence,'$.offline_unix_ms')=?`
	require.NoError(t, s.db.QueryRow(seedQuery, one.ID, offlineFirst).Scan(&originalSeed))
	require.NoError(t, s.db.QueryRow(seedQuery, reordered.ID, offlineFirst).Scan(&reorderedSeed))
	require.NotEqual(t, originalSeed, reorderedSeed)
	require.NoError(t, s.DeleteSpotifyPlan(ctx, 1, reordered.ID))

	row := strings.Trim(offlineBatch(0, 1), "[]")
	duplicate := prepareSpotifyPlanFixture(t, s, 1, scope.ID, "["+row+","+row+"]")
	require.EqualValues(t, 2, duplicate.Unresolved)
	require.Zero(t, duplicate.Keep)
	missing := prepareSpotifyPlanFixture(t, s, 1, scope.ID, offlineBatch(0, 1), offlineSample(""))
	require.EqualValues(t, 2, missing.Unresolved)

	total, err := s.Count("SELECT count(*) FROM listens")
	require.NoError(t, err)
	require.Zero(t, total)
}

func TestSpotifyOfflineOverlapReassessmentAndStaleness(t *testing.T) {
	s := planFixture(t)
	ctx := t.Context()
	scope, err := s.CreateSpotifyAccount(ctx, 1, "Synthetic scope")
	require.NoError(t, err)
	require.NoError(t, s.Exec(`INSERT INTO tracks(id,release_id) VALUES(2,1);
		INSERT INTO track_aliases VALUES(2,'Song','fixture',1); INSERT INTO artist_tracks VALUES(1,2,1)`))
	raw := offlineBatch(0, 1)
	require.NoError(t, s.Exec("INSERT INTO listens(track_id,user_id,listened_at,ingestion) VALUES(1,1,?,'listenbrainz')", offlineFirst/1000))
	plan := prepareSpotifyPlanFixture(t, s, 1, scope.ID, raw)
	groups, err := s.ListSpotifyPlanGroups(ctx, 1, plan.ID, 0)
	require.NoError(t, err)
	track := int64(1)
	decision := spotifyhistory.Decision{Revision: plan.Revision, Action: "keep", Track: &track}
	pending, err := s.DecideSpotifyPlanGroup(ctx, 1, plan.ID, groups.Groups[0].ID, decision)
	require.NoError(t, err)
	require.EqualValues(t, 1, pending.Unresolved)
	groups, err = s.ListSpotifyPlanGroups(ctx, 1, plan.ID, 0)
	require.NoError(t, err)
	require.NotZero(t, groups.Groups[0].TargetFlags&spotifyhistory.ReviewOverlap)

	decision.Revision = pending.Revision
	ready, err := s.DecideSpotifyPlanGroup(ctx, 1, plan.ID, groups.Groups[0].ID, decision)
	require.NoError(t, err)
	token, err := s.ChallengeSpotifyPlan(ctx, 1, plan.ID, ready.Revision)
	require.NoError(t, err)
	// The date window spans two days. An in-window unrelated second and
	// another listener's exact same second cannot invalidate the plan.
	require.NoError(t, s.Exec(`INSERT INTO listens(track_id,user_id,listened_at,ingestion)
		VALUES(1,1,?,'listenbrainz'),(1,2,?,'listenbrainz')`, offlineFirst/1000+60, offlineFirst/1000))
	current, err := s.GetSpotifyPlan(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.False(t, current.Stale)
	require.NoError(t, s.Exec("DELETE FROM listens WHERE user_id=1 AND listened_at=?", offlineFirst/1000))
	_, err = s.ConfirmSpotifyPlan(ctx, 1, plan.ID, token)
	require.ErrorIs(t, err, spotifyhistory.ErrPlanStale)
}

func TestPortableV4OfflineReplayRecovery(t *testing.T) {
	src, dst := planFixture(t), portableFixture(t)
	ctx := t.Context()
	scope, err := src.CreateSpotifyAccount(ctx, 1, "Synthetic scope")
	require.NoError(t, err)
	raw := offlineBatch(0, 1)
	var ev spotifyhistory.Event
	require.NoError(t, spotifyhistory.ReadFile(ctx, strings.NewReader(raw), func(e spotifyhistory.Event) error { ev = e; return nil }))
	body, err := json.Marshal(ev.TimestampEvidence)
	require.NoError(t, err)
	token, origin := spotifyhistory.PlannedOccurrenceIdentity(scope.ID, strings.Repeat("1", 64), 1)
	key := ev.ReplayCandidate() + ":" + token + ":" + ev.Fingerprint()
	// Fixture representing a committed event. Production import execution remains disabled.
	require.NoError(t, src.Exec(`INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos,ingestion,measured_ms,replay_namespace,external_key,portable_origin,portable_event,spotify_timestamp_evidence)
		VALUES(1,1,?,0,'spotify_import',1000,?,?,?,1,?)`, ev.Time.Unix(), spotifyhistory.AccountPrefix+scope.ID, key, origin, string(body)))

	for _, version := range []int{portable.Version2, portable.Version3} {
		var blocked bytes.Buffer
		require.ErrorIs(t, src.ExportPortableHistoryVersion(ctx, 1, &blocked, version), portable.ErrTimestampEvidence)
		require.Empty(t, blocked.Bytes())
		require.NoError(t, src.ExportPortableHistoryVersion(ctx, 2, &blocked, version))
	}
	var stream bytes.Buffer
	require.NoError(t, src.ExportPortableHistoryVersion(ctx, 1, &stream, portable.Version4))
	require.Contains(t, stream.String(), portable.HeaderV4)
	require.Contains(t, stream.String(), string(body))
	_, err = dst.RestorePortableHistory(ctx, 2, bytes.NewReader(stream.Bytes()), portable.RestoreOptions{MaxVersion: portable.Version3})
	require.ErrorIs(t, err, portable.ErrInvalid)
	result, err := dst.RestorePortableHistory(ctx, 2, bytes.NewReader(stream.Bytes()), portable.RestoreOptions{})
	require.NoError(t, err)
	require.EqualValues(t, 1, result.Inserted)

	require.NoError(t, dst.Exec("UPDATE listens SET source='navidrome',provenance='user_confirmed'; UPDATE track_aliases SET alias='Corrected'"))
	result, err = dst.RestorePortableHistory(ctx, 2, bytes.NewReader(stream.Bytes()), portable.RestoreOptions{})
	require.NoError(t, err)
	require.EqualValues(t, 1, result.Replays)
	var roundTrip bytes.Buffer
	require.NoError(t, dst.ExportPortableHistoryVersion(ctx, 2, &roundTrip, portable.Version4))
	require.Contains(t, roundTrip.String(), string(body))
	require.Contains(t, roundTrip.String(), key)
	require.Contains(t, roundTrip.String(), origin)
	require.Contains(t, roundTrip.String(), "Corrected")
	require.Contains(t, roundTrip.String(), "\x22source\x22:\x22navidrome\x22")

	retry := prepareSpotifyPlanFixture(t, dst, 2, scope.ID, raw)
	require.EqualValues(t, 1, retry.Report.Recognized)
	require.EqualValues(t, 1, retry.Unresolved)
	drift := prepareSpotifyPlanFixture(t, dst, 2, scope.ID, offlineBatch(1, 2))
	require.Zero(t, drift.Report.Recognized)
	require.EqualValues(t, 1, drift.Unresolved)
	missing := prepareSpotifyPlanFixture(t, dst, 2, scope.ID, offlineSample(""))
	require.Zero(t, missing.Report.Recognized)
	require.EqualValues(t, 1, missing.Unresolved)
	other, err := dst.CreateSpotifyAccount(ctx, 2, "Another account")
	require.NoError(t, err)
	report, err := dst.PreviewSpotifyHistory(ctx, 2, other.ID, spotifyhistory.Policy{Mode: "completed"}, spotifyFiles(raw), func(spotifyhistory.Progress) error { return nil })
	require.NoError(t, err)
	require.Zero(t, report.Recognized)

	local, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	off := time.Date(2019, 12, 31, 23, 15, 0, 0, time.UTC)
	require.NotEqual(t, time.Unix(ev.Time.Unix(), 0).UTC().Day(), off.Day())
	require.Equal(t, ev.Time.In(local).Day(), off.In(local).Day())
}
