package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"sync"
	"testing"
	"time"

	migrations "github.com/gabehf/koito/db/migrations_sqlite"
	"github.com/gabehf/koito/internal/db"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func eventDatabase(t testing.TB, file string) *sql.DB {
	t.Helper()
	raw, err := sql.Open("sqlite", file+"?_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)")
	require.NoError(t, err)
	t.Cleanup(func() { raw.Close() })
	goose.SetBaseFS(migrations.Files)
	require.NoError(t, goose.SetDialect("sqlite3"))
	return raw
}

func verifyEventIntegrity(t *testing.T, raw *sql.DB) {
	t.Helper()
	var result string
	require.NoError(t, raw.QueryRow("PRAGMA integrity_check").Scan(&result))
	require.Equal(t, "ok", result)
	var n int
	require.NoError(t, raw.QueryRow("SELECT COUNT(*) FROM pragma_foreign_key_check").Scan(&n))
	require.Zero(t, n)
}

func TestListeningEventUpgrade(t *testing.T) {
	for _, version := range []int64{2, 4} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "candidate.db")
			raw := eventDatabase(t, path)
			require.NoError(t, goose.UpTo(raw, ".", version))
			_, err := raw.Exec(`INSERT INTO users(id,username,password) VALUES(1,'one','fixture'),(2,'two','fixture');
                INSERT INTO artists(id) VALUES(1);
                INSERT INTO releases(id) VALUES(1);
                INSERT INTO tracks(id,release_id,duration) VALUES(1,1,201),(2,1,0);
                INSERT INTO artist_tracks VALUES(1,1,1),(1,2,1);
                INSERT INTO api_keys(key,user_id,created_at) VALUES('fixture',2,0);
                INSERT INTO listens(track_id,listened_at,user_id,client) VALUES(1,0,2,' Navidrome '),(1,123456789,1,''),(2,-1,2,'unknown');`)
			require.NoError(t, err)
			if version == 4 {
				_, err = raw.Exec(`INSERT INTO navidrome_metadata_sync VALUES('fixture',42,'{}');
                    INSERT INTO wrapped_editions VALUES('fixture',2,'saved',42,'{}',x'010203')`)
				require.NoError(t, err)
			}
			backup := filepath.Join(dir, "before.db")
			_, err = raw.Exec("VACUUM INTO ?", backup)
			require.NoError(t, err)
			require.NoError(t, goose.UpTo(raw, ".", 5))
			raw.Close()
			raw = eventDatabase(t, path)
			require.NoError(t, goose.UpTo(raw, ".", 5))
			verifyEventIntegrity(t, raw)
			_, err = raw.Exec("ATTACH DATABASE ? AS original", backup)
			require.NoError(t, err)
			var count int
			require.NoError(t, raw.QueryRow(`SELECT COUNT(*) FROM listens n JOIN original.listens o
                ON (n.event_id,n.track_id,n.listened_at,n.user_id,n.client)=(o.rowid,o.track_id,o.listened_at,o.user_id,o.client)
                WHERE n.source='unknown' AND n.provenance='unclassified' AND n.ingestion='unknown'
                AND n.measured_ms IS NULL AND n.external_key IS NULL`).Scan(&count))
			require.Equal(t, 3, count)
			require.NoError(t, raw.QueryRow("SELECT COUNT(*) FROM listens").Scan(&count))
			require.Equal(t, 3, count)
			if version == 4 {
				require.NoError(t, raw.QueryRow(`SELECT COUNT(*) FROM (SELECT * FROM original.wrapped_editions EXCEPT SELECT * FROM wrapped_editions)`).Scan(&count))
				require.Zero(t, count)
				require.NoError(t, raw.QueryRow("SELECT observed_at FROM navidrome_metadata_sync").Scan(&count))
				require.Equal(t, 42, count)
			}
			_, err = raw.Exec("DETACH DATABASE original")
			require.NoError(t, err)
			_, err = raw.Exec("INSERT INTO listens(track_id,listened_at,user_id,client) VALUES(1,0,1,'new event')")
			require.NoError(t, err)
			require.ErrorContains(t, goose.Down(raw, "."), "restore_pre_005_backup")
			v, err := goose.GetDBVersion(raw)
			require.NoError(t, err)
			require.EqualValues(t, 5, v)
			require.NoError(t, raw.QueryRow("SELECT COUNT(*) FROM listens").Scan(&count))
			require.Equal(t, 4, count)
			old := eventDatabase(t, backup)
			restored := filepath.Join(dir, "restored.db")
			_, err = old.Exec("VACUUM INTO ?", restored)
			require.NoError(t, err)
			rollback := eventDatabase(t, restored)
			verifyEventIntegrity(t, rollback)
			v, err = goose.GetDBVersion(rollback)
			require.NoError(t, err)
			require.Equal(t, version, v)
			require.NoError(t, rollback.QueryRow("SELECT COUNT(*) FROM listens").Scan(&count))
			require.Equal(t, 3, count)
		})
	}
}

