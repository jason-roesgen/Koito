// Package portable defines the versioned listening-history stream independently of SQLite.
package portable

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gabehf/koito/internal/spotifyhistory"
)

const (
	MaxFile  = 1 << 30
	MaxLine  = 32 << 20
	Header   = `{"format":"koito-listening-history","version":"2"}`
	HeaderV3 = `{"format":"koito-listening-history","version":"3"}`
	Version2 = 2
	Version3 = 3
	Version4 = 4
	HeaderV4 = `{"format":"koito-listening-history","version":"4"}`
)

var ErrInvalid = errors.New("invalid portable listening history")
var ErrPrecision = errors.New("portable v2 cannot preserve fractional timestamp precision")
var ErrTimestampEvidence = errors.New("portable history v4 is required to preserve Spotify event evidence")
var ErrConflict = errors.New("portable listening history conflicts with destination")

type Alias struct {
	Name    string `json:"name"`
	Source  string `json:"source"`
	Primary bool   `json:"primary"`
}

type Credit struct {
	Artist  int64 `json:"artist,string"`
	Primary bool  `json:"primary"`
}

type Catalog struct {
	Kind     string   `json:"kind"`
	Ref      int64    `json:"ref,string"`
	MBID     *string  `json:"mbid"`
	Aliases  []Alias  `json:"aliases"`
	Album    int64    `json:"album,omitempty,string"`
	Credits  []Credit `json:"credits,omitempty"`
	Various  bool     `json:"various_artists,omitempty"`
	Duration int64    `json:"duration_seconds,omitempty"`
}

type Event struct {
	Kind               string                            `json:"kind"`
	SpotifyReplayLinks []spotifyhistory.ReplayLink       `json:"spotify_replay_links,omitempty"`
	SpotifyTimestamp   *spotifyhistory.TimestampEvidence `json:"spotify_timestamp,omitempty"`
	Origin             string                            `json:"origin"`
	ID                 int64                             `json:"id,string"`
	Track              int64                             `json:"track,string"`
	Second             *int64                            `json:"listened_at_unix_second"`
	Nanos              *int32                            `json:"listened_at_nanos,omitempty"`
	Client             string                            `json:"client"`
	Source             string                            `json:"source"`
	Provenance         string                            `json:"provenance"`
	Ingestion          string                            `json:"ingestion"`
	Namespace          string                            `json:"replay_namespace"`
	ExternalKey        *string                           `json:"external_key"`
	MeasuredMS         *int64                            `json:"measured_ms"`
	RecordingEvidence  *string                           `json:"recording_evidence,omitempty"`
}

// Verify runs after the complete stream has been validated and before a database write.
type RestoreOptions struct {
	Preview    bool
	MaxVersion int
	// ReconcileSpotify enables the explicit, single-account desktop rehearsal
	// policy. Normal restores keep exact catalog projection matching.
	ReconcileSpotify bool
	Verify           func([32]byte) error
	// CheckDestination runs after reserving the SQLite writer. A session must
	// use the same connection for preview and apply to compare data_version.
	CheckDestination func(int64) error
	Progress         func(stage string, events int64)
	JobID            string
}

type Result struct {
	Inserted  int64 `json:"inserted"`
	Replays   int64 `json:"replays"`
	Rejected  int64 `json:"rejected"`
	Conflicts int64 `json:"conflicts"`
	Preview   bool  `json:"preview"`
}

type footer struct {
	Kind   string `json:"kind"`
	Events int64  `json:"events"`
	SHA256 string `json:"sha256"`
}

type Encoder struct {
	w       *bufio.Writer
	hash    hash.Hash
	bytes   int64
	events  int64
	version int
}

func NewEncoder(w io.Writer) (*Encoder, error) {
	return NewEncoderVersion(w, Version2)
}

