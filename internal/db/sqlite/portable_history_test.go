package sqlite

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/portable"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func portableFixture(t testing.TB) *Sqlite {
	t.Helper()
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "history.sqlite"))
	raw.SetMaxOpenConns(4)
	_, err := raw.Exec("PRAGMA journal_mode=WAL")
	require.NoError(t, err)
	require.NoError(t, goose.Up(raw, "."))
	s := &Sqlite{db: raw}
	require.NoError(t, s.Exec("INSERT INTO users(id,username,password) VALUES (1,'fixture-a','secret-password-a'),(2,'fixture-b','secret-password-b')"))
	return s
}

func portableDump(t testing.TB, s *Sqlite, owner int32) []byte {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, s.ExportPortableHistory(context.Background(), owner, &out))
	return out.Bytes()
}

func portableEvents(t testing.TB, file []byte) (catalog []portable.Catalog, events []portable.Event) {
	t.Helper()
	require.NoError(t, portable.Read(bytes.NewReader(file), func(c portable.Catalog, _ []byte) error { catalog = append(catalog, c); return nil },
		func(e portable.Event, _ []byte) error { events = append(events, e); return nil }))
	return
}

func TestPortableHistoryRoundTrip(t *testing.T) {
	src, dst := portableFixture(t), portableFixture(t)
	ctx := t.Context()
	require.NoError(t, src.Exec(`
		INSERT INTO artists(id,musicbrainz_id) VALUES(1,'32c3c127-cfb0-4720-9f8c-88f25796beab'),(2,NULL);
		INSERT INTO artist_aliases VALUES(1,'Artist','fixture',1),(2,'Guest','fixture',1);
		INSERT INTO releases(id,various_artists) VALUES(1,1);
		INSERT INTO release_aliases VALUES(1,'Album','fixture',1);
		INSERT INTO artist_releases VALUES(1,1,1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,181);
		INSERT INTO track_aliases VALUES(1,'Song','fixture',1),(1,'Song alt name','fixture',0);
		INSERT INTO artist_tracks VALUES(1,1,1),(2,1,0);
		INSERT INTO api_keys(key,user_id,created_at,label) VALUES('test-api-secret',1,1,'test-key-label');
		INSERT INTO sessions VALUES('test-session-secret',1,1,9999999999,0);
		INSERT INTO listens(track_id,listened_at,user_id,client,source,provenance,ingestion,measured_ms,replay_namespace,external_key) VALUES
		(1,100,1,'','unknown','unclassified','listenbrainz',NULL,'legacy',NULL),
		(1,100,1,?,'navidrome','connection','listenbrainz',0,'legacy',NULL),
		(1,100,1,'extended','spotify','import_format','spotify_import',12345,'spotify:test','genuine-event'),
		(1,100,2,'other private client','unknown','unclassified','listenbrainz',NULL,'legacy',NULL);
	`, strings.Repeat("界", 1600)))
	require.NoError(t, dst.Exec(`
		INSERT INTO artists(id) VALUES(50);
		INSERT INTO releases(id) VALUES(50);
		INSERT INTO tracks(id,release_id,duration) VALUES(50,50,400);
		INSERT INTO listens(event_id,track_id,listened_at,user_id) VALUES(50,50,500,1)`))
	file := portableDump(t, src, 1)
	for _, hidden := range []string{"test-api-secret", "test-session-secret", "secret-password", "other private client", "fixture-a"} {
		require.NotContains(t, string(file), hidden)
	}
	catalog, before := portableEvents(t, file)
	require.Len(t, catalog, 4)
	require.Len(t, before, 3)
	preview, err := dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file), portable.RestoreOptions{Preview: true})
	require.NoError(t, err)
	require.Equal(t, portable.Result{Preview: true, Inserted: 3}, preview)
	n, err := dst.Count("SELECT count(*) FROM listens WHERE user_id=2")
	require.NoError(t, err)
	require.Zero(t, n)
	result, err := dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file), portable.RestoreOptions{})
	require.NoError(t, err)
	require.Equal(t, portable.Result{Inserted: 3}, result)
	got, after := portableEvents(t, portableDump(t, dst, 2))
	require.NotEqual(t, before[0].Track, after[0].Track)
	album := got[2].Ref
	for i := range catalog {
		catalog[i].Ref = got[i].Ref
	}
	catalog[2].Credits[0].Artist = got[0].Ref
	catalog[3].Credits[0].Artist = got[0].Ref
	catalog[3].Credits[1].Artist = got[1].Ref
	catalog[3].Album = album
	require.Equal(t, catalog, got)
	for i := range before {
		before[i].Track = after[i].Track
	}
	require.Equal(t, before, after)
	var minID, total int
	require.NoError(t, dst.db.QueryRow(`SELECT MIN(event_id),SUM(duration)
		FROM listens l JOIN tracks ON track_id=id WHERE l.user_id=2`).Scan(&minID, &total))
	require.Greater(t, minID, 50)
	require.Equal(t, 181*3, total)

	// Later source correction and track merge/editor decisions take precedence.
	require.NoError(t, dst.Exec(`UPDATE listens SET source='navidrome',provenance='user_confirmed',track_id=50 WHERE user_id=2 AND client=''`))
	result, err = dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file), portable.RestoreOptions{})
	require.NoError(t, err)
	require.Equal(t, portable.Result{Replays: 3}, result)
	var source string
	var track int
	require.NoError(t, dst.db.QueryRow("SELECT source,track_id FROM listens WHERE user_id=2 AND client=''").Scan(&source, &track))
	require.Equal(t, "navidrome", source)
	require.Equal(t, 50, track)
	result, err = src.RestorePortableHistory(ctx, 1, bytes.NewReader(file), portable.RestoreOptions{})
	require.NoError(t, err)
	require.Equal(t, portable.Result{Replays: 3}, result)
	verifyEventIntegrity(t, dst.db)
}

