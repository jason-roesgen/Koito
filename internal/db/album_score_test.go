package db

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAlbumScoreRevisionOne(t *testing.T) {
	for _, test := range []struct {
		name           string
		tracks         int
		counts         []int64
		score, balance float64
	}{
		{"complete and even", 4, []int64{3, 3, 3, 3}, 100, 1},
		{"one track on repeat", 4, []int64{12}, 51.3, .25},
		{"all tracks played once", 4, []int64{1, 1, 1, 1}, 76.7, 1},
		{"unbalanced", 4, []int64{3, 1}, 41.7, .4},
		{"single track edition", 1, []int64{20}, 100, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			score, ok := CalculateAlbumScore(test.tracks, test.counts)
			require.True(t, ok)
			require.Equal(t, "album_score", score.Methodology)
			require.Equal(t, 1, score.Revision)
			require.Equal(t, test.score, score.Value)
			require.InDelta(t, test.balance, score.Balance, 1e-9)
			require.Equal(t, float64(len(test.counts))/float64(test.tracks), score.Coverage)
		})
	}
	for _, counts := range [][]int64{nil, {1, 1, 1}, {1, 0}, {-1}, {math.MaxInt64, 1}} {
		_, ok := CalculateAlbumScore(2, counts)
		require.False(t, ok)
	}
}
