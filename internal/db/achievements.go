package db

import (
	"context"
	"time"
)

// FirstDiamondTarget shares the existing certification thresholds.
func FirstDiamondTarget(metric string) Certification {
	if metric == CertificationTime {
		return listeningTimeDiamond(1)
	}
	return CertificationTarget(certificationDiamondPlays)
}

type AchievementTiers struct {
	Gold     int64 `json:"gold"`
	Platinum int64 `json:"platinum"`
	Diamond  int64 `json:"diamond"`
}

func (t *AchievementTiers) Add(tier string) {
	switch tier {
	case "gold":
		t.Gold++
	case "platinum":
		t.Platinum++
	case "diamond":
		t.Diamond++
	}
}

func (t AchievementTiers) Total() int64 { return t.Gold + t.Platinum + t.Diamond }

type AchievementEvent struct {
	TrackID int32         `json:"track_id"`
	Award   Certification `json:"award"`
}

type AchievementUpgrade struct {
	AchievementEvent
	From           Certification `json:"from"`
	ElapsedSeconds int64         `json:"elapsed_seconds"`
}

type AchievementArtist struct {
	ArtistID int32 `json:"artist_id"`
	Songs    int   `json:"songs"`
	Events   int64 `json:"events"`
}

type AchievementProgress struct {
	TrackID int32         `json:"track_id"`
	Current int64         `json:"current"`
	Target  Certification `json:"target"`
	Ratio   float64       `json:"ratio"`
}

type AchievementMonth struct {
	Month  int                `json:"month"`
	Counts AchievementTiers   `json:"counts"`
	Events []AchievementEvent `json:"events"`
}

type AchievementSummary struct {
	Methodology    string                          `json:"methodology"`
	Revision       int                             `json:"revision"`
	Earned         AchievementTiers                `json:"earned"`
	HeldAtStart    AchievementTiers                `json:"held_at_start"`
	First          *AchievementEvent               `json:"first,omitempty"`
	HighestDiamond *AchievementEvent               `json:"highest_diamond,omitempty"`
	Diamonds       []AchievementEvent              `json:"diamonds"`
	GoldRush       int                             `json:"gold_rush_month,omitempty"`
	Upgrades       map[string][]AchievementUpgrade `json:"upgrades"`
	Artists        []AchievementArtist             `json:"artists"`
	Upcoming       []AchievementProgress           `json:"upcoming"`
	RoadToDiamond  []AchievementProgress           `json:"road_to_diamond"`
	Months         []AchievementMonth              `json:"months"`
	Tracks         map[int32]WrappedChartEntity    `json:"track_catalog"`
	ArtistCatalog  map[int32]WrappedChartEntity    `json:"artist_catalog"`
}

type AchievementHistory struct {
	Sources *[]string `json:"sources,omitempty"`
	AchievementSummary
	Metric       string             `json:"metric"`
	Month        string             `json:"month"`
	CurrentMonth string             `json:"current_month"`
	Timezone     string             `json:"timezone"`
	EndExclusive time.Time          `json:"end_exclusive"`
	Timeline     []AchievementEvent `json:"timeline"`
	Page         int                `json:"page"`
	ItemsPerPage int                `json:"items_per_page"`
	NextPage     bool               `json:"has_next_page"`
}

type AchievementHistoryStore interface {
	GetAchievementHistory(ctx context.Context, start, end time.Time, metric string, page int) (*AchievementHistory, error)
}
