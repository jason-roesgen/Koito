package sqlite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

// Run with -benchtime=1x. Timings exclude fixture setup; migration includes WAL writes.
// This is an offline synthetic benchmark, with no configurable database destination.
func BenchmarkListeningEventUpgrade(b *testing.B) {
	for range b.N {
		path := filepath.Join(b.TempDir(), "synthetic.db")
		raw := eventDatabase(b, path)
		raw.SetMaxOpenConns(1)
		_, err := raw.Exec("PRAGMA journal_mode=WAL")
		require.NoError(b, err)
		require.NoError(b, goose.UpTo(raw, ".", 4))
		_, err = raw.Exec(`INSERT INTO users(id,username,password) VALUES(1,'fixture','fixture');
            INSERT INTO releases(id) VALUES(1);
            WITH RECURSIVE seq(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM seq WHERE i<9000)
            INSERT INTO tracks(id,release_id,duration) SELECT i,1,120+i%241 FROM seq;
            WITH RECURSIVE seq(i) AS (VALUES(0) UNION ALL SELECT i+1 FROM seq WHERE i<259999)
            INSERT INTO listens(track_id,listened_at,user_id,client)
            SELECT CASE WHEN i%3=0 THEN (i/3)%100+1 ELSE i%9000+1 END,1640995200+i*360,1,'fixture' FROM seq`)
		require.NoError(b, err)
		store := &Sqlite{db: raw}
		measure := func(label string, modern bool) {
			b.Helper()
			_, err := raw.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
			require.NoError(b, err)
			info, err := os.Stat(path)
			require.NoError(b, err)
			b.ReportMetric(float64(info.Size()), label+"-db-bytes")
			// Grouped time rankings exercise one catalog join per event and top-N ordering.
			query := `SELECT t.id,SUM(max(0,t.duration)) AS seconds FROM listens l
                JOIN tracks t ON t.id=l.track_id WHERE l.listened_at BETWEEN ? AND ?
                GROUP BY t.id ORDER BY seconds DESC,t.id LIMIT 100`
			var samples []time.Duration
			var reference string
			for range 6 {
				started := time.Now()
				rows, err := raw.Query(query, 1640995200, 1740000000)
				require.NoError(b, err)
				var result string
				for rows.Next() {
					var id, sec int64
					require.NoError(b, rows.Scan(&id, &sec))
					result += fmt.Sprintf("%d=%d;", id, sec)
				}
				require.NoError(b, rows.Err())
				require.NoError(b, rows.Close())
				samples = append(samples, time.Since(started))
				if reference == "" {
					reference = result
				}
				require.Equal(b, reference, result)
			}
			b.ReportMetric(float64(samples[0].Microseconds())/1000, label+"-first-rank-ms")
			slices.Sort(samples[1:])
			b.ReportMetric(float64(samples[3].Microseconds())/1000, label+"-warm-rank-ms")
			for _, q := range []string{query, `SELECT track_id FROM listens WHERE track_id=? AND listened_at=?`} {
				rows, err := raw.Query("EXPLAIN QUERY PLAN "+q, 1640995200, 1740000000)
				require.NoError(b, err)
				for rows.Next() {
					var a, c, d int
					var plan string
					require.NoError(b, rows.Scan(&a, &c, &d, &plan))
					b.Log(label, plan)
				}
				require.NoError(b, rows.Err())
				require.NoError(b, rows.Close())
			}
			start := time.Now()
			for i := range 1000 {
				at := int64(1800000000 + i)
				if modern {
					err = store.SaveListen(context.Background(), db.SaveListenOpts{UserID: 1, TrackID: 1, Time: time.Unix(at, 0)})
				} else {
					_, err = raw.Exec("INSERT OR IGNORE INTO listens(track_id,user_id,listened_at,client) VALUES(1,1,?,'')", at)
				}
				require.NoError(b, err)
			}
			b.ReportMetric(float64(time.Since(start).Microseconds())/1000, label+"-us-per-write")
			_, err = raw.Exec("DELETE FROM listens WHERE listened_at>=1800000000")
			require.NoError(b, err)
		}
		measure("rc1", false)
		start := time.Now()
		require.NoError(b, goose.Up(raw, "."))
		b.ReportMetric(float64(time.Since(start).Microseconds())/1000, "migration-ms")
		measure("phase1", true)
		var count int
		require.NoError(b, raw.QueryRow("SELECT COUNT(*) FROM listens").Scan(&count))
		require.Equal(b, 260000, count)
	}
}
