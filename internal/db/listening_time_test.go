package db

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestListeningTimeCoverageAndOverflow(t *testing.T) {
	var s ListeningTime
	zero := int64(0)
	precise := int64(1511)
	require.NoError(t, s.Add(200, &zero))
	require.NoError(t, s.Add(0, &precise))
	require.NoError(t, s.Add(180, nil))
	require.NoError(t, s.Add(-1, nil))
	require.Equal(t, ListeningTime{Events: 4, MeasuredEvents: 2, FallbackEvents: 1, EstimatedMS: 380000, MeasuredMS: 1511, FallbackMS: 180000}, s)
	require.EqualValues(t, 181511, s.BestAvailableMS())
	original := s
	negative := int64(-1)
	huge := int64(math.MaxInt64)
	require.Error(t, s.Add(0, &negative))
	require.Error(t, s.Add(math.MaxInt64, nil))
	require.Error(t, s.Add(0, &huge))
	require.Equal(t, original, s)
}
