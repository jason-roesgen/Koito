package db

import "errors"

// ErrNotFound is returned by Store methods when a queried row does not exist.
var ErrNotFound = errors.New("not found")

var ErrAmbiguousListen = errors.New("multiple listening events share this track and second")
