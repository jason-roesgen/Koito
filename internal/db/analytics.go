package db

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/gabehf/koito/internal/models"
)

var ErrAnalyticsScope = errors.New("invalid analytics scope")

// AnalyticsScope is an authenticated owner and an optional union of sources.
// Legacy instance-wide callers continue to use their existing store methods.
type AnalyticsScope struct {
	owner   int32
	sources []string
	entity  AnalyticsEntity
}

func NewAnalyticsScope(owner int32, sources []string) (AnalyticsScope, error) {
	if owner <= 0 || len(sources) > 8 {
		return AnalyticsScope{}, ErrAnalyticsScope
	}
	for _, source := range sources {
		if !ValidListeningSource(source) {
			return AnalyticsScope{}, ErrAnalyticsScope
		}
	}
	sources = append([]string{}, sources...)
	slices.Sort(sources)
	return AnalyticsScope{owner: owner, sources: slices.Compact(sources)}, nil
}

func (s AnalyticsScope) Owner() int32 { return s.owner }

func (s AnalyticsScope) Sources() []string { return append([]string{}, s.sources...) }

type AnalyticsEntity struct {
	Kind string `json:"kind"`
	ID   int32  `json:"id"`
}

func (s AnalyticsScope) WithEntity(entity AnalyticsEntity) (AnalyticsScope, error) {
	if entity.ID <= 0 || (entity.Kind != "track" && entity.Kind != "album" && entity.Kind != "artist") {
		return AnalyticsScope{}, ErrAnalyticsScope
	}
	s.entity = entity
	return s, nil
}

func (s AnalyticsScope) Entity() AnalyticsEntity { return s.entity }

type AnalyticsEntityReport struct {
	Entity   AnalyticsEntity   `json:"entity"`
	Sources  []string          `json:"sources"`
	From     int64             `json:"from"`
	To       int64             `json:"to"`
	First    *time.Time        `json:"first_listen"`
	Last     *time.Time        `json:"last_listen"`
	Duration DurationBreakdown `json:"duration"`
	Activity AnalyticsActivity `json:"activity"`
	Interest []InterestBucket  `json:"interest"`
}

type AnalyticsOverview struct {
	Duration         DurationBreakdown `json:"duration"`
	Plays            int64             `json:"listen_count"`
	Tracks           int64             `json:"track_count"`
	Albums           int64             `json:"album_count"`
	Artists          int64             `json:"artist_count"`
	EstimatedSeconds int64             `json:"estimated_seconds"`
	MeasuredEvents   int64             `json:"measured_events"`
	ActiveDays       int               `json:"days_active"`
	LongestStreak    int               `json:"longest_streak"`
	MinutesListened  int64             `json:"minutes_listened"`
	AvgDailyPlays    float64           `json:"avg_daily_plays"`
	TracksPerArtist  float64           `json:"tracks_per_artist"`
	AlbumsPerArtist  float64           `json:"albums_per_artist"`
	Sources          []string          `json:"sources"`
}

type AnalyticsHistoryOptions struct {
	GetItemsOpts
	OldestFirst bool
}

type AnalyticsHistory struct {
	*PaginatedResponse[*models.Listen]
	Sources []string `json:"sources"`
}

type AnalyticsDay struct {
	Date    string `json:"date"`
	Listens int64  `json:"listens"`
}

type AnalyticsActivity struct {
	Activity []AnalyticsDay `json:"activity"`
	Sources  []string       `json:"sources"`
	EndDate  string         `json:"end_date"`
	Total    int64          `json:"total"`
	Streak   int            `json:"streak"`
}

type AnalyticsHour struct {
	Hour     int               `json:"hour"`
	Plays    int64             `json:"plays"`
	Duration DurationBreakdown `json:"duration"`
}

type AnalyticsHourly struct {
	Sources  []string          `json:"sources"`
	Timezone string            `json:"timezone"`
	Hours    [24]AnalyticsHour `json:"hours"`
}

type AnalyticsTrendBucket struct {
	Start    string            `json:"start"`
	Duration DurationBreakdown `json:"duration"`
}

type AnalyticsTrendEntities struct {
	Tracks  int64 `json:"tracks"`
	Albums  int64 `json:"albums"`
	Artists int64 `json:"artists"`
}

type AnalyticsTrends struct {
	Sources       []string               `json:"sources"`
	Timezone      string                 `json:"timezone"`
	Step          string                 `json:"step"`
	From          int64                  `json:"from"`
	To            int64                  `json:"to"`
	Duration      DurationBreakdown      `json:"duration"`
	FromDate      string                 `json:"from_date"`
	ToDate        string                 `json:"to_date"`
	CalendarDays  int64                  `json:"calendar_days"`
	Buckets       []AnalyticsTrendBucket `json:"buckets"`
	Unique        AnalyticsTrendEntities `json:"unique"`
	FirstRecorded AnalyticsTrendEntities `json:"first_recorded"`
}

type AnalyticsStore interface {
	GetAnalyticsTrends(context.Context, AnalyticsScope, Timeframe, string) (AnalyticsTrends, error)
	GetAnalyticsEntity(context.Context, AnalyticsScope, Timeframe) (AnalyticsEntityReport, error)
	GetAnalyticsRankings(context.Context, AnalyticsScope, AnalyticsRankingOptions) (AnalyticsRankings, error)
	GetAnalyticsHourly(context.Context, AnalyticsScope, Timeframe) (AnalyticsHourly, error)
	GetAnalyticsHistory(context.Context, AnalyticsScope, AnalyticsHistoryOptions) (AnalyticsHistory, error)
	GetAnalyticsActivity(context.Context, AnalyticsScope, Timeframe) (AnalyticsActivity, error)
	GetAnalyticsPreferenceKey(context.Context, int32) (string, error)
	GetAnalyticsOverview(context.Context, AnalyticsScope, Timeframe) (AnalyticsOverview, error)
}