func TestPortableHistoryConflictsAndRecovery(t *testing.T) {
	src, dst := portableFixture(t), portableFixture(t)
	ctx := t.Context()
	for _, s := range []*Sqlite{src, dst} {
		require.NoError(t, s.Exec("INSERT INTO releases(id) VALUES(1); INSERT INTO tracks(id,release_id) VALUES(1,1)"))
	}
	require.NoError(t, src.Exec(`INSERT INTO listens(track_id,user_id,listened_at,replay_namespace,external_key) VALUES
		(1,1,10,'legacy',NULL),(1,1,20,'spotify:source','same-external')`))
	require.NoError(t, dst.Exec(`INSERT INTO listens(track_id,user_id,listened_at,replay_namespace,external_key) VALUES
		(1,2,20,'spotify:source','same-external')`))
	file := portableDump(t, src, 1)
	result, err := dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file[:len(file)-3]), portable.RestoreOptions{})
	require.ErrorIs(t, err, portable.ErrInvalid)
	require.EqualValues(t, 1, result.Rejected)
	result, err = dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file), portable.RestoreOptions{})
	require.ErrorIs(t, err, portable.ErrConflict)
	require.EqualValues(t, 1, result.Conflicts)
	require.Zero(t, result.Inserted)
	count, err := dst.Count("SELECT count(*) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.NoError(t, dst.Exec("DELETE FROM listens"))
	result, err = dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file), portable.RestoreOptions{})
	require.NoError(t, err)
	require.EqualValues(t, 2, result.Inserted)

	catalog, events := portableEvents(t, file)
	events[0].Client = "different immutable evidence"
	var corrupt bytes.Buffer
	w, err := portable.NewEncoder(&corrupt)
	require.NoError(t, err)
	for _, c := range catalog {
		require.NoError(t, w.Write(c))
	}
	for _, e := range events {
		require.NoError(t, w.Write(e))
	}
	require.NoError(t, w.Close())
	result, err = dst.RestorePortableHistory(ctx, 2, &corrupt, portable.RestoreOptions{})
	require.ErrorIs(t, err, portable.ErrConflict)
	require.EqualValues(t, 1, result.Conflicts)
	count, err = dst.Count("SELECT count(*) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 2, count)
}

