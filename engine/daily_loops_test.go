package engine_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestDailyLoopsAPILoginGate(t *testing.T) {
	login(t)
	cfg.SetLoginGate(true)
	t.Cleanup(func() { cfg.SetLoginGate(false) })
	for _, tc := range []struct {
		name, query   string
		authenticated bool
		status        int
	}{
		{name: "anonymous", status: http.StatusUnauthorized},
		{name: "page", query: "?tz=Europe/Berlin", authenticated: true, status: http.StatusOK},
		{name: "invalid page", query: "?page=0", authenticated: true, status: http.StatusBadRequest},
		{name: "invalid date", query: "?from=2024-02-30", authenticated: true, status: http.StatusBadRequest},
		{name: "reversed dates", query: "?from=2024-03-02&to=2024-03-01", authenticated: true, status: http.StatusBadRequest},
		{name: "invalid sort", query: "?sort=time", authenticated: true, status: http.StatusBadRequest},
		{name: "invalid order", query: "?order=up", authenticated: true, status: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, host()+"/apis/web/v1/daily-loops"+tc.query, nil)
			require.NoError(t, err)
			if tc.authenticated {
				req.AddCookie(&http.Cookie{Name: "koito_session", Value: session})
			}
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			defer resp.Body.Close()
			require.Equal(t, tc.status, resp.StatusCode)
			if tc.status == http.StatusOK {
				var page db.DailyLoopPage
				require.NoError(t, json.NewDecoder(resp.Body).Decode(&page))
				require.NotNil(t, page.Items)
				require.Equal(t, "Europe/Berlin", page.Timezone)
				require.Equal(t, 50, page.MinimumPlays)
			}
		})
	}
}
