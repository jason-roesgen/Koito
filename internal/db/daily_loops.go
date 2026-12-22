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
	FirstPlay time.Time          `json:"first_play"`
	LastPlay  time.Time          `json:"last_play"`
	Hours     [24]int64          `json:"hours"` // Plays by local clock hour.
}

type DailyLoopOpts struct {
	Timezone           *time.Location
	Scope              *AnalyticsScope
	Query, Sort, Order string
	From, To           string // Inclusive local calendar dates, in YYYY-MM-DD format.
	Page               int
}

type DailyLoopOverview struct {
	TotalLoops  int64      `json:"total_loops"`
	UniqueSongs int        `json:"unique_songs"`
	Record      *DailyLoop `json:"record"`
}

type DailyLoopPage struct {
	PaginatedResponse[DailyLoop]
	MinimumPlays int               `json:"minimum_plays"`
	Timezone     string            `json:"timezone"`
	Overview     DailyLoopOverview `json:"overview"`
}

type DailyLoopStore interface {
	GetDailyLoops(context.Context, DailyLoopOpts) (*DailyLoopPage, error)
}
