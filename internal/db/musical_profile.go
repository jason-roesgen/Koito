package db

import (
	"context"
	"time"
)

type ProfilePeriod struct {
	Start    time.Time
	End      time.Time
	Timezone *time.Location
}

type ProfileOptions struct {
	Period                                      ProfilePeriod
	Source, Metric, Credit, Dimension, Category string
}

type ProfileWeight struct {
	Plays   float64 `json:"plays"`
	Seconds float64 `json:"estimated_seconds"`
}

type ProfileCoverage struct {
	Covered ProfileWeight `json:"covered"`
	Unknown ProfileWeight `json:"unknown"`
	Missing ProfileWeight `json:"missing"`
	Generic ProfileWeight `json:"uninformative"`
}

type ProfileCategory struct {
	Key      string        `json:"key"`
	Label    string        `json:"label"`
	Fraction ProfileWeight `json:"fractional"`
	Full     ProfileWeight `json:"full"`
	TrackID  int32         `json:"track_id,omitempty"`
}

type ProfileMonth struct {
	Month      string                   `json:"month"`
	Categories map[string]ProfileWeight `json:"categories"`
	Covered    ProfileWeight            `json:"covered"`
}

type ProfileDaypart struct {
	Key     string            `json:"key"`
	Covered ProfileWeight     `json:"covered"`
	Leaders []ProfileCategory `json:"leaders"`
}

type ProfileDimension struct {
	Coverage            ProfileCoverage   `json:"coverage"`
	Categories          []ProfileCategory `json:"categories"`
	CategoryCount       int               `json:"category_count"`
	EffectiveCategories ProfileWeight     `json:"effective_categories"`
	Months              []ProfileMonth    `json:"months"`
	Dayparts            []ProfileDaypart  `json:"dayparts"`
}

type ProfileAverage struct {
	Plays *float64 `json:"plays"`
	Time  *float64 `json:"time"`
}

type MusicalProfile struct {
	SourceAvailable bool                         `json:"source_available"`
	Timezone        string                       `json:"timezone"`
	Metric          string                       `json:"rank_by"`
	Credit          string                       `json:"credit"`
	Totals          ProfileWeight                `json:"totals"`
	Dimensions      map[string]*ProfileDimension `json:"dimensions"`
	ReleaseAge      ProfileAverage               `json:"release_age"`
	Tempo           ProfileAverage               `json:"tempo"`
	Tracks          []WrappedRanking             `json:"top_tracks"`
	Artists         []WrappedRanking             `json:"top_artists"`
	Catalog         map[int32]WrappedChartEntity `json:"track_catalog"`
}

type MusicalProfileStore interface {
	GetMusicalProfile(context.Context, ProfileOptions) (*MusicalProfile, error)
	GetScopedMusicalProfile(context.Context, AnalyticsScope, ProfileOptions) (*MusicalProfile, error)
}
