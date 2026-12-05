package db

import "context"

type WrappedRecording struct {
	Title, Artist, Album, MusicBrainzID string
	Duration                            int64
}

type WrappedSoundtrackStore interface {
	GetWrappedRecording(context.Context, int32) (WrappedRecording, error)
}
