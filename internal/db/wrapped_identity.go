package db

type WrappedIdentitySignal struct {
	Label     string  `json:"label"`
	Measure   string  `json:"measure"`
	Value     float64 `json:"value"`
	Threshold float64 `json:"threshold"`
	Unit      string  `json:"unit"`
}

type WrappedIdentityDay struct {
	Date             string `json:"date"`
	Plays            int64  `json:"plays"`
	EstimatedSeconds int64  `json:"estimated_seconds"`
}

type WrappedIdentityMonth struct {
	Month            int   `json:"month"`
	Plays            int64 `json:"plays"`
	EstimatedSeconds int64 `json:"estimated_seconds"`
	ObsessionDays    int   `json:"obsession_days"`
}

type WrappedDaypart struct {
	Key              string             `json:"key"`
	Plays            int64              `json:"plays"`
	EstimatedSeconds int64              `json:"estimated_seconds"`
	TopTrack         *WrappedChartEntry `json:"top_track"`
	TopArtist        *WrappedChartEntry `json:"top_artist"`
}

type WrappedObsession struct {
	TrackID int32  `json:"track_id"`
	Start   string `json:"start"`
	End     string `json:"end"`
	Days    int    `json:"days"`
	Plays   int64  `json:"plays"`
}

type WrappedTrackDays struct {
	ID    int32 `json:"id"`
	Days  int   `json:"days"`
	Plays int64 `json:"plays"`
}

type WrappedEmergingTrack struct {
	ID       int32 `json:"id"`
	Recent   int64 `json:"recent_plays"`
	Previous int64 `json:"previous_plays"`
}

type WrappedIdentityStreak struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Days  int    `json:"days"`
}

type WrappedIdentity struct {
	AverageEstimatedSeconds float64                      `json:"average_estimated_seconds_per_day"`
	Dominant                *WrappedIdentitySignal       `json:"dominant"`
	Characteristics         []WrappedIdentitySignal      `json:"characteristics"`
	FirstPlays              int64                        `json:"first_plays"`
	RepeatPlays             int64                        `json:"repeat_plays"`
	FirstShare              float64                      `json:"first_share"`
	RepeatShare             float64                      `json:"repeat_share"`
	ReturningArtistShare    float64                      `json:"returning_artist_share"`
	LeadingArtistShare      float64                      `json:"leading_artist_share"`
	TopFiveTrackShare       float64                      `json:"top_five_track_share"`
	EffectiveTracks         float64                      `json:"effective_tracks"`
	EffectiveArtists        float64                      `json:"effective_artists"`
	RepeatSessionPlays      int64                        `json:"repeat_session_plays"`
	Dayparts                [4]WrappedDaypart            `json:"dayparts"`
	HourlyPlays             [24]int64                    `json:"hourly_plays"`
	Days                    []WrappedIdentityDay         `json:"days"`
	Months                  [12]WrappedIdentityMonth     `json:"months"`
	LongestStreak           *WrappedIdentityStreak       `json:"longest_streak"`
	MostPlayedDay           *WrappedIdentityDay          `json:"most_played_day"`
	LongestListeningDay     *WrappedIdentityDay          `json:"longest_listening_day"`
	BusiestMonth            *WrappedIdentityMonth        `json:"busiest_month"`
	ObsessionCount          int                          `json:"obsession_count"`
	Obsessions              []WrappedObsession           `json:"obsessions"`
	MostObsessiveMonth      *WrappedIdentityMonth        `json:"most_obsessive_month"`
	MostDays                []WrappedTrackDays           `json:"most_days"`
	EmergingWindowDays      int                          `json:"emerging_window_days"`
	Emerging                []WrappedEmergingTrack       `json:"emerging"`
	RediscoveryCandidates   []WrappedMemoryFavorite      `json:"rediscovery_candidates"`
	TrackCatalog            map[int32]WrappedChartEntity `json:"track_catalog"`
	ArtistCatalog           map[int32]WrappedChartEntity `json:"artist_catalog"`
}

// These are observations against explicit thresholds, with priority in this order.
func (i *WrappedIdentity) Classify(plays int64) {
	i.Dominant = nil
	i.Characteristics = []WrappedIdentitySignal{}
	if plays < 30 {
		return
	}
	nightShare := float64(i.Dayparts[3].Plays) / float64(plays)
	replayShare := float64(i.RepeatSessionPlays) / float64(plays)
	diversity := min(i.EffectiveTracks/18, i.EffectiveArtists/6)
	for _, rule := range []WrappedIdentitySignal{
		{"Explorer", "First recorded plays", i.FirstShare, .30, "share"},
		{"Loyalist", "Plays credited to the leading artist", i.LeadingArtistShare, .35, "share"},
		{"On Repeat", "Plays in qualifying Repeat Sessions", replayShare, .15, "share"},
		{"Night Listener", "Plays from 22:00 to 04:59", nightShare, .35, "share"},
		{"Wide Rotation", "Effective diversity against 18 songs and 6 artists", diversity, 1, "ratio"},
	} {
		if rule.Value >= rule.Threshold {
			if i.Dominant == nil {
				i.Dominant = &rule
			} else {
				i.Characteristics = append(i.Characteristics, rule)
			}
		}
	}
}
