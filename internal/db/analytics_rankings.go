package db

import "github.com/gabehf/koito/internal/models"

type AnalyticsRankingOptions struct {
	Timeframe   Timeframe
	Kind        string
	RankBy      string
	Duration    DurationMode
	Page, Limit int
}

type AnalyticsRankingItem struct {
	ID               int32                 `json:"id"`
	Name             string                `json:"name"`
	Title            string                `json:"title"`
	Image            models.ImageList      `json:"image"`
	Artists          []models.SimpleArtist `json:"artists"`
	VariousArtists   bool                  `json:"is_various_artists"`
	Plays            int64                 `json:"listen_count"`
	EstimatedSeconds int64                 `json:"time_listened"`
	Duration         DurationBreakdown     `json:"duration"`
}

type AnalyticsRankings struct {
	From     int64                                                          `json:"from"`
	To       int64                                                          `json:"to"`
	Sources  []string                                                       `json:"sources"`
	RankBy   string                                                         `json:"rank_by"`
	Duration DurationMode                                                   `json:"duration_mode"`
	Rankings map[string]PaginatedResponse[RankedItem[AnalyticsRankingItem]] `json:"rankings"`
}
