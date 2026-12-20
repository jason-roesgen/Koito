package sqlite

import (
	"database/sql"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestScopedMilestonesProfileAndAlbumScore(t *testing.T) {
	s := repeatFixture(t)
	ctx := t.Context()
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	start := time.Date(2024, 3, 31, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 1)
	require.Equal(t, 23*time.Hour, end.Sub(start))
	at := start.Unix()
	require.NoError(t, s.Exec(`
		INSERT INTO releases(id) VALUES(2);
		UPDATE tracks SET release_id=2 WHERE id=3;
		INSERT INTO navidrome_metadata_sync VALUES ('active',1,'{}');
		INSERT INTO navidrome_album_metadata VALUES
		  ('active','A','{"tracklist_verified":true,"declared_tracks":2,"tracks":[{"id":"one"},{"id":"two"}],"original_release_date":"1984"}',1);
		INSERT INTO navidrome_track_metadata VALUES
		  ('active',1,'one','A','matched','{"genres":["Soul","Jazz"," soul "],"moods":["Warm"],"bpm":100}',1),
		  ('active',2,'two','A','matched','{"genres":["Soul"],"moods":["Other"]}',1);
		WITH RECURSIVE n(i) AS (VALUES(0) UNION ALL SELECT i+1 FROM n WHERE i<97)
		INSERT INTO listens(user_id,track_id,listened_at,source,provenance)
		SELECT 1,CASE WHEN i<14 THEN 1 ELSE 3 END,?+CASE WHEN i<14 THEN i ELSE i+86 END,'navidrome','connection' FROM n;`, at))
	require.NoError(t, s.Exec(`
		INSERT INTO listens(user_id,track_id,listened_at,source,provenance,measured_ms) VALUES
		  (1,1,?,'spotify','import_format',0),(1,2,?,'spotify','import_format',NULL),
		  (1,3,?,'unknown','unclassified',NULL),
		  (2,2,?,'spotify','import_format',900000),
		  (1,1,unixepoch('2999-01-01'),'spotify','import_format',900000)`, at+13, at+184, end.Unix(), at))
	scope := func(owner int32, sources ...string) db.AnalyticsScope {
		t.Helper()
		result, err := db.NewAnalyticsScope(owner, sources)
		require.NoError(t, err)
		return result
	}
	combined := scope(1, "spotify", "navidrome")
	milestones := func(scope db.AnalyticsScope) *db.MilestoneHistory {
		t.Helper()
		result, err := s.GetScopedMilestoneHistory(ctx, scope)
		require.NoError(t, err)
		return result
	}
	history := milestones(combined)
	require.EqualValues(t, 100, history.Plays)
	require.EqualValues(t, 62, history.Minutes)
	require.Equal(t, at+184, history.PlayMilestones[1].ReachedAt.Unix())
	require.Equal(t, at+13, history.MinuteMilestones[0].ReachedAt.Unix())
	require.Nil(t, milestones(scope(1, "navidrome")).MinuteMilestones[0].ReachedAt)
	require.EqualValues(t, 1, milestones(scope(1, "unknown")).Plays)
	require.EqualValues(t, 101, milestones(scope(1)).Plays)
	require.EqualValues(t, 1, milestones(scope(2)).Plays)
	legacy, err := s.GetMilestoneHistory(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 102, legacy.Plays)

	opts := db.ProfileOptions{Period: db.ProfilePeriod{Start: start, End: end, Timezone: loc},
		Source: "active", Metric: "plays", Credit: "fractional", Dimension: "genres", Category: "soul"}
	profile := func(scope db.AnalyticsScope, opts db.ProfileOptions) *db.MusicalProfile {
		t.Helper()
		result, err := s.GetScopedMusicalProfile(ctx, scope, opts)
		require.NoError(t, err)
		return result
	}
	report := profile(combined, opts)
	require.EqualValues(t, 100, report.Totals.Plays)
	require.EqualValues(t, 3720, report.Totals.Seconds)
	genres := report.Dimensions["genres"]
	require.EqualValues(t, 16, genres.Coverage.Covered.Plays)
	require.EqualValues(t, 84, genres.Coverage.Unknown.Plays)
	require.EqualValues(t, 1, report.Dimensions["moods"].Coverage.Generic.Plays)
	require.Equal(t, "soul", genres.Categories[0].Key)
	require.EqualValues(t, 8.5, genres.Categories[0].Fraction.Plays)
	require.EqualValues(t, 1920, genres.Categories[0].Fraction.Seconds)
	require.EqualValues(t, 16, genres.Categories[0].Full.Plays)
	require.EqualValues(t, 40, *report.ReleaseAge.Time)
	require.EqualValues(t, 100, *report.Tempo.Time)
	require.EqualValues(t, 16, report.Artists[0].Plays)
	require.EqualValues(t, 15, report.Artists[1].Plays)
	opts.Metric, opts.Credit = "time", "full"
	asTime := profile(combined, opts)
	require.Equal(t, genres.Coverage, asTime.Dimensions["genres"].Coverage)
	require.EqualValues(t, 120, profile(scope(2), opts).Totals.Seconds)
	opts.Period.Start, opts.Period.End = end, end.AddDate(0, 0, 1)
	require.EqualValues(t, 1, profile(scope(1, "unknown"), opts).Totals.Plays)
	require.Nil(t, profile(combined, opts).Tempo.Time)

	score := func(scope db.AnalyticsScope) *db.AlbumScore {
		t.Helper()
		result, err := s.GetScopedAlbumScore(ctx, scope, 1, "active", end.Unix()-1)
		require.NoError(t, err)
		return result
	}
	require.InDelta(t, 67.5, score(scope(1, "navidrome")).Value, 1e-9)
	require.InDelta(t, 76.7, score(scope(1, "spotify")).Value, 1e-9)
	require.InDelta(t, 89.2, score(combined).Value, 1e-9)
	require.EqualValues(t, 16, score(combined).Plays)
	require.Equal(t, 2, score(combined).Tracks)
	require.Nil(t, score(scope(1, "unknown")))
	require.EqualValues(t, 1, score(scope(2)).Plays)
	_, err = s.GetScopedAlbumScore(ctx, combined, 500, "active", end.Unix())
	require.ErrorIs(t, err, sql.ErrNoRows)

	// A reclassification and older import change the live threshold crossing.
	require.NoError(t, s.Exec("UPDATE listens SET source='unknown', provenance='unclassified' WHERE user_id=1 AND source='spotify' AND track_id=1 AND listened_at=?", at+13))
	require.Nil(t, milestones(combined).PlayMilestones[1].ReachedAt)
	require.Nil(t, milestones(combined).MinuteMilestones[0].ReachedAt)
	require.NoError(t, s.Exec(`INSERT INTO listens(user_id,track_id,listened_at,source,provenance)
		VALUES (1,1,?,'spotify','import_format')`, at-1))
	require.Equal(t, at+13, milestones(combined).MinuteMilestones[0].ReachedAt.Unix())
	require.NoError(t, s.Exec("UPDATE tracks SET duration=300 WHERE id=1"))
	require.Equal(t, at+10, milestones(combined).MinuteMilestones[0].ReachedAt.Unix())

	// Catalog correction changes attribution while preserving the count of events.
	require.NoError(t, s.MergeTracks(ctx, 2, 1))
	require.EqualValues(t, 16, score(combined).Plays)
	require.Equal(t, 2, score(combined).Tracks)
	require.Equal(t, 1, score(combined).Played)
	require.InDelta(t, 67.5, score(combined).Value, 1e-9)
	require.EqualValues(t, 100, milestones(combined).Plays)
}
