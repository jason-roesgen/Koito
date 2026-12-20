package engine_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestPersonalChartsLoginGate(t *testing.T) {
	login(t)
	cfg.SetLoginGate(true)
	t.Cleanup(func() { cfg.SetLoginGate(false) })
	read := func(auth bool, expected int) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, host()+"/apis/web/v1/charts?tz=Europe/Berlin", nil)
		require.NoError(t, err)
		if auth {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: session})
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, expected, resp.StatusCode)
		if expected == http.StatusOK {
			var report db.PersonalCharts
			require.NoError(t, json.NewDecoder(resp.Body).Decode(&report))
			require.Equal(t, 1, report.Methodology)
			require.Equal(t, "Europe/Berlin", report.Timezone)
			require.Len(t, report.Frames, 1)
			require.True(t, report.Frames[0].Provisional)
		}
	}
	read(false, http.StatusUnauthorized)
	read(true, http.StatusOK)
	cfg.SetLoginGate(false)
	read(false, http.StatusOK)
}

func TestPersonalChartsScopedHTTP(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	owner, first := acceptanceSession(t, "charts-owner")
	other, second := acceptanceSession(t, "charts-other")
	require.NoError(t, store.Exec(`INSERT INTO releases(id) VALUES(1); INSERT INTO tracks(id,release_id,duration) VALUES(1,1,120);
		INSERT INTO track_aliases VALUES(1,'Disposable chart song','fixture',1);
		INSERT INTO listens(user_id,track_id,listened_at,source,provenance,measured_ms)
		VALUES (?,1,unixepoch('2024-12-30'),'spotify','import_format',0),
		       (?,1,unixepoch('2024-12-30'),'navidrome','connection',500)`, owner, other))
	const rangeQuery = "charts?at=2024-12-30&tz=UTC"
	path := acceptanceAPI + rangeQuery
	login(t)
	getApiKey(t, session)
	acceptanceResponse(t, path, "", "", http.StatusUnauthorized)
	acceptanceResponse(t, path, "", apikey, http.StatusUnauthorized)
	acceptanceResponse(t, path+"&owner_id=1", first, "", http.StatusBadRequest)
	acceptanceResponse(t, path+"&source=arbitrary", first, "", http.StatusBadRequest)
	acceptanceResponse(t, path+"&duration_mode=nope", first, "", http.StatusBadRequest)
	acceptanceResponse(t, path+"&duration_mode=", first, "", http.StatusBadRequest)
	acceptanceResponse(t, acceptanceAPI+"charts?at=2021-W53", first, "", http.StatusBadRequest)
	result := acceptanceReport[db.PersonalCharts](t, rangeQuery+"&source=spotify&rank_by=time&duration_mode=measured", first)
	require.Equal(t, "2025-01-06", result.Frames[0].End)
	require.Equal(t, "0", *result.Frames[0].Rows[0].Duration.SelectedMS)
	require.Equal(t, []string{"spotify"}, *result.Sources)
	empty := acceptanceReport[db.PersonalCharts](t, rangeQuery+"&source=spotify", second)
	require.Empty(t, empty.Frames[0].Rows)
	legacy := acceptanceResponse(t, "/apis/web/v1/"+rangeQuery, first, "", http.StatusOK)
	require.NotContains(t, string(legacy), `"sources"`)
	require.Contains(t, string(legacy), `"plays":2`)
	require.NoError(t, store.Exec(`INSERT INTO listens(user_id,track_id,listened_at,source,provenance)
		VALUES (?,1,unixepoch('2021-01-01'),'spotify','import_format')`, owner))
	week53 := acceptanceReport[db.PersonalCharts](t, "charts?at=2020-12-28&tz=UTC&source=spotify", first)
	require.Equal(t, "2020-12-28", week53.Frames[0].Start)
	require.Equal(t, "2021-01-04", week53.Frames[0].End)
	require.EqualValues(t, 1, week53.Frames[0].Rows[0].Plays)
	acceptanceResponse(t, acceptanceAPI+"overview?year=2020&week=53&tz=UTC&source=spotify", first, "", http.StatusOK)
	acceptanceResponse(t, acceptanceAPI+"overview?year=2021&week=53&tz=UTC&source=spotify", first, "", http.StatusBadRequest)

}
