package sqlite

import (
	"database/sql"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestCatalogMergePreservesListeningEvents(t *testing.T) {
	for _, operation := range []string{"tracks", "albums", "artists"} {
		t.Run(operation, func(t *testing.T) {
			s := repeatFixture(t)
			ctx := t.Context()
			_, err := s.db.Exec(`INSERT INTO releases(id) VALUES(2);
				UPDATE tracks SET release_id=2 WHERE id=3;
				INSERT OR IGNORE INTO artist_releases VALUES(1,1,1),(3,2,1);
				DELETE FROM artist_tracks WHERE track_id=2`)
			require.NoError(t, err)
			at := time.Unix(1700000000, 0)
			ms := int64(1234)
			for _, item := range []db.SaveListenOpts{
				{UserID: 1, TrackID: 1, Time: at, Client: "old  label"},
				{UserID: 2, TrackID: 2, Time: at, Source: "spotify", ReplayNamespace: "spotify", Provenance: "import_format", Ingestion: "fixture", MeasuredMS: &ms, ExternalKey: "fixture"},
			} {
				require.NoError(t, s.SaveListen(ctx, item))
			}
			type identity struct {
				id, owner, second                     int64
				client, source, provenance, ingestion string
				ms                                    sql.NullInt64
				external                              sql.NullString
			}
			events := func() []identity {
				rows, err := s.db.QueryContext(ctx, `SELECT event_id,user_id,listened_at,client,source,provenance,ingestion,measured_ms,external_key
					FROM listens ORDER BY event_id`)
				require.NoError(t, err)
				defer rows.Close()
				var out []identity
				for rows.Next() {
					var e identity
					require.NoError(t, rows.Scan(&e.id, &e.owner, &e.second, &e.client, &e.source, &e.provenance, &e.ingestion, &e.ms, &e.external))
					out = append(out, e)
				}
				require.NoError(t, rows.Err())
				return out
			}
			before := events()
			require.Len(t, before, 2)
			switch operation {
			case "tracks":
				require.Error(t, s.MergeTracks(ctx, 1, 404))
				require.Equal(t, before, events())
				require.NoError(t, s.MergeTracks(ctx, 1, 2))
				var moved int
				require.NoError(t, s.db.QueryRow("SELECT COUNT(*) FROM listens WHERE track_id=2").Scan(&moved))
				require.Equal(t, 2, moved)
			case "albums":
				require.NoError(t, s.MergeAlbums(ctx, 1, 2, false))
			case "artists":
				require.NoError(t, s.MergeArtists(ctx, 1, 2, false))
			}
			require.Equal(t, before, events())
			verifyEventIntegrity(t, s.db)
		})
	}
}

func TestExplicitArtistDeletionKeepsSoleReleaseCascade(t *testing.T) {
	s := repeatFixture(t)
	require.NoError(t, s.Exec(`DELETE FROM artist_releases WHERE release_id=1 AND artist_id<>1;
		INSERT OR IGNORE INTO artist_releases VALUES(1,1,1)`))
	recordRepeats(t, s, 1, 1, 1000)
	require.NoError(t, s.DeleteArtist(t.Context(), 1))
	count, err := s.Count("SELECT COUNT(*) FROM listens")
	require.NoError(t, err)
	require.Zero(t, count)
}
