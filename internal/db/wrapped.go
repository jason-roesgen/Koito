package db

import (
	"context"
	"time"
)

const WrappedSchemaVersion = 1

type WrappedPeriod struct {
	Year         int       `json:"year"`
	CurrentYear  int       `json:"current_year"`
	Timezone     string    `json:"timezone"`
	Start        time.Time `json:"start"`
	EndExclusive time.Time `json:"end_exclusive"`
	AsOf         time.Time `json:"as_of"`
	Complete     bool      `json:"calendar_year_complete"`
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

type WrappedYear struct {
	SchemaVersion   int              `json:"schema_version"`
	Period          WrappedPeriod    `json:"period"`
	Dataset         string           `json:"dataset"`
	HistoryCoverage string           `json:"history_coverage"`
	DurationBasis   string           `json:"duration_basis"`
	RankBy          string           `json:"rank_by"`
	Totals          WrappedTotals    `json:"totals"`
	Tracks          []WrappedRanking `json:"top_tracks"`
	Artists         []WrappedRanking `json:"top_artists"`
	Albums          []WrappedRanking `json:"top_albums"`
}

type WrappedStore interface {
	GetWrappedYear(context.Context, WrappedPeriod, string) (*WrappedYear, error)
}