type pausedPortableWriter struct {
	out             bytes.Buffer
	started, resume chan struct{}
	flushed         bool
	discard         bool
}

func (w *pausedPortableWriter) Write(p []byte) (int, error) {
	if !w.flushed {
		w.flushed = true
		close(w.started)
		<-w.resume
	}
	if w.discard {
		return len(p), nil
	}
	return w.out.Write(p)
}

func TestPortableHistoryConcurrentSnapshot(t *testing.T) {
	src := portableFixture(t)
	require.NoError(t, src.Exec(`INSERT INTO releases(id) VALUES(1); INSERT INTO tracks(id,release_id,duration) VALUES(1,1,180);
		WITH RECURSIVE series(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM series WHERE i<1550)
		INSERT INTO listens(track_id,user_id,listened_at,client) SELECT 1,1,100,'loop' FROM series;`))
	writer := &pausedPortableWriter{started: make(chan struct{}), resume: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- src.ExportPortableHistory(t.Context(), 1, writer) }()
	select {
	case err := <-done:
		t.Fatalf("export stopped before its first write: %v", err)
	case <-writer.started:
	}
	err := src.Exec(`UPDATE listens SET source='navidrome',provenance='user_confirmed' WHERE event_id=1;
		INSERT INTO listens(track_id,user_id,listened_at) VALUES(1,1,101);
		DELETE FROM listens WHERE event_id=2;
		UPDATE tracks SET duration=999 WHERE id=1`)
	close(writer.resume)
	require.NoError(t, err)
	require.NoError(t, <-done)
	catalog, events := portableEvents(t, writer.out.Bytes())
	require.Len(t, events, 1550)
	require.EqualValues(t, 180, catalog[1].Duration)
	origins := make(map[string]bool)
	for _, e := range events {
		require.False(t, origins[e.Origin])
		origins[e.Origin] = true
		require.Equal(t, "unknown", e.Source)
		require.EqualValues(t, 100, *e.Second)
	}
}

func TestPortableHistoryMigrationAndForwardRecovery(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "existing.sqlite"))
	require.NoError(t, goose.UpTo(raw, ".", 8))
	_, err := raw.Exec(`INSERT INTO users(id,username,password) VALUES(1,'fixture','fixture');
   INSERT INTO releases(id) VALUES(1); INSERT INTO tracks(id,release_id) VALUES(1,1);
   INSERT INTO listens(event_id,track_id,user_id,listened_at,client) VALUES(61,1,1,-7,'original');`)
	require.NoError(t, err)
	require.NoError(t, goose.Up(raw, "."))
	store := &Sqlite{db: raw}
	first := portableDump(t, store, 1)
	require.NoError(t, goose.Up(raw, "."))
	require.Equal(t, first, portableDump(t, store, 1))
	_, events := portableEvents(t, first)
	require.Len(t, events, 1)
	require.EqualValues(t, 61, events[0].ID)
	require.EqualValues(t, -7, *events[0].Second)
	require.Equal(t, "original", events[0].Client)
	require.Error(t, goose.DownTo(raw, ".", 8))
	require.Equal(t, first, portableDump(t, store, 1))
	verifyEventIntegrity(t, raw)
}

