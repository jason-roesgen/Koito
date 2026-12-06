package engine_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestWrappedAPILoginAndValidation(t *testing.T) {
	login(t)
	cfg.SetLoginGate(true)
	t.Cleanup(func() { cfg.SetLoginGate(false) })

	path := host() + "/apis/web/v1/wrapped"
	anonymous, err := http.Get(path)
	require.NoError(t, err)
	require.NoError(t, anonymous.Body.Close())
	require.Equal(t, http.StatusUnauthorized, anonymous.StatusCode)

	for _, tc := range []struct {
		query string
		code  int
	}{
		{"?year=2024&rank_by=time&tz=Europe/Berlin", http.StatusOK},
		{"?year=3000", http.StatusBadRequest},
		{"?year=0", http.StatusBadRequest},
		{"?rank_by=unknown", http.StatusBadRequest},
	} {
		t.Run(tc.query, func(t *testing.T) {
			request, err := http.NewRequest(http.MethodGet, path+tc.query, nil)
			require.NoError(t, err)
			request.AddCookie(&http.Cookie{Name: "koito_session", Value: session})
			response, err := http.DefaultClient.Do(request)
			require.NoError(t, err)
			defer response.Body.Close()
			require.Equal(t, tc.code, response.StatusCode)
			if tc.code == http.StatusOK {
				var report db.WrappedYear
				require.NoError(t, json.NewDecoder(response.Body).Decode(&report))
				require.Equal(t, db.WrappedSchemaVersion, report.SchemaVersion)
				require.Equal(t, "no-store", response.Header.Get("Cache-Control"))
				require.Equal(t, "Europe/Berlin", report.Period.Timezone)
				require.Equal(t, 2024, report.Period.Year)
				require.Equal(t, "time", report.RankBy)
				require.NotNil(t, report.Evolution.TopRepeatSessions)
				require.NotNil(t, report.Evolution.TopDailyLoops)
				require.Equal(t, "morning", report.Identity.Dayparts[0].Key)
				require.Len(t, report.Identity.Days, 366)
				require.NotNil(t, report.Identity.Characteristics)
				require.Equal(t, report.Totals.Plays, report.Identity.FirstPlays+report.Identity.RepeatPlays)
				require.Equal(t, db.RepeatSessionMinimumPlays, report.Evolution.RepeatMinimumPlays)
				require.Equal(t, db.DailyLoopMinimumPlays, report.Evolution.DailyMinimumPlays)
				require.Equal(t, db.WrappedChartSize, report.HistoricalCharts.Limit)
				require.Len(t, report.HistoricalCharts.Monthly.Periods, 12)
				require.NotEmpty(t, report.HistoricalCharts.Weekly.Periods)
				require.NotNil(t, report.SongDetails)
				require.NotNil(t, report.Memories.Years)
				require.NotNil(t, report.Memories.ArtistCards)
				require.True(t, report.Period.EndExclusive.Equal(report.Memories.LifetimeEndExclusive))
				for _, metric := range []string{"plays", "time"} {
					require.NotNil(t, report.Certifications[metric])
					require.Equal(t, 12, report.Certifications[metric].Months[11].Month)
					require.NotNil(t, report.Certifications[metric].Fastest["diamond"])
				}
			}
		})
	}
}

func TestWrappedSoundtrackRequiresSessionEvenWhenWrappedIsPublic(t *testing.T) {
	login(t)
	cfg.SetLoginGate(false)
	for _, suffix := range []string{"", "/1"} {
		url := host() + "/apis/web/v1/wrapped/soundtrack" + suffix
		response, err := http.Get(url)
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		require.Equal(t, http.StatusUnauthorized, response.StatusCode)

		request, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)
		request.AddCookie(&http.Cookie{Name: "koito_session", Value: session})
		response, err = http.DefaultClient.Do(request)
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		require.Equal(t, http.StatusNotFound, response.StatusCode) // disabled by default
	}
}

func TestAchievementHistoryAPILoginAndValidation(t *testing.T) {
	login(t)
	cfg.SetLoginGate(true)
	t.Cleanup(func() { cfg.SetLoginGate(false) })
	path := host() + "/apis/web/v1/hall-of-fame/history"
	anonymous, err := http.Get(path)
	require.NoError(t, err)
	require.NoError(t, anonymous.Body.Close())
	require.Equal(t, http.StatusUnauthorized, anonymous.StatusCode)

	for _, tc := range []struct {
		query string
		code  int
	}{
		{"?month=2024-03&metric=time&tz=Europe/Berlin", http.StatusOK},
		{"?month=2024-3", http.StatusBadRequest},
		{"?month=9999-12", http.StatusBadRequest},
		{"?metric=both", http.StatusBadRequest},
		{"?page=0", http.StatusBadRequest},
	} {
		t.Run(tc.query, func(t *testing.T) {
			request, err := http.NewRequest(http.MethodGet, path+tc.query, nil)
			require.NoError(t, err)
			request.AddCookie(&http.Cookie{Name: "koito_session", Value: session})
			response, err := http.DefaultClient.Do(request)
			require.NoError(t, err)
			defer response.Body.Close()
			require.Equal(t, tc.code, response.StatusCode)
			if tc.code == http.StatusOK {
				var history db.AchievementHistory
				require.NoError(t, json.NewDecoder(response.Body).Decode(&history))
				require.Equal(t, "private, no-store", response.Header.Get("Cache-Control"))
				require.Equal(t, "2024-03", history.Month)
				require.Equal(t, "Europe/Berlin", history.Timezone)
				require.Equal(t, "time", history.Metric)
				require.Equal(t, 1, history.Revision)
				require.NotNil(t, history.Timeline)
			}
		})
	}
}
