package db

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
)

const (
	SourceUnknown            = "unknown"
	SourceNavidrome          = "navidrome"
	SourceSpotify            = "spotify"
	SourceGroupPageSize      = 24
	MaxSourceSelectionGroups = 32
	MaxSourceClientBytes     = 4096
)

var ErrStaleSourcePreview = errors.New("listening source preview is stale")

var ErrStaleSourceConnection = errors.New("listening source connection is stale")

func ValidConnectionRevision(revision string) bool {
	_, err := hex.DecodeString(revision)
	return len(revision) == 64 && err == nil && revision == strings.ToLower(revision)
}

func ValidListeningSource(source string) bool {
	return source == SourceUnknown || source == SourceNavidrome || source == SourceSpotify
}

type SourceActivity struct {
	Plays    int64  `json:"plays"`
	Measured int64  `json:"measured"`
	First    *int64 `json:"first"`
	Latest   *int64 `json:"latest"`
}

type SourceSummary struct {
	Source string `json:"source"`
	SourceActivity
	ConfiguredKeys int `json:"configured_keys"`
}

type SourceGroupKey struct {
	Client string `json:"client"`
	Source string `json:"source"`
}

type SourceGroup struct {
	SourceGroupKey
	SourceActivity
}

type SourceOverview struct {
	Sources     []SourceSummary    `json:"sources"`
	Groups      []SourceGroup      `json:"groups"`
	GroupsMore  bool               `json:"groups_more"`
	Connections []SourceConnection `json:"connections"`
	Total       int64              `json:"total"`
}

type SourceConnection struct {
	ID       int32  `json:"id"`
	Label    string `json:"label"`
	Revision string `json:"revision"`
	Source   string `json:"source"`
}

type SourceSelection struct {
	Mode        string           `json:"mode"`
	Destination string           `json:"destination"`
	Groups      []SourceGroupKey `json:"groups,omitempty"`
}

func (o SourceSelection) Valid() bool {
	if !ValidListeningSource(o.Destination) {
		return false
	}
	switch o.Mode {
	case "unclassified":
		return o.Destination != SourceUnknown && len(o.Groups) == 0
	case "groups":
		if len(o.Groups) == 0 || len(o.Groups) > MaxSourceSelectionGroups {
			return false
		}
		for _, group := range o.Groups {
			if !ValidListeningSource(group.Source) || group.Source == o.Destination || len(group.Client) > MaxSourceClientBytes {
				return false
			}
		}
		return true
	default:
		return false
	}
}

type SourcePreview struct {
	Destination string `json:"destination"`
	SourceActivity
	Groups      []SourceGroup `json:"groups"`
	GroupsMore  bool          `json:"groups_more"`
	Fingerprint [32]byte      `json:"-"`
}

type ListeningSourcesStore interface {
	GetSourceOverview(ctx context.Context, owner int32, page int) (SourceOverview, error)
	PreviewSourceSelection(ctx context.Context, owner int32, selection SourceSelection) (SourcePreview, error)
	ApplySourceSelection(ctx context.Context, owner int32, selection SourceSelection, fingerprint [32]byte) (int64, error)
	SetSourceConnection(ctx context.Context, owner, keyID int32, source, revision string) error
}
