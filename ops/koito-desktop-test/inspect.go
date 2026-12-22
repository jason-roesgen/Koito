// Offline Phase 6.4 inspector. Only the staged importer's wire fields survive.
// Never include input paths, parse errors, hashes, or event values in output.
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	sh "github.com/gabehf/koito/internal/spotifyhistory"
)

var fields = map[string]bool{
	"ts": true, "ms_played": true, "offline": true, "offline_timestamp": true,
	"master_metadata_track_name": true, "master_metadata_album_artist_name": true,
	"master_metadata_album_album_name": true, "spotify_track_uri": true,
	"reason_start": true, "reason_end": true, "skipped": true,
	"episode_name": true, "episode_show_name": true, "spotify_episode_uri": true,
	"audiobook_title": true, "audiobook_uri": true,
	"audiobook_chapter_title": true, "audiobook_chapter_uri": true,
}

var invalid = errors.New("unsupported input")
var collision = errors.New("ambiguous file identity")
var limit = errors.New("outside staging limits")

type audit struct {
	Extra    bool `json:"unused_fields_present"`
	Review   bool `json:"row_review_required"`
	Offline  bool `json:"offline_evidence_present"`
	Repeated bool `json:"identical_files_present"`
	// Private only. Never send the file linkage manifest to stdout.
	manifest              map[string]string
	originals             map[string]string
	total, spool, records int64
	output                string
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Compare the pinned parser's complete event stream, including chronology,
// offline evidence, media exclusions, reasons and nullable measurements.
func evidence(data []byte, a *audit) ([]byte, error) {
	hash := sha256.New()
	enc := json.NewEncoder(hash)
	err := sh.ReadFile(context.Background(), bytes.NewReader(data), func(e sh.Event) error {
		if a != nil {
			a.records++
			if a.records > sh.DraftMaxRecords {
				return limit
			}
			if e.Invalid != "" || e.URI == "" || e.Album == "" || e.MeasuredMS == nil {
				a.Review = true
			}
			if t := e.TimestampEvidence; t != nil {
				if t.Offline != nil || t.Status != "missing" {
					a.Offline = true
				}
				if t.OfflineMS == nil && t.Status != "missing" && t.Status != "null" && t.Status != "zero" {
					a.Review = true
				}
			}
			// draftRecord adds a JSON TimestampValid boolean and a newline.
			row, err := json.Marshal(struct {
				sh.Event
				TimestampValid bool
			}{e, e.TimestampEvidence != nil})
			if err != nil {
				return invalid
			}
			a.spool += int64(len(row) + 1)
			if a.spool > sh.DraftMaxSpoolBytes {
				return limit
			}
		}
		return enc.Encode(e)
	})
	return hash.Sum(nil), err
}

func (a *audit) file(reader io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(reader, sh.DraftMaxFileBytes+1))
	if err != nil {
		return invalid
	}
	a.total += int64(len(data))
	if len(data) > sh.DraftMaxFileBytes || a.total > sh.DraftMaxInputBytes {
		return limit
	}
	original := digest(data)
	if _, ok := a.manifest[original]; ok {
		a.Repeated = true
		return nil
	}
	before, err := evidence(data, a)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if _, err = decoder.Token(); err != nil {
		return invalid
	}
	var buf bytes.Buffer
	buf.WriteByte('[')
	for decoder.More() {
		if _, err = decoder.Token(); err != nil {
			return invalid
		}
		row := map[string]json.RawMessage{}
		seen := map[string]bool{}
		for decoder.More() {
			token, err := decoder.Token()
			if err != nil {
				return invalid
			}
			key := token.(string)
			folded := strings.ToLower(key)
			if seen[folded] {
				return invalid
			}
			seen[folded] = true
			var value json.RawMessage
			if decoder.Decode(&value) != nil {
				return invalid
			}
			if !fields[folded] {
				a.Extra = true
				continue
			}
			// Keep unsupported scalar types out of retained evidence.
			if !bytes.Equal(value, []byte("null")) {
				switch key {
				case "ts", "reason_start", "reason_end":
					if value[0] != '"' {
						return invalid
					}
				case "offline", "skipped":
					if value[0] != 't' && value[0] != 'f' {
						return invalid
					}
				case "ms_played", "offline_timestamp":
					if value[0] != '-' && (value[0] < '0' || value[0] > '9') {
						return invalid
					}
				}
			}
			if key != folded || value[0] == '{' || value[0] == '[' {
				return invalid
			}
			// Do not round numeric evidence through float64 or rewrite timestamps.
			row[key] = value
		}
		if _, err = decoder.Token(); err != nil {
			return invalid
		}
		if buf.Len() > 1 {
			buf.WriteByte(',')
		}
		line, err := json.Marshal(row)
		if err != nil {
			return invalid
		}
		buf.Write(line)
	}
	buf.WriteByte(']')
	clean := buf.Bytes()
	if len(clean) > sh.DraftMaxFileBytes {
		return limit
	}
	after, err := evidence(clean, nil)
	if err != nil || !bytes.Equal(before, after) {
		return invalid
	}
	id := digest(clean)
	if _, ok := a.originals[id]; ok {
		return collision
	}
	a.originals[id] = original
	a.manifest[original] = id
	if a.output != "" {
		return os.WriteFile(filepath.Join(a.output, id+".json"), clean, 0600)
	}
	return nil
}

