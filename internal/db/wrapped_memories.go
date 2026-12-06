package db

import "time"

type WrappedMemoryTotals struct {
	Plays                  int64 `json:"plays"`
	EstimatedSeconds       int64 `json:"estimated_seconds"`
	PlaysWithKnownDuration int64 `json:"plays_with_known_duration"`
	ActiveDays             int   `json:"active_days"`
	UniqueTracks           int   `json:"unique_tracks"`
	UniqueArtists          int   `json:"unique_artists"`
}

type WrappedMemoryYear struct {
	Year      int                 `json:"year"`
	Partial   bool                `json:"partial"`
	Totals    WrappedMemoryTotals `json:"totals"`
	TopTrack  *WrappedChartEntry  `json:"top_track"`
	TopArtist *WrappedChartEntry  `json:"top_artist"`
	TopAlbum  *WrappedChartEntry  `json:"top_album"`
}

type WrappedEncounter struct {
	WrappedChartEntry
	FirstRecordedAt time.Time `json:"first_recorded_at"`
}

type WrappedMemoryFavorite struct {
	ID           int32      `json:"id"`
	Plays        int64      `json:"plays"`
	Years        int        `json:"years,omitempty"`
	GapDays      int        `json:"gap_days,omitempty"`
	LastPlayedAt *time.Time `json:"last_played_at,omitempty"`
	ReturnedAt   *time.Time `json:"returned_at,omitempty"`
}

type WrappedComparisonSide struct {
	Year         int                 `json:"year"`
	EndExclusive string              `json:"end_exclusive"`
	Totals       WrappedMemoryTotals `json:"totals"`
	TopTracks    []int32             `json:"top_tracks"`
	TopArtists   []int32             `json:"top_artists"`
}

type WrappedComparison struct {
	MatchedDays   bool                  `json:"matched_days"`
	Selected      WrappedComparisonSide `json:"selected"`
	Previous      WrappedComparisonSide `json:"previous"`
	SharedTracks  []int32               `json:"shared_tracks"`
	SharedArtists []int32               `json:"shared_artists"`
}

type WrappedArtistPeak struct {
	Period           string `json:"period"`
	Plays            int64  `json:"plays"`
	EstimatedSeconds int64  `json:"estimated_seconds"`
}

type WrappedArtistAwards struct {
	Gold     int `json:"gold"`
	Platinum int `json:"platinum"`
	Diamond  int `json:"diamond"`
}

type WrappedArtistCard struct {
	ArtistID        int32                          `json:"artist_id"`
	Rank            int                            `json:"rank"`
	LifetimePlays   int64                          `json:"lifetime_plays"`
	LifetimeSeconds int64                          `json:"lifetime_estimated_seconds"`
	FirstRecordedAt *time.Time                     `json:"first_recorded_at"`
	PeakMonth       *WrappedArtistPeak             `json:"peak_month"`
	PeakYear        *WrappedArtistPeak             `json:"peak_year"`
	FavoriteTrack   *WrappedChartEntry             `json:"favorite_track"`
	CertifiedSongs  map[string]WrappedArtistAwards `json:"certified_songs"`
}

type WrappedMemories struct {
	LifetimeEndExclusive time.Time                    `json:"lifetime_end_exclusive"`
	Years                []WrappedMemoryYear          `json:"years"`
	FavoriteTracks       []WrappedEncounter           `json:"favorite_tracks"`
	FavoriteArtists      []WrappedEncounter           `json:"favorite_artists"`
	FirstRecordedTracks  []WrappedEncounter           `json:"first_recorded_tracks"`
	FirstRecordedArtists []WrappedEncounter           `json:"first_recorded_artists"`
	Evergreens           []WrappedMemoryFavorite      `json:"evergreens"`
	InRotation           []WrappedMemoryFavorite      `json:"in_rotation"`
	Forgotten            []WrappedMemoryFavorite      `json:"forgotten"`
	Rediscovered         []WrappedMemoryFavorite      `json:"rediscovered"`
	Comparison           *WrappedComparison           `json:"comparison"`
	ArtistCards          []WrappedArtistCard          `json:"artist_cards"`
	TrackCatalog         map[int32]WrappedChartEntity `json:"track_catalog"`
	ArtistCatalog        map[int32]WrappedChartEntity `json:"artist_catalog"`
	AlbumCatalog         map[int32]WrappedChartEntity `json:"album_catalog"`
}
