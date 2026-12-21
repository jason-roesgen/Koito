package sqlite

import (
	"bytes"
	"testing"

	"github.com/gabehf/koito/internal/portable"
	"github.com/stretchr/testify/require"
)

func TestPortableV4CatalogDuration(t *testing.T) {
	for _, test := range []struct {
		name               string
		incoming, existing int
		both, destination  string
		conflict, separate bool
	}{
		{name: "unknown incoming", existing: 212},
		{name: "both unknown"},
		{name: "known equal", incoming: 212, existing: 212},
		{name: "unknown existing", incoming: 212, conflict: true},
		{name: "one second difference", incoming: 211, existing: 212, conflict: true},
		{name: "no millisecond conversion", incoming: 212000, existing: 212, conflict: true},
		{name: "negative is not missing", incoming: -1, existing: 212, conflict: true},
		{name: "matching MBID", existing: 212, both: "UPDATE tracks SET musicbrainz_id='fbd01fb6-8969-431b-a486-9280f0b72308'"},
		{name: "MBID incompatible lengths", incoming: 211, existing: 212, both: "UPDATE tracks SET musicbrainz_id='fbd01fb6-8969-431b-a486-9280f0b72308'", conflict: true},
		{name: "MBID incompatible mix", existing: 212, both: "UPDATE tracks SET musicbrainz_id='fbd01fb6-8969-431b-a486-9280f0b72308'", destination: "UPDATE track_aliases SET alias='Title (Mix)'", conflict: true},
		{name: "anonymous release", existing: 212, both: "DELETE FROM release_aliases", conflict: true},
		{name: "missing artist", existing: 212, both: "DELETE FROM artist_tracks", conflict: true},
		{name: "no title", existing: 212, both: "DELETE FROM track_aliases", conflict: true},
		{name: "alternate edition", existing: 212, destination: "UPDATE release_aliases SET alias='Alternate edition'", separate: true},
		{name: "different mix", existing: 212, destination: "UPDATE track_aliases SET alias='Title (Mix)'", separate: true},
		{name: "multiple candidates", existing: 212, destination: `INSERT INTO tracks(id,release_id,duration) VALUES(2,1,0);
            INSERT INTO track_aliases VALUES(2,'Title','other',1); INSERT INTO artist_tracks VALUES(1,2,1)`, conflict: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			src, dst := portableFixture(t), portableFixture(t)
			for _, s := range []*Sqlite{src, dst} {
				require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES(1); INSERT INTO artist_aliases VALUES(1,'Artist','fixture',1);
                    INSERT INTO releases(id) VALUES(1); INSERT INTO release_aliases VALUES(1,'Album','fixture',1);
                    INSERT INTO tracks(id,release_id) VALUES(1,1); INSERT INTO track_aliases VALUES(1,'Title','fixture',1);
                    INSERT INTO artist_tracks VALUES(1,1,1);`+test.both))
			}
			require.NoError(t, src.Exec("UPDATE tracks SET duration=?", test.incoming))
			require.NoError(t, dst.Exec("UPDATE tracks SET duration=?", test.existing))
			if test.destination != "" {
				require.NoError(t, dst.Exec(test.destination))
			}
			require.NoError(t, src.Exec(`INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos,measured_ms,source,provenance,ingestion)
                VALUES(1,1,500,123,45901,'spotify','import_format','spotify_import')`))
			require.NoError(t, dst.Exec(`INSERT INTO listens(track_id,user_id,listened_at,source,provenance,ingestion)
                VALUES(1,2,500,'navidrome','connection','listenbrainz')`))
			var stream bytes.Buffer
			require.NoError(t, src.ExportPortableHistoryVersion(ctx, 1, &stream, portable.Version4))
			before := portableDump(t, dst, 2)
			for pass := 0; pass < 3; pass++ {
				result, err := dst.RestorePortableHistory(ctx, 2, bytes.NewReader(stream.Bytes()), portable.RestoreOptions{Preview: pass == 0})
				if pass == 0 || test.conflict {
					require.Equal(t, before, portableDump(t, dst, 2))
				}
				if test.conflict {
					require.ErrorIs(t, err, portable.ErrConflict)
					require.Zero(t, result.Inserted)
					if pass == 1 {
						return
					}
					continue
				}
				require.NoError(t, err)
				if pass < 2 {
					require.EqualValues(t, 1, result.Inserted)
				} else {
					require.Zero(t, result.Inserted)
					require.EqualValues(t, 1, result.Replays)
				}
			}
			var count, length, spotifyTrack int
			require.NoError(t, dst.db.QueryRow("SELECT count(*),min(duration) FILTER(WHERE id=1) FROM tracks").Scan(&count, &length))
			require.Equal(t, test.existing, length)
			require.NoError(t, dst.db.QueryRow(`SELECT track_id FROM listens WHERE user_id=2 AND source='spotify' AND
                provenance='import_format' AND listened_at=500 AND listened_at_nanos=123 AND measured_ms=45901`).Scan(&spotifyTrack))
			require.Equal(t, test.separate, spotifyTrack != 1)
			require.Equal(t, spotifyTrack, count)
			n, err := dst.Count("SELECT count(*) FROM listens WHERE user_id=2 AND track_id=1 AND source='navidrome' AND measured_ms IS NULL")
			require.NoError(t, err)
			require.Equal(t, 1, n)
		})
	}
}
