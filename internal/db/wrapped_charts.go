package db

import "time"

const WrappedChartSize = 10

type WrappedChartEntry struct {
	ID               int32 `json:"id"`
	Plays            int64 `json:"plays"`
	EstimatedSeconds int64 `json:"estimated_seconds"`
}

type WrappedChartPeriod struct {
	Start        string              `json:"start"`
	EndExclusive string              `json:"end_exclusive"`
	Partial      bool                `json:"partial"`
	Tracks       []WrappedChartEntry `json:"tracks"`
	Artists      []WrappedChartEntry `json:"artists"`
}

type WrappedChartPeak struct {
	Rank        int    `json:"rank"`
	PeriodStart string `json:"period_start"`
}

type WrappedChartReign struct {
	ID               int32  `json:"id"`
	Periods          int    `json:"periods"`
	FirstPeriodStart string `json:"first_period_start"`
	LastPeriodStart  string `json:"last_period_start"`
}

type WrappedChartClimb struct {
	ID          int32  `json:"id"`
	FromRank    int    `json:"from_rank"`
	ToRank      int    `json:"to_rank"`
	PeriodStart string `json:"period_start"`
}

type WrappedChartLeadChange struct {
	PreviousID  int32  `json:"previous_id"`
	NewID       int32  `json:"new_id"`
	PeriodStart string `json:"period_start"`
}

type WrappedChartHighlights struct {
	Peaks         map[int32]WrappedChartPeak `json:"peaks"`
	LongestReign  *WrappedChartReign         `json:"longest_reign"`
	TopClimbs     []WrappedChartClimb        `json:"top_climbs"`
	LeaderChanges []WrappedChartLeadChange   `json:"leader_changes"`
}

type WrappedChartSeries struct {
	Periods          []WrappedChartPeriod   `json:"periods"`
	TrackHighlights  WrappedChartHighlights `json:"track_highlights"`
	ArtistHighlights WrappedChartHighlights `json:"artist_highlights"`
}

type WrappedChartEntity struct {
	Name  string `json:"name"`
	Image string `json:"image"`
}

type WrappedCharts struct {
	Limit         int                          `json:"limit"`
	Monthly       WrappedChartSeries           `json:"monthly"`
	Weekly        WrappedChartSeries           `json:"weekly"`
	TrackCatalog  map[int32]WrappedChartEntity `json:"track_catalog"`
	ArtistCatalog map[int32]WrappedChartEntity `json:"artist_catalog"`
}

type WrappedTrackMoment struct {
	TrackID  int32     `json:"track_id"`
	PlayedAt time.Time `json:"played_at"`
}

type WrappedBookends struct {
	First *WrappedTrackMoment `json:"first"`
	Last  *WrappedTrackMoment `json:"last"`
}

type WrappedSongMonth struct {
	Month            int   `json:"month"`
	Plays            int64 `json:"plays"`
	EstimatedSeconds int64 `json:"estimated_seconds"`
}

type WrappedSongRepeat struct {
	Plays     int64     `json:"plays"`
	StartedAt time.Time `json:"started_at"`
}

type WrappedSongDay struct {
	Plays int64  `json:"plays"`
	Date  string `json:"date"`
}

type WrappedSongAwards struct {
	Count   int64          `json:"count"`
	Latest  *Certification `json:"latest"`
	Highest *Certification `json:"highest"`
}

type WrappedSongDetail struct {
	TrackID         int32                         `json:"track_id"`
	Months          [12]WrappedSongMonth          `json:"months"`
	FirstRecordedAt *time.Time                    `json:"first_recorded_at"`
	LongestRepeat   *WrappedSongRepeat            `json:"longest_repeat"`
	BiggestDay      *WrappedSongDay               `json:"biggest_day"`
	Awards          map[string]*WrappedSongAwards `json:"awards"`
}
