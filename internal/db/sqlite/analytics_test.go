package sqlite

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestAnalyticsOverviewSourceUnion(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "overview.db"))
	require.NoError(t, goose.Up(raw, "."))
	_, err := raw.Exec(`
		INSERT INTO users(id,username,password) VALUES(1,'owner','fixture'),(2,'other','fixture');
		INSERT INTO releases(id) VALUES(1),(2);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,180),(2,1,240),(3,2,0);
		INSERT INTO artists(id) VALUES(1),(2),(3);
		INSERT INTO artist_tracks(artist_id,track_id,is_primary) VALUES(1,1,1),(2,1,0),(2,2,1),(3,3,1);
		INSERT INTO listens(event_id,user_id,track_id,listened_at,source,provenance,measured_ms,replay_namespace,external_key)
		VALUES (1,1,1,1704151800,'navidrome','connection',NULL,'fixture','first'),
		       (2,1,1,1704151800,'spotify','import_format',0,'fixture','second'),
		       (3,1,2,1704151800,'unknown','unclassified',NULL,'fixture','third'),
		       (4,1,3,1704238200,'spotify','import_format',1234,'fixture','fourth'),
		       (5,2,2,1704151800,'spotify','import_format',999,'fixture','second')`)
	require.NoError(t, err)
	s := &Sqlite{db: raw}
	loc, err := time.LoadLocation("Asia/Kathmandu")
	require.NoError(t, err)
	tf := db.Timeframe{From: time.Unix(1704151800, 0), To: time.Unix(1704238200, 0), Timezone: loc}
	get := func(owner int32, sources ...string) db.AnalyticsOverview {
		t.Helper()
		scope, err := db.NewAnalyticsScope(owner, sources)
		require.NoError(t, err)
		got, err := s.GetAnalyticsOverview(t.Context(), scope, tf)
		require.NoError(t, err)
		return got
	}
	all := get(1)
	require.EqualValues(t, 4, all.Plays)
	require.EqualValues(t, 3, all.Tracks)
	require.EqualValues(t, 2, all.Albums)
	require.EqualValues(t, 3, all.Artists)
	require.EqualValues(t, 600, all.EstimatedSeconds)
	require.EqualValues(t, 2, all.MeasuredEvents)
	require.Equal(t, 2, all.ActiveDays)
	require.Equal(t, 2, all.LongestStreak)
	union := get(1, db.SourceSpotify, db.SourceNavidrome, db.SourceSpotify)
	require.EqualValues(t, 3, union.Plays)
	require.EqualValues(t, 2, union.Tracks)
	require.EqualValues(t, 2, union.Albums)
	require.EqualValues(t, 3, union.Artists)
	require.EqualValues(t, 360, union.EstimatedSeconds)
	require.EqualValues(t, 2, union.MeasuredEvents)
	require.Equal(t, []string{"navidrome", "spotify"}, union.Sources)
	require.EqualValues(t, 1, get(1, db.SourceUnknown).Plays)
	require.EqualValues(t, 1, get(2, db.SourceSpotify).Plays)
	empty := get(2, db.SourceNavidrome)
	require.Zero(t, empty.Plays)
	require.Zero(t, empty.AvgDailyPlays)

	var identityBefore, identityAfter string
	const identity = "SELECT portable_origin || ':' || portable_event || ':' || replay_namespace || ':' || external_key FROM listens WHERE event_id=2"
	require.NoError(t, raw.QueryRow(identity).Scan(&identityBefore))
	_, err = raw.Exec("UPDATE listens SET source='navidrome', provenance='user_confirmed' WHERE event_id=2; UPDATE tracks SET duration=300 WHERE id=1")
	require.NoError(t, err)
	require.NoError(t, raw.QueryRow(identity).Scan(&identityAfter))
	require.Equal(t, identityBefore, identityAfter)
	require.EqualValues(t, 1, get(1, db.SourceSpotify).Plays)
	require.EqualValues(t, 2, get(1, db.SourceNavidrome).Plays)
	require.EqualValues(t, 600, get(1, db.SourceNavidrome).EstimatedSeconds)
	require.EqualValues(t, 1, get(1, db.SourceNavidrome).MeasuredEvents)
	tf.To = tf.From
	require.EqualValues(t, 3, get(1).Plays)
	require.Equal(t, 1, get(1).ActiveDays)

	// 11:30 and 23:30 UTC are on the same UTC date but different local
	// dates with a fractional offset. Include both boundary seconds.
	_, err = raw.Exec("INSERT INTO listens(user_id,track_id,listened_at) VALUES(1,1,1704108600)")
	require.NoError(t, err)
	tf.From = time.Unix(1704108600, 0)
	require.Equal(t, 2, get(1).ActiveDays)

	firstKey, err := s.GetAnalyticsPreferenceKey(t.Context(), 1)
	require.NoError(t, err)
	repeatedKey, err := s.GetAnalyticsPreferenceKey(t.Context(), 1)
	require.NoError(t, err)
	require.Len(t, firstKey, 64)
	require.Equal(t, firstKey, repeatedKey)
	secondKey, err := s.GetAnalyticsPreferenceKey(t.Context(), 2)
	require.NoError(t, err)
	require.NotEqual(t, firstKey, secondKey)
	_, err = raw.Exec("UPDATE portable_instance SET origin=lower(hex(randomblob(16))) WHERE singleton=1")
	require.NoError(t, err)
	otherInstallKey, err := s.GetAnalyticsPreferenceKey(t.Context(), 1)
	require.NoError(t, err)
	require.NotEqual(t, firstKey, otherInstallKey)

	_, err = s.GetAnalyticsOverview(t.Context(), db.AnalyticsScope{}, tf)
	require.ErrorIs(t, err, db.ErrAnalyticsScope)
}

