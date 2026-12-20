package sqlite

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestWrappedPersonalEditionMigrationAndFrozenReports(t *testing.T) {
	file := filepath.Join(t.TempDir(), "editions.db")
	open := func(filename string) *Sqlite { return &Sqlite{db: eventDatabase(t, filename)} }
	s := open(file)
	require.NoError(t, goose.UpTo(s.db, ".", 19))
	require.NoError(t, s.Exec(`
		INSERT INTO users(id,username,password) VALUES(1,'first','fixture'),(2,'second','fixture');
		INSERT INTO releases(id) VALUES(1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,240),(2,1,0),(3,1,180);
		INSERT INTO track_aliases VALUES(1,'Original title','fixture',1);
		INSERT INTO navidrome_metadata_sync VALUES ('active',100,'{}');
		INSERT INTO navidrome_track_metadata VALUES
		  ('active',1,'track-1',NULL,'matched','{"genres":["Jazz"]}',100),
		  ('active',3,'track-3',NULL,'matched','{"genres":["Excluded"]}',100);
		INSERT INTO listens(user_id,track_id,listened_at,source,provenance,measured_ms,replay_namespace,external_key)
		VALUES(1,1,unixepoch('2024-02-29'),'navidrome','connection',NULL,'wrapped','nav'),
		      (1,1,unixepoch('2024-02-29'),'spotify','import_format',0,'wrapped','sp-zero'),
		      (1,2,unixepoch('2024-02-29'),'spotify','import_format',NULL,'wrapped','sp-unknown'),
		      (1,3,unixepoch('2024-02-29'),'unknown','unclassified',501,'wrapped','unknown'),
		      (2,2,unixepoch('2024-02-29'),'spotify','import_format',1000000,'wrapped','other')`))
	cutoff := time.Date(2024, 6, 1, 10, 0, 0, 0, time.UTC)
	legacy := seedLegacyWrappedEdition(t, s, db.NewWrappedPeriod(2024, time.UTC, cutoff))
	legacyBefore, err := s.GetWrappedEdition(t.Context(), 1, legacy.ID)
	require.NoError(t, err)
	backup := filepath.Join(t.TempDir(), "pre-020.db")
	require.NoError(t, s.Exec("VACUUM INTO ?", backup))
	require.NoError(t, goose.Up(s.db, "."))
	verifyEventIntegrity(t, s.db)

	stage := func(owner int32, mode db.DurationMode, at time.Time, sources ...string) *db.WrappedEditionPreview {
		t.Helper()
		scope, err := db.NewAnalyticsScope(owner, sources)
		require.NoError(t, err)
		opts, err := db.NewWrappedGeneration(scope, 2024, time.UTC, at, "active", "time", mode)
		require.NoError(t, err)
		p, err := s.StageWrappedEdition(t.Context(), opts, "test-version")
		require.NoError(t, err)
		return p
	}
	first := stage(1, db.DurationHybrid, cutoff, "spotify", "navidrome", "spotify")
	twin := stage(1, db.DurationHybrid, cutoff, "navidrome", "spotify")
	require.NotEqual(t, first.Reference, twin.Reference)
	require.Equal(t, first.Report, twin.Report)
	require.EqualValues(t, 3, first.Report.Totals.Plays)
	require.Equal(t, "240000", *first.Report.Duration.SelectedMS)
	require.Equal(t, "0", *first.Report.Duration.MeasuredMS)
	require.EqualValues(t, 2, first.Report.Duration.UnmeasuredEvents)
	require.Equal(t, []string{"navidrome", "spotify"}, *first.Report.Sources)
	require.NoError(t, s.db.Close())
	s = open(file)
	require.NoError(t, goose.Up(s.db, "."))
	// Changes after the preview must affect the next generation only.
	require.NoError(t, s.Exec(`
		UPDATE tracks SET duration=600 WHERE id=1;
		UPDATE track_aliases SET alias='Corrected title' WHERE track_id=1;
		UPDATE navidrome_track_metadata SET metadata='{"genres":["Soul"]}' WHERE track_id=1;
		UPDATE listens SET source='unknown',provenance='unclassified' WHERE external_key='sp-zero';
		INSERT INTO listens(user_id,track_id,listened_at,source,provenance,ingestion,measured_ms,replay_namespace,external_key)
		VALUES(1,1,unixepoch('2024-01-01'),'spotify','import_format','spotify_import',801123,'wrapped','backfill')`))
	_, _, err = s.SaveWrappedPersonalEdition(t.Context(), 2, first.Reference, "Wrong owner")
	require.ErrorIs(t, err, sql.ErrNoRows)
	require.ErrorIs(t, s.DeleteWrappedPersonalEdition(t.Context(), 2, first.Reference), sql.ErrNoRows)

	type outcome struct {
		edition *db.WrappedEdition
		created bool
		err     error
	}
	outcomes := make(chan outcome, 6)
	var workers sync.WaitGroup
	for range cap(outcomes) {
		workers.Go(func() {
			edition, created, err := s.SaveWrappedPersonalEdition(t.Context(), 1, first.Reference, "Frozen combined")
			outcomes <- outcome{edition, created, err}
		})
	}
	workers.Wait()
	close(outcomes)
	created := 0
	for result := range outcomes {
		require.NoError(t, result.err)
		require.Equal(t, first.Reference, result.edition.ID)
		if result.created {
			created++
		}
	}
	require.Equal(t, 1, created)
	require.NoError(t, s.db.Close())
	s = open(file)
	require.NoError(t, goose.Up(s.db, "."))
	require.ErrorIs(t, s.DiscardWrappedEditionPreview(t.Context(), 1, first.Reference), sql.ErrNoRows)
	retry, createdAgain, err := s.SaveWrappedPersonalEdition(t.Context(), 1, first.Reference, "Another name")
	require.NoError(t, err)
	require.False(t, createdAgain)
	require.Equal(t, "Frozen combined", retry.Name)
	require.Equal(t, db.WrappedPersonalArchiveVersion, retry.ArchiveVersion)
	require.NotNil(t, retry.SavedAt)
	require.Equal(t, cutoff.Add(time.Second), retry.CutoffExclusive)
	require.Equal(t, first.Report.Duration, retry.Duration)
	require.Equal(t, db.DurationHybrid, retry.DurationMode)

	detail, err := s.GetWrappedPersonalEdition(t.Context(), 1, retry.ID)
	require.NoError(t, err)
	var frozen struct {
		Report   json.RawMessage           `json:"report"`
		Sources  db.WrappedArchiveSources  `json:"sources"`
		Metadata db.WrappedArchiveMetadata `json:"metadata"`
	}
	require.NoError(t, json.Unmarshal(detail.Snapshot, &frozen))
	expected, err := json.Marshal(first.Report)
	require.NoError(t, err)
	require.Equal(t, string(expected), string(frozen.Report))
	require.Equal(t, "listening_event_source", frozen.Sources.BreakdownBasis)
	require.Len(t, *frozen.Sources.ClassifiedBreakdown, 2)
	spotify := (*frozen.Sources.ClassifiedBreakdown)[1]
	require.Equal(t, "spotify", spotify.Source)
	require.EqualValues(t, 2, spotify.Duration.Events)
	require.Equal(t, "0", *spotify.Duration.MeasuredMS)
	require.EqualValues(t, 240, frozen.Metadata.Tracks[1].DurationSeconds)
	require.JSONEq(t, `{"genres":["Jazz"]}`, string(frozen.Metadata.Tracks[1].Tags))
	require.NotContains(t, frozen.Metadata.Tracks, int32(3))
	_, err = s.GetWrappedPersonalEdition(t.Context(), 2, retry.ID)
	require.ErrorIs(t, err, sql.ErrNoRows)
	_, err = s.GetWrappedEdition(t.Context(), 1, retry.ID)
	require.ErrorIs(t, err, sql.ErrNoRows)
	require.ErrorIs(t, s.DeleteWrappedEdition(t.Context(), 1, retry.ID), sql.ErrNoRows)
	legacyAfter, err := s.GetWrappedEdition(t.Context(), 1, legacy.ID)
	require.NoError(t, err)
	require.Equal(t, legacyBefore, legacyAfter)

	_, newTwin, err := s.SaveWrappedPersonalEdition(t.Context(), 1, twin.Reference, "Another edition")
	require.NoError(t, err)
	require.True(t, newTwin)
	all := stage(1, db.DurationMeasured, cutoff.AddDate(0, 1, 0))
	require.Equal(t, []string{}, *all.Report.Sources)
	require.EqualValues(t, 5, all.Report.Totals.Plays)
	_, _, err = s.SaveWrappedPersonalEdition(t.Context(), 1, all.Reference, "New cutoff")
	require.NoError(t, err)
	single := stage(1, db.DurationMeasured, cutoff, "spotify")
	require.EqualValues(t, 2, single.Report.Totals.Plays)
	_, _, err = s.SaveWrappedPersonalEdition(t.Context(), 1, single.Reference, "Spotify")
	require.NoError(t, err)
	saved, err := s.ListWrappedPersonalEditions(t.Context(), 1)
	require.NoError(t, err)
	require.Len(t, saved, 4)
	replay, err := s.GetWrappedPersonalEdition(t.Context(), 1, retry.ID)
	require.NoError(t, err)
	require.Equal(t, detail, replay)

	require.NoError(t, s.DeleteWrappedPersonalEdition(t.Context(), 1, retry.ID))
	_, _, err = s.SaveWrappedPersonalEdition(t.Context(), 1, retry.ID, "Recover deleted")
	require.ErrorIs(t, err, sql.ErrNoRows)
	expired := stage(1, db.DurationEstimated, cutoff, "spotify")
	loadedPreview, err := s.GetWrappedEditionPreview(t.Context(), 1, expired.Reference)
	require.NoError(t, err)
	expectedJSON, err := json.Marshal(expired.Report)
	require.NoError(t, err)
	actualJSON, err := json.Marshal(loadedPreview.Report)
	require.NoError(t, err)
	require.JSONEq(t, string(expectedJSON), string(actualJSON))
	require.NoError(t, s.Exec("UPDATE wrapped_personal_editions SET expires_at=unixepoch() WHERE id=?", expired.Reference))
	_, err = s.GetWrappedEditionPreview(t.Context(), 1, expired.Reference)
	require.ErrorIs(t, err, sql.ErrNoRows)
	_, _, err = s.SaveWrappedPersonalEdition(t.Context(), 1, expired.Reference, "Expired")
	require.ErrorIs(t, err, sql.ErrNoRows)
	_ = stage(1, db.DurationEstimated, cutoff, "navidrome")
	left, err := s.Count("SELECT COUNT(*) FROM wrapped_personal_editions WHERE id=?", expired.Reference)
	require.NoError(t, err)
	require.Zero(t, left)
	require.Error(t, goose.DownTo(s.db, ".", 19))
	current, err := goose.GetDBVersion(s.db)
	require.NoError(t, err)
	require.EqualValues(t, 20, current)
	verifyEventIntegrity(t, s.db)

	old := open(backup)
	version, err := goose.GetDBVersion(old.db)
	require.NoError(t, err)
	require.EqualValues(t, 19, version)
	fromBackup, err := old.GetWrappedEdition(t.Context(), 1, legacy.ID)
	require.NoError(t, err)
	require.Equal(t, legacyBefore, fromBackup)
	verifyEventIntegrity(t, old.db)
}

