package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestAnalyticsHistoryAndActivityReconcile(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "activity.db"))
	require.NoError(t, goose.Up(raw, "."))
	_, err := raw.Exec(`
		INSERT INTO users(id,username,password) VALUES(1,'owner','fixture'),(2,'other','fixture');
		INSERT INTO releases(id) VALUES(1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,120);
		INSERT INTO track_aliases(track_id,alias,source,is_primary) VALUES(1,'Song','fixture',1);
		INSERT INTO artists(id) VALUES(1);
		INSERT INTO artist_aliases(artist_id,alias,source,is_primary) VALUES(1,'Artist','fixture',1);
		INSERT INTO artist_tracks(artist_id,track_id,is_primary) VALUES(1,1,1);
		INSERT INTO listens(event_id,user_id,track_id,listened_at,listened_at_nanos,source,provenance,replay_namespace,external_key)
			VALUES (1,1,1,unixepoch('2024-02-28 23:00:00'),NULL,'unknown','unclassified','fixture','one'),
			       (2,1,1,unixepoch('2024-02-29 23:00:00'),0,'spotify','import_format','fixture','two'),
			       (3,1,1,unixepoch('2024-03-30 23:00:00'),9,'spotify','import_format','fixture','three'),
			       (4,1,1,unixepoch('2024-03-30 23:00:00'),0,'navidrome','connection','fixture','four'),
			       (5,1,1,unixepoch('2024-03-31 22:00:00'),0,'spotify','import_format','fixture','five'),
			       (6,2,1,unixepoch('2024-03-30 23:00:00'),NULL,'spotify','import_format','fixture','three'),
			       (7,1,1,unixepoch('2024-12-31 23:00:00'),0,'spotify','import_format','fixture','seven');
	`)
	require.NoError(t, err)
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	s := &Sqlite{db: raw}
	scope, err := db.NewAnalyticsScope(1, []string{"spotify", "navidrome", "spotify"})
	require.NoError(t, err)
	ctx := t.Context()
	opts := db.AnalyticsHistoryOptions{GetItemsOpts: db.GetItemsOpts{Timeframe: db.Timeframe{Year: 2024, Month: 3, Timezone: loc}, Page: 1, Limit: 1}}
	page, err := s.GetAnalyticsHistory(ctx, scope, opts)
	require.NoError(t, err)
	require.EqualValues(t, 3, page.TotalCount)
	require.EqualValues(t, 3, page.Items[0].EventID)
	require.Equal(t, 9, page.Items[0].Time.Nanosecond())
	require.True(t, page.HasNextPage)
	opts.Page = 2
	page, err = s.GetAnalyticsHistory(ctx, scope, opts)
	require.NoError(t, err)
	require.EqualValues(t, 4, page.Items[0].EventID)
	require.Equal(t, "navidrome", page.Items[0].Source)
	opts.Page = 1
	opts.OldestFirst = true
	page, err = s.GetAnalyticsHistory(ctx, scope, opts)
	require.NoError(t, err)
	require.EqualValues(t, 2, page.Items[0].EventID)
	activity, err := s.GetAnalyticsActivity(ctx, scope, opts.Timeframe)
	require.NoError(t, err)
	require.Equal(t, "2024-03-31", activity.EndDate)
	require.EqualValues(t, 2, activity.Activity[len(activity.Activity)-1].Listens)
	overview, err := s.GetAnalyticsOverview(ctx, scope, opts.Timeframe)
	require.NoError(t, err)
	require.Equal(t, overview.Plays, activity.Total)
	require.Equal(t, overview.Plays, page.TotalCount)
	all, err := db.NewAnalyticsScope(1, nil)
	require.NoError(t, err)
	feb, err := s.GetAnalyticsActivity(ctx, all, db.Timeframe{Year: 2024, Month: 2, Timezone: loc})
	require.NoError(t, err)
	require.Equal(t, "2024-02-29", feb.EndDate)
	require.EqualValues(t, 1, feb.Total)
	require.EqualValues(t, 1, feb.Activity[len(feb.Activity)-1].Listens)
	year, err := s.GetAnalyticsActivity(ctx, scope, db.Timeframe{Year: 2025, Timezone: loc})
	require.NoError(t, err)
	require.EqualValues(t, 1, year.Total)
	empty, err := s.GetAnalyticsActivity(ctx, scope, db.Timeframe{Year: 2023, Timezone: loc})
	require.NoError(t, err)
	require.Zero(t, empty.Total)
	_, err = raw.Exec("UPDATE listens SET source='unknown',provenance='unclassified' WHERE event_id=4")
	require.NoError(t, err)
	page, err = s.GetAnalyticsHistory(ctx, scope, opts)
	require.NoError(t, err)
	activity, err = s.GetAnalyticsActivity(ctx, scope, opts.Timeframe)
	require.NoError(t, err)
	require.EqualValues(t, 2, page.TotalCount)
	require.Equal(t, page.TotalCount, activity.Total)
}