func inspect(input, output string) (*audit, error) {
	a := &audit{output: output, manifest: map[string]string{}, originals: map[string]string{}}
	if !filepath.IsAbs(input) || !utf8.ValidString(input) {
		return nil, invalid
	}
	info, err := os.Lstat(input)
	if err != nil || !info.Mode().IsRegular() {
		return nil, invalid
	}
	f, err := os.Open(input)
	if err != nil {
		return nil, invalid
	}
	defer f.Close()
	switch strings.ToLower(filepath.Ext(input)) {
	case ".json":
		if err = a.file(f); err != nil {
			return nil, err
		}
	case ".zip":
		archive, err := zip.NewReader(f, info.Size())
		if err != nil {
			return nil, invalid
		}
		count := 0
		for _, member := range archive.File {
			name := filepath.Base(member.Name)
			if !strings.HasPrefix(name, "Streaming_History_Audio") || !strings.HasSuffix(name, ".json") {
				continue
			}
			if !member.Mode().IsRegular() || !filepath.IsLocal(member.Name) {
				return nil, invalid
			}
			count++
			if count > sh.DraftMaxFiles || member.UncompressedSize64 > sh.DraftMaxFileBytes {
				return nil, limit
			}
			r, err := member.Open()
			if err != nil {
				return nil, invalid
			}
			err = a.file(r)
			r.Close()
			if err != nil {
				return nil, err
			}
		}
	default:
		return nil, invalid
	}
	if a.records == 0 {
		return nil, invalid
	}
	if output != "" {
		index, err := json.Marshal(a.manifest)
		if err != nil {
			return nil, invalid
		}
		if err = os.WriteFile(filepath.Join(output, "manifest.sha256-map"), index, 0600); err != nil {
			return nil, err
		}
	}
	return a, nil
}

func run() error {
	if len(os.Args) != 2 {
		return invalid
	}
	input, err := io.ReadAll(io.LimitReader(os.Stdin, 4097))
	if err != nil || len(input) > 4096 {
		return invalid
	}
	out := ""
	switch os.Args[1] {
	case "sanitize":
		home, err := os.UserHomeDir()
		if err != nil {
			return invalid
		}
		out, err = os.MkdirTemp(home, ".koito-private-")
		if err != nil {
			return invalid
		}
	case "inspect":
	default:
		return invalid
	}
	a, err := inspect(strings.TrimSuffix(string(input), "\n"), out)
	if err != nil {
		if out != "" {
			os.RemoveAll(out)
		}
		return err
	}
	if out != "" {
		fmt.Println("Private derivative directory ~/" + filepath.Base(out))
	}
	return json.NewEncoder(os.Stdout).Encode(a)
}

func main() {
	if err := run(); err != nil {
		switch err {
		case collision:
			fmt.Fprintln(os.Stderr, "STOP: distinct files collapse after redaction. Review file identity privately.")
		case limit, sh.ErrLimit:
			fmt.Fprintln(os.Stderr, "STOP: staging limit exceeded. Do not split or rewrite files automatically.")
		default:
			fmt.Fprintln(os.Stderr, "STOP: unable to verify archive structure or evidence safely.")
		}
		os.Exit(1)
	}
}