func TestWrappedPersonalEditionQuotasAndFailedPromotion(t *testing.T) {
	s := repeatFixture(t)
	scope, err := db.NewAnalyticsScope(1, nil)
	require.NoError(t, err)
	opts, err := db.NewWrappedGeneration(scope, 2024, time.UTC, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), "", "plays", db.DurationEstimated)
	require.NoError(t, err)
	first, err := s.StageWrappedEdition(t.Context(), opts, "test")
	require.NoError(t, err)
	_, err = s.StageWrappedEdition(t.Context(), opts, "test")
	require.NoError(t, err)
	_, err = s.StageWrappedEdition(t.Context(), opts, "test")
	require.ErrorIs(t, err, db.ErrWrappedPreviewQuota)
	require.NoError(t, s.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<32)
		INSERT INTO wrapped_editions(id,user_id,name,created_at,info,payload) SELECT 'quota-'||i,1,'fixture',i,'{}',x'00' FROM n`))
	_, _, err = s.SaveWrappedPersonalEdition(t.Context(), 1, first.Reference, "blocked")
	require.ErrorIs(t, err, db.ErrWrappedArchiveQuota)
	_, err = s.GetWrappedPersonalEdition(t.Context(), 1, first.Reference)
	require.ErrorIs(t, err, sql.ErrNoRows)
	require.NoError(t, s.Exec("DELETE FROM wrapped_editions WHERE id='quota-1'"))
	require.NoError(t, s.Exec(`CREATE TRIGGER fail_save BEFORE UPDATE OF saved_at ON wrapped_personal_editions
		BEGIN SELECT RAISE(ABORT, 'synthetic failure'); END;`))
	_, _, err = s.SaveWrappedPersonalEdition(t.Context(), 1, first.Reference, "blocked")
	require.ErrorContains(t, err, "synthetic failure")
	require.NoError(t, s.Exec("DROP TRIGGER fail_save"))
	edition, created, err := s.SaveWrappedPersonalEdition(t.Context(), 1, first.Reference, "success")
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, "success", edition.Name)
	_, err = s.CreateWrappedEdition(t.Context(), 1, "shared quota", "test", opts.Period, "plays")
	require.ErrorIs(t, err, db.ErrWrappedArchiveQuota)
}
