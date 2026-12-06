package db

import (
	"context"
	"errors"
)

var ErrMetadataCatalogChanged = errors.New("Koito catalog changed since the preview")

type MetadataIdentity struct {
	ID                                               int64
	Title, Artist, Album, RecordingMBID, ReleaseMBID string
	Duration                                         int64
}

type MetadataWeight struct {
	Plays, Seconds int64
}

type MetadataLink struct {
	TrackID                           int64
	ExternalID, AlbumID, Method, JSON string
}

type MetadataEdition struct {
	ExternalID, JSON string
}

type MetadataCatalog struct {
	Tracks   []MetadataIdentity
	Weights  map[int64]MetadataWeight
	Previous map[string]MetadataLink
}

type MetadataSnapshot struct {
	Source     string
	ObservedAt int64
	Catalog    []MetadataIdentity
	Tracks     []MetadataLink
	Albums     []MetadataEdition
	Report     string
}

type NavidromeMetadataStore interface {
	LoadMetadataCatalog(context.Context, string) (MetadataCatalog, error)
	GetMetadataReport(context.Context, string) (string, error)
	SaveMetadataSnapshot(context.Context, MetadataSnapshot) error
}
