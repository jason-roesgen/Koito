package sqlite

import (
	"context"
	"math/big"
	"path/filepath"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestAnalyticsHourlyReconcilesThroughDST(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "hours.db"))
	require.NoError(t, goose.Up(raw, "."))
	_, err := raw.Exec(`
		INSERT INTO users(id,username,password) VALUES(1,'owner','fixture'),(2,'other','fixture');
		INSERT INTO releases(id) VALUES(1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,60),(2,1,0);
		INSERT INTO listens(event_id,user_id,track_id,listened_at,source,provenance,measured_ms,replay_namespace,external_key)
			VALUES (1,1,1,unixepoch('2024-10-27 00:00:00'),'spotify','import_format',90213,'fixture','first'),
			       (2,1,1,unixepoch('2024-10-27 00:00:00'),'navidrome','connection',NULL,'fixture','second'),
			       (3,1,1,unixepoch('2024-10-27 01:00:00'),'unknown','unclassified',NULL,'fixture','third'),
			       (4,1,1,unixepoch('2024-10-27 02:00:00'),'spotify','import_format',0,'fixture','fourth'),
			       (5,1,2,unixepoch('2024-10-27 22:59:59'),'navidrome','connection',NULL,'fixture','fifth'),
			       (6,1,1,unixepoch('2024-10-27 23:00:00'),'spotify','import_format',63551,'fixture','sixth'),
			       (7,2,1,unixepoch('2024-10-27 02:00:00'),'spotify','import_format',999,'fixture','seventh');
	`)
	require.NoError(t, err)
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	tf := db.Timeframe{From: time.Date(2024, 10, 27, 0, 0, 0, 0, loc), To: time.Date(2024, 10, 27, 23, 59, 59, 0, loc), Timezone: loc}
	combined, err := db.NewAnalyticsScope(1, []string{"spotify", "navidrome", "spotify"})
	require.NoError(t, err)
	s := &Sqlite{db: raw}
	ctx := t.Context()
	hourly, err := s.GetAnalyticsHourly(ctx, combined, tf)
	require.NoError(t, err)
	require.Equal(t, "Europe/Berlin", hourly.Timezone)
	require.Equal(t, []string{"navidrome", "spotify"}, hourly.Sources)
	require.EqualValues(t, 2, hourly.Hours[2].Plays)
	require.Equal(t, "90213", *hourly.Hours[2].Duration.MeasuredMS)
	require.Equal(t, "150213", *hourly.Hours[2].Duration.HybridMS)
	require.Equal(t, "0", *hourly.Hours[3].Duration.MeasuredMS)
	require.EqualValues(t, 1, hourly.Hours[23].Plays)
	require.Nil(t, hourly.Hours[23].Duration.HybridMS)
	require.Nil(t, hourly.Hours[0].Duration.MeasuredCoverage)
	overview, err := s.GetAnalyticsOverview(ctx, combined, tf)
	require.NoError(t, err)
	activity, err := s.GetAnalyticsActivity(ctx, combined, tf)
	require.NoError(t, err)
	history, err := s.GetAnalyticsHistory(ctx, combined, db.AnalyticsHistoryOptions{
		GetItemsOpts: db.GetItemsOpts{Timeframe: tf, Limit: 1, Page: 1},
	})
	require.NoError(t, err)
	var plays, measured int64
	for _, hour := range hourly.Hours {
		plays += hour.Plays
		measured += hour.Duration.MeasuredEvents
	}
	require.EqualValues(t, 4, plays)
	require.Equal(t, plays, overview.Plays)
	require.Equal(t, plays, activity.Total)
	require.Equal(t, plays, history.TotalCount)
	require.Equal(t, measured, overview.Duration.MeasuredEvents)
	for _, mode := range []db.DurationMode{db.DurationEstimated, db.DurationMeasured, db.DurationHybrid} {
		var total big.Int
		for _, hour := range hourly.Hours {
			hour.Duration.Select(mode)
			if hour.Duration.SelectedMS != nil {
				value, ok := new(big.Int).SetString(*hour.Duration.SelectedMS, 10)
				require.True(t, ok)
				total.Add(&total, value)
			}
		}
		overview.Duration.Select(mode)
		require.Equal(t, *overview.Duration.SelectedMS, total.String())
	}

	// The last second of the 25-hour local day belongs to the selected
	// album, while the next midnight belongs to the next local date.
	entityScope, err := combined.WithEntity(db.AnalyticsEntity{Kind: "album", ID: 1})
	require.NoError(t, err)
	entity, err := s.GetAnalyticsEntity(ctx, entityScope, tf)
	require.NoError(t, err)
	require.Equal(t, activity, entity.Activity)
	require.Equal(t, "2024-10-27", entity.Activity.EndDate)
	require.EqualValues(t, 4, entity.Activity.Activity[len(entity.Activity.Activity)-1].Listens)
	require.Equal(t, tf.To.UTC(), *entity.Last)
	require.EqualValues(t, 90000, entity.To-entity.From+1)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = s.GetAnalyticsEntity(canceled, entityScope, tf)
	require.ErrorIs(t, err, context.Canceled)

	_, err = raw.Exec("UPDATE listens SET source='navidrome',provenance='user_confirmed' WHERE event_id=3; UPDATE tracks SET duration=120 WHERE id=1")
	require.NoError(t, err)
	hourly, err = s.GetAnalyticsHourly(ctx, combined, tf)
	require.NoError(t, err)
	overview, err = s.GetAnalyticsOverview(ctx, combined, tf)
	require.NoError(t, err)
	require.EqualValues(t, 3, hourly.Hours[2].Plays)
	require.EqualValues(t, 5, overview.Plays)
	require.Equal(t, "90213", *hourly.Hours[2].Duration.MeasuredMS)
	require.Equal(t, "330213", *hourly.Hours[2].Duration.HybridMS)
	require.Equal(t, hourly.Hours[2].Duration.HybridMS, overview.Duration.HybridMS)
}
