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
	"unicode/utf8"
)

const (
	MaxFile = 1 << 30
	MaxLine = 32 << 20
	Header  = `{"format":"koito-listening-history","version":"2"}`
)

var ErrInvalid = errors.New("invalid portable listening history")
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
	Kind              string  `json:"kind"`
	Origin            string  `json:"origin"`
	ID                int64   `json:"id,string"`
	Track             int64   `json:"track,string"`
	Second            *int64  `json:"listened_at_unix_second"`
	Client            string  `json:"client"`
	Source            string  `json:"source"`
	Provenance        string  `json:"provenance"`
	Ingestion         string  `json:"ingestion"`
	Namespace         string  `json:"replay_namespace"`
	ExternalKey       *string `json:"external_key"`
	MeasuredMS        *int64  `json:"measured_ms"`
	RecordingEvidence *string `json:"recording_evidence,omitempty"`
}

// Verify runs after the complete stream has been validated and before a database write.
type RestoreOptions struct {
	Preview bool
	Verify  func([32]byte) error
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
	w      *bufio.Writer
	hash   hash.Hash
	bytes  int64
	events int64
}

func NewEncoder(w io.Writer) (*Encoder, error) {
	e := &Encoder{w: bufio.NewWriterSize(w, 64<<10), hash: sha256.New()}
	return e, e.line([]byte(Header), true)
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
	if _, ok := value.(Event); ok {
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

func decode(raw []byte, into any) error {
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
	// Scanner normalizes CRLF. The digest therefore covers canonical LF record separators.
	limit := &io.LimitedReader{R: r, N: MaxFile + 1}
	scan := bufio.NewScanner(limit)
	scan.Buffer(make([]byte, 64<<10), MaxLine)
	h := sha256.New()
	if !scan.Scan() || scan.Text() != Header {
		return fmt.Errorf("%w: expected version 2 header", ErrInvalid)
	}
	h.Write([]byte(Header + "\n"))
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
			Kind string `json:"kind"`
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
