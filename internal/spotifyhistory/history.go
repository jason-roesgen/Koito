// Package spotifyhistory reads Extended Streaming History for the preview only.
package spotifyhistory

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxFiles       = 16
	MaxUpload      = 256 << 20
	MaxRecords     = 600000
	maxRecordBytes = 128 << 10
	MaxMeasuredMS  = 7 * 24 * 60 * 60 * 1000
	// Reserved for events with preview-v1 fingerprints as their external key.
	ReplayNamespace  = "spotify:extended:v1"
	AccountPrefix    = "spotify:account:v1:"
	AccountPrefixEnd = "spotify:account:v1;"
)

var (
	ErrAccount      = errors.New("select an available Spotify account scope")
	ErrAccountLabel = errors.New("provide a Spotify account label of 1–80 characters")
	ErrAccountLimit = errors.New("Spotify account scope limit reached")
	accountID       = regexp.MustCompile(`^[a-f0-9]{32}$`)
	ErrFormat       = errors.New("expected Spotify Extended Streaming History JSON")
	ErrMalformed    = errors.New("malformed history JSON")
	ErrLimit        = errors.New("history exceeds the preview limits")
	trackURI        = regexp.MustCompile(`^spotify:track:[0-9A-Za-z]{22}$`)
	timestamp       = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]{1,9})?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)
)

type Account struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func ValidAccount(id string) bool { return accountID.MatchString(id) }

var occurrenceKey = regexp.MustCompile(`^[a-f0-9]{64}:[a-f0-9]{32}:[a-f0-9]{64}$`)

// ScopedOccurrence identifies the reserved, credential-free Spotify key format.
func ScopedOccurrence(namespace, key string) bool {
	scope, ok := strings.CutPrefix(namespace, AccountPrefix)
	return ok && ValidAccount(scope) && occurrenceKey.MatchString(key)
}

// ReplayCandidate locates potentially identical observations within an account.
// It does not identify a unique occurrence or depend on optional playback evidence.
func (e Event) ReplayCandidate() string {
	if e.URI == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(e.URI + "|" + e.Time.UTC().Format(time.RFC3339Nano)))
	return hex.EncodeToString(sum[:])
}

type Policy struct {
	Mode      string `json:"mode"`
	MinimumMS int64  `json:"minimum_ms"`
}

func (p Policy) Valid() bool {
	switch p.Mode {
	case "completed", "positive":
		return p.MinimumMS == 0
	case "minimum":
		return p.MinimumMS > 0 && p.MinimumMS <= MaxMeasuredMS
	}
	return false
}

type Event struct {
	Time                   time.Time
	timestampValid         bool
	TimestampEvidence      *TimestampEvidence
	Title, Artist, Album   string
	URI                    string
	MeasuredMS             *int64
	ReasonStart, ReasonEnd string
	Skipped                *bool
	Invalid                string
}

func (p Policy) Exclusion(e Event) string {
	if e.Invalid != "" {
		return e.Invalid
	}
	if p.Mode == "completed" {
		if e.ReasonEnd != "trackdone" {
			return "not_completed"
		}
		return ""
	}
	if e.MeasuredMS == nil {
		return "missing_duration"
	}
	if *e.MeasuredMS == 0 {
		return "zero_duration"
	}
	if p.Mode == "minimum" && *e.MeasuredMS < p.MinimumMS {
		return "below_minimum"
	}
	return ""
}

// Fingerprint identifies evidence for an observation, not a unique provider
// event. Preserve occurrence multiplicity and review collisions separately.
func (e Event) Fingerprint() string {
	recording := []string{e.URI}
	if e.URI == "" {
		recording = []string{e.Title, e.Artist, e.Album}
	}
	facts := []any{recording, e.Time.UTC().Format(time.RFC3339Nano), e.MeasuredMS, e.ReasonStart, e.ReasonEnd, e.Skipped}
	if e.TimestampEvidence != nil && e.TimestampEvidence.OfflineMS != nil {
		facts = append(facts, e.TimestampEvidence.OfflineMS)
	}
	evidence, _ := json.Marshal(facts)
	sum := sha256.Sum256(evidence)
	return hex.EncodeToString(sum[:])
}

type wireEvent struct {
	Offline          json.RawMessage `json:"offline"`
	OfflineTimestamp json.RawMessage `json:"offline_timestamp"`
	Time             json.RawMessage `json:"ts"`
	Title            string          `json:"master_metadata_track_name"`
	Artist           string          `json:"master_metadata_album_artist_name"`
	Album            string          `json:"master_metadata_album_album_name"`
	URI              string          `json:"spotify_track_uri"`
	Measured         json.RawMessage `json:"ms_played"`
	ReasonStart      string          `json:"reason_start"`
	ReasonEnd        string          `json:"reason_end"`
	Skipped          *bool           `json:"skipped"`
	Episode          string          `json:"episode_name"`
	Show             string          `json:"episode_show_name"`
	EpisodeURI       string          `json:"spotify_episode_uri"`
	Audiobook        string          `json:"audiobook_title"`
	AudiobookURI     string          `json:"audiobook_uri"`
	Chapter          string          `json:"audiobook_chapter_title"`
	ChapterURI       string          `json:"audiobook_chapter_uri"`
}