func NewEncoderVersion(w io.Writer, version int) (*Encoder, error) {
	header := Header
	switch version {
	case Version2:
	case Version3:
		header = HeaderV3
	case Version4:
		header = HeaderV4
	default:
		return nil, ErrInvalid
	}
	e := &Encoder{w: bufio.NewWriterSize(w, 64<<10), hash: sha256.New(), version: version}
	return e, e.line([]byte(header), true)
}

func (e *Encoder) line(line []byte, digest bool) error {
	if len(line) >= MaxLine || e.bytes+int64(len(line))+1 > MaxFile {
		return errors.New("portable history exceeds format size limit")
	}
	if _, err := e.w.Write(line); err != nil {
		return err
	}
	if err := e.w.WriteByte('\n'); err != nil {
		return err
	}
	e.bytes += int64(len(line)) + 1
	if digest {
		e.hash.Write(line)
		e.hash.Write([]byte{'\n'})
	}
	return nil
}

func (e *Encoder) Write(value any) error {
	if item, ok := value.(Event); ok {
		if item.Nanos != nil {
			if e.version < Version3 {
				return ErrPrecision
			}
			if item.Second == nil || !ValidPrecision(*item.Second, *item.Nanos) {
				return ErrInvalid
			}
		}
		if item.SpotifyTimestamp != nil {
			if e.version < Version4 {
				return ErrTimestampEvidence
			}
			if !item.validSpotifyTimestamp() {
				return ErrInvalid
			}
		}
		if len(item.SpotifyReplayLinks) != 0 {
			if e.version < Version4 {
				return ErrTimestampEvidence
			}
			if !item.validSpotifyReplayLinks() {
				return ErrInvalid
			}
		}
		e.events++
	}
	line, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return e.line(line, true)
}

func (e *Encoder) Close() error {
	line, err := json.Marshal(footer{"end", e.events, hex.EncodeToString(e.hash.Sum(nil))})
	if err != nil {
		return err
	}
	if err = e.line(line, false); err != nil {
		return err
	}
	return e.w.Flush()
}

// checkObjectKeys rejects duplicate members before typed decoding. Go matches
// struct fields case-insensitively, so case aliases count as duplicates too.
func checkObjectKeys(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			token, err := decoder.Token()
			if err != nil {
				return err
			}
			key := strings.Map(func(r rune) rune {
				minimum := r
				for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
					minimum = min(minimum, next)
				}
				return minimum
			}, token.(string))
			if _, duplicate := seen[key]; duplicate {
				return ErrInvalid
			}
			seen[key] = struct{}{}
			if err := checkObjectKeys(decoder); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := checkObjectKeys(decoder); err != nil {
				return err
			}
		}
	default:
		return ErrInvalid
	}
	_, err = decoder.Token()
	return err
}

func decode(raw []byte, into any) error {
	keys := json.NewDecoder(bytes.NewReader(raw))
	keys.UseNumber()
	if err := checkObjectKeys(keys); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return ErrInvalid
	}
	return nil
}

// Read requires the header, ordered catalog records and events, and an intact trailer.
// Callbacks run before the trailer is known and must stage data only.
func Read(r io.Reader, catalog func(Catalog, []byte) error, event func(Event, []byte) error) error {
	return ReadVersion(r, Version4, catalog, event)
}

