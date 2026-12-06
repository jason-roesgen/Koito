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
	ID               int32  `json:"id"`
	Name             string `json:"name"`
	Image            string `json:"image"`
	Plays            int64  `json:"plays"`
	EstimatedSeconds int64  `json:"estimated_seconds"`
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
