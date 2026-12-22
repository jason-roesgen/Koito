package db

import (
	"context"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
)

const (
	SourceUnknown            = "unknown"
	SourceNavidrome          = "navidrome"
	SourceSpotify            = "spotify"
	SourceGroupPageSize      = 24
	MaxSourceSelectionGroups = 32
	MaxSourceLabelBytes      = 256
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

// A group's representative event ID never identifies another listen. Its source
// binds the reference to the classification displayed to the owner.
func ParseSourceGroupID(value string) (int64, string, bool) {
	raw, source, ok := strings.Cut(value, ":")
	if !ok || !ValidListeningSource(source) || len(raw) > 19 {
		return 0, "", false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, source, err == nil && id > 0 && raw == strconv.FormatInt(id, 10)
}

type SourceGroup struct {
	ID              string `json:"id"`
	Client          string `json:"client"`
	ClientTruncated bool   `json:"client_truncated,omitempty"`
	Source          string `json:"source"`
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
	Mode        string   `json:"mode"`
	Destination string   `json:"destination"`
	Groups      []string `json:"groups,omitempty"`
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
			_, source, ok := ParseSourceGroupID(group)
			if !ok || source == o.Destination {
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
