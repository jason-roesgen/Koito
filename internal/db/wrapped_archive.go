package db

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

const WrappedArchiveVersion = 1
const WrappedLegacySourceScope = "legacy_instance_all_recorded"

var (
	ErrWrappedArchiveQuota = errors.New("wrapped archive quota reached")
	ErrWrappedEditionSize  = errors.New("wrapped edition exceeds size limit")
)

type WrappedEdition struct {
	ID                 string        `json:"id"`
	Name               string        `json:"name"`
	GeneratedAt        time.Time     `json:"generated_at"`
	ArchiveVersion     int           `json:"archive_version"`
	AnnualSchema       int           `json:"annual_schema_version"`
	ApplicationVersion string        `json:"application_version"`
	Year               int           `json:"year"`
	Timezone           string        `json:"timezone"`
	CutoffExclusive    time.Time     `json:"cutoff_exclusive"`
	ObservedThrough    time.Time     `json:"observed_through"`
	Complete           bool          `json:"calendar_year_complete"`
	RankBy             string        `json:"rank_by"`
	SourceScope        string        `json:"source_scope"`
	Totals             WrappedTotals `json:"totals"`
	StorageBytes       int64         `json:"storage_bytes"`
}

type WrappedSourceCount struct {
	Client           string `json:"client"`
	Plays            int64  `json:"plays"`
	EstimatedSeconds int64  `json:"estimated_seconds"`
}

type WrappedArchiveSources struct {
	Scope          string               `json:"scope"`
	BreakdownBasis string               `json:"breakdown_basis"`
	Breakdown      []WrappedSourceCount `json:"breakdown"`
}

type WrappedArchiveTrackMetadata struct {
	DurationSeconds int64           `json:"duration_seconds"`
	Edition         string          `json:"edition,omitempty"`
	Recording       string          `json:"recording,omitempty"`
	Tags            json.RawMessage `json:"tags,omitempty"`
}

type WrappedArchiveMetadata struct {
	ObservedAt *time.Time                            `json:"navidrome_observed_at,omitempty"`
	Tracks     map[int32]WrappedArchiveTrackMetadata `json:"tracks"`
	Editions   map[string]json.RawMessage            `json:"editions"`
}

type WrappedArchiveThresholds struct {
	PlayStep                 int   `json:"play_step"`
	PlatinumPlayStep         int64 `json:"platinum_play_step"`
	DiamondPlayStep          int64 `json:"diamond_play_step"`
	GoldTimeSeconds          int64 `json:"gold_time_seconds"`
	PlatinumTimeSeconds      int64 `json:"platinum_time_seconds"`
	DiamondTimeStepSeconds   int64 `json:"diamond_time_step_seconds"`
	RepeatMinimumPlays       int   `json:"repeat_minimum_plays"`
	RepeatGraceSeconds       int   `json:"repeat_grace_seconds"`
	RepeatFallbackGapSeconds int   `json:"repeat_fallback_gap_seconds"`
	DailyMinimumPlays        int   `json:"daily_minimum_plays"`
}

type WrappedArchiveSnapshot struct {
	Report        *WrappedYear             `json:"report"`
	Methodologies map[string]int           `json:"methodologies"`
	Thresholds    WrappedArchiveThresholds `json:"thresholds"`
	Sources       WrappedArchiveSources    `json:"sources"`
	Metadata      WrappedArchiveMetadata   `json:"metadata"`
}

type WrappedEditionDetail struct {
	Edition  WrappedEdition  `json:"edition"`
	Snapshot json.RawMessage `json:"snapshot"`
}

type WrappedArchiveStore interface {
	CreateWrappedEdition(ctx context.Context, owner int32, name, version string, period WrappedPeriod, rankBy string) (*WrappedEdition, error)
	ListWrappedEditions(ctx context.Context, owner int32) ([]WrappedEdition, error)
	GetWrappedEdition(ctx context.Context, owner int32, id string) (*WrappedEditionDetail, error)
	RenameWrappedEdition(ctx context.Context, owner int32, id, name string) error
	DeleteWrappedEdition(ctx context.Context, owner int32, id string) error
}

func (p WrappedPeriod) CutoffExclusive() time.Time {
	end := p.AsOf.Add(time.Second)
	if p.EndExclusive.Before(end) {
		return p.EndExclusive
	}
	return end
}

func WrappedMethodologies(report *WrappedYear) map[string]int {
	methods := map[string]int{
		"wrapped_annual": 1, "estimated_catalog_listening_time": 1, "certification_plays": 1, "certification_time": 1,
		"repeat_sessions": 1, "daily_loops": 1, "historical_charts": 1,
		"musical_identity": 1, "musical_memories": 1, "song_story_inputs": 1,
	}
	for _, awards := range report.Certifications {
		if awards.Achievements != nil {
			methods[awards.Achievements.Methodology] = awards.Achievements.Revision
		}
	}
	if report.Profile != nil {
		methods["musical_profile"] = 1
	}
	if report.AlbumScores != nil && len(report.AlbumScores.Top) > 0 {
		score := report.AlbumScores.Top[0]
		methods[score.Methodology] = score.Revision
	}
	return methods
}

func NewWrappedArchiveSnapshot(report *WrappedYear) WrappedArchiveSnapshot {
	return WrappedArchiveSnapshot{
		Report: report, Methodologies: WrappedMethodologies(report),
		Thresholds: WrappedArchiveThresholds{
			PlayStep: CertificationPlayStep, PlatinumPlayStep: certificationPlatinumPlays, DiamondPlayStep: certificationDiamondPlays,
			GoldTimeSeconds: listeningTimeTargets[0].Seconds, PlatinumTimeSeconds: listeningTimeTargets[1].Seconds,
			DiamondTimeStepSeconds: listeningTimeDiamondStep,
			RepeatMinimumPlays:     report.Evolution.RepeatMinimumPlays, DailyMinimumPlays: report.Evolution.DailyMinimumPlays,
			RepeatGraceSeconds: RepeatSessionGraceSeconds, RepeatFallbackGapSeconds: RepeatSessionFallbackGapSeconds,
		},
		Sources:  WrappedArchiveSources{Scope: WrappedLegacySourceScope, BreakdownBasis: "raw_recorded_client", Breakdown: []WrappedSourceCount{}},
		Metadata: WrappedArchiveMetadata{Tracks: map[int32]WrappedArchiveTrackMetadata{}, Editions: map[string]json.RawMessage{}},
	}
}
