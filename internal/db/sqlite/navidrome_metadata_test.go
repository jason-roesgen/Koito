package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	migrations "github.com/gabehf/koito/db/migrations_sqlite"
	"github.com/gabehf/koito/internal/db"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestMetadataMigrationAndAtomicRefresh(t *testing.T) {
	ctx := context.Background()
	raw, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "existing.db")+"?_pragma=foreign_keys(ON)")
	require.NoError(t, err)
	t.Cleanup(func() { raw.Close() })
	raw.SetMaxOpenConns(1)
	goose.SetBaseFS(migrations.Files)
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.UpTo(raw, ".", 2))
	store := &Sqlite{db: raw}
	require.NoError(t, store.Exec(`
		INSERT INTO users(id,username,password) VALUES (1,'test','test');
		INSERT INTO releases(id) VALUES (1);
		INSERT INTO tracks(id,release_id,duration) VALUES (1,1,200);
		INSERT INTO listens(track_id,listened_at,user_id) VALUES (1,100,1)
	`))
	require.NoError(t, goose.UpTo(raw, ".", 3))
	catalog, err := store.LoadMetadataCatalog(ctx, "library")
	require.NoError(t, err)
	require.Equal(t, db.MetadataWeight{Plays: 1, Seconds: 200}, catalog.Weights[1])
	plan := db.MetadataSnapshot{Source: "library", ObservedAt: 10, Catalog: catalog.Tracks, Report: "{}",
		Albums: []db.MetadataEdition{{ExternalID: "album", JSON: "{}"}},
		Tracks: []db.MetadataLink{{TrackID: 1, ExternalID: "song", AlbumID: "album", Method: "metadata", JSON: "{}"}},
	}
	require.NoError(t, store.SaveMetadataSnapshot(ctx, plan))
	plan.ObservedAt++
	require.NoError(t, store.SaveMetadataSnapshot(ctx, plan))
	var updated int64
	require.NoError(t, store.QueryRow("SELECT updated_at FROM navidrome_track_metadata").Scan(&updated))
	require.EqualValues(t, 10, updated)
	require.NoError(t, store.Exec("UPDATE tracks SET duration=201"))
	plan.Albums, plan.Tracks = nil, nil
	require.ErrorIs(t, store.SaveMetadataSnapshot(ctx, plan), db.ErrMetadataCatalogChanged)
	catalog, err = store.LoadMetadataCatalog(ctx, "library")
	require.NoError(t, err)
	require.Len(t, catalog.Previous, 1)
	plan.Catalog = catalog.Tracks
	require.NoError(t, store.SaveMetadataSnapshot(ctx, plan))
	var count int
	require.NoError(t, store.QueryRow("SELECT COUNT(*) FROM navidrome_album_metadata").Scan(&count))
	require.Zero(t, count)
	require.NoError(t, goose.DownTo(raw, ".", 2))
	require.NoError(t, store.QueryRow("SELECT COUNT(*) FROM listens").Scan(&count))
	require.Equal(t, 1, count)
}
