package spotifyhistory

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
)

const (
	ReviewCatalog = 1 << iota
	ReviewUnmatched
	ReviewPossibleReplay
	ReviewLegacy
	ReviewOverlap
	ReviewRecording
	ReviewOccurrence
	ReviewLabelConflict
)

const PlanPageSize = 50

var (
	ErrPlanUnavailable = errors.New("Spotify import plan unavailable")
	ErrPlanStale       = errors.New("catalog or listening history changed; analyze the archive again")
	ErrPlanConflict    = errors.New("plan revision, confirmation or pending plan conflicts")
	ErrPlanDecision    = errors.New("invalid or unresolved Spotify review decision")
)

type Plan struct {
	ID         string `json:"id"`
	Account    string `json:"account"`
	Policy     Policy `json:"policy"`
	Revision   int64  `json:"revision"`
	ExpiresAt  int64  `json:"expires_at"`
	Approved   bool   `json:"approved"`
	Stale      bool   `json:"stale"`
	Unresolved int64  `json:"unresolved"`
	Keep       int64  `json:"keep"`
	Replays    int64  `json:"replays"`
	Excluded   int64  `json:"excluded"`
	Report     Report `json:"report"`
}

type PlanGroup struct {
	ID               int64               `json:"id"`
	TimestampSamples []TimestampEvidence `json:"timestamp_samples,omitempty"`
	Recording        string              `json:"recording"`
	Title            string              `json:"title"`
	Artist           string              `json:"artist"`
	Album            string              `json:"album"`
	TargetFlags      int                 `json:"target_flags,omitempty"`
	Flags            int                 `json:"flags"`
	SuggestedTrack   *int64              `json:"suggested_track"`
	SelectedTrack    *int64              `json:"selected_track"`
	Observations     int64               `json:"observations"`
	Decision         string              `json:"decision"`
}

type PlanPage struct {
	Groups []PlanGroup `json:"groups"`
	Next   int64       `json:"next,omitempty"`
}

type Decision struct {
	Revision int64  `json:"revision"`
	Action   string `json:"action"`
	Track    *int64 `json:"track"`
}

type Confirmation struct {
	Revision  int64  `json:"revision"`
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at,omitempty"`
}

// PlannedOccurrenceIdentity allocates stable, portable identities for an
// exact source object. The ordinal includes excluded objects.
func PlannedOccurrenceIdentity(account, fileDigest string, ordinal int64) (occurrenceID, portableOrigin string) {
	seed := account + ":" + fileDigest + ":" + strconv.FormatInt(ordinal, 10)
	occurrence := sha256.Sum256([]byte("koito:spotify:occurrence:v1:" + seed))
	origin := sha256.Sum256([]byte("koito:spotify:portable:v1:" + seed))
	return hex.EncodeToString(occurrence[:16]), hex.EncodeToString(origin[:16])
}