func TestPortableHistoryDivergentClones(t *testing.T) {
	base := portableFixture(t)
	require.NoError(t, base.Exec(`INSERT INTO releases(id) VALUES(1);
  INSERT INTO tracks(id,release_id,duration) VALUES(1,1,180),(2,1,200);
  INSERT INTO track_aliases VALUES(1,'First track','test',1),(2,'Second track','test',1);
  INSERT INTO listens(track_id,user_id,listened_at) VALUES(1,1,10)`))
	clone := func() *Sqlite {
		file := filepath.Join(t.TempDir(), "copy.sqlite")
		require.NoError(t, base.Exec("VACUUM INTO ?", file))
		return &Sqlite{db: eventDatabase(t, file)}
	}
	a, b := clone(), clone()
	ctx := t.Context()
	for i, store := range []*Sqlite{a, b} {
		require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{TrackID: int32(i + 1), UserID: 1, Time: time.Unix(20, 0)}))
	}
	data := portableDump(t, a, 1)
	_, left := portableEvents(t, data)
	_, right := portableEvents(t, portableDump(t, b, 1))
	require.Equal(t, left[0], right[0])
	require.NotEqual(t, left[1].Origin, right[1].Origin)
	result, err := b.RestorePortableHistory(ctx, 1, bytes.NewReader(data), portable.RestoreOptions{})
	require.NoError(t, err)
	require.Equal(t, portable.Result{Inserted: 1, Replays: 1}, result)
	// Retry a live legacy submission after restore using its original track.
	require.NoError(t, b.SaveListen(ctx, db.SaveListenOpts{TrackID: 1, UserID: 1, Time: time.Unix(20, 0)}))
	require.NoError(t, b.SaveListen(ctx, db.SaveListenOpts{TrackID: 1, UserID: 1, Time: time.Unix(21, 0)}))
	exported := portableDump(t, b, 1)
	_, all := portableEvents(t, exported)
	require.Len(t, all, 4)
	require.Equal(t, left[1], all[1])
	require.Equal(t, right[1], all[2])
	c := portableFixture(t)
	result, err = c.RestorePortableHistory(ctx, 1, bytes.NewReader(exported), portable.RestoreOptions{})
	require.NoError(t, err)
	require.EqualValues(t, 4, result.Inserted)
	_, roundTrip := portableEvents(t, portableDump(t, c, 1))
	require.Len(t, roundTrip, 4)
	for i := range all {
		all[i].Track = roundTrip[i].Track
	}
	require.Equal(t, all, roundTrip)
	verifyEventIntegrity(t, c.db)
}

func TestPortableHistoryLegacyIdentityCollisionMigration(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "schema-009.sqlite"))
	require.NoError(t, goose.UpTo(raw, ".", 9))
	_, err := raw.Exec(`INSERT INTO users(id,username,password) VALUES(1,'fixture','fixture');
  INSERT INTO releases(id) VALUES(1); INSERT INTO tracks(id,release_id) VALUES(1,1);
  INSERT INTO listens(event_id,track_id,user_id,listened_at) VALUES(2,1,1,20);
  INSERT INTO listens(event_id,track_id,user_id,listened_at,portable_origin,portable_event)
  SELECT 3,1,1,30,origin,2 FROM portable_instance;`)
	require.NoError(t, err)
	require.NoError(t, goose.Up(raw, "."))
	s := &Sqlite{db: raw}
	catalog, events := portableEvents(t, portableDump(t, s, 1))
	require.Len(t, events, 2)
	require.NotEqual(t, events[0].Origin, events[1].Origin)
	// Recreate a schema-009 portable record without immutable evidence.
	legacy := events[1]
	legacy.RecordingEvidence = nil
	var file bytes.Buffer
	writer, err := portable.NewEncoder(&file)
	require.NoError(t, err)
	for _, entry := range catalog {
		require.NoError(t, writer.Write(entry))
	}
	require.NoError(t, writer.Write(legacy))
	require.NoError(t, writer.Close())
	_, err = s.RestorePortableHistory(t.Context(), 1, bytes.NewReader(file.Bytes()), portable.RestoreOptions{})
	require.ErrorIs(t, err, portable.ErrConflict)
	dest := portableFixture(t)
	result, err := dest.RestorePortableHistory(t.Context(), 1, bytes.NewReader(file.Bytes()), portable.RestoreOptions{})
	require.NoError(t, err)
	require.EqualValues(t, 1, result.Inserted)
	_, err = dest.RestorePortableHistory(t.Context(), 1, bytes.NewReader(file.Bytes()), portable.RestoreOptions{})
	require.ErrorIs(t, err, portable.ErrConflict)
	require.Error(t, s.Exec("UPDATE listens SET portable_event=10 WHERE event_id=2"))
	require.Error(t, s.Exec(`INSERT INTO listens(track_id,user_id,listened_at,portable_origin,portable_event)
    SELECT 1,1,99,portable_origin,portable_event FROM listens WHERE event_id=3`))
	verifyEventIntegrity(t, raw)
}

