package db

import (
	"context"
	"time"

	"github.com/gabehf/koito/internal/models"
)

const DailyLoopMinimumPlays = 50

type DailyLoop struct {
	Track     models.SimpleTrack `json:"track"`
	Date      string             `json:"date"` // Calendar date in the response timezone.
	PlayCount int64              `json:"play_count"`
}

type DailyLoopPage struct {
	PaginatedResponse[DailyLoop]
	MinimumPlays int    `json:"minimum_plays"`
	Timezone     string `json:"timezone"`
}

type DailyLoopStore interface {
	GetDailyLoops(context.Context, *time.Location, int) (*DailyLoopPage, error)
}
