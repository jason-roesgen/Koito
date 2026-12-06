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