func TestPortableHistoryCatalogAliasProvenance(t *testing.T) {
	src, dst := portableFixture(t), portableFixture(t)
	for _, s := range []*Sqlite{src, dst} {
		require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES(1); INSERT INTO artist_aliases VALUES(1,'Artist','original',1);
   INSERT INTO releases(id) VALUES(1); INSERT INTO artist_releases VALUES(1,1,1);
   INSERT INTO release_aliases VALUES(1,'Album','original',1);
   INSERT INTO tracks(id,release_id,duration) VALUES(1,1,180);
   INSERT INTO track_aliases VALUES(1,'Track','original',1);
   INSERT INTO artist_tracks VALUES(1,1,1)`))
	}
	require.NoError(t, src.Exec("INSERT INTO listens(track_id,user_id,listened_at) VALUES(1,1,55)"))
	require.NoError(t, dst.Exec("UPDATE artist_aliases SET source='local'; UPDATE release_aliases SET source='local'; UPDATE track_aliases SET source='local'"))
	file := portableDump(t, src, 1)
	ctx := t.Context()
	result, err := dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file), portable.RestoreOptions{})
	require.NoError(t, err)
	require.EqualValues(t, 1, result.Inserted)
	for _, table := range []string{"artist_aliases", "release_aliases", "track_aliases"} {
		var total int
		var source string
		require.NoError(t, dst.db.QueryRow("SELECT count(*),min(source) FROM "+table).Scan(&total, &source))
		require.Equal(t, 1, total)
		require.Equal(t, "local", source)
	}
	require.NoError(t, dst.Exec("INSERT INTO artists(id) VALUES(2); INSERT INTO artist_aliases VALUES(2,'Artist','other',1)"))
	result, err = dst.RestorePortableHistory(ctx, 1, bytes.NewReader(file), portable.RestoreOptions{})
	require.ErrorIs(t, err, portable.ErrConflict)
	require.EqualValues(t, 1, result.Conflicts)
	require.Zero(t, result.Inserted)
	n, err := dst.Count("SELECT count(*) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 1, n)
}

func BenchmarkPortableHistory(b *testing.B) {
	src := portableFixture(b)
	require.NoError(b, src.Exec(`INSERT INTO artists(id) VALUES(1); INSERT INTO artist_aliases VALUES(1,'Fixture Artist','fixture',1);
		INSERT INTO releases(id) VALUES(1); INSERT INTO artist_releases VALUES(1,1,1);
		WITH RECURSIVE series(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM series WHERE i<9000)
		INSERT INTO tracks(id,release_id,duration) SELECT i,1,180+(i%91) FROM series;
		INSERT INTO track_aliases SELECT id,printf('Track %d',id),'fixture',1 FROM tracks;
		INSERT INTO artist_tracks(track_id,artist_id,is_primary) SELECT id,1,1 FROM tracks;
		WITH RECURSIVE series(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM series WHERE i<260000)
		INSERT INTO listens(track_id,user_id,listened_at,client,measured_ms) SELECT 1+(i%9000),1,1700000000+i,'fixture',i%200000 FROM series;`))
	ctx := context.Background()
	file, err := os.Create(filepath.Join(b.TempDir(), "export.ndjson"))
	require.NoError(b, err)
	b.Cleanup(func() { file.Close() })
	require.NoError(b, src.ExportPortableHistory(ctx, 1, file))
	stat, err := file.Stat()
	require.NoError(b, err)
	b.Run("export", func(b *testing.B) {
		b.SetBytes(stat.Size())
		for range b.N {
			require.NoError(b, src.ExportPortableHistory(ctx, 1, io.Discard))
		}
	})
	b.Run("restore", func(b *testing.B) {
		b.SetBytes(stat.Size())
		for i := range b.N {
			b.StopTimer()
			dst := portableFixture(b)
			_, err = file.Seek(0, io.SeekStart)
			require.NoError(b, err, "iteration %d", i)
			b.StartTimer()
			result, err := dst.RestorePortableHistory(ctx, 2, file, portable.RestoreOptions{})
			require.NoError(b, err)
			require.EqualValues(b, 260000, result.Inserted)
		}
	})
	b.Run("write-with-export-snapshot", func(b *testing.B) {
		var elapsed time.Duration
		for i := range b.N {
			writer := &pausedPortableWriter{started: make(chan struct{}), resume: make(chan struct{})}
			done := make(chan error, 1)
			writer.discard = true
			go func() { done <- src.ExportPortableHistory(ctx, 1, writer) }()
			select {
			case err := <-done:
				b.Fatalf("export stopped before writing: %v", err)
			case <-writer.started:
			}
			start := time.Now()
			err := src.Exec("INSERT INTO listens(track_id,user_id,listened_at) VALUES(1,1,?)", 1750000000+i)
			elapsed += time.Since(start)
			close(writer.resume)
			require.NoError(b, err)
			require.NoError(b, <-done)
		}
		b.ReportMetric(float64(elapsed.Microseconds())/float64(b.N), "write-us/op")
	})

}

func TestPortableV3PrecisionRoundTrip(t *testing.T) {
	src, dst, third := portableFixture(t), portableFixture(t), portableFixture(t)
	require.NoError(t, src.Exec(`INSERT INTO artists(id) VALUES(1);
		INSERT INTO artist_aliases VALUES(1,'Artist','fixture',1);
		INSERT INTO releases(id) VALUES(1);
		INSERT INTO release_aliases VALUES(1,'Album','fixture',1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,180);
		INSERT INTO track_aliases VALUES(1,'Song','fixture',1);
		INSERT INTO artist_tracks VALUES(1,1,1);
		INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos) VALUES
			(1,1,30,999999999),(1,1,30,1),(1,1,30,0),(1,1,29,NULL),(1,1,31,0)`))
	require.ErrorIs(t, src.ExportPortableHistory(t.Context(), 1, io.Discard), portable.ErrPrecision)
	var out bytes.Buffer
	require.NoError(t, src.ExportPortableHistoryVersion(t.Context(), 1, &out, portable.Version3))
	require.ErrorIs(t, func() error {
		_, err := dst.RestorePortableHistory(t.Context(), 1, bytes.NewReader(out.Bytes()), portable.RestoreOptions{MaxVersion: portable.Version2})
		return err
	}(), portable.ErrInvalid)
	restore := func(store *Sqlite, input []byte) portable.Result {
		t.Helper()
		result, err := store.RestorePortableHistory(t.Context(), 1, bytes.NewReader(input), portable.RestoreOptions{})
		require.NoError(t, err)
		return result
	}
	require.EqualValues(t, 5, restore(dst, out.Bytes()).Inserted)
	require.NoError(t, dst.Exec(`UPDATE listens SET source='navidrome',provenance='user_confirmed' WHERE listened_at_nanos=1;
		UPDATE track_aliases SET alias='Corrected Song'`))
	require.EqualValues(t, 5, restore(dst, out.Bytes()).Replays)
	var reexport bytes.Buffer
	require.NoError(t, dst.ExportPortableHistoryVersion(t.Context(), 1, &reexport, portable.Version3))
	require.EqualValues(t, 5, restore(third, reexport.Bytes()).Inserted)
	_, records := portableEvents(t, reexport.Bytes())
	require.Nil(t, records[0].Nanos)
	require.EqualValues(t, 29, *records[0].Second)
	for i, ns := range []int{0, 1, 999999999, 0} {
		require.EqualValues(t, ns, *records[i+1].Nanos)
	}
	require.Equal(t, "navidrome", records[2].Source)
	require.EqualValues(t, 31, *records[4].Second)
	require.Error(t, src.Exec("UPDATE listens SET listened_at_nanos=1000000000"))
	require.Error(t, src.Exec("UPDATE listens SET listened_at=253402300800 WHERE listened_at_nanos IS NOT NULL"))
}

func TestPreciseListeningHistoryOrderAcrossPages(t *testing.T) {
	s := portableFixture(t)
	require.NoError(t, s.Exec(`INSERT INTO releases(id) VALUES(1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,180);
		INSERT INTO track_aliases VALUES(1,'Song','fixture',1)`))
	at := time.Unix(1577836800, 0)
	opts := db.SaveListenOpts{UserID: 1, TrackID: 1, Time: at, ReplayNamespace: "fixture:precise", ExternalKey: "later"}
	later, earlier := int32(999999999), int32(1)
	opts.ListenedAtNanos = &later
	added, err := s.InsertListen(t.Context(), opts)
	require.NoError(t, err)
	require.True(t, added)
	added, err = s.InsertListen(t.Context(), opts)
	require.NoError(t, err)
	require.False(t, added)
	opts.ListenedAtNanos = &earlier
	_, err = s.InsertListen(t.Context(), opts)
	require.Error(t, err)
	opts.ExternalKey = "earlier"
	added, err = s.InsertListen(t.Context(), opts)
	require.NoError(t, err)
	require.True(t, added)
	for i, id := range []int64{1, 2} {
		page, err := s.GetListensPaginated(t.Context(), db.GetItemsOpts{Page: i + 1, Limit: 1, Timeframe: db.Timeframe{From: at, To: at}})
		require.NoError(t, err)
		require.Len(t, page.Items, 1)
		require.Equal(t, id, page.Items[0].EventID)
		require.Equal(t, at.Unix(), page.Items[0].Time.Unix())
		require.Zero(t, page.Items[0].Time.Nanosecond())
	}
}

func TestPortableRestoreReceiptMigrationAndBackup(t *testing.T) {
	dir := t.TempDir()
	raw := eventDatabase(t, filepath.Join(dir, "live.sqlite"))
	require.NoError(t, goose.UpTo(raw, ".", 18))
	s := &Sqlite{db: raw}
	require.NoError(t, s.Exec(`INSERT INTO users(id,username,password) VALUES(1,'source-fixture','password'),(2,'destination-fixture','password');
		INSERT INTO releases(id) VALUES(1); INSERT INTO tracks(id,release_id) VALUES(1,1);
		INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos,measured_ms) VALUES(1,1,123,42,789)`))
	backup := filepath.Join(dir, "pre-019.sqlite")
	require.NoError(t, s.Exec("VACUUM INTO ?", backup))
	baseline := eventDatabase(t, backup)
	version, err := goose.GetDBVersion(baseline)
	require.NoError(t, err)
	require.EqualValues(t, 18, version)

	write := func(store *Sqlite) []byte {
		t.Helper()
		var buffer bytes.Buffer
		require.NoError(t, store.ExportPortableHistoryVersion(t.Context(), 1, &buffer, portable.Version4))
		return buffer.Bytes()
	}
	expected := write(&Sqlite{db: baseline})
	require.NoError(t, goose.UpTo(raw, ".", 19))
	require.NoError(t, goose.UpTo(raw, ".", 19))
	require.Equal(t, expected, write(s))
	result, err := s.RestorePortableHistory(t.Context(), 2, bytes.NewReader(expected),
		portable.RestoreOptions{MaxVersion: portable.Version4, JobID: "verified-job"})
	require.NoError(t, err)
	require.Equal(t, portable.Result{Inserted: 1}, result)
	receipt, found, err := s.PortableRestoreReceipt(t.Context(), 2, "verified-job")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, result, receipt)
	_, found, err = s.PortableRestoreReceipt(t.Context(), 1, "verified-job")
	require.NoError(t, err)
	require.False(t, found)
	require.Error(t, goose.DownTo(raw, ".", 18))
	verifyEventIntegrity(t, raw)
	verifyEventIntegrity(t, baseline)
	var previous, upgraded int
	require.NoError(t, baseline.QueryRow("SELECT count(*) FROM listens").Scan(&previous))
	require.NoError(t, raw.QueryRow("SELECT count(*) FROM listens").Scan(&upgraded))
	require.Equal(t, 1, previous)
	require.Equal(t, 2, upgraded)
}
