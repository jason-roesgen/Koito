package sqlite

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestScopedWrappedReconcilesPhaseFourAndPreservesArchives(t *testing.T) {
	s := repeatFixture(t)
	ctx := t.Context()
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	first := time.Date(2024, 1, 1, 0, 0, 0, 0, loc)
	last := first.AddDate(1, 0, 0)
	observed := last.AddDate(0, 2, 0)
	repeatedHour := time.Date(2024, 10, 27, 0, 30, 0, 0, time.UTC)
	require.NoError(t, s.Exec(`
		INSERT INTO releases(id) VALUES(2);
		UPDATE tracks SET release_id=2 WHERE id=3;
		INSERT INTO navidrome_metadata_sync VALUES ('active',1,'{}');
		INSERT INTO navidrome_album_metadata VALUES
			('active','a','{"tracklist_verified":true,"declared_tracks":2,"tracks":[{"id":"one"},{"id":"two"}],"original_release_date":"1984"}',1);
		INSERT INTO navidrome_track_metadata VALUES
			('active',1,'one','a','matched','{"genres":["Jazz","Soul"],"bpm":100}',1),
			('active',2,'two','a','matched','{}',1);
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<199)
			INSERT INTO listens(user_id,track_id,listened_at,source,provenance)
			SELECT 1,1,?-i*300,'navidrome','connection' FROM n;`, first.Unix()))
	require.NoError(t, s.Exec(`
		INSERT INTO listens(user_id,track_id,listened_at,source,provenance,measured_ms,replay_namespace,external_key) VALUES
		  (1,1,?,'navidrome','connection',NULL,'annual','nav-one'),
		  (1,1,?,'navidrome','connection',NULL,'annual','nav-two'),
		  (1,1,?,'spotify','import_format',0,'annual','sp-zero'),
		  (1,1,?,'spotify','import_format',900123,'annual','sp-long'),
		  (1,2,?,'spotify','import_format',NULL,'annual','sp-missing'),
		  (1,3,?,'spotify','import_format',0,'annual','sp-track-zero'),
		  (1,3,?,'unknown','unclassified',NULL,'annual','unknown'),
		  (1,1,?,'navidrome','connection',NULL,'annual','next-year'),
		  (2,1,?,'spotify','import_format',999999,'annual','other-owner')`,
		first.Unix(), first.Unix()+240, first.Unix(), first.Unix()+480,
		repeatedHour.Unix(), repeatedHour.Add(time.Hour).Unix(), last.Unix()-1, last.Unix(), first.Unix()))
	require.NoError(t, s.Exec(`UPDATE listens SET listened_at_nanos=876543210,ingestion='spotify_import',
		spotify_timestamp_evidence=json_object('offline_unix_ms',?)
		WHERE external_key='sp-long'`, first.AddDate(-1, 0, 0).UnixMilli()))
	scope := func(owner int32, sources ...string) db.AnalyticsScope {
		t.Helper()
		out, err := db.NewAnalyticsScope(owner, sources)
		require.NoError(t, err)
		return out
	}
	generate := func(scope db.AnalyticsScope, rank string, duration db.DurationMode) *db.WrappedYear {
		t.Helper()
		opts, err := db.NewWrappedGeneration(scope, 2024, loc, observed, "active", rank, duration)
		require.NoError(t, err)
		report, err := s.GetScopedWrappedYear(ctx, opts)
		require.NoError(t, err)
		return report
	}

	legacyPeriod := db.NewWrappedPeriod(2024, loc, observed)
	legacyPeriod.MetadataSource = "active"
	legacyBefore, err := s.GetWrappedYear(ctx, legacyPeriod, "plays")
	require.NoError(t, err)
	require.EqualValues(t, 8, legacyBefore.Totals.Plays)
	edition, err := s.CreateWrappedEdition(ctx, 1, "Legacy fixture", "test", legacyPeriod, "plays")
	require.NoError(t, err)
	before, err := s.GetWrappedEdition(ctx, 1, edition.ID)
	require.NoError(t, err)
	require.Equal(t, db.WrappedLegacySourceScope, before.Edition.SourceScope)

	combined := scope(1, "spotify", "navidrome", "spotify")
	report := generate(combined, "plays", db.DurationHybrid)
	require.Equal(t, []string{"navidrome", "spotify"}, *report.Sources)
	require.Equal(t, "personal", report.Generation.Scope)
	require.Equal(t, last, report.Generation.CutoffExclusive)
	require.Equal(t, db.DurationHybrid, report.Generation.DurationMode)
	require.Equal(t, "catalog_duration_estimate", report.DurationBasis)
	require.Equal(t, db.WrappedTotals{Plays: 6, EstimatedSeconds: 1080, PlaysWithKnownDuration: 5,
		ActiveDays: 2, UniqueTracks: 3, UniqueAlbums: 2, UniqueArtists: 3}, report.Totals)
	require.Equal(t, "1500123", *report.Duration.SelectedMS)
	require.Equal(t, "900123", *report.Duration.MeasuredMS)
	require.Equal(t, "600000", *report.Duration.FallbackMS)
	require.EqualValues(t, 3, report.Duration.MeasuredEvents)
	require.EqualValues(t, 50, *report.Duration.MeasuredCoverage)
	require.EqualValues(t, 2, report.HourlyDuration[2].Events)
	require.Equal(t, "120000", *report.HourlyDuration[2].HybridMS)
	require.Equal(t, "0", *report.HourlyDuration[2].MeasuredMS)
	require.Nil(t, report.HourlyDuration[3].MeasuredMS)

	tf := db.Timeframe{From: first, To: last.Add(-time.Second), ExplicitRange: true, Timezone: loc}
	overview, err := s.GetAnalyticsOverview(ctx, combined, tf)
	require.NoError(t, err)
	overview.Duration.Select(db.DurationHybrid)
	require.Equal(t, overview.Duration, *report.Duration)
	require.EqualValues(t, overview.Artists, report.Totals.UniqueArtists)
	hourly, err := s.GetAnalyticsHourly(ctx, combined, tf)
	require.NoError(t, err)
	hourly.Hours[2].Duration.Select(db.DurationHybrid)
	require.Equal(t, hourly.Hours[2].Duration, report.HourlyDuration[2])
	profile, err := s.GetScopedMusicalProfile(ctx, combined, db.ProfileOptions{
		Period: db.ProfilePeriod{Start: first, End: last, Timezone: loc},
		Source: "active", Metric: "plays", Credit: "fractional",
	})
	require.NoError(t, err)
	require.Equal(t, *profile, *report.Profile)
	require.NotNil(t, report.AlbumScores)
	require.EqualValues(t, 87.5, report.AlbumScores.Top[0].Value)
	require.EqualValues(t, 5, report.AlbumScores.Top[0].Plays)
	require.Equal(t, []int32{1, 2, 3}, []int32{report.Tracks[0].ID, report.Tracks[1].ID, report.Tracks[2].ID})
	require.EqualValues(t, 5, report.Artists[0].Plays) // The second artist has two credited tracks.
	require.EqualValues(t, 4, report.Artists[1].Plays)
	require.Empty(t, report.Evolution.TopRepeatSessions) // The same-second collision interrupts Repeat Sessions.
	require.EqualValues(t, 2, report.SongDetails[1].LongestRepeat.Plays)
	require.EqualValues(t, 1, report.Certifications["plays"].Months[0].Gold)
	require.Equal(t, first.Unix(), report.Certifications["plays"].Fastest["gold"][0].Award.ReachedAt.Unix())
	require.EqualValues(t, 199*300, report.Certifications["plays"].Fastest["gold"][0].ElapsedSeconds)
	require.Equal(t, "2024-01-01", report.HistoricalCharts.Weekly.Periods[0].Start)
	require.Equal(t, "2025-01-01", report.HistoricalCharts.Weekly.Periods[len(report.HistoricalCharts.Weekly.Periods)-1].EndExclusive)
	require.EqualValues(t, 2025, report.Memories.Years[len(report.Memories.Years)-1].Year)
	require.EqualValues(t, 203, report.Memories.ArtistCards[1].LifetimePlays)

	estimated := generate(combined, "plays", db.DurationEstimated)
	require.Equal(t, report.HistoricalCharts, estimated.HistoricalCharts)
	require.Equal(t, report.Certifications, estimated.Certifications)
	require.Equal(t, report.AlbumScores, estimated.AlbumScores)
	require.Equal(t, report.Profile, estimated.Profile)
	require.EqualValues(t, report.Tracks[0].ID, estimated.Tracks[0].ID)
	measured := generate(combined, "time", db.DurationMeasured)
	require.Len(t, measured.Tracks, 2)
	require.EqualValues(t, 1, measured.Tracks[0].ID)
	require.EqualValues(t, 3, measured.Tracks[1].ID)
	require.Equal(t, "0", *measured.Tracks[1].Duration.SelectedMS)

	fullRank, err := s.GetAnalyticsRankings(ctx, combined, db.AnalyticsRankingOptions{
		Timeframe: tf, Kind: "tracks", RankBy: "time", Duration: db.DurationMeasured, Page: 1, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, fullRank.Rankings["tracks"].Items, 3)
	for i, row := range measured.Tracks {
		item := fullRank.Rankings["tracks"].Items[i].Item
		require.EqualValues(t, row.ID, item.ID)
		require.Equal(t, row.Duration, &item.Duration)
	}
	require.Nil(t, fullRank.Rankings["tracks"].Items[2].Item.Duration.SelectedMS)
	month, err := s.GetScopedAchievementHistory(ctx, combined, first, first.AddDate(0, 1, 0), db.CertificationPlays, 1)
	require.NoError(t, err)
	require.Len(t, month.Timeline, 1)
	require.Equal(t, report.Certifications["plays"].Fastest["gold"][0].Award, month.Timeline[0].Award)

	require.Nil(t, report.Tracks[1].Duration.MeasuredMS)
	require.EqualValues(t, 2, generate(scope(1, "navidrome"), "plays", db.DurationEstimated).Totals.Plays)
	spotify := generate(scope(1, "spotify"), "plays", db.DurationEstimated)
	require.EqualValues(t, 4, spotify.Totals.Plays)
	require.Zero(t, spotify.Certifications["plays"].Months[0].Gold)
	require.Equal(t, first.Unix(), spotify.SongDetails[1].FirstRecordedAt.Unix())
	unknown := generate(scope(1, "unknown"), "time", db.DurationMeasured)
	require.EqualValues(t, 1, unknown.Totals.Plays)
	require.Empty(t, unknown.Tracks)
	require.Nil(t, unknown.Duration.SelectedMS)
	require.EqualValues(t, 7, generate(scope(1), "plays", db.DurationEstimated).Totals.Plays)
	require.EqualValues(t, 1, generate(scope(2), "plays", db.DurationEstimated).Totals.Plays)
	require.Zero(t, generate(scope(2, "navidrome"), "plays", db.DurationEstimated).Totals.Plays)

	require.NoError(t, s.Exec(`UPDATE listens SET source='navidrome',provenance='user_confirmed' WHERE external_key='sp-long'`))
	require.NoError(t, s.Exec("UPDATE tracks SET duration=300 WHERE id=1"))
	corrected := generate(combined, "plays", db.DurationHybrid)
	require.Equal(t, report.Duration.MeasuredMS, corrected.Duration.MeasuredMS)
	require.Equal(t, "1320000", *corrected.Duration.EstimatedMS)
	require.EqualValues(t, 3, generate(scope(1, "spotify"), "plays", db.DurationEstimated).Totals.Plays)
	var fingerprint string
	require.NoError(t, s.QueryRow(`SELECT printf('%d/%d/%d',listened_at,listened_at_nanos,measured_ms)
		FROM listens WHERE replay_namespace='annual' AND external_key='sp-long'`).Scan(&fingerprint))
	require.Equal(t, fmt.Sprintf("%d/876543210/900123", first.Unix()+480), fingerprint)
	after, err := s.GetWrappedEdition(ctx, 1, edition.ID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	_, err = s.GetWrappedEdition(ctx, 2, edition.ID)
	require.ErrorIs(t, err, sql.ErrNoRows)
	raw, err := json.Marshal(legacyBefore)
	require.NoError(t, err)
	require.NotContains(t, string(raw), `"generation"`)
	require.NotContains(t, string(raw), `"hourly_duration"`)
}

func TestScopedWrappedCivilYearAndProvisionalCutoff(t *testing.T) {
	s := repeatFixture(t)
	scope, err := db.NewAnalyticsScope(1, nil)
	require.NoError(t, err)
	loc, err := time.LoadLocation("Asia/Kathmandu")
	require.NoError(t, err)
	cutoff := time.Date(1985, 12, 31, 18, 30, 0, 0, time.UTC)
	require.Equal(t, "1986-01-01 00:15", cutoff.In(loc).Format("2006-01-02 15:04"))
	for _, delta := range []int64{-1, 0, 1} {
		require.NoError(t, s.Exec(`INSERT INTO listens(user_id,track_id,listened_at,source,provenance)
			VALUES(1,1,?,'navidrome','connection')`, cutoff.Unix()+delta))
	}
	opts, err := db.NewWrappedGeneration(scope, 1986, loc, cutoff.Add(995*time.Millisecond), "", "time", db.DurationMeasured)
	require.NoError(t, err)
	report, err := s.GetScopedWrappedYear(t.Context(), opts)
	require.NoError(t, err)
	require.False(t, report.Period.Complete)
	require.Equal(t, cutoff, report.Period.Start.UTC())
	require.Equal(t, cutoff.Add(time.Second), report.Generation.CutoffExclusive.UTC())
	require.EqualValues(t, 1, report.Totals.Plays)
	require.EqualValues(t, 1, report.Identity.HourlyPlays[0])
	require.Nil(t, report.Duration.SelectedMS)
	require.Empty(t, report.Tracks)
	require.Equal(t, "1986-01-01", report.HistoricalCharts.Weekly.Periods[0].Start)
	require.True(t, report.HistoricalCharts.Weekly.Periods[0].Partial)
	require.EqualValues(t, 1, report.HistoricalCharts.Weekly.Periods[0].Tracks[0].Plays)

	opts, err = db.NewWrappedGeneration(scope, 1987, loc, cutoff.AddDate(2, 0, 0), "", "plays", db.DurationEstimated)
	require.NoError(t, err)
	report, err = s.GetScopedWrappedYear(t.Context(), opts)
	require.NoError(t, err)
	require.True(t, report.Period.Complete)
	require.Zero(t, report.Totals)
	require.Empty(t, report.Tracks)
	require.Nil(t, report.Duration.MeasuredCoverage)
	require.Nil(t, report.Bookends.First)
}

func TestScopedWrappedExactTimeRankingBeyondMachinePrecision(t *testing.T) {
	var d wrappedDurations
	d.tracks = map[int32]*db.DurationAccumulator{}
	d.releases = map[int32]int32{}
	lower, higher := int64(9007199254740992), int64(9007199254740993)
	for _, event := range []struct {
		id       int32
		measured *int64
	}{{1, &lower}, {2, &higher}, {1, &lower}, {2, &higher}} {
		require.NoError(t, d.add(event.id, 1, 0, 10, event.measured))
	}
	report := &db.WrappedYear{RankBy: "time"}
	require.NoError(t, d.finish(report, map[int32][]int32{1: {1, 2}, 2: {2}}, db.DurationMeasured))
	require.EqualValues(t, 2, report.Tracks[0].ID)
	require.Equal(t, "18014398509481986", *report.Tracks[0].Duration.SelectedMS)
	require.Equal(t, "36028797018963970", *report.Albums[0].Duration.SelectedMS)
	require.Equal(t, report.Albums[0].Duration, report.Artists[0].Duration)
	require.Equal(t, report.Albums[0].Duration, report.Duration)
}