func TestListeningEventMigrationIsAtomic(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "fixture.db"))
	raw.SetMaxOpenConns(1)
	require.NoError(t, goose.UpTo(raw, ".", 4))
	_, err := raw.Exec(`PRAGMA foreign_keys=OFF;
        INSERT INTO listens(track_id,listened_at,user_id) VALUES(99,1,1);
        PRAGMA foreign_keys=ON`)
	require.NoError(t, err)
	require.Error(t, goose.Up(raw, "."))
	v, err := goose.GetDBVersion(raw)
	require.NoError(t, err)
	require.EqualValues(t, 4, v)
	var count int
	require.NoError(t, raw.QueryRow("SELECT COUNT(*) FROM listens WHERE track_id=99").Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, raw.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name='listening_events_new'").Scan(&count))
	require.Zero(t, count)
	_, err = raw.Exec(`INSERT INTO users(id,username,password) VALUES(1,'fixture','fixture');
        INSERT INTO releases(id) VALUES(1);INSERT INTO tracks(id,release_id) VALUES(99,1)`)
	require.NoError(t, err)
	require.NoError(t, goose.Up(raw, "."))
	verifyEventIntegrity(t, raw)
}

func TestListenIdentityAndCompatibility(t *testing.T) {
	s := repeatFixture(t)
	ctx := context.Background()
	at := time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)
	save := func(e db.SaveListenOpts) { t.Helper(); require.NoError(t, s.SaveListen(ctx, e)) }
	a := db.SaveListenOpts{TrackID: 1, UserID: 1, Time: at, Client: "navidrome"}
	save(a)
	save(a)
	bad := a
	bad.Provenance = "connection"
	require.Error(t, s.SaveListen(ctx, bad))
	require.ErrorIs(t, s.DeleteListen(ctx, 2, 1, at), db.ErrNotFound)
	a.UserID = 2
	save(a)
	a.UserID = 1
	ms := int64(1529)
	a.Source = "spotify"
	a.ReplayNamespace = "spotify"
	a.Provenance = "import_format"
	a.Ingestion = "test"
	a.ExternalKey = "fixture:1"
	a.MeasuredMS = &ms
	save(a)
	save(a)
	ms++
	require.Error(t, s.SaveListen(ctx, a))
	ms--
	a.UserID = 2
	save(a)
	a.UserID = 1
	a.Source = "navidrome"
	a.ReplayNamespace = "navidrome"
	a.Provenance = "connection"
	save(a)
	a.ExternalKey = "fixture:2"
	ms = 0
	save(a)
	a.ExternalKey = "fixture:3"
	ms = -1
	require.Error(t, s.SaveListen(ctx, a))
	ms = 0
	a.Source = "made-up"
	require.Error(t, s.SaveListen(ctx, a))
	var sums db.ListeningTime
	rows, err := s.db.Query("SELECT t.duration,l.measured_ms FROM listens l JOIN tracks t ON t.id=l.track_id")
	require.NoError(t, err)
	for rows.Next() {
		var dur int64
		var measured *int64
		require.NoError(t, rows.Scan(&dur, &measured))
		require.NoError(t, sums.Add(dur, measured))
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	require.EqualValues(t, 6, sums.Events)
	require.EqualValues(t, 4, sums.MeasuredEvents)
	require.EqualValues(t, 3*1529, sums.MeasuredMS)
	require.EqualValues(t, 6*240000, sums.EstimatedMS)
	require.EqualValues(t, 2*240000+3*1529, sums.BestAvailableMS())
	period := db.NewWrappedPeriod(2024, time.UTC, at.AddDate(1, 0, 0))
	report, err := s.GetWrappedYear(ctx, period, "plays")
	require.NoError(t, err)
	require.EqualValues(t, 6, report.Totals.Plays)
	require.EqualValues(t, 6*240, report.Totals.EstimatedSeconds)
	require.EqualValues(t, 6, report.Tracks[0].Plays)
	require.ErrorIs(t, s.DeleteListen(ctx, 1, 1, at), db.ErrAmbiguousListen)
	var id int64
	require.NoError(t, s.QueryRow("SELECT event_id FROM listens WHERE external_key='fixture:2'").Scan(&id))
	require.ErrorIs(t, s.DeleteListenByID(ctx, 2, id), db.ErrNotFound)
	require.NoError(t, s.DeleteListenByID(ctx, 1, id))
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: 2, UserID: 1, Time: at}))
	require.NoError(t, s.MergeTracks(ctx, 2, 1))
	n, err := s.Count("SELECT COUNT(*) FROM listens WHERE track_id=1")
	require.NoError(t, err)
	require.Equal(t, 6, n)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	require.ErrorIs(t, s.SaveListen(canceled, db.SaveListenOpts{TrackID: 1, UserID: 1, Time: at}), context.Canceled)
	require.ErrorIs(t, s.DeleteListenByID(canceled, 1, id), context.Canceled)
	verifyEventIntegrity(t, s.db)
}