func ReadVersion(r io.Reader, maxVersion int, catalog func(Catalog, []byte) error, event func(Event, []byte) error) error {
	if maxVersion == 0 {
		maxVersion = Version4
	}
	// Scanner normalizes CRLF. The digest therefore covers canonical LF record separators.
	limit := &io.LimitedReader{R: r, N: MaxFile + 1}
	scan := bufio.NewScanner(limit)
	scan.Buffer(make([]byte, 64<<10), MaxLine)
	h := sha256.New()
	if !scan.Scan() {
		return fmt.Errorf("%w: missing portable history header", ErrInvalid)
	}
	header := scan.Text()
	version := map[string]int{Header: Version2, HeaderV3: Version3, HeaderV4: Version4}[header]
	if version == 0 || version > maxVersion {
		return fmt.Errorf("%w: unsupported portable history version", ErrInvalid)
	}
	h.Write([]byte(header + "\n"))
	var count, line int64 = 0, 1
	var lastKind int
	for scan.Scan() {
		line++
		raw := scan.Bytes()
		bad := fmt.Errorf("%w: record %d", ErrInvalid, line)
		if !utf8.Valid(raw) {
			return bad
		}
		var row struct {
			Kind               string          `json:"kind"`
			SpotifyTimestamp   json.RawMessage `json:"spotify_timestamp"`
			SpotifyReplayLinks json.RawMessage `json:"spotify_replay_links"`
		}
		if json.Unmarshal(raw, &row) != nil {
			return bad
		}
		switch row.Kind {
		case "artist", "album", "track":
			order := map[string]int{"artist": 1, "album": 2, "track": 3}[row.Kind]
			if order < lastKind {
				return bad
			}
			lastKind = order
			var item Catalog
			if decode(raw, &item) != nil || item.Ref <= 0 {
				return bad
			}
			if err := catalog(item, raw); err != nil {
				return fmt.Errorf("record %d: %w", line, err)
			}
		case "event":
			lastKind = 4
			var item Event
			if decode(raw, &item) != nil || item.ID <= 0 || item.Track <= 0 || item.Second == nil || !ValidOrigin(item.Origin) || item.RecordingEvidence != nil && !ValidOrigin(*item.RecordingEvidence) {
				return bad
			}
			if item.Nanos != nil && (version < Version3 || !ValidPrecision(*item.Second, *item.Nanos)) {
				return bad
			}
			if row.SpotifyTimestamp != nil && (version < Version4 || item.SpotifyTimestamp == nil || !item.validSpotifyTimestamp()) {
				return bad
			}
			if row.SpotifyReplayLinks != nil && (version < Version4 || !item.validSpotifyReplayLinks()) {
				return bad
			}
			if err := event(item, raw); err != nil {
				return fmt.Errorf("record %d: %w", line, err)
			}
			count++
		case "end":
			var end footer
			if decode(raw, &end) != nil || end.Events != count || end.SHA256 != hex.EncodeToString(h.Sum(nil)) || scan.Scan() || scan.Err() != nil || limit.N == 0 {
				return bad
			}
			return nil
		default:
			return bad
		}
		h.Write(raw)
		h.Write([]byte{'\n'})
	}
	if err := scan.Err(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return fmt.Errorf("%w: missing end record after %s records", ErrInvalid, strconv.FormatInt(line, 10))
}

func (e Event) validSpotifyReplayLinks() bool {
	if len(e.SpotifyReplayLinks) == 0 || len(e.SpotifyReplayLinks) > spotifyhistory.MaxReplayLinks ||
		e.Ingestion != "spotify_import" || e.ExternalKey == nil || !spotifyhistory.ScopedOccurrence(e.Namespace, *e.ExternalKey) {
		return false
	}
	origins := make(map[string]bool, len(e.SpotifyReplayLinks))
	previous := ""
	for _, link := range e.SpotifyReplayLinks {
		if !ValidOrigin(link.Origin) || !ValidOrigin(link.Occurrence) || link.Origin == e.Origin ||
			link.Occurrence == (*e.ExternalKey)[65:97] || origins[link.Origin] || link.Occurrence <= previous {
			return false
		}
		previous = link.Occurrence
		origins[link.Origin] = true
	}
	return true
}

func (e Event) validSpotifyTimestamp() bool {
	return e.Second != nil && e.Nanos != nil && e.Ingestion == "spotify_import" &&
		e.ExternalKey != nil && spotifyhistory.ScopedOccurrence(e.Namespace, *e.ExternalKey) &&
		e.SpotifyTimestamp.ValidFor(*e.Second, *e.Nanos)
}

func ValidPrecision(second int64, nanos int32) bool {
	return second >= -62135596800 && second <= 253402300799 && nanos >= 0 && nanos < 1_000_000_000
}

func ValidOrigin(value string) bool {
	if len(value) != 32 {
		return false
	}
	for _, c := range value {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
