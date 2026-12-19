package sqlite

import (
	"math/big"
	"path/filepath"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestAnalyticsRankingsAttributionAndDuration(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "rank.db"))
	require.NoError(t, goose.Up(raw, "."))
	_, err := raw.Exec(`
		INSERT INTO users(id,username,password) VALUES(1,'listener','fixture'),(2,'other','fixture');
		INSERT INTO releases(id) VALUES(1),(2);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,120),(2,1,0),(3,2,60);
		INSERT INTO artists(id) VALUES(1),(2),(3);
		INSERT INTO artist_tracks(artist_id,track_id,is_primary) VALUES(1,1,1),(2,1,0),(1,2,1),(2,3,1);
		INSERT INTO artist_releases(artist_id,release_id,is_primary) VALUES(3,1,1);
		INSERT INTO track_aliases(track_id,alias,source,is_primary) VALUES(1,'Original','fixture',1),(1,'Alternate','fixture',0);
		INSERT INTO listens(event_id,user_id,track_id,listened_at,source,provenance,measured_ms,replay_namespace,external_key)
			VALUES (1,1,1,1000,'spotify','import_format',0,'fixture','zero'),
			       (2,1,1,1000,'spotify','import_format',135013,'fixture','long'),
			       (3,1,1,1000,'navidrome','connection',NULL,'fixture','estimate'),
			       (4,1,2,1000,'unknown','unclassified',NULL,'fixture','missing'),
			       (5,1,3,1000,'spotify','import_format',0,'fixture','zero-only'),
			       (6,2,2,1000,'spotify','import_format',777,'fixture','other'),
			       (7,1,3,1001,'spotify','import_format',999,'fixture','outside');
	`)
	require.NoError(t, err)
	s := &Sqlite{db: raw}
	tf := db.Timeframe{From: time.Unix(1000, 0), To: time.Unix(1000, 0)}
	all, err := db.NewAnalyticsScope(1, nil)
	require.NoError(t, err)
	get := func(scope db.AnalyticsScope, opts db.AnalyticsRankingOptions) db.AnalyticsRankings {
		t.Helper()
		result, err := s.GetAnalyticsRankings(t.Context(), scope, opts)
		require.NoError(t, err)
		return result
	}
	opts := db.AnalyticsRankingOptions{Timeframe: tf, RankBy: "plays", Duration: db.DurationEstimated, Limit: 10, Page: 1}
	result := get(all, opts)
	track := result.Rankings["tracks"].Items
	require.EqualValues(t, 3, track[0].Item.Plays)
	require.Equal(t, "Original", track[0].Item.Title)
	require.Equal(t, "135013", *track[0].Item.Duration.MeasuredMS)
	require.Equal(t, "255013", *track[0].Item.Duration.HybridMS)
	require.EqualValues(t, 1, track[1].Item.Plays)
	require.EqualValues(t, 2, track[1].Rank)
	require.EqualValues(t, 2, track[2].Rank)
	artist := result.Rankings["artists"].Items
	require.Len(t, artist, 2)
	require.EqualValues(t, 4, artist[0].Item.Plays)
	require.EqualValues(t, 4, artist[1].Item.Plays)
	require.EqualValues(t, 1, artist[0].Item.ID)
	require.EqualValues(t, 1, artist[1].Rank)
	album := result.Rankings["albums"].Items
	require.EqualValues(t, 4, album[0].Item.Plays)
	require.EqualValues(t, 1, album[1].Item.Plays)
	overview, err := s.GetAnalyticsOverview(t.Context(), all, tf)
	require.NoError(t, err)
	require.Equal(t, overview.Plays, album[0].Item.Plays+album[1].Item.Plays)
	require.Equal(t, overview.Plays, track[0].Item.Plays+track[1].Item.Plays+track[2].Item.Plays)
	require.Greater(t, artist[0].Item.Plays+artist[1].Item.Plays, overview.Plays)

	opts.Duration = db.DurationMeasured
	playMeasured := get(all, opts).Rankings["tracks"].Items
	for i := range track {
		require.Equal(t, track[i].Item.ID, playMeasured[i].Item.ID)
	}
	opts.RankBy = "time"
	timed := get(all, opts).Rankings["tracks"].Items
	require.EqualValues(t, 3, timed[1].Item.ID)
	require.Equal(t, "0", *timed[1].Item.Duration.SelectedMS)
	require.EqualValues(t, 2, timed[2].Item.ID)
	require.Nil(t, timed[2].Item.Duration.SelectedMS)
	opts.Kind, opts.Page, opts.Limit = "tracks", 2, 1
	second := get(all, opts).Rankings["tracks"]
	require.EqualValues(t, 3, second.TotalCount)
	require.EqualValues(t, 3, second.Items[0].Item.ID)
	require.True(t, second.HasNextPage)

	opts.Kind, opts.Page, opts.Limit, opts.Duration = "tracks", 1, 10, db.DurationHybrid
	union, err := db.NewAnalyticsScope(1, []string{"spotify", "navidrome", "spotify"})
	require.NoError(t, err)
	combined := get(union, opts).Rankings["tracks"]
	require.EqualValues(t, 2, combined.TotalCount)
	require.Equal(t, "255013", *combined.Items[0].Item.Duration.SelectedMS)
	require.EqualValues(t, 2, combined.Items[0].Item.Duration.MeasuredEvents)
	other, err := db.NewAnalyticsScope(2, []string{"spotify"})
	require.NoError(t, err)
	require.EqualValues(t, 2, get(other, opts).Rankings["tracks"].Items[0].Item.ID)
	opts.Timeframe.To = opts.Timeframe.From.Add(-time.Second)
	require.Empty(t, get(union, opts).Rankings["tracks"].Items)

	_, err = raw.Exec("UPDATE tracks SET duration=60 WHERE id=1; UPDATE track_aliases SET alias='Corrected' WHERE track_id=1 AND is_primary=1; UPDATE listens SET source='unknown',provenance='unclassified' WHERE event_id=3")
	require.NoError(t, err)
	opts.Timeframe = tf
	corrected := get(union, opts).Rankings["tracks"].Items[0].Item
	require.Equal(t, "Corrected", corrected.Title)
	require.Equal(t, "135013", *corrected.Duration.SelectedMS)
	require.EqualValues(t, 2, corrected.Plays)
	var evidence int64
	require.NoError(t, raw.QueryRow("SELECT measured_ms FROM listens WHERE event_id=2 AND external_key='long'").Scan(&evidence))
	require.EqualValues(t, 135013, evidence)
}

func TestAnalyticsRankingsCompareExactLargeValues(t *testing.T) {
	bigger, _ := new(big.Int).SetString("18446744073709551614", 10)
	smaller, _ := new(big.Int).SetString("18446744073709551613", 10)
	require.Positive(t, compareAnalyticsRank(analyticsRankCandidate{score: bigger}, analyticsRankCandidate{score: smaller}, "time"))
}
