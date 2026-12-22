package spotifyhistory

import (
	"context"
	"encoding/json"
	"io"
	"time"
)

// Files supplies file readers sequentially. A reader remains owned by the caller
// and may be closed as soon as the visitor returns.
type Files func(visit func(io.Reader) error) error

// Observations replays one validated file at a time. A visitor must consume its
// records synchronously before it returns.
type ObservationFile func(consume func(Event) error) error

type Observations func(visit func(ObservationFile) error) error

// Output of multipart preview and staged archive uploads share one analyzer.
func ReadObservations(ctx context.Context, files Files) Observations {
	return func(visit func(ObservationFile) error) error {
		return files(func(input io.Reader) error {
			return visit(func(consume func(Event) error) error {
				return ReadFile(ctx, input, consume)
			})
		})
	}
}

type PreviewLimits struct {
	Files, Records int64
}

type Progress struct {
	Analyzed int64 `json:"analyzed"`
	Eligible int64 `json:"eligible"`
}

type RecordingCounts struct {
	Matched   int64 `json:"matched"`
	Unmatched int64 `json:"unmatched"`
	Ambiguous int64 `json:"ambiguous"`
}

type Report struct {
	PlanID            string           `json:"plan_id,omitempty"`
	Files             int64            `json:"files"`
	Detected          int64            `json:"detected"`
	Earliest          *time.Time       `json:"earliest"`
	Latest            *time.Time       `json:"latest"`
	Eligible          int64            `json:"eligible"`
	Excluded          map[string]int64 `json:"excluded"`
	EligibleSkipped   int64            `json:"eligible_skipped"`
	MeasuredEvents    int64            `json:"measured_events"`
	MeasuredMS        int64            `json:"measured_ms"`
	New               int64            `json:"new"`
	Recognized        int64            `json:"recognized"`
	Repeated          int64            `json:"repeated"`
	Review            int64            `json:"review"`
	EvidenceAmbiguity int64            `json:"evidence_ambiguity"`
	LegacyMatches     int64            `json:"legacy_matches"`
	CrossSource       int64            `json:"cross_source"`
	SameSecond        int64            `json:"same_second"`
	Recordings        RecordingCounts  `json:"recordings"`
}

func (r *Report) Observe(e Event) {
	r.Detected++
	if !e.timestampValid {
		return
	}
	if r.Earliest == nil || e.Time.Before(*r.Earliest) {
		r.Earliest = &e.Time
	}
	if r.Latest == nil || e.Time.After(*r.Latest) {
		r.Latest = &e.Time
	}
}

func (e Event) RecordingKey() string {
	if e.URI != "" {
		return e.URI
	}
	value, _ := json.Marshal([]string{e.Title, e.Artist, e.Album})
	return string(value)
}
