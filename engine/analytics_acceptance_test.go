package engine_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

func acceptanceSession(t *testing.T, name string) (int32, string) {
	t.Helper()
	user, err := store.SaveUser(t.Context(), db.SaveUserOpts{Username: name, Password: "Disposable-fixture-password", Role: models.UserRoleUser})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Exec("DELETE FROM users WHERE id=?", user.ID)) })
	session, err := store.SaveSession(t.Context(), user.ID, time.Now().Add(time.Hour), false)
	require.NoError(t, err)
	return user.ID, session.ID.String()
}

func acceptanceResponse(t *testing.T, path, session, key string, status int) []byte {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, host()+path, nil)
	require.NoError(t, err)
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: session})
	}
	if key != "" {
		req.Header.Set("Authorization", "Token "+key)
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Equal(t, status, res.StatusCode, "%s: %s", path, body)
	if status == http.StatusOK && key == "" && strings.HasPrefix(path, acceptanceAPI) {
		require.Equal(t, "private, no-store", res.Header.Get("Cache-Control"))
	}
	return body
}

const acceptanceAPI = "/apis/web/v1/analytics/"

func acceptanceReport[T any](t *testing.T, path, session string) T {
	t.Helper()
	var out T
	body := acceptanceResponse(t, acceptanceAPI+path, session, "", http.StatusOK)
	require.NoError(t, json.Unmarshal(body, &out), "%s", path)
	return out
}