func decode(raw []byte) (Event, bool) {
	var row wireEvent
	err := json.Unmarshal(raw, &row)
	recognized := len(row.Time) > 0 || len(row.Measured) > 0 || row.URI != "" || row.Title != "" || row.EpisodeURI != "" || row.AudiobookURI != ""
	var stamp string
	_ = json.Unmarshal(row.Time, &stamp)
	parsed, timestampValid := parseExportedTimestamp(stamp)
	out := Event{
		Time: parsed, timestampValid: timestampValid, Title: strings.TrimSpace(row.Title), Artist: strings.TrimSpace(row.Artist), Album: strings.TrimSpace(row.Album),
		URI: row.URI, ReasonStart: row.ReasonStart, ReasonEnd: row.ReasonEnd, Skipped: row.Skipped,
	}
	if timestampValid {
		raw, status, ms := interpretOffline(row.OfflineTimestamp)
		evidence := TimestampEvidence{ExportedAt: stamp, Raw: raw, Status: status, OfflineMS: ms}
		var offline *bool
		if json.Unmarshal(row.Offline, &offline) == nil {
			evidence.Offline = offline
		}
		out.TimestampEvidence = &evidence
	}
	switch {
	case err != nil:
		out.Invalid = "invalid_fields"
	case !timestampValid:
		out.Invalid = "invalid_timestamp"
	case row.Episode != "" || row.Show != "" || row.EpisodeURI != "" || row.Audiobook != "" || row.AudiobookURI != "" || row.Chapter != "" || row.ChapterURI != "" ||
		row.URI != "" && !trackURI.MatchString(row.URI):
		out.Invalid = "unsupported_media"
	case out.Title == "" || out.Artist == "":
		out.Invalid = "missing_metadata"
	case len(row.Measured) > 0 && (json.Unmarshal(row.Measured, &out.MeasuredMS) != nil ||
		out.MeasuredMS != nil && (*out.MeasuredMS < 0 || *out.MeasuredMS > MaxMeasuredMS)):
		out.Invalid = "invalid_duration"
	}
	return out, recognized
}

func parseExportedTimestamp(stamp string) (time.Time, bool) {
	if !timestamp.MatchString(stamp) {
		return time.Time{}, false
	}
	instant, err := time.Parse(time.RFC3339Nano, stamp)
	utc := instant.UTC()
	return utc, err == nil && utc.Year() >= 1 && utc.Year() <= 9999
}

func nonSpace(reader *bufio.Reader) (byte, error) {
	for {
		b, err := reader.ReadByte()
		if err != nil || b != ' ' && b != '\t' && b != '\r' && b != '\n' {
			return b, err
		}
	}
}

// ReadFile frames one bounded JSON object at a time. Unknown fields are never
// copied into the Event passed to the visitor. The visitor must stage results
// until the complete file (including its closing bracket) has been validated.
func ReadFile(ctx context.Context, input io.Reader, visit func(Event) error) error {
	reader := bufio.NewReader(input)
	first, err := nonSpace(reader)
	if err != nil || first != '[' {
		return ErrFormat
	}
	next, err := nonSpace(reader)
	recognized := false
	empty := next == ']'
	for !empty {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err != nil || next != '{' {
			return ErrMalformed
		}
		raw, err := readObject(reader)
		if err != nil {
			return err
		}
		if !utf8.Valid(raw) || !json.Valid(raw) {
			return ErrMalformed
		}
		event, known := decode(raw)
		recognized = recognized || known
		if err = visit(event); err != nil {
			return err
		}
		next, err = nonSpace(reader)
		if err != nil {
			return ErrMalformed
		}
		if next == ']' {
			break
		}
		if next != ',' {
			return ErrMalformed
		}
		next, err = nonSpace(reader)
	}
	if _, err = nonSpace(reader); !errors.Is(err, io.EOF) {
		return ErrMalformed
	}
	if !empty && !recognized {
		return ErrFormat
	}
	return nil
}

func readObject(reader *bufio.Reader) ([]byte, error) {
	raw := []byte{'{'}
	depth := 1
	quoted, escaped := false, false
	for depth > 0 {
		if len(raw) >= maxRecordBytes {
			return nil, ErrLimit
		}
		b, err := reader.ReadByte()
		if err != nil {
			return nil, ErrMalformed
		}
		raw = append(raw, b)
		if quoted {
			switch {
			case escaped:
				escaped = false
			case b == '\\':
				escaped = true
			case b == '"':
				quoted = false
			}
			continue
		}
		switch b {
		case '"':
			quoted = true
		case '[', '{':
			depth++
			if depth > 64 {
				return nil, ErrLimit
			}
		case ']', '}':
			depth--
		}
	}
	return raw, nil
}