func BenchmarkAnalyticsOverview(b *testing.B) {
	raw := eventDatabase(b, filepath.Join(b.TempDir(), "overview.db"))
	require.NoError(b, goose.Up(raw, "."))
	_, err := raw.Exec(`
		INSERT INTO users(id,username,password) VALUES(1,'owner','fixture'),(2,'other','fixture');
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<3000)
			INSERT INTO releases(id) SELECT i FROM n;
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<9000)
			INSERT INTO tracks(id,release_id,duration) SELECT i,(i-1)/3+1,60+i%300 FROM n;
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<1200)
			INSERT INTO artists(id) SELECT i FROM n;
		INSERT INTO artist_tracks(artist_id,track_id,is_primary) SELECT id%1200+1,id,1 FROM tracks;
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<260000)
			INSERT INTO listens(user_id,track_id,listened_at,source,provenance,measured_ms)
			SELECT CASE WHEN i%7=0 THEN 2 ELSE 1 END,i%9000+1,1600000000+i*143,
				CASE WHEN i%10<2 THEN 'spotify' WHEN i%10<4 THEN 'unknown' ELSE 'navidrome' END,
				CASE WHEN i%10 BETWEEN 2 AND 3 THEN 'unclassified' ELSE 'user_confirmed' END,
				CASE WHEN i%10<2 THEN i%300000 END FROM n;
		ANALYZE`)
	require.NoError(b, err)
	s := &Sqlite{db: raw}
	tf := db.Timeframe{Period: db.PeriodAllTime, Timezone: time.UTC}
	for _, source := range []string{"", db.SourceSpotify, db.SourceNavidrome, "legacy"} {
		b.Run(fmt.Sprintf("scope=%q", source), func(b *testing.B) {
			ctx := b.Context()
			if source == "legacy" {
				b.ReportAllocs()
				for b.Loop() {
					_, err := s.CountListens(ctx, tf)
					require.NoError(b, err)
					_, err = s.CountArtists(ctx, tf)
					require.NoError(b, err)
					_, err = s.CountTracks(ctx, tf)
					require.NoError(b, err)
					_, err = s.CountAlbums(ctx, tf)
					require.NoError(b, err)
					_, err = s.CountTimeListened(ctx, tf)
					require.NoError(b, err)
					_, err = s.GetActiveDays(ctx, tf.Timezone)
					require.NoError(b, err)
					_, err = s.GetLongestListenStreak(ctx, db.ListenActivityOpts{Timezone: tf.Timezone})
					require.NoError(b, err)
				}
				return
			}
			var sources []string
			if source != "" {
				sources = []string{source}
			}
			scope, err := db.NewAnalyticsScope(1, sources)
			require.NoError(b, err)
			filter, args, err := analyticsEventFilter(scope, 0, time.Now().Unix())
			require.NoError(b, err)
			plan, err := raw.Query("EXPLAIN QUERY PLAN SELECT l.track_id, COUNT(*), COUNT(l.measured_ms) FROM listens l WHERE "+filter+" GROUP BY l.track_id", args...)
			require.NoError(b, err)
			for plan.Next() {
				var id, parent, unused int
				var detail string
				require.NoError(b, plan.Scan(&id, &parent, &unused, &detail))
				b.Log(detail)
			}
			require.NoError(b, plan.Err())
			require.NoError(b, plan.Close())
			b.ReportAllocs()
			for b.Loop() {
				_, err := s.GetAnalyticsOverview(ctx, scope, tf)
				require.NoError(b, err)
			}
		})
	}
	scope, err := db.NewAnalyticsScope(1, []string{db.SourceSpotify})
	require.NoError(b, err)
	for _, page := range []int{1, 1000} {
		b.Run(fmt.Sprintf("history/page=%d", page), func(b *testing.B) {
			opts := db.AnalyticsHistoryOptions{GetItemsOpts: db.GetItemsOpts{Timeframe: tf, Page: page, Limit: 30}}
			b.ReportAllocs()
			for b.Loop() {
				_, err := s.GetAnalyticsHistory(b.Context(), scope, opts)
				require.NoError(b, err)
			}
		})
	}
	b.Run("activity", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, err := s.GetAnalyticsActivity(b.Context(), scope, tf)
			require.NoError(b, err)
		}
	})

	combined, err := db.NewAnalyticsScope(1, []string{db.SourceSpotify, db.SourceNavidrome})
	require.NoError(b, err)
	for _, mode := range []db.DurationMode{db.DurationEstimated, db.DurationMeasured, db.DurationHybrid} {
		b.Run("duration="+string(mode), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				result, err := s.GetAnalyticsOverview(b.Context(), combined, tf)
				require.NoError(b, err)
				result.Duration.Select(mode)
				require.NotNil(b, result.Duration.SelectedMS)
			}
		})
	}

	{
		planScope, args, err := analyticsEventFilter(combined, 0, time.Now().Unix())
		require.NoError(b, err)
		for _, probe := range []struct{ name, sql string }{
			{"trend rows", "SELECT l.listened_at,t.duration,l.measured_ms FROM listens l JOIN tracks t ON t.id=l.track_id WHERE " + planScope},
			{"trend firsts", "SELECT l.track_id,MIN(l.listened_at),MAX(l.listened_at) FROM listens l WHERE " + planScope + " GROUP BY l.track_id"},
			{"repeat", "SELECT l.event_id,l.user_id,l.track_id,l.listened_at,t.duration FROM listens l JOIN tracks t ON t.id=l.track_id WHERE " + planScope + " ORDER BY l.listened_at,l.event_id"},
			{"daily loops", "SELECT l.track_id,l.user_id,l.listened_at FROM listens l WHERE " + planScope + " ORDER BY l.track_id"},
		} {
			plan, err := raw.Query("EXPLAIN QUERY PLAN "+probe.sql, args...)
			require.NoError(b, err)
			for plan.Next() {
				var id, parent, unused int
				var detail string
				require.NoError(b, plan.Scan(&id, &parent, &unused, &detail))
				b.Log(probe.name, detail)
			}
			require.NoError(b, plan.Err())
			require.NoError(b, plan.Close())
		}

		month := db.Timeframe{Year: 2021, Month: 1, Timezone: time.UTC}
		for _, query := range []string{"trends", "rewind", "repeat", "daily-loops", "rankings-page"} {
			b.Run("historical/"+query, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					switch query {
					case "trends", "rewind":
						_, err := s.GetAnalyticsTrends(b.Context(), combined, month, "day")
						require.NoError(b, err)
						if query == "rewind" {
							_, err := s.GetAnalyticsRankings(b.Context(), combined, db.AnalyticsRankingOptions{
								Timeframe: month, RankBy: "time", Duration: db.DurationHybrid, Limit: 5, Page: 1,
							})
							require.NoError(b, err)
						}
					case "repeat":
						_, err := s.GetRepeatSessions(b.Context(), db.RepeatSessionOpts{Scope: &combined})
						require.NoError(b, err)
					case "daily-loops":
						_, err := s.GetDailyLoops(b.Context(), db.DailyLoopOpts{Scope: &combined, Timezone: time.UTC})
						require.NoError(b, err)
					case "rankings-page":
						_, err := s.GetAnalyticsRankings(b.Context(), combined, db.AnalyticsRankingOptions{
							Timeframe: tf, Kind: "tracks", RankBy: "time", Duration: db.DurationHybrid, Limit: 20, Page: 10,
						})
						require.NoError(b, err)
					}
				}
			})
		}
	}

	{
		now := time.Date(2021, 10, 25, 12, 0, 0, 0, time.UTC)
		filter, args, err := personalChartEventFilter(&combined, 0, now.Unix())
		require.NoError(b, err)
		for _, query := range []string{
			"SELECT MIN(l.listened_at) FROM listens l WHERE " + filter,
			"SELECT l.listened_at,l.track_id,t.duration,l.measured_ms FROM listens l JOIN tracks t ON t.id=l.track_id WHERE " + filter + " ORDER BY l.listened_at",
		} {
			rows, err := raw.Query("EXPLAIN QUERY PLAN "+query, args...)
			require.NoError(b, err)
			for rows.Next() {
				var id, parent, unused int
				var detail string
				require.NoError(b, rows.Scan(&id, &parent, &unused, &detail))
				b.Log("charts", detail)
			}
			require.NoError(b, rows.Err())
			require.NoError(b, rows.Close())
		}
		for _, tc := range []struct {
			name, kind, frequency, metric, view string
			mode                                db.DurationMode
		}{
			{"weekly-plays", "songs", "weekly", "plays", "standings", db.DurationEstimated},
			{"monthly-hybrid", "artists", "monthly", "time", "standings", db.DurationHybrid},
			{"yearly-measured", "albums", "yearly", "time", "standings", db.DurationMeasured},
			{"career", "songs", "weekly", "plays", "history", db.DurationEstimated},
			{"number-ones", "songs", "weekly", "plays", "leaders", db.DurationEstimated},
			{"records", "albums", "weekly", "time", "records", db.DurationEstimated},
			{"race", "songs", "weekly", "time", "race", db.DurationHybrid},
		} {
			b.Run("charts/"+tc.name, func(b *testing.B) {
				opts := db.PersonalChartOptions{Scope: &combined, Duration: tc.mode, Kind: tc.kind,
					Frequency: tc.frequency, Metric: tc.metric, View: tc.view, Location: time.UTC,
					Now: now, Entity: 1, Page: 1, Limit: 25}
				if tc.view == "race" {
					opts.To = db.ChartPeriod(db.ChartDate(now), tc.frequency)
					opts.From = db.StepChartPeriod(opts.To, tc.frequency, -59)
				}
				b.ReportAllocs()
				for b.Loop() {
					_, err := s.GetPersonalCharts(b.Context(), opts)
					require.NoError(b, err)
				}
			})
		}
	}

	// Reuse the Phase 4 fixture while adding one verified local metadata
	// snapshot for Profile and Album Score. The timed loop excludes setup.
	b.Run("remaining", func(b *testing.B) {
		_, err := raw.Exec(`
			INSERT INTO navidrome_metadata_sync VALUES ('benchmark',1,'{}');
			INSERT INTO navidrome_album_metadata
			SELECT 'benchmark','album-'||id,
				printf('{"tracklist_verified":true,"declared_tracks":3,"tracks":[{"id":"song-%d"},{"id":"song-%d"},{"id":"song-%d"}],"original_release_date":"1984"}',id*3-2,id*3-1,id*3),1
			FROM releases;
			INSERT INTO navidrome_track_metadata
			SELECT 'benchmark',id,'song-'||id,'album-'||release_id,'matched',
				printf('{"genres":["Genre %d","Shared"],"moods":["Mood %d"],"bpm":%d}',id%40,id%12,70+id%105),1 FROM tracks;
			ANALYZE`)
		require.NoError(b, err)
		const album int32 = 1
		cutoff := time.Now().Truncate(time.Second)
		filter, args, err := analyticsEventFilter(combined, -1<<63, cutoff.Unix())
		require.NoError(b, err)
		for _, tc := range []struct {
			name, query string
			args        []any
		}{
			{"milestones", "SELECT l.listened_at,t.duration FROM listens l JOIN tracks t ON t.id=l.track_id WHERE " + filter + " ORDER BY l.listened_at,l.track_id", args},
			{"profile", "SELECT l.track_id,t.duration,l.listened_at FROM listens l JOIN tracks t ON t.id=l.track_id WHERE " + filter, args},
			{"album", "SELECT t.id,COUNT(*) FROM tracks t JOIN listens l ON l.track_id=t.id WHERE t.release_id=? AND " + filter + " GROUP BY t.id", append([]any{album}, args...)},
		} {
			rows, err := raw.Query("EXPLAIN QUERY PLAN "+tc.query, tc.args...)
			require.NoError(b, err)
			for rows.Next() {
				var id, parent, unused int
				var detail string
				require.NoError(b, rows.Scan(&id, &parent, &unused, &detail))
				b.Log(tc.name, detail)
			}
			require.NoError(b, rows.Err())
			require.NoError(b, rows.Close())
		}
		for _, test := range []string{"milestones", "profile-all", "profile-month", "album-score", "overview-and-milestones", "album-page-core"} {
			b.Run(test, func(b *testing.B) {
				ctx := b.Context()
				opts := db.ProfileOptions{Period: db.ProfilePeriod{End: cutoff, Timezone: time.UTC},
					Source: "benchmark", Metric: "time", Credit: "fractional", Dimension: "genres", Category: "shared"}
				if test == "profile-month" {
					opts.Period.Start = time.Date(2021, 10, 1, 0, 0, 0, 0, time.UTC)
					opts.Period.End = opts.Period.Start.AddDate(0, 1, 0)
				}
				entity, err := combined.WithEntity(db.AnalyticsEntity{Kind: "album", ID: album})
				require.NoError(b, err)
				b.ReportAllocs()
				for b.Loop() {
					if test == "overview-and-milestones" {
						_, err := s.GetAnalyticsOverview(ctx, combined, tf)
						require.NoError(b, err)
					}
					if test == "album-page-core" {
						_, err := s.GetAnalyticsEntity(ctx, entity, tf)
						require.NoError(b, err)
					}
					switch test {
					case "milestones", "overview-and-milestones":
						_, err := s.GetScopedMilestoneHistory(ctx, combined)
						require.NoError(b, err)
					case "profile-all", "profile-month":
						_, err := s.GetScopedMusicalProfile(ctx, combined, opts)
						require.NoError(b, err)
					default:
						score, err := s.GetScopedAlbumScore(ctx, combined, album, "benchmark", cutoff.Unix())
						require.NoError(b, err)
						require.NotNil(b, score)
					}
				}
			})
		}
	})

	b.Run("wrapped", func(b *testing.B) {
		_, err := raw.Exec(`
			INSERT INTO navidrome_metadata_sync VALUES ('wrapped-fixture',1,'{}');
			INSERT INTO navidrome_track_metadata
				SELECT 'wrapped-fixture',id,'track-'||id,NULL,'matched',
					printf('{"genres":["Genre %d","Shared"],"bpm":%d}',id%40,70+id%105),1 FROM tracks;`)
		require.NoError(b, err)
		now := time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC)
		period := db.NewWrappedPeriod(2021, time.UTC, now)
		period.MetadataSource = "wrapped-fixture"
		personal, err := db.NewAnalyticsScope(1, nil)
		require.NoError(b, err)
		spotify, err := db.NewAnalyticsScope(1, []string{db.SourceSpotify})
		require.NoError(b, err)
		annual, args, err := evolutionEventFilter(&combined, period.Start.Unix(), period.CutoffExclusive().Unix())
		require.NoError(b, err)
		history, historyArgs, err := analyticsEventFilter(combined, -1<<63, period.AsOf.Unix())
		require.NoError(b, err)
		for _, probe := range []struct {
			name, query string
			args        []any
		}{
			{"annual", "SELECT l.track_id,t.release_id,t.duration,l.listened_at,l.measured_ms FROM listens l JOIN tracks t ON t.id=l.track_id WHERE " + annual, args},
			{"history", achievementListensColumns + " JOIN " + achievementListensPredicate + history + achievementListensOrder, historyArgs},
		} {
			rows, err := raw.Query("EXPLAIN QUERY PLAN "+probe.query, probe.args...)
			require.NoError(b, err)
			for rows.Next() {
				var id, parent, unused int
				var detail string
				require.NoError(b, rows.Scan(&id, &parent, &unused, &detail))
				b.Log(probe.name, detail)
			}
			require.NoError(b, rows.Err())
			require.NoError(b, rows.Close())
		}
		b.Run("legacy-estimated", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, err := s.GetWrappedYear(b.Context(), period, "time")
				require.NoError(b, err)
			}
		})
		for _, probe := range []struct {
			name  string
			scope db.AnalyticsScope
			mode  db.DurationMode
		}{
			{"personal-estimated", personal, db.DurationEstimated},
			{"spotify-measured", spotify, db.DurationMeasured},
			{"combined-hybrid", combined, db.DurationHybrid},
		} {
			b.Run(probe.name, func(b *testing.B) {
				opts, err := db.NewWrappedGeneration(probe.scope, 2021, time.UTC, now, period.MetadataSource, "time", probe.mode)
				require.NoError(b, err)
				b.ReportAllocs()
				for b.Loop() {
					_, err := s.GetScopedWrappedYear(b.Context(), opts)
					require.NoError(b, err)
				}
			})
		}
		b.Run("combined-evolution", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				tx, err := raw.BeginTx(b.Context(), &sql.TxOptions{ReadOnly: true})
				require.NoError(b, err)
				report := &db.WrappedYear{Period: period}
				_, err = loadWrappedEvolution(b.Context(), tx, report, time.UTC, period.Start.Unix(), period.CutoffExclusive().Unix(), &combined)
				require.NoError(b, tx.Rollback())
				require.NoError(b, err)
			}
		})
		b.Run("combined-lookback", func(b *testing.B) {
			creditTx, err := raw.BeginTx(b.Context(), &sql.TxOptions{ReadOnly: true})
			require.NoError(b, err)
			credits, err := loadWrappedArtistCredits(b.Context(), creditTx)
			require.NoError(b, creditTx.Rollback())
			require.NoError(b, err)
			b.ReportAllocs()
			for b.Loop() {
				tx, err := raw.BeginTx(b.Context(), &sql.TxOptions{ReadOnly: true})
				require.NoError(b, err)
				report := &db.WrappedYear{Period: period, RankBy: "time", Certifications: map[string]*db.WrappedAwards{
					db.CertificationPlays: newWrappedAwards(), db.CertificationTime: newWrappedAwards(),
				}}
				err = scanWrappedHistory(b.Context(), tx, report, period.Start.Unix(), period.CutoffExclusive().Unix(), nil, credits, &combined)
				require.NoError(b, tx.Rollback())
				require.NoError(b, err)
			}
		})
	})

	b.Run("wrapped-archive", func(b *testing.B) {
		_, err := raw.Exec(`
			INSERT INTO navidrome_metadata_sync VALUES ('archive-fixture',1,'{}');
			INSERT INTO navidrome_track_metadata
				SELECT 'archive-fixture',id,'track-'||id,NULL,'matched',
					printf('{"genres":["Genre %d","Shared"],"bpm":%d}',id%40,70+id%105),1 FROM tracks;`)
		require.NoError(b, err)
		now := time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC)
		opts, err := db.NewWrappedGeneration(combined, 2021, time.UTC, now, "archive-fixture", "time", db.DurationHybrid)
		require.NoError(b, err)
		stageAndSave := func(b *testing.B) (*db.WrappedEdition, time.Duration, time.Duration) {
			b.Helper()
			begin := time.Now()
			review, err := s.StageWrappedEdition(b.Context(), opts, "benchmark")
			require.NoError(b, err)
			staged := time.Now()
			edition, created, err := s.SaveWrappedPersonalEdition(b.Context(), combined.Owner(), review.Reference, "Benchmark")
			require.NoError(b, err)
			require.True(b, created)
			return edition, staged.Sub(begin), time.Since(staged)
		}
		b.Run("generate-and-save", func(b *testing.B) {
			var stage, save time.Duration
			var storage int64
			b.ReportAllocs()
			for b.Loop() {
				edition, stageElapsed, saveElapsed := stageAndSave(b)
				stage += stageElapsed
				save += saveElapsed
				storage = edition.StorageBytes
				b.StopTimer()
				require.NoError(b, s.DeleteWrappedPersonalEdition(b.Context(), combined.Owner(), edition.ID))
				b.StartTimer()
			}
			b.ReportMetric(float64(stage.Nanoseconds())/float64(b.N), "stage-ns/op")
			b.ReportMetric(float64(save.Nanoseconds())/float64(b.N), "save-ns/op")
			b.ReportMetric(float64(storage), "snapshot-bytes")
		})
		edition, _, _ := stageAndSave(b)
		second, _, _ := stageAndSave(b)
		preview, err := s.StageWrappedEdition(b.Context(), opts, "benchmark")
		require.NoError(b, err)
		b.Run("preview-load", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, err := s.GetWrappedEditionPreview(b.Context(), combined.Owner(), preview.Reference)
				require.NoError(b, err)
			}
		})
		require.NoError(b, s.DiscardWrappedEditionPreview(b.Context(), combined.Owner(), preview.Reference))
		b.Run("list", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				editions, err := s.ListWrappedPersonalEditions(b.Context(), combined.Owner())
				require.NoError(b, err)
				require.Len(b, editions, 2)
			}
		})
		b.Run("load", func(b *testing.B) {
			var size int
			b.ReportAllocs()
			for b.Loop() {
				detail, err := s.GetWrappedPersonalEdition(b.Context(), combined.Owner(), edition.ID)
				require.NoError(b, err)
				size = len(detail.Snapshot)
			}
			b.ReportMetric(float64(size), "json-bytes")
		})
		require.NoError(b, s.DeleteWrappedPersonalEdition(b.Context(), combined.Owner(), second.ID))
		require.NoError(b, s.DeleteWrappedPersonalEdition(b.Context(), combined.Owner(), edition.ID))
	})

	for _, kind := range []string{"track", "album", "artist"} {
		entity, err := combined.WithEntity(db.AnalyticsEntity{Kind: kind, ID: 1})
		require.NoError(b, err)
		filter, args, err := analyticsEventFilter(entity, 0, time.Now().Unix())
		require.NoError(b, err)
		plan, err := raw.Query("EXPLAIN QUERY PLAN SELECT l.listened_at, COALESCE(l.listened_at_nanos,0), t.duration, l.measured_ms FROM listens l JOIN tracks t ON t.id=l.track_id WHERE "+filter+" ORDER BY l.listened_at, COALESCE(l.listened_at_nanos,0), l.event_id", args...)
		require.NoError(b, err)
		for plan.Next() {
			var id, parent, unused int
			var detail string
			require.NoError(b, plan.Scan(&id, &parent, &unused, &detail))
			b.Log(kind, detail)
		}
		require.NoError(b, plan.Err())
		require.NoError(b, plan.Close())
		for _, query := range []string{"summary", "history", "activity", "page-flow"} {
			b.Run("entity/"+kind+"/"+query, func(b *testing.B) {
				history := db.AnalyticsHistoryOptions{GetItemsOpts: db.GetItemsOpts{Timeframe: tf, Page: 1, Limit: 11}}
				b.ReportAllocs()
				for b.Loop() {
					if query == "summary" || query == "page-flow" {
						_, err := s.GetAnalyticsEntity(b.Context(), entity, tf)
						require.NoError(b, err)
					}
					if query == "history" || query == "page-flow" {
						_, err := s.GetAnalyticsHistory(b.Context(), entity, history)
						require.NoError(b, err)
					}
					if query == "activity" {
						_, err := s.GetAnalyticsActivity(b.Context(), entity, tf)
						require.NoError(b, err)
					}
					if query == "page-flow" && kind != "track" {
						groups, limit := "tracks", 8
						if kind == "artist" {
							groups, limit = "tracks,albums", 99
						}
						_, err := s.GetAnalyticsRankings(b.Context(), entity, db.AnalyticsRankingOptions{
							Timeframe: tf, Kind: groups, RankBy: "time", Duration: db.DurationHybrid, Limit: limit, Page: 1,
						})
						require.NoError(b, err)
					}
				}
			})
		}
	}

	b.Run("hourly/legacy-plays-and-estimates", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, err := s.GetHourlyListening(b.Context(), tf)
			require.NoError(b, err)
		}
	})
	for _, selection := range []struct {
		label string
		scope db.AnalyticsScope
	}{
		{"Spotify", scope}, {"Combined", combined},
	} {
		b.Run("hourly/"+selection.label, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, err := s.GetAnalyticsHourly(b.Context(), selection.scope, tf)
				require.NoError(b, err)
			}
		})
	}
	b.Run("hourly/Combined-plays-only-probe", func(b *testing.B) {
		filter, args, err := analyticsEventFilter(combined, 0, time.Now().Unix())
		require.NoError(b, err)
		b.ReportAllocs()
		for b.Loop() {
			rows, err := raw.QueryContext(b.Context(), "SELECT l.listened_at FROM listens l WHERE "+filter, args...)
			require.NoError(b, err)
			var second int64
			var counts [24]int64
			for rows.Next() {
				require.NoError(b, rows.Scan(&second))
				counts[time.Unix(second, 0).UTC().Hour()]++
			}
			require.NoError(b, rows.Err())
			require.NoError(b, rows.Close())
			require.Positive(b, counts[0])
		}
	})

	b.Run("hourly/Combined-dashboard", func(b *testing.B) {
		opts := db.AnalyticsHistoryOptions{GetItemsOpts: db.GetItemsOpts{Timeframe: tf, Page: 1, Limit: 28}}
		b.ReportAllocs()
		for b.Loop() {
			ctx := b.Context()
			_, err := s.GetAnalyticsOverview(ctx, combined, tf)
			require.NoError(b, err)
			_, err = s.GetAnalyticsActivity(ctx, combined, tf)
			require.NoError(b, err)
			_, err = s.GetAnalyticsHistory(ctx, combined, opts)
			require.NoError(b, err)
			_, err = s.GetAnalyticsHourly(ctx, combined, tf)
			require.NoError(b, err)
		}
	})

	rankOptions := db.AnalyticsRankingOptions{Timeframe: tf, RankBy: "plays", Duration: db.DurationEstimated, Page: 1, Limit: 10}
	for _, kind := range []string{"tracks", "albums", "artists", ""} {
		for _, metric := range []string{"plays", "time"} {
			opts := rankOptions
			opts.Kind, opts.RankBy = kind, metric
			if metric == "time" {
				opts.Duration = db.DurationHybrid
			}
			b.Run("rankings/"+kind+"/"+metric, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					_, err := s.GetAnalyticsRankings(b.Context(), combined, opts)
					require.NoError(b, err)
				}
			})
		}
	}
	b.Run("rankings/combined-dashboard", func(b *testing.B) {
		historyOpts := db.AnalyticsHistoryOptions{GetItemsOpts: db.GetItemsOpts{Timeframe: tf, Page: 1, Limit: 28}}
		b.ReportAllocs()
		for b.Loop() {
			ctx := b.Context()
			_, err := s.GetAnalyticsOverview(ctx, combined, tf)
			require.NoError(b, err)
			_, err = s.GetAnalyticsActivity(ctx, combined, tf)
			require.NoError(b, err)
			_, err = s.GetAnalyticsHistory(ctx, combined, historyOpts)
			require.NoError(b, err)
			_, err = s.GetAnalyticsHourly(ctx, combined, tf)
			require.NoError(b, err)
			_, err = s.GetAnalyticsRankings(ctx, combined, rankOptions)
			require.NoError(b, err)
		}
	})

}
