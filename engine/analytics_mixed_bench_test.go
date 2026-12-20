package engine_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

func BenchmarkAnalyticsMixedHTTP(b *testing.B) {
	benchmarkAnalyticsMixedHTTP(b, false, false)
}

func BenchmarkAnalyticsMixedWithChartsHTTP(b *testing.B) {
	benchmarkAnalyticsMixedHTTP(b, true, false)
}

const analyticsMetadataFixtureUser = "analytics-fixture"

func BenchmarkAnalyticsFinalMixedHTTP(b *testing.B) {
	if enabled, _, _, _ := cfg.NavidromeMetadataConfig(); !enabled {
		b.Skip("run with KOITO_TEST_ANALYTICS_METADATA=1")
	}
	benchmarkAnalyticsMixedHTTP(b, true, true)
}

func benchmarkAnalyticsMixedHTTP(b *testing.B, includeCharts, final bool) {
	ctx := b.Context()
	session, err := store.SaveSession(ctx, 1, time.Now().Add(time.Hour), false)
	require.NoError(b, err)
	other, err := store.SaveUser(ctx, db.SaveUserOpts{Username: "benchmark-other", Password: "Disposable-fixture-password", Role: models.UserRoleUser})
	require.NoError(b, err)
	key, err := store.SaveApiKey(ctx, db.SaveApiKeyOpts{Key: "koito-synthetic-analytics-benchmark", UserID: 1, Label: "Synthetic Navidrome"})
	require.NoError(b, err)
	require.NoError(b, store.Exec("UPDATE api_keys SET listening_source='navidrome' WHERE id=?", key.ID))
	require.NoError(b, store.Exec(`
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<3000)
			INSERT INTO releases(id) SELECT i FROM n;
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<9000)
			INSERT INTO tracks(id,release_id,duration) SELECT i,(i-1)/3+1,60+i%300 FROM n;
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<1200)
			INSERT INTO artists(id) SELECT i FROM n;
		INSERT INTO artist_tracks(artist_id,track_id,is_primary) SELECT id%1200+1,id,1 FROM tracks;
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<260000)
			INSERT INTO listens(user_id,track_id,listened_at,source,provenance,measured_ms)
			SELECT CASE WHEN i%7=0 THEN ? ELSE 1 END,i%9000+1,1600000000+i*143,
				CASE WHEN i%10<2 THEN 'spotify' WHEN i%10<4 THEN 'unknown' ELSE 'navidrome' END,
				CASE WHEN i%10 BETWEEN 2 AND 3 THEN 'unclassified' ELSE 'user_confirmed' END,
				CASE WHEN i%10<2 THEN i%300000 END FROM n;
		ANALYZE`, other.ID))
	if final {
		_, baseURL, _, _ := cfg.NavidromeMetadataConfig()
		metadata := fmt.Sprintf("%x", sha256.Sum256([]byte(baseURL+"\x00"+analyticsMetadataFixtureUser+"\x00")))
		require.NoError(b, store.Exec(`
			INSERT INTO navidrome_metadata_sync VALUES (?,1,'{}');
			INSERT INTO navidrome_track_metadata
			SELECT ?,id,'song-'||id,NULL,'matched',
				printf('{"genres":["Genre %d","Shared"],"moods":["Mood %d"],"bpm":%d}',id%40,id%12,70+id%105),1 FROM tracks;
			INSERT INTO track_aliases VALUES(1,'Synthetic chart leader','fixture',1);
			UPDATE listens SET track_id=1 WHERE event_id BETWEEN 1 AND 4000
			  AND user_id=1 AND source IN ('navidrome','spotify');
			ANALYZE`, metadata, metadata))
	}
	const source = "&source=navidrome&source=spotify"
	type pageFlow struct {
		name  string
		paths []string
	}
	work := []pageFlow{
		{"dashboard", []string{"overview?period=all_time", "activity?period=all_time", "hourly?period=all_time", "history?period=all_time&limit=28", "rankings?period=all_time&limit=10"}},
		{"entity", []string{"entity?artist_id=1&period=all_time", "history?artist_id=1&period=all_time&limit=11", "rankings?artist_id=1&kind=tracks%2Calbums&limit=99"}},
		{"full-ranking", []string{"rankings?kind=tracks&page=10&limit=20&rank_by=time&duration_mode=hybrid"}},
		{"historical", []string{"trends?year=2021&month=1&step=day", "rankings?year=2021&month=1&limit=5", "repeat-sessions?tz=UTC", "daily-loops?tz=UTC"}},
	}

	if includeCharts {
		work = append(work, pageFlow{"charts", []string{
			"charts?kind=songs&period=weekly&at=2021-10-11",
			"charts?kind=artists&period=monthly&rank_by=time&duration_mode=hybrid&at=2021-10-01",
			"charts?kind=songs&period=weekly&view=race&from=2021-01-04&to=2021-10-25",
		}})
	}

	if final {
		work = append(work,
			pageFlow{"certifications", []string{"hall-of-fame?view=songs&metric=time", "hall-of-fame/history?month=2020-09&tz=UTC&metric=plays"}},
			pageFlow{"profile", []string{"musical-profile?section=genres&rank_by=time&category=shared", "musical-profile?range=month&month=2021-10&section=moods&tz=UTC"}},
		)
	}

	client := &http.Client{Timeout: 20 * time.Second}
	request := func(method, path, body string) (int, time.Duration, error) {
		req, err := http.NewRequestWithContext(ctx, method, host()+path, strings.NewReader(body))
		if err != nil {
			return 0, 0, err
		}
		if method == http.MethodGet {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: session.ID.String()})
		} else {
			req.Header.Set("Authorization", "Token "+key.Key)
			req.Header.Set("Content-Type", "application/json")
		}
		start := time.Now()
		res, err := client.Do(req)
		if err != nil {
			return 0, 0, err
		}
		defer res.Body.Close()
		_, err = io.Copy(io.Discard, res.Body)
		return res.StatusCode, time.Since(start), err
	}
	if final {
		for _, probe := range []struct{ path, key string }{
			{"hall-of-fame?view=songs&metric=time", "songs"},
			{"hall-of-fame/history?month=2020-09&tz=UTC&metric=plays", "timeline"},
			{"musical-profile?section=genres&rank_by=time&category=shared", "source_available"},
		} {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, host()+acceptanceAPI+probe.path+source, nil)
			require.NoError(b, err)
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: session.ID.String()})
			resp, err := client.Do(req)
			require.NoError(b, err)
			var result map[string]json.RawMessage
			err = json.NewDecoder(resp.Body).Decode(&result)
			require.NoError(b, resp.Body.Close())
			require.Equal(b, http.StatusOK, resp.StatusCode)
			require.NoError(b, err)
			if probe.key == "source_available" {
				require.Equal(b, "true", string(result[probe.key]))
			} else {
				var rows []json.RawMessage
				require.NoError(b, json.Unmarshal(result[probe.key], &rows))
				require.NotEmpty(b, rows)
			}
		}
	}
	const submissions = 40
	const rounds = 3
	// Each invocation measures complete sequential page flows concurrently
	// with the other page workers and the single FIFO scrobble writer.
	for b.Loop() {
		start := make(chan struct{})
		errs := make(chan error, len(work)+1)
		pageTimes := make([][]time.Duration, len(work))
		readTimes := make([][][]time.Duration, len(work))
		var submissionTimes []time.Duration
		var readers sync.WaitGroup
		for i, feature := range work {
			readers.Go(func() {
				<-start
				readTimes[i] = make([][]time.Duration, len(feature.paths))
				for range rounds {
					wall := time.Now()
					for j, path := range feature.paths {
						code, elapsed, err := request(http.MethodGet, acceptanceAPI+path+source, "")
						if err != nil || code != http.StatusOK {
							errs <- fmt.Errorf("%s: HTTP %d (%v)", path, code, err)
							return
						}
						readTimes[i][j] = append(readTimes[i][j], elapsed)
					}
					pageTimes[i] = append(pageTimes[i], time.Since(wall))
				}
			})
		}
		retryable := 0
		var writer sync.WaitGroup
		writer.Go(func() {
			<-start
			ticker := time.NewTicker(30 * time.Millisecond)
			defer ticker.Stop()
			for i := range submissions {
				<-ticker.C
				payload := fmt.Sprintf(`{"listen_type":"single","payload":[{"listened_at":%d,"track_metadata":{"artist_name":"Synthetic mixed writer","release_name":"Synthetic mixed release","track_name":"Synthetic mixed song"}}]}`, 1650000000+i)
				wall := time.Now()
				for attempt := 0; ; attempt++ {
					code, _, err := request(http.MethodPost, "/apis/listenbrainz/1/submit-listens", payload)
					if err == nil && code == http.StatusOK {
						submissionTimes = append(submissionTimes, time.Since(wall))
						break
					}
					if err != nil || code != http.StatusServiceUnavailable || attempt >= 3 {
						errs <- fmt.Errorf("submission %d: HTTP %d (%v)", i, code, err)
						return
					}
					retryable++
					time.Sleep(50 * time.Millisecond)
				}
			}
		})
		close(start)
		writer.Wait()
		readers.Wait()
		close(errs)
		for err := range errs {
			require.NoError(b, err)
		}
		require.Len(b, submissionTimes, submissions)
		count, err := store.Count(`SELECT COUNT(DISTINCT listened_at) FROM listens
			WHERE user_id=1 AND source='navidrome' AND ingestion='listenbrainz' AND listened_at BETWEEN 1650000000 AND 1650000039`)
		require.NoError(b, err)
		require.Equal(b, submissions, count)
		count, err = store.Count("SELECT COUNT(*) FROM listens WHERE ingestion='listenbrainz'")
		require.NoError(b, err)
		require.Equal(b, submissions, count)
		// Ensure a later benchmark iteration works from the same initial state.
		require.NoError(b, store.Exec("DELETE FROM listens WHERE ingestion='listenbrainz'"))
		for i, times := range pageTimes {
			b.Logf("mixed %s page flow: %v", work[i].name, times)
			if final {
				for j, path := range work[i].paths {
					b.Logf("mixed read %s: %v", path, readTimes[i][j])
				}
			}
		}
		sort.Slice(submissionTimes, func(i, j int) bool { return submissionTimes[i] < submissionTimes[j] })
		b.Logf("mixed writes: %d acknowledged and persisted exactly once; p50 %s; p95 %s; max %s; %d HTTP 503 responses",
			submissions, submissionTimes[19], submissionTimes[37], submissionTimes[39], retryable)
	}
}