func TestListenExportCursorTies(t *testing.T) {
	s := repeatFixture(t)
	at := time.Unix(-1, 0)
	ctx := context.Background()
	for i := 0; i < 7; i++ {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: 1, UserID: 1, Time: at, Source: "spotify",
			Provenance: "import_format", ReplayNamespace: "spotify", ExternalKey: fmt.Sprint(i)}))
	}
	opts := db.GetExportPageOpts{UserID: 1, ListenedAt: time.Unix(math.MinInt64, 0), Limit: 2}
	var seen []int64
	for i := 0; i < 5; i++ {
		items, err := s.GetExportPage(ctx, opts)
		require.NoError(t, err)
		for _, item := range items {
			seen = append(seen, item.EventID)
			opts.EventID = item.EventID
			opts.TrackID = item.TrackID
			opts.ListenedAt = item.ListenedAt
		}
		if len(items) < 2 {
			break
		}
	}
	require.Equal(t, []int64{1, 2, 3, 4, 5, 6, 7}, seen)
}

func TestMigrationKeepsAnnualStatistics(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "annual.db"))
	require.NoError(t, goose.UpTo(raw, ".", 4))
	_, err := raw.Exec(`INSERT INTO users(id,username,password) VALUES(1,'owner','fixture');
        INSERT INTO releases(id) VALUES(1);INSERT INTO tracks(id,release_id,duration) VALUES(1,1,181);
        INSERT INTO artists(id) VALUES(1);INSERT INTO artist_tracks VALUES(1,1,1);
        WITH RECURSIVE seq(i) AS (VALUES(0) UNION ALL SELECT i+1 FROM seq WHERE i<499)
        INSERT INTO listens(track_id,user_id,listened_at) SELECT 1,1,1704067200+i*181 FROM seq`)
	require.NoError(t, err)
	// Use the published schema's query as an independent oracle before migrating.
	var count, seconds int64
	require.NoError(t, raw.QueryRow("SELECT COUNT(*),SUM(t.duration) FROM listens l JOIN tracks t ON t.id=l.track_id").Scan(&count, &seconds))
	s := &Sqlite{db: raw}
	ctx := context.Background()
	period := db.NewWrappedPeriod(2024, time.UTC, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	before, err := s.GetWrappedYear(ctx, period, "plays")
	require.NoError(t, err)
	edition, err := s.CreateWrappedEdition(ctx, 1, "Synthetic 2024", "v0.5.0-rc.1", period, "plays")
	require.NoError(t, err)
	archiveBefore, err := s.GetWrappedEdition(ctx, 1, edition.ID)
	require.NoError(t, err)
	require.NoError(t, goose.Up(raw, "."))
	report, err := s.GetWrappedYear(ctx, period, "plays")
	require.NoError(t, err)
	require.Equal(t, before, report)
	require.Equal(t, count, report.Totals.Plays)
	require.Equal(t, seconds, report.Totals.EstimatedSeconds)
	archiveAfter, err := s.GetWrappedEdition(ctx, 1, edition.ID)
	require.NoError(t, err)
	require.Equal(t, archiveBefore, archiveAfter)
	_, err = json.Marshal(report)
	require.NoError(t, err)
}

func TestListenConcurrentReplay(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "concurrent.db"))
	raw.SetMaxOpenConns(4)
	_, err := raw.Exec("PRAGMA journal_mode=WAL")
	require.NoError(t, err)
	require.NoError(t, goose.Up(raw, "."))
	_, err = raw.Exec(`INSERT INTO users(id,username,password) VALUES(1,'owner','fixture');
		INSERT INTO releases(id) VALUES(1); INSERT INTO tracks(id,release_id) VALUES(1,1);`)
	require.NoError(t, err)
	s := &Sqlite{db: raw}
	at := time.Unix(1700000000, 0)
	inputs := []db.SaveListenOpts{
		{TrackID: 1, UserID: 1, Time: at},
		{TrackID: 1, UserID: 1, Time: at, Source: "spotify", Provenance: "import_format", ReplayNamespace: "spotify", ExternalKey: "fixture:1"},
	}
	var workers sync.WaitGroup
	errs := make(chan error, 16)
	for i := range cap(errs) {
		workers.Go(func() { errs <- s.SaveListen(context.Background(), inputs[i%len(inputs)]) })
	}
	workers.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	count, err := s.Count("SELECT COUNT(*) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 2, count)
	verifyEventIntegrity(t, raw)
}

