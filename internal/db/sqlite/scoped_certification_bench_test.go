package sqlite

import (
	"database/sql"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func BenchmarkScopedCertifications(b *testing.B) {
	dsn := seedHallBenchmark(b, 13)
	raw, err := sql.Open("sqlite", dsn)
	require.NoError(b, err)
	defer raw.Close()
	_, err = raw.Exec(`UPDATE listens SET
			source=CASE WHEN event_id%10<5 THEN 'navidrome' WHEN event_id%10<8 THEN 'spotify' ELSE 'unknown' END,
			provenance=CASE WHEN event_id%10<8 THEN 'user_confirmed' ELSE 'unclassified' END;
			WITH RECURSIVE ids(i) AS (VALUES(2) UNION ALL SELECT i+1 FROM ids WHERE i<819)
				INSERT INTO releases(id) SELECT i FROM ids;
			UPDATE tracks SET release_id=(id-1)/10+1;
			ANALYZE`)
	require.NoError(b, err)
	s := &Sqlite{db: raw}
	scope, err := db.NewAnalyticsScope(1, []string{"navidrome", "spotify"})
	require.NoError(b, err)
	filter, args, err := certificationEventFilter(&scope, time.Now().Unix())
	require.NoError(b, err)
	for name, query := range map[string]string{
		"eligibility": "SELECT l.track_id,COUNT(*) FROM listens l WHERE " + filter + " GROUP BY l.track_id",
		"crossing":    "SELECT l.listened_at FROM listens l WHERE l.track_id=25 AND " + filter + " ORDER BY l.listened_at LIMIT 1",
		"history":     "SELECT t.id,l.listened_at FROM listens l JOIN tracks t ON t.id=l.track_id WHERE " + filter + " ORDER BY t.id,l.listened_at",
	} {
		rows, err := raw.Query("EXPLAIN QUERY PLAN "+query, args...)
		require.NoError(b, err)
		for rows.Next() {
			var id, parent, unused int
			var detail string
			require.NoError(b, rows.Scan(&id, &parent, &unused, &detail))
			b.Log(name, detail)
		}
		require.NoError(b, rows.Err())
		require.NoError(b, rows.Close())
	}
	start := time.Date(2023, time.November, 1, 0, 0, 0, 0, time.UTC)
	for _, metric := range []string{db.CertificationPlays, db.CertificationTime} {
		for _, name := range []string{"directory", "monthly-history", "track", "album", "featured-artist"} {
			b.Run(metric+"/"+name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					switch name {
					case "directory":
						res, err := s.GetHallOfFame(b.Context(), db.HallOfFameOpts{Scope: &scope, Metric: metric, View: "songs", Page: 2})
						require.NoError(b, err)
						require.NotEmpty(b, res.Songs)
					case "monthly-history":
						_, err := s.GetScopedAchievementHistory(b.Context(), scope, start, start.AddDate(0, 1, 0), metric, 1)
						require.NoError(b, err)
					case "track":
						_, err := s.GetScopedTrackCertifications(b.Context(), scope, 27, metric)
						require.NoError(b, err)
					case "album":
						_, err := s.GetScopedCollectionCertifications(b.Context(), scope, db.AnalyticsEntity{Kind: "album", ID: 3}, metric)
						require.NoError(b, err)
					case "featured-artist":
						_, err := s.GetScopedCollectionCertifications(b.Context(), scope, db.AnalyticsEntity{Kind: "artist", ID: 1}, metric)
						require.NoError(b, err)
					}
				}
			})
		}
	}
}
