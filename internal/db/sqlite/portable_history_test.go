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
	preview, err := dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file), true)
	require.NoError(t, err)
	require.Equal(t, portable.Result{Preview: true, Inserted: 3}, preview)
	n, err := dst.Count("SELECT count(*) FROM listens WHERE user_id=2")
	require.NoError(t, err)
	require.Zero(t, n)
	result, err := dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file), false)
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
	result, err = dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file), false)
	require.NoError(t, err)
	require.Equal(t, portable.Result{Replays: 3}, result)
	var source string
	var track int
	require.NoError(t, dst.db.QueryRow("SELECT source,track_id FROM listens WHERE user_id=2 AND client=''").Scan(&source, &track))
	require.Equal(t, "navidrome", source)
	require.Equal(t, 50, track)
	result, err = src.RestorePortableHistory(ctx, 1, bytes.NewReader(file), false)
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
	result, err := dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file[:len(file)-3]), false)
	require.ErrorIs(t, err, portable.ErrInvalid)
	require.EqualValues(t, 1, result.Rejected)
	result, err = dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file), false)
	require.ErrorIs(t, err, portable.ErrConflict)
	require.EqualValues(t, 1, result.Conflicts)
	require.Zero(t, result.Inserted)
	count, err := dst.Count("SELECT count(*) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.NoError(t, dst.Exec("DELETE FROM listens"))
	result, err = dst.RestorePortableHistory(ctx, 2, bytes.NewReader(file), false)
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
	result, err = dst.RestorePortableHistory(ctx, 2, &corrupt, false)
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
	for i, e := range events {
		require.EqualValues(t, i+1, e.ID)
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
			result, err := dst.RestorePortableHistory(ctx, 2, file, false)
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