func TestReplayIdentityUpgradeAndCorrection(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "origin.db"))
	require.NoError(t, goose.UpTo(raw, ".", 6))
	_, err := raw.Exec(`
		INSERT INTO users(id,username,password) VALUES(1,'owner','fixture');
		INSERT INTO releases(id) VALUES(1);
		INSERT INTO tracks(id,release_id) VALUES(1,1),(2,1);
		INSERT INTO listens(event_id,track_id,listened_at,user_id,client,source,provenance,ingestion,measured_ms,external_key)
			VALUES (5,1,1700000000,1,' label ','unknown','unclassified','listenbrainz',NULL,NULL),
			(6,1,1700000000,1,' label ','spotify','import_format','fixture',0,'same'),
			(9,2,1700000000,1,'','unknown','unclassified','legacy',NULL,NULL);
		DELETE FROM listens WHERE event_id=9`)
	require.NoError(t, err)
	require.NoError(t, goose.UpTo(raw, ".", 7))
	require.NoError(t, goose.UpTo(raw, ".", 7))
	verifyEventIntegrity(t, raw)
	require.ErrorContains(t, goose.Down(raw, "."), "restore_pre_007_backup")
	require.NoError(t, goose.Up(raw, "."))
	s := &Sqlite{db: raw}
	ctx := t.Context()
	var got int
	require.NoError(t, raw.QueryRow(`SELECT COUNT(*) FROM listens WHERE track_id=1 AND listened_at=1700000000
		AND user_id=1 AND client=' label ' AND
		((event_id=5 AND replay_namespace='legacy' AND source='unknown' AND provenance='unclassified' AND ingestion='listenbrainz' AND measured_ms IS NULL AND external_key IS NULL)
		OR (event_id=6 AND replay_namespace='spotify' AND source='spotify' AND provenance='import_format' AND ingestion='fixture' AND measured_ms=0 AND external_key='same'))`).Scan(&got))
	require.Equal(t, 2, got)
	zero := int64(0)
	key := db.SaveListenOpts{TrackID: 1, UserID: 1, Time: time.Unix(1700000000, 0), Client: " label ",
		Source: "spotify", Provenance: "import_format", ReplayNamespace: "spotify", Ingestion: "fixture", MeasuredMS: &zero, ExternalKey: "same"}
	other := key
	other.Source, other.Provenance, other.ReplayNamespace = "navidrome", "connection", "navidrome:fixture"
	inserted, err := s.InsertListen(ctx, other)
	require.NoError(t, err)
	require.True(t, inserted)
	require.NoError(t, raw.QueryRow("SELECT event_id FROM listens WHERE replay_namespace='navidrome:fixture'").Scan(&got))
	require.Greater(t, got, 9)
	for _, source := range []string{"navidrome", "unknown"} {
		provenance := "user_confirmed"
		if source == "unknown" {
			provenance = "unclassified"
		}
		_, err = raw.Exec("UPDATE listens SET source=?,provenance=? WHERE event_id=6", source, provenance)
		require.NoError(t, err)
		inserted, err := s.InsertListen(ctx, key)
		require.NoError(t, err)
		require.False(t, inserted)
	}
	_, err = raw.Exec("UPDATE listens SET replay_namespace='navidrome:fixture' WHERE event_id=6")
	require.ErrorContains(t, err, "listening replay identity is immutable")
	conflict := key
	conflict.Time = key.Time.Add(time.Second)
	_, err = s.InsertListen(ctx, conflict)
	require.Error(t, err)
	// A merge can leave indistinguishable keyless rows. A retry must not pretend
	// it can identify which existing observation the caller meant.
	_, err = raw.Exec(`INSERT INTO listens(track_id,listened_at,user_id) VALUES(2,1700000000,1)`)
	require.NoError(t, err)
	require.NoError(t, s.MergeTracks(ctx, 2, 1))
	legacy := db.SaveListenOpts{TrackID: 1, UserID: 1, Time: key.Time}
	inserted, err = s.InsertListen(ctx, legacy)
	require.ErrorIs(t, err, db.ErrAmbiguousListen)
	require.False(t, inserted)
	verifyEventIntegrity(t, raw)
}
