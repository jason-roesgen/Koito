package models

import (
	"time"
)

// a Listen is the same thing as a 'scrobble' but i despise the word scrobble so i will not use it
type Listen struct {
	Source  string      `json:"source,omitempty"`
	EventID int64       `json:"event_id,string,omitempty"`
	Time    time.Time   `json:"time"`
	Track   SimpleTrack `json:"track"`
}
