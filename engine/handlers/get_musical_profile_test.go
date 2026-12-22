package handlers

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMusicalProfileCalendarPeriod(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	now := time.Date(2024, 12, 31, 12, 0, 0, 0, loc)
	period, err := profilePeriod(url.Values{"range": {"custom"}, "from": {"2024-03-31"}, "to": {"2024-03-31"}}, now)
	require.NoError(t, err)
	require.Equal(t, 23*time.Hour, period.End.Sub(period.Start))
	period, err = profilePeriod(url.Values{"range": {"month"}, "month": {"2024-02"}}, now)
	require.NoError(t, err)
	require.Equal(t, 29*24*time.Hour, period.End.Sub(period.Start))
	_, err = profilePeriod(url.Values{"range": {"custom"}, "from": {"2024-03-01"}, "to": {"2024-02-29"}}, now)
	require.Error(t, err)
	_, err = profilePeriod(url.Values{"range": {"month"}, "month": {"2024-02-30"}}, now)
	require.Error(t, err)
}

func TestMusicalProfileMidnightTransitions(t *testing.T) {
	for _, test := range []struct {
		zone, day, wantStart, wantEnd string
	}{
		{"America/Sao_Paulo", "2018-11-04", "2018-11-04T03:00:00Z", "2018-11-05T02:00:00Z"},
		{"America/Havana", "2024-11-03", "2024-11-03T04:00:00Z", "2024-11-04T05:00:00Z"},
		{"Pacific/Apia", "2011-12-29", "2011-12-29T10:00:00Z", "2011-12-30T10:00:00Z"},
	} {
		t.Run(test.zone, func(t *testing.T) {
			loc, err := time.LoadLocation(test.zone)
			require.NoError(t, err)
			period, err := profilePeriod(url.Values{"range": {"custom"}, "from": {test.day}, "to": {test.day}}, time.Date(2025, 1, 1, 0, 0, 0, 0, loc))
			require.NoError(t, err)
			require.Equal(t, test.wantStart, period.Start.UTC().Format(time.RFC3339))
			require.Equal(t, test.wantEnd, period.End.UTC().Format(time.RFC3339))
		})
	}
	loc, err := time.LoadLocation("Pacific/Apia")
	require.NoError(t, err)
	_, err = profilePeriod(url.Values{"range": {"custom"}, "from": {"2011-12-30"}, "to": {"2011-12-31"}}, time.Date(2025, 1, 1, 0, 0, 0, 0, loc))
	require.Error(t, err)
}
