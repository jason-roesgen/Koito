package spotifyhistory

import (
	"bytes"
	"regexp"
	"strconv"
)

// TimestampEvidence describes a Spotify Extended Streaming History observation.
// ExportedAt is the stream-ending timestamp. OfflineMS is supporting evidence.
type TimestampEvidence struct {
	ExportedAt string `json:"exported_at"`
	Offline    *bool  `json:"offline,omitempty"`
	Raw        string `json:"offline_raw,omitempty"`
	Status     string `json:"offline_status"`
	OfflineMS  *int64 `json:"offline_unix_ms,omitempty"`
}

const (
	offlineMin = 946684800  // 2000-01-01 UTC
	offlineEnd = 4102444800 // 2100-01-01 UTC
)

var jsonNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)
var jsonInteger = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)

func interpretOffline(raw []byte) (literal, status string, milliseconds *int64) {
	raw = bytes.TrimSpace(raw)
	switch {
	case len(raw) == 0:
		return "", "missing", nil
	case bytes.Equal(raw, []byte("null")):
		return "", "null", nil
	case !jsonNumber.Match(raw):
		return "", "malformed", nil
	case len(raw) > 64:
		if jsonInteger.Match(raw) {
			return "", "overflow", nil
		}
		return "", "malformed", nil
	}
	literal = string(raw)
	if !jsonInteger.Match(raw) {
		return literal, "malformed", nil
	}
	n, err := strconv.ParseInt(literal, 10, 64)
	switch {
	case err != nil:
		return literal, "overflow", nil
	case n < 0:
		return literal, "negative", nil
	case n == 0:
		return literal, "zero", nil
	case n >= offlineMin && n < offlineEnd:
		ms := n * 1000
		return literal, "seconds", &ms
	case n >= offlineMin*1000 && n < offlineEnd*1000:
		return literal, "milliseconds", &n
	default:
		return literal, "out_of_range", nil
	}
}

func (e TimestampEvidence) ValidFor(second int64, nanos int32) bool {
	instant, valid := parseExportedTimestamp(e.ExportedAt)
	if !valid || instant.Unix() != second || int32(instant.Nanosecond()) != nanos {
		return false
	}
	if e.Raw == "" {
		switch e.Status {
		case "missing", "null", "malformed", "overflow":
			return e.OfflineMS == nil
		default:
			return false
		}
	}
	literal, status, ms := interpretOffline([]byte(e.Raw))
	if literal != e.Raw || status != e.Status {
		return false
	}
	if ms == nil || e.OfflineMS == nil {
		return ms == nil && e.OfflineMS == nil
	}
	return *ms == *e.OfflineMS
}
