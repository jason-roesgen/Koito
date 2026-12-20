package db

import (
	"context"
	"math"
)

const AlbumScoreMethodology = "album_score"
const AlbumScoreRevision = 1

type AlbumScore struct {
	Methodology string  `json:"methodology"`
	Revision    int     `json:"revision"`
	Value       float64 `json:"score"`
	Plays       int64   `json:"plays"`
	Tracks      int     `json:"edition_tracks"`
	Played      int     `json:"played_tracks"`
	Frequency   float64 `json:"frequency"`
	Coverage    float64 `json:"coverage"`
	Balance     float64 `json:"balance"`
}

// CalculateAlbumScore expects one positive count per distinct played edition track.
func CalculateAlbumScore(editionTracks int, counts []int64) (AlbumScore, bool) {
	if len(counts) == 0 || len(counts) > editionTracks {
		return AlbumScore{}, false
	}
	var plays int64
	var squares float64
	for _, count := range counts {
		if count <= 0 || count > math.MaxInt64-plays {
			return AlbumScore{}, false
		}
		plays += count
		squares += float64(count) * float64(count)
	}
	size := float64(editionTracks)
	frequency := min(1, float64(plays)/(3*size))
	coverage := float64(len(counts)) / size
	balance := min(coverage, float64(plays)*float64(plays)/(squares*size))
	return AlbumScore{
		Methodology: AlbumScoreMethodology, Revision: AlbumScoreRevision,
		Value: math.Round(10*(35*frequency+40*coverage+25*balance)) / 10,
		Plays: plays, Tracks: editionTracks, Played: len(counts),
		Frequency: frequency, Coverage: coverage, Balance: balance,
	}, true
}

type AlbumScoreEntry struct {
	AlbumID int32  `json:"album_id"`
	Name    string `json:"name"`
	Image   string `json:"image"`
	AlbumScore
}

type WrappedAlbumScores struct {
	EligibleAlbums int               `json:"eligible_albums"`
	Top            []AlbumScoreEntry `json:"top"`
}

type AlbumScoreStore interface {
	GetAlbumScore(ctx context.Context, albumID int32, source string, asOf int64) (*AlbumScore, error)
	GetScopedAlbumScore(ctx context.Context, scope AnalyticsScope, albumID int32, source string, asOf int64) (*AlbumScore, error)
}
