package db

import (
	"context"
	"time"
)

const WrappedSchemaVersion = 1

type WrappedPeriod struct {
	Year           int       `json:"year"`
	CurrentYear    int       `json:"current_year"`
	Timezone       string    `json:"timezone"`
	Start          time.Time `json:"start"`
	EndExclusive   time.Time `json:"end_exclusive"`
	AsOf           time.Time `json:"as_of"`
	Complete       bool      `json:"calendar_year_complete"`
	MetadataSource string    `json:"-"`
}

func NewWrappedPeriod(year int, loc *time.Location, now time.Time) WrappedPeriod {
	start, end := TimeframeToTimeRange(Timeframe{Year: year, Timezone: loc})
	end = end.Add(time.Second)
	return WrappedPeriod{
		Year: year, CurrentYear: now.In(loc).Year(), Timezone: loc.String(), Start: start, EndExclusive: end,
		AsOf: now.In(loc).Truncate(time.Second), Complete: !now.Before(end),
	}
}

// WrappedGeneration fixes the inputs to a personal live report before any reads.
type WrappedGeneration struct {
	Scope        AnalyticsScope
	Period       WrappedPeriod
	RankBy       string
	DurationMode DurationMode
}

func NewWrappedGeneration(scope AnalyticsScope, year int, loc *time.Location, now time.Time, metadataSource, rankBy string, mode DurationMode) (WrappedGeneration, error) {
	if loc == nil || year < 1 || year > now.In(loc).Year() {
		return WrappedGeneration{}, ErrAnalyticsScope
	}
	period := NewWrappedPeriod(year, loc, now)
	period.Start = ChartBoundary(time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC), loc)
	period.EndExclusive = ChartBoundary(time.Date(year+1, 1, 1, 0, 0, 0, 0, time.UTC), loc)
	period.Complete = !now.Before(period.EndExclusive)
	period.MetadataSource = metadataSource
	o := WrappedGeneration{Scope: scope, Period: period, RankBy: rankBy, DurationMode: mode}
	return o, o.Validate()
}

func (o WrappedGeneration) Validate() error {
	if o.Scope.Owner() <= 0 || o.Scope.Entity() != (AnalyticsEntity{}) ||
		(o.RankBy != "plays" && o.RankBy != "time") || !o.DurationMode.Valid() ||
		o.Period.Year < 1 || o.Period.Year > o.Period.CurrentYear ||
		!o.Period.Start.Before(o.Period.CutoffExclusive()) {
		return ErrAnalyticsScope
	}
	return nil
}

type WrappedGenerationInfo struct {
	Scope            string         `json:"scope"`
	CutoffExclusive  time.Time      `json:"cutoff_exclusive"`
	DurationMode     DurationMode   `json:"duration_mode"`
	ChapterTimeBasis string         `json:"chapter_time_basis"`
	Methodologies    map[string]int `json:"methodologies"`
}

type WrappedTotals struct {
	Plays                  int64 `json:"plays"`
	EstimatedSeconds       int64 `json:"estimated_seconds"`
	PlaysWithKnownDuration int64 `json:"plays_with_known_duration"`
	ActiveDays             int   `json:"active_days"`
	UniqueTracks           int   `json:"unique_tracks"`
	UniqueArtists          int   `json:"unique_artists"`
	UniqueAlbums           int   `json:"unique_albums"`
}

type WrappedRanking struct {
	ID               int32              `json:"id"`
	Name             string             `json:"name"`
	Image            string             `json:"image"`
	Plays            int64              `json:"plays"`
	EstimatedSeconds int64              `json:"estimated_seconds"`
	Duration         *DurationBreakdown `json:"duration,omitempty"`
}

type WrappedEvolution struct {
	RepeatMinimumPlays int                   `json:"repeat_minimum_plays"`
	DailyMinimumPlays  int                   `json:"daily_minimum_plays"`
	RepeatOverview     RepeatSessionOverview `json:"repeat_overview"`
	DailyOverview      DailyLoopOverview     `json:"daily_overview"`
	TopRepeatSessions  []RepeatSession       `json:"top_repeat_sessions"`
	TopDailyLoops      []DailyLoop           `json:"top_daily_loops"`
}

type WrappedAwardMonth struct {
	Month    int   `json:"month"`
	Gold     int64 `json:"gold"`
	Platinum int64 `json:"platinum"`
	Diamond  int64 `json:"diamond"`
}

type WrappedFastestAward struct {
	TrackID        int32         `json:"track_id"`
	Title          string        `json:"title"`
	ElapsedSeconds int64         `json:"elapsed_seconds"`
	Award          Certification `json:"award"`
}

type WrappedAwardHighlight struct {
	TrackID int32         `json:"track_id"`
	Title   string        `json:"title"`
	Award   Certification `json:"award"`
}

type WrappedAwards struct {
	Achievements   *AchievementSummary              `json:"achievements,omitempty"`
	Representative *WrappedAwardHighlight           `json:"representative,omitempty"`
	Months         [12]WrappedAwardMonth            `json:"months"`
	Fastest        map[string][]WrappedFastestAward `json:"fastest"`
}

type WrappedYear struct {
	Generation       *WrappedGenerationInfo       `json:"generation,omitempty"`
	Sources          *[]string                    `json:"sources,omitempty"`
	Duration         *DurationBreakdown           `json:"duration,omitempty"`
	HourlyDuration   *[24]DurationBreakdown       `json:"hourly_duration,omitempty"`
	Identity         WrappedIdentity              `json:"musical_identity"`
	Profile          *MusicalProfile              `json:"musical_profile,omitempty"`
	AlbumScores      *WrappedAlbumScores          `json:"album_scores,omitempty"`
	Memories         WrappedMemories              `json:"memories"`
	HistoricalCharts WrappedCharts                `json:"historical_charts"`
	Bookends         WrappedBookends              `json:"bookends"`
	SongDetails      map[int32]*WrappedSongDetail `json:"song_details"`
	SchemaVersion    int                          `json:"schema_version"`
	Period           WrappedPeriod                `json:"period"`
	Dataset          string                       `json:"dataset"`
	HistoryCoverage  string                       `json:"history_coverage"`
	DurationBasis    string                       `json:"duration_basis"`
	RankBy           string                       `json:"rank_by"`
	Totals           WrappedTotals                `json:"totals"`
	Tracks           []WrappedRanking             `json:"top_tracks"`
	Artists          []WrappedRanking             `json:"top_artists"`
	Albums           []WrappedRanking             `json:"top_albums"`
	Evolution        WrappedEvolution             `json:"listening_evolution"`
	Certifications   map[string]*WrappedAwards    `json:"certifications"`
}

type WrappedStore interface {
	GetWrappedYear(context.Context, WrappedPeriod, string) (*WrappedYear, error)
}

type ScopedWrappedStore interface {
	GetScopedWrappedYear(context.Context, WrappedGeneration) (*WrappedYear, error)
}