func TestAnalyticsCrossPageAcceptance(t *testing.T) {
	t.Cleanup(func() { truncateTestData(t) })
	truncateTestData(t)
	owner, ownerSession := acceptanceSession(t, "acceptance-listener")
	other, otherSession := acceptanceSession(t, "acceptance-other")
	require.NoError(t, store.Exec(`
		INSERT INTO releases(id) VALUES (1),(2);
		INSERT INTO release_aliases VALUES (1,'First album','fixture',1),(2,'Second album','fixture',1);
		INSERT INTO tracks(id,release_id,duration) VALUES (1,1,120),(2,1,0),(3,2,180);
		INSERT INTO track_aliases VALUES (1,'Loop','fixture',1),(2,'Interruption','fixture',1),(3,'Other','fixture',1);
		INSERT INTO artists(id) VALUES (1),(2),(3),(4);
		INSERT INTO artist_aliases VALUES (1,'Primary','fixture',1),(2,'Featured','fixture',1),(3,'Other','fixture',1),(4,'Album only','fixture',1);
		INSERT INTO artist_tracks VALUES (1,1,1),(2,1,0),(3,2,1),(2,3,1);
		INSERT INTO artist_releases VALUES (4,1,1)`))
	berlin, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	start := time.Date(2024, 2, 29, 0, 0, 0, 0, berlin).Unix()
	end := start + 86400 - 1
	add := func(id int, user int32, track int, second int64, nanos *int, source string, measured *int) {
		t.Helper()
		provenance := map[string]string{"navidrome": "connection", "spotify": "import_format", "unknown": "unclassified"}[source]
		require.NoError(t, store.Exec(`INSERT INTO listens(event_id,user_id,track_id,listened_at,listened_at_nanos,source,provenance,measured_ms,replay_namespace,external_key)
			VALUES (?,?,?,?,?,?,?,?, 'cross-page-fixture', ?)`, id, user, track, second, nanos, source, provenance, measured, strconv.Itoa(id)))
	}
	var zero, high, precise int = 0, 135013, 987654321
	for i := range 50 {
		source := "navidrome"
		var measured *int
		if i%2 == 1 {
			source = "spotify"
		}
		if i == 1 {
			measured = &zero
		} else if i == 3 {
			measured = &high
		}
		add(100+i, owner, 1, start+int64(i*120), &precise, source, measured)
	}
	add(200, owner, 2, start+360, nil, "unknown", nil) // Same second as play #4 of Loop.
	add(201, owner, 2, start+6000, nil, "spotify", nil)
	add(202, owner, 3, start+6000, &precise, "navidrome", nil)
	add(203, owner, 3, start-1, nil, "navidrome", nil)
	add(204, owner, 3, end+1, nil, "navidrome", nil)
	add(205, other, 1, start, nil, "spotify", &zero)
	add(206, other, 1, start+120, nil, "spotify", &zero)
	add(207, other, 1, start+240, nil, "spotify", &zero)

	// An offline observation date outside this report must not move
	// event 103 out of its recorded day or interrupt its repeat run.
	require.NoError(t, store.Exec(`UPDATE listens SET ingestion='spotify_import',
		spotify_timestamp_evidence=json_object('offline_unix_ms',?)
		WHERE event_id=103`, (start-86400)*1000+375))

	filters := fmt.Sprintf("from=%d&to=%d&tz=Europe%%2FBerlin", start, end)
	both := filters + "&source=spotify&source=navidrome&source=spotify"
	const bothSources = "&source=spotify&source=navidrome"
	activity := acceptanceReport[db.AnalyticsActivity](t, "activity?"+both, ownerSession)
	require.EqualValues(t, 52, activity.Total)
	require.Equal(t, "2024-02-29", activity.EndDate)
	require.EqualValues(t, 52, activity.Activity[len(activity.Activity)-1].Listens)
	var defaultDuration db.DurationBreakdown
	for i, tc := range []struct{ mode, want string }{{"", "6180000"}, {"estimated", "6180000"}, {"measured", "135013"}, {"hybrid", "6075013"}} {
		q := both
		if tc.mode != "" {
			q += "&duration_mode=" + tc.mode
		}
		overview := acceptanceReport[db.AnalyticsOverview](t, "overview?"+q, ownerSession)
		require.Equal(t, []string{"navidrome", "spotify"}, overview.Sources)
		require.EqualValues(t, 52, overview.Plays)
		require.EqualValues(t, 3, overview.Tracks)
		require.EqualValues(t, 2, overview.Albums)
		require.EqualValues(t, 3, overview.Artists)
		require.EqualValues(t, 2, overview.Duration.MeasuredEvents)
		require.EqualValues(t, 50, overview.Duration.UnmeasuredEvents)
		require.InDelta(t, 100.0*2/52, *overview.Duration.MeasuredCoverage, 1e-10)
		require.Equal(t, tc.want, *overview.Duration.SelectedMS)
		if i == 0 {
			require.Equal(t, db.DurationEstimated, overview.Duration.Mode)
			defaultDuration = overview.Duration
		}
		trends := acceptanceReport[db.AnalyticsTrends](t, "trends?"+q+"&step=day", ownerSession)
		require.Equal(t, overview.Duration, trends.Duration)
		require.Len(t, trends.Buckets, 1)
		require.Equal(t, "2024-02-29", trends.Buckets[0].Start)
		require.Equal(t, overview.Duration, trends.Buckets[0].Duration)
		require.Equal(t, db.AnalyticsTrendEntities{Tracks: 3, Albums: 2, Artists: 3}, trends.Unique)
		require.Equal(t, db.AnalyticsTrendEntities{Tracks: 2, Albums: 1, Artists: 2}, trends.FirstRecorded)
		ranks := acceptanceReport[db.AnalyticsRankings](t, "rankings?"+q, ownerSession)
		require.Equal(t, start, ranks.From)
		require.Equal(t, end, ranks.To)
		for kind, want := range map[string][]struct{ id, plays, rank int64 }{
			"tracks":  {{1, 50, 1}, {2, 1, 2}, {3, 1, 2}},
			"albums":  {{1, 51, 1}, {2, 1, 2}},
			"artists": {{2, 51, 1}, {1, 50, 2}, {3, 1, 3}},
		} {
			require.EqualValues(t, len(want), ranks.Rankings[kind].TotalCount)
			for j, expectation := range want {
				row := ranks.Rankings[kind].Items[j]
				require.EqualValues(t, expectation.id, row.Item.ID)
				require.EqualValues(t, expectation.plays, row.Item.Plays)
				require.EqualValues(t, expectation.rank, row.Rank)
			}
		}
	}
	hourly := acceptanceReport[db.AnalyticsHourly](t, "hourly?"+both, ownerSession)
	require.EqualValues(t, 30, hourly.Hours[0].Plays)
	require.EqualValues(t, 22, hourly.Hours[1].Plays)
	require.Equal(t, "135013", *hourly.Hours[0].Duration.MeasuredMS)
	require.Nil(t, hourly.Hours[1].Duration.MeasuredMS)
	require.Equal(t, "3600000", *hourly.Hours[0].Duration.EstimatedMS)
	require.Equal(t, "2580000", *hourly.Hours[1].Duration.EstimatedMS)
	require.Equal(t, "3495013", *hourly.Hours[0].Duration.HybridMS)
	recent := acceptanceReport[db.AnalyticsHistory](t, "history?"+both+"&limit=1", ownerSession)
	next := acceptanceReport[db.AnalyticsHistory](t, "history?"+both+"&limit=1&page=2", ownerSession)
	require.EqualValues(t, 52, recent.TotalCount)
	require.EqualValues(t, 52, next.TotalCount)
	require.EqualValues(t, 202, recent.Items[0].EventID)
	require.EqualValues(t, 201, next.Items[0].EventID)
	for field, count := range map[string]int64{"track_id=1": 50, "album_id=1": 51, "artist_id=2": 51, "artist_id=4": 0} {
		q := both + "&" + field
		report := acceptanceReport[db.AnalyticsEntityReport](t, "entity?"+q, ownerSession)
		require.Equal(t, count, report.Duration.Events)
		require.Equal(t, count, report.Activity.Total)
		history := acceptanceReport[db.AnalyticsHistory](t, "history?"+q+"&limit=1", ownerSession)
		require.Equal(t, count, history.TotalCount)
		if count == 0 {
			require.Nil(t, report.Duration.SelectedMS)
			require.Nil(t, report.First)
		}
	}
	full := acceptanceReport[db.AnalyticsRankings](t, "rankings?"+both+"&kind=tracks&limit=1&page=2", ownerSession)
	require.EqualValues(t, 2, full.Rankings["tracks"].Items[0].Item.ID)
	require.True(t, full.Rankings["tracks"].HasNextPage)
	timed := acceptanceReport[db.AnalyticsRankings](t, "rankings?"+both+"&kind=tracks&rank_by=time&duration_mode=measured", ownerSession)
	require.Equal(t, "135013", *timed.Rankings["tracks"].Items[0].Item.Duration.SelectedMS)
	require.Nil(t, timed.Rankings["tracks"].Items[1].Item.Duration.SelectedMS)
	zeroResult := acceptanceReport[db.AnalyticsOverview](t, "overview?"+both, otherSession)
	require.EqualValues(t, 3, zeroResult.Plays)
	require.Equal(t, "0", *zeroResult.Duration.MeasuredMS)
	for source, estimated := range map[string]string{"navidrome": "3180000", "spotify": "3000000"} {
		report := acceptanceReport[db.AnalyticsOverview](t, "overview?"+filters+"&source="+source, ownerSession)
		require.EqualValues(t, 26, report.Plays)
		require.Equal(t, estimated, *report.Duration.EstimatedMS)
	}
	require.EqualValues(t, 53, acceptanceReport[db.AnalyticsOverview](t, "overview?"+filters, ownerSession).Plays)
	unknown := acceptanceReport[db.AnalyticsOverview](t, "overview?"+filters+"&source=unknown", ownerSession)
	require.EqualValues(t, 1, unknown.Plays)
	require.Nil(t, unknown.Duration.HybridMS)

	date := "?from=2024-02-29&to=2024-02-29&tz=Europe%2FBerlin"
	repeat := acceptanceReport[db.RepeatSessionPage](t, "repeat-sessions"+date+bothSources, ownerSession)
	require.Len(t, repeat.Items, 1)
	require.EqualValues(t, 50, repeat.Items[0].PlayCount)
	require.EqualValues(t, 5880, repeat.Items[0].ElapsedSeconds)
	require.EqualValues(t, 6000, *repeat.Items[0].EstimatedSeconds)
	withUnknown := acceptanceReport[db.RepeatSessionPage](t, "repeat-sessions"+date, ownerSession)
	require.Len(t, withUnknown.Items, 2)
	require.EqualValues(t, 46, withUnknown.Items[0].PlayCount)
	require.EqualValues(t, 3, withUnknown.Items[1].PlayCount)
	loops := acceptanceReport[db.DailyLoopPage](t, "daily-loops"+date+bothSources, ownerSession)
	require.Len(t, loops.Items, 1)
	require.EqualValues(t, 50, loops.Items[0].PlayCount)
	require.EqualValues(t, 30, loops.Items[0].Hours[0])
	require.EqualValues(t, 20, loops.Items[0].Hours[1])
	require.Empty(t, acceptanceReport[db.DailyLoopPage](t, "daily-loops"+date+"&source=spotify", ownerSession).Items)
	require.Empty(t, acceptanceReport[db.DailyLoopPage](t, "daily-loops"+date+bothSources, otherSession).Items)

	// 2020 has an ISO week 53, but 2021 does not.
	validWeek := acceptanceReport[db.AnalyticsTrends](t, "trends?year=2020&week=53&step=week&tz=UTC", ownerSession)
	require.Equal(t, "2020-12-28", validWeek.FromDate)
	require.Equal(t, "2021-01-03", validWeek.ToDate)
	acceptanceResponse(t, acceptanceAPI+"trends?year=2021&week=53", ownerSession, "", http.StatusBadRequest)
	login(t)
	getApiKey(t, session)
	for _, path := range []string{"overview", "activity", "hourly", "history", "rankings", "entity", "trends", "repeat-sessions", "daily-loops", "preference-key"} {
		acceptanceResponse(t, acceptanceAPI+path, "", "", http.StatusUnauthorized)
		acceptanceResponse(t, acceptanceAPI+path, "", apikey, http.StatusUnauthorized)
		if path != "preference-key" {
			acceptanceResponse(t, acceptanceAPI+path+"?owner_id="+strconv.Itoa(int(other)), ownerSession, "", http.StatusBadRequest)
		}
	}
	for _, path := range []string{"stats", "listens", "top/tracks", "repeat-sessions", "daily-loops", "summary?year=2024&month=2"} {
		acceptanceResponse(t, "/apis/web/v1/"+path, ownerSession, "", http.StatusOK)
	}

	var legacyHistory db.PaginatedResponse[*models.Listen]
	body := acceptanceResponse(t, "/apis/web/v1/listens?limit=1&"+both, ownerSession, "", http.StatusOK)
	require.NoError(t, json.Unmarshal(body, &legacyHistory))
	require.EqualValues(t, 56, legacyHistory.TotalCount)
	var legacyRepeat db.RepeatSessionPage
	body = acceptanceResponse(t, fmt.Sprintf("/apis/web/v1/repeat-sessions?from=%d&to=%d", start, end+1),
		ownerSession, "", http.StatusOK)
	require.NoError(t, json.Unmarshal(body, &legacyRepeat))
	require.Len(t, legacyRepeat.Items, 3)
	require.EqualValues(t, 46, legacyRepeat.Items[0].PlayCount)

	// Milestones and edition scores are all-time. Use the same fixture's
	// known adjacent-day events, while constraining Profile to the leap day.
	milestones := acceptanceReport[db.MilestoneHistory](t, "milestones?"+bothSources[1:], ownerSession)
	require.EqualValues(t, 54, milestones.Plays)
	require.EqualValues(t, 109, milestones.Minutes)
	require.Equal(t, start-1, milestones.PlayMilestones[0].ReachedAt.Unix())
	require.Equal(t, start+3360, milestones.MinuteMilestones[0].ReachedAt.Unix())
	require.EqualValues(t, 55, acceptanceReport[db.MilestoneHistory](t, "milestones", ownerSession).Plays)
	require.EqualValues(t, 3, acceptanceReport[db.MilestoneHistory](t, "milestones", otherSession).Plays)
	profilePath := "musical-profile" + date + "&range=custom&section=genres"
	unknownProfile := acceptanceReport[db.MusicalProfile](t, profilePath+"&source=unknown", ownerSession)
	require.EqualValues(t, 1, unknownProfile.Totals.Plays)
	require.Zero(t, unknownProfile.Totals.Seconds)
	require.Nil(t, unknownProfile.Tempo.Time)
	combinedProfile := acceptanceReport[db.MusicalProfile](t, profilePath+bothSources, ownerSession)
	require.EqualValues(t, 52, combinedProfile.Totals.Plays)
	require.EqualValues(t, 6180, combinedProfile.Totals.Seconds)
	require.EqualValues(t, 52, combinedProfile.Dimensions["genres"].Coverage.Unknown.Plays)
	require.EqualValues(t, 53, acceptanceReport[db.MusicalProfile](t, profilePath, ownerSession).Totals.Plays)
	require.EqualValues(t, 3, acceptanceReport[db.MusicalProfile](t, profilePath+bothSources, otherSession).Totals.Plays)

	require.NoError(t, store.Exec(`
		INSERT INTO navidrome_metadata_sync VALUES ('analytics-fixture',1,'{}');
		INSERT INTO navidrome_album_metadata VALUES
		  ('analytics-fixture','album','{"tracklist_verified":true,"declared_tracks":2,"tracks":[{"id":"one"},{"id":"two"}],"original_release_date":"1984"}',1);
		INSERT INTO navidrome_track_metadata VALUES
		  ('analytics-fixture',1,'one','album','matched','{"genres":["Jazz","Soul"],"bpm":100}',1),
		  ('analytics-fixture',2,'two','album','matched','{"genres":["Soul"],"moods":["Other"]}',1)`))
	t.Cleanup(func() {
		require.NoError(t, store.Exec("DELETE FROM navidrome_metadata_sync WHERE source='analytics-fixture'"))
	})
	scope, err := db.NewAnalyticsScope(owner, []string{"spotify", "navidrome"})
	require.NoError(t, err)
	profile, err := store.GetScopedMusicalProfile(t.Context(), scope, db.ProfileOptions{
		Period: db.ProfilePeriod{Start: time.Unix(start, 0), End: time.Unix(end+1, 0), Timezone: berlin},
		Source: "analytics-fixture", Metric: "time", Credit: "fractional", Dimension: "genres", Category: "soul",
	})
	require.NoError(t, err)
	genre := profile.Dimensions["genres"]
	require.EqualValues(t, 51, genre.Coverage.Covered.Plays)
	require.EqualValues(t, 6000, genre.Coverage.Covered.Seconds)
	require.EqualValues(t, 1, genre.Coverage.Unknown.Plays)
	require.EqualValues(t, 180, genre.Coverage.Unknown.Seconds)
	require.EqualValues(t, 25, genre.Categories[0].Fraction.Plays) // Jazz wins the time tie by name.
	require.EqualValues(t, 26, genre.Categories[1].Fraction.Plays)
	require.EqualValues(t, 40, *profile.ReleaseAge.Time)
	require.Len(t, profile.Tracks, 1) // The second track is covered by genre but has no estimated time.
	require.EqualValues(t, 50, profile.Tracks[0].Plays)
	score, err := store.GetScopedAlbumScore(t.Context(), scope, 1, "analytics-fixture", end)
	require.NoError(t, err)
	require.NotNil(t, score)
	require.EqualValues(t, 51, score.Plays)
	require.EqualValues(t, 88, score.Value) // 35 + 40 + 25 * 51² / (2 * (50²+1)), rounded.
	require.Equal(t, 1, score.Revision)

	const chartPath = "charts?at=2024-02-26&tz=Europe%2FBerlin"
	chart := acceptanceReport[db.PersonalCharts](t, chartPath+bothSources, ownerSession)
	require.Equal(t, "2024-03-04", chart.Frames[0].End)
	require.EqualValues(t, 50, chart.Frames[0].Rows[0].Plays)
	require.EqualValues(t, 3, chart.Frames[0].Rows[1].Plays)
	require.EqualValues(t, 1, chart.Frames[0].Rows[2].Plays)
	chartMeasuredPreference := acceptanceReport[db.PersonalCharts](t, chartPath+bothSources+"&duration_mode=measured", ownerSession)
	require.Equal(t, chart.Duration, chartMeasuredPreference.Duration)
	require.Equal(t, chart.Frames, chartMeasuredPreference.Frames)
	require.EqualValues(t, 3, acceptanceReport[db.PersonalCharts](t, chartPath+bothSources, otherSession).Frames[0].Rows[0].Plays)

	// Add older events outside the chart week. Only lifetime milestones and
	// certifications in these checks should move; Profile's day is unchanged.
	require.NoError(t, store.Exec(`WITH RECURSIVE series(n) AS (VALUES(0) UNION ALL SELECT n+1 FROM series WHERE n<149)
		INSERT INTO listens(user_id,track_id,listened_at,source,provenance)
		SELECT ?,1,unixepoch('2024-01-01')+n,'navidrome','connection' FROM series`, owner))
	trackAward := acceptanceReport[db.TrackCertifications](t, "certifications/track/1?metric=plays"+bothSources, ownerSession)
	require.EqualValues(t, 200, trackAward.Plays)
	require.Equal(t, start+5880, trackAward.Current.ReachedAt.Unix())
	require.Equal(t, "gold", trackAward.Current.Tier)
	hall := acceptanceReport[db.HallOfFame](t, "hall-of-fame?view=songs&metric=plays"+bothSources, ownerSession)
	require.Len(t, hall.Songs, 1)
	require.Equal(t, *trackAward.Current, hall.Songs[0].Current)
	month := acceptanceReport[db.AchievementHistory](t, "hall-of-fame/history?month=2024-02&tz=Europe%2FBerlin&metric=plays"+bothSources, ownerSession)
	require.Len(t, month.Timeline, 1)
	require.Equal(t, *trackAward.Current, month.Timeline[0].Award)
	require.Empty(t, acceptanceReport[db.HallOfFame](t, "hall-of-fame?view=songs&metric=time"+bothSources, ownerSession).Songs)
	afterImport := acceptanceReport[db.PersonalCharts](t, chartPath+bothSources, ownerSession)
	require.EqualValues(t, 50, afterImport.Frames[0].Rows[0].Plays)
	require.Equal(t, "reentry", afterImport.Frames[0].Rows[0].Movement)
	require.Equal(t, combinedProfile, acceptanceReport[db.MusicalProfile](t, profilePath+bothSources, ownerSession))

	require.NoError(t, store.Exec(`CREATE TABLE acceptance_evidence AS SELECT event_id,listened_at,listened_at_nanos,measured_ms,portable_origin,portable_event,replay_namespace,external_key,spotify_timestamp_evidence FROM listens;
		UPDATE listens SET source='navidrome',provenance='user_confirmed' WHERE event_id=200;
		UPDATE tracks SET release_id=2,duration=150 WHERE id=1`))
	t.Cleanup(func() { require.NoError(t, store.Exec("DROP TABLE acceptance_evidence")) })
	const evidence = "SELECT event_id,listened_at,listened_at_nanos,measured_ms,portable_origin,portable_event,replay_namespace,external_key,spotify_timestamp_evidence FROM listens"
	changed, err := store.Count("SELECT count(*) FROM (" + evidence + " EXCEPT SELECT * FROM acceptance_evidence)")
	require.NoError(t, err)
	require.Zero(t, changed)
	removed, err := store.Count("SELECT count(*) FROM (SELECT * FROM acceptance_evidence EXCEPT " + evidence + ")")
	require.NoError(t, err)
	require.Zero(t, removed)
	corrected := acceptanceReport[db.AnalyticsOverview](t, "overview?"+both, ownerSession)
	require.EqualValues(t, 53, corrected.Plays)
	require.Equal(t, defaultDuration.MeasuredMS, corrected.Duration.MeasuredMS)
	require.Equal(t, "7680000", *corrected.Duration.EstimatedMS)
	require.EqualValues(t, 51, acceptanceReport[db.AnalyticsEntityReport](t, "entity?"+both+"&album_id=2", ownerSession).Duration.Events)
	require.EqualValues(t, 7680, acceptanceReport[db.MusicalProfile](t, profilePath+bothSources, ownerSession).Totals.Seconds)
	require.EqualValues(t, 150+54+1, acceptanceReport[db.MilestoneHistory](t, "milestones?"+bothSources[1:], ownerSession).Plays)
	require.Len(t, acceptanceReport[db.HallOfFame](t, "hall-of-fame?view=songs&metric=time"+bothSources, ownerSession).Songs, 1)
	var integrity string
	require.NoError(t, store.QueryRow("PRAGMA integrity_check").Scan(&integrity))
	require.Equal(t, "ok", integrity)
	violations, err := store.Count("SELECT COUNT(*) FROM pragma_foreign_key_check")
	require.NoError(t, err)
	require.Zero(t, violations)
}

func TestAnalyticsRepeatSessionsSkippedCivilDate(t *testing.T) {
	_, account := acceptanceSession(t, "acceptance-civil-date")
	report := acceptanceReport[db.RepeatSessionPage](t, "repeat-sessions?from=2011-12-30&to=2011-12-30&tz=Pacific%2FApia", account)
	require.Empty(t, report.Items)
	acceptanceResponse(t, acceptanceAPI+"repeat-sessions?from=2011-12-31&to=2011-12-30&tz=Pacific%2FApia", account, "", http.StatusBadRequest)
}
