package engine_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

func TestAnalyticsOverviewRequiresAnOwnerSession(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	ctx := t.Context()
	loggedIn := func(name string) (*models.User, string) {
		u, err := store.SaveUser(ctx, db.SaveUserOpts{Username: name, Password: "Disposable-password", Role: models.UserRoleUser})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Exec("DELETE FROM users WHERE id=?", u.ID)) })
		session, err := store.SaveSession(ctx, u.ID, time.Now().Add(time.Hour), false)
		require.NoError(t, err)
		return u, session.ID.String()
	}
	first, session1 := loggedIn("analytics-first")
	second, session2 := loggedIn("analytics-second")
	require.NoError(t, store.Exec("INSERT INTO releases(id) VALUES(99001); INSERT INTO tracks(id,release_id,duration) VALUES(99001,99001,120)"))
	for _, owner := range []*models.User{first, second} {
		require.NoError(t, store.Exec(`INSERT INTO listens(user_id,track_id,listened_at,source,provenance)
			VALUES (?,99001,1000,'navidrome','connection')`, owner.ID))
	}
	require.NoError(t, store.Exec(`INSERT INTO listens(user_id,track_id,listened_at,source,provenance,measured_ms,replay_namespace,external_key)
		VALUES (?,99001,1000,'spotify','import_format',0,'test','owner-spotify')`, first.ID))
	const keyEndpoint = "/apis/web/v1/analytics/preference-key"
	preferenceKey := func(session string, want int) string {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, host()+keyEndpoint, nil)
		require.NoError(t, err)
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: session})
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		require.Equal(t, want, res.StatusCode)
		if want != http.StatusOK {
			return ""
		}
		require.Equal(t, "private, no-store", res.Header.Get("Cache-Control"))
		var payload struct {
			Key string `json:"key"`
		}
		require.NoError(t, json.NewDecoder(res.Body).Decode(&payload))
		require.Len(t, payload.Key, 64)
		return payload.Key
	}
	preferenceKey("", http.StatusUnauthorized)
	key1 := preferenceKey(session1, http.StatusOK)
	require.Equal(t, key1, preferenceKey(session1, http.StatusOK))
	require.NotEqual(t, key1, preferenceKey(session2, http.StatusOK))

	const endpoint = "/apis/web/v1/analytics/overview"
	request := func(session, path string, want int) db.AnalyticsOverview {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, host()+path, nil)
		require.NoError(t, err)
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: session})
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		require.Equal(t, want, res.StatusCode)
		var overview db.AnalyticsOverview
		if want == http.StatusOK {
			require.Equal(t, "private, no-store", res.Header.Get("Cache-Control"))
			require.NoError(t, json.NewDecoder(res.Body).Decode(&overview))
		}
		return overview
	}
	request("", endpoint+"?source=spotify", http.StatusUnauthorized)
	request(session1, endpoint+"?owner_id=2", http.StatusBadRequest)
	request(session1, endpoint+"?source=", http.StatusBadRequest)
	request(session1, endpoint+"?source=made-up", http.StatusBadRequest)
	request(session1, endpoint+"?from=1200&to=1000", http.StatusBadRequest)
	request(session1, endpoint+"?period=bogus", http.StatusBadRequest)
	got := request(session1, endpoint+"?source=spotify&source=navidrome&source=spotify&from=1000&to=1000", http.StatusOK)
	require.EqualValues(t, 2, got.Plays)
	require.EqualValues(t, 240, got.EstimatedSeconds)
	require.EqualValues(t, 1, got.MeasuredEvents)
	require.Equal(t, []string{"navidrome", "spotify"}, got.Sources)
	require.Zero(t, request(session2, endpoint+"?source=spotify", http.StatusOK).Plays)
	require.EqualValues(t, 1, request(session2, endpoint, http.StatusOK).Plays)
	request(session1, endpoint+"?duration_mode=invalid", http.StatusBadRequest)
	request(session1, endpoint+"?duration_mode=measured&duration_mode=hybrid", http.StatusBadRequest)
	request(session1, endpoint+"?duration_mode=", http.StatusBadRequest)
	for _, test := range []struct {
		mode db.DurationMode
		want string
	}{
		{db.DurationEstimated, "240000"}, {db.DurationMeasured, "0"}, {db.DurationHybrid, "120000"},
	} {
		result := request(session1, endpoint+"?from=1000&to=1000&duration_mode="+string(test.mode), http.StatusOK)
		require.EqualValues(t, 2, result.Plays)
		require.EqualValues(t, 240, result.EstimatedSeconds)
		require.EqualValues(t, 4, result.MinutesListened)
		require.Equal(t, test.mode, result.Duration.Mode)
		require.Equal(t, test.want, *result.Duration.SelectedMS)
	}

	for _, route := range []string{"history", "activity"} {
		url := "/apis/web/v1/analytics/" + route
		request("", url+"?source=spotify", http.StatusUnauthorized)
		request(session1, url+"?source=spotify&owner_id=2", http.StatusBadRequest)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, host()+url+"?source=spotify&from=1000&to=1000", nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: session2})
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		require.Equal(t, http.StatusOK, res.StatusCode)
		require.Equal(t, "private, no-store", res.Header.Get("Cache-Control"))
		var got struct {
			Total        int64    `json:"total"`
			HistoryTotal int64    `json:"total_record_count"`
			Sources      []string `json:"sources"`
		}
		require.NoError(t, json.NewDecoder(res.Body).Decode(&got))
		require.Zero(t, got.Total)
		require.Zero(t, got.HistoryTotal)
		require.Equal(t, []string{"spotify"}, got.Sources)
	}

	const hourlyPath = "/apis/web/v1/analytics/hourly"
	zero := "0"
	request("", hourlyPath+"?source=spotify", http.StatusUnauthorized)
	request(session1, hourlyPath+"?duration_mode=invalid", http.StatusBadRequest)
	request(session1, hourlyPath+"?owner_id=2", http.StatusBadRequest)
	for _, fixture := range []struct {
		session string
		plays   int64
		want    *string
	}{
		{session1, 1, &zero}, {session2, 0, nil},
	} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, host()+hourlyPath+"?from=1000&to=1000&tz=UTC&source=spotify&duration_mode=measured", nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: fixture.session})
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		require.Equal(t, http.StatusOK, res.StatusCode)
		require.Equal(t, "private, no-store", res.Header.Get("Cache-Control"))
		var hourly db.AnalyticsHourly
		require.NoError(t, json.NewDecoder(res.Body).Decode(&hourly))
		require.Equal(t, fixture.plays, hourly.Hours[0].Plays)
		require.Equal(t, fixture.want, hourly.Hours[0].Duration.SelectedMS)
	}

	const rankingsPath = "/apis/web/v1/analytics/rankings"
	request("", rankingsPath+"?source=spotify", http.StatusUnauthorized)
	request(session1, rankingsPath+"?owner_id=2", http.StatusBadRequest)
	request(session1, rankingsPath+"?rank_by=measured", http.StatusBadRequest)
	request(session1, rankingsPath+"?kind=genre", http.StatusBadRequest)
	for _, fixture := range []struct {
		session string
		want    int64
	}{{session1, 1}, {session2, 0}} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, host()+rankingsPath+"?source=spotify&duration_mode=measured&rank_by=time&kind=tracks", nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: fixture.session})
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		require.Equal(t, http.StatusOK, res.StatusCode)
		require.Equal(t, "private, no-store", res.Header.Get("Cache-Control"))
		var rankings db.AnalyticsRankings
		require.NoError(t, json.NewDecoder(res.Body).Decode(&rankings))
		require.Equal(t, fixture.want, rankings.Rankings["tracks"].TotalCount)
		require.Equal(t, db.DurationMeasured, rankings.Duration)
	}

	const entityPath = "/apis/web/v1/analytics/entity"
	request("", entityPath+"?track_id=99001", http.StatusUnauthorized)
	request(session1, entityPath, http.StatusBadRequest)
	request(session1, entityPath+"?track_id=99001&album_id=99001", http.StatusBadRequest)
	request(session1, entityPath+"?track_id=99001&owner_id=2", http.StatusBadRequest)
	request(session1, entityPath+"?track_id=99001&track_id=99002", http.StatusBadRequest)
	request(session1, entityPath+"?track_id=0", http.StatusBadRequest)
	for _, fixture := range []struct {
		session  string
		plays    int64
		duration *string
		cutoff   string
	}{
		{session1, 1, &zero, "1000"}, {session2, 0, nil, "1000"}, {session1, 0, nil, "999"},
	} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, host()+entityPath+
			"?track_id=99001&from=-62135596800&to="+fixture.cutoff+"&source=spotify&duration_mode=measured", nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: fixture.session})
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		require.Equal(t, http.StatusOK, res.StatusCode)
		require.Equal(t, "private, no-store", res.Header.Get("Cache-Control"))
		var report db.AnalyticsEntityReport
		require.NoError(t, json.NewDecoder(res.Body).Decode(&report))
		require.EqualValues(t, 99001, report.Entity.ID)
		require.Equal(t, fixture.plays, report.Activity.Total)
		require.Equal(t, fixture.plays, report.Duration.Events)
		require.Equal(t, fixture.duration, report.Duration.SelectedMS)
	}

	for _, route := range []string{"trends", "repeat-sessions", "daily-loops"} {
		path := "/apis/web/v1/analytics/" + route
		request("", path, http.StatusUnauthorized)
		request(session1, path+"?owner_id=2", http.StatusBadRequest)
		request(session1, path+"?source=bogus", http.StatusBadRequest)
		request(session1, path+"?source=spotify", http.StatusOK)
	}
	request(session1, "/apis/web/v1/analytics/repeat-sessions?from=2024-02-30", http.StatusBadRequest)
	request(session1, "/apis/web/v1/analytics/trends?period=ytd&year=2024", http.StatusBadRequest)

	// Midnight did not exist when São Paulo entered DST on this date.
	request(session1, "/apis/web/v1/analytics/repeat-sessions?from=2018-11-04&to=2018-11-04&tz=America%2FSao_Paulo", http.StatusOK)

}
