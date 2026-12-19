package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestAnalyticsDurationBreakdown(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "duration.db"))
	require.NoError(t, goose.Up(raw, "."))
	_, err := raw.Exec(`
		INSERT INTO users(id,username,password) VALUES(1,'owner','fixture'),(2,'other','fixture');
		INSERT INTO releases(id) VALUES(1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,120),(2,1,0);
		INSERT INTO listens(event_id,user_id,track_id,listened_at,source,provenance,measured_ms,replay_namespace,external_key)
			VALUES (1,1,1,1000,'spotify','import_format',0,'fixture','zero'),
			       (2,1,1,1000,'spotify','import_format',135013,'fixture','long'),
			       (3,1,1,1000,'navidrome','connection',NULL,'fixture','estimate'),
			       (4,1,2,1000,'unknown','unclassified',NULL,'fixture','missing'),
			       (5,2,1,1000,'spotify','import_format',777,'fixture','other'),
			       (6,1,2,2000,'spotify','import_format',9223372036854775807,'fixture','huge-1'),
			       (7,1,2,2000,'spotify','import_format',9223372036854775807,'fixture','huge-2');
	`)
	require.NoError(t, err)
	s := &Sqlite{db: raw}
	get := func(owner int32, second int64, sources ...string) db.AnalyticsOverview {
		t.Helper()
		scope, err := db.NewAnalyticsScope(owner, sources)
		require.NoError(t, err)
		tf := db.Timeframe{From: time.Unix(second, 0), To: time.Unix(second, 0)}
		report, err := s.GetAnalyticsOverview(t.Context(), scope, tf)
		require.NoError(t, err)
		return report
	}
	all := get(1, 1000)
	d := all.Duration
	require.EqualValues(t, 4, all.Plays)
	require.EqualValues(t, 2, all.Tracks)
	require.EqualValues(t, 360, all.EstimatedSeconds)
	require.EqualValues(t, 6, all.MinutesListened)
	require.EqualValues(t, 4, d.Events)
	require.EqualValues(t, 2, d.MeasuredEvents)
	require.EqualValues(t, 2, d.UnmeasuredEvents)
	require.EqualValues(t, 3, d.EstimatedEvents)
	require.EqualValues(t, 1, d.FallbackEvents)
	require.Equal(t, 50.0, *d.MeasuredCoverage)
	require.Equal(t, "135013", *d.MeasuredMS)
	require.Equal(t, "360000", *d.EstimatedMS)
	require.Equal(t, "120000", *d.FallbackMS)
	require.Equal(t, "255013", *d.HybridMS)
	require.Equal(t, d.EstimatedMS, d.SelectedMS)
	d.Select(db.DurationHybrid)
	require.Equal(t, "255013", *d.SelectedMS)

	combined := get(1, 1000, "navidrome", "spotify", "spotify")
	require.EqualValues(t, 3, combined.Plays)
	require.Equal(t, d.HybridMS, combined.Duration.HybridMS)
	spotify := get(1, 1000, "spotify").Duration
	require.Equal(t, 100.0, *spotify.MeasuredCoverage)
	require.Nil(t, spotify.FallbackMS)
	require.Equal(t, spotify.MeasuredMS, spotify.HybridMS)
	nav := get(1, 1000, "navidrome").Duration
	require.Equal(t, 0.0, *nav.MeasuredCoverage)
	require.Nil(t, nav.MeasuredMS)
	unknown := get(1, 1000, "unknown").Duration
	require.Nil(t, unknown.EstimatedMS)
	require.Nil(t, unknown.HybridMS)
	empty := get(1, 3000).Duration
	require.Nil(t, empty.MeasuredCoverage)
	require.Nil(t, empty.SelectedMS)
	require.Equal(t, "777", *get(2, 1000).Duration.MeasuredMS)
	require.Equal(t, "18446744073709551614", *get(1, 2000).Duration.MeasuredMS)

	const identity = "SELECT portable_origin || ':' || portable_event || ':' || external_key FROM listens WHERE event_id=2"
	var before, after string
	require.NoError(t, raw.QueryRow(identity).Scan(&before))
	_, err = raw.Exec("UPDATE tracks SET duration=60 WHERE id=1; UPDATE listens SET source='navidrome',provenance='user_confirmed' WHERE event_id=2")
	require.NoError(t, err)
	require.NoError(t, raw.QueryRow(identity).Scan(&after))
	require.Equal(t, before, after)
	d = get(1, 1000).Duration
	require.Equal(t, "135013", *d.MeasuredMS)
	require.Equal(t, "60000", *d.FallbackMS)
	require.Equal(t, "195013", *d.HybridMS)
	require.Equal(t, "0", *get(1, 1000, "spotify").Duration.MeasuredMS)
	require.Equal(t, "135013", *get(1, 1000, "navidrome").Duration.MeasuredMS)
}
