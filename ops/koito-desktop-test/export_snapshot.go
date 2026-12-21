//go:build ignore

// Build only with the pinned portable_export.go in run.sh's disposable build.
// The normal store constructor runs migrations and prunes unapproved plans.
// This adapter gives the unchanged exporter a single immutable snapshot instead.
package main

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"

	"github.com/gabehf/koito/internal/portable"
	_ "modernc.org/sqlite"
)

type Sqlite struct{ db *sql.DB }

func snapshotExport() error {
	db, err := sql.Open("sqlite", "file:committed/data/koito.db?mode=ro&immutable=1&_pragma=query_only(1)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var owner int32
	if err := db.QueryRow("SELECT id FROM users WHERE username='phase64' AND (SELECT count(*) FROM users)=1").Scan(&owner); err != nil {
		return err
	}
	f, err := os.OpenFile("history-v4.ndjson", os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = (&Sqlite{db: db}).ExportPortableHistoryVersion(context.Background(), owner, f, portable.Version4); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	reader := bufio.NewReader(f)
	header, err := reader.Peek(len(portable.HeaderV4))
	if err != nil || string(header) != portable.HeaderV4 {
		return portable.ErrInvalid
	}
	// Stream both sides in the accepted export order. The initial Desktop
	// import has no separate replay links, as checked by ingest.reconcile.
	rows, err := db.Query(`SELECT portable_origin,portable_event,track_id,listened_at,listened_at_nanos,
		client,source,provenance,ingestion,replay_namespace,external_key,measured_ms,
		portable_recording_evidence,spotify_timestamp_evidence FROM listens WHERE user_id=?
		ORDER BY listened_at,coalesce(listened_at_nanos,0),track_id,event_id`, owner)
	if err != nil {
		return err
	}
	defer rows.Close()
	refs := map[string]map[int64]bool{"artist": {}, "album": {}, "track": {}}
	err = portable.ReadVersion(reader, portable.Version4, func(c portable.Catalog, _ []byte) error {
		if refs[c.Kind][c.Ref] || (c.Kind == "track" && !refs["album"][c.Album]) {
			return portable.ErrInvalid
		}
		for _, credit := range c.Credits {
			if !refs["artist"][credit.Artist] {
				return portable.ErrInvalid
			}
		}
		refs[c.Kind][c.Ref] = true
		return nil
	}, func(e portable.Event, _ []byte) error {
		var expected portable.Event
		var raw string
		if !rows.Next() || !refs["track"][e.Track] || len(e.SpotifyReplayLinks) != 0 {
			return portable.ErrInvalid
		}
		if err := rows.Scan(&expected.Origin, &expected.ID, &expected.Track, &expected.Second, &expected.Nanos,
			&expected.Client, &expected.Source, &expected.Provenance, &expected.Ingestion, &expected.Namespace,
			&expected.ExternalKey, &expected.MeasuredMS, &expected.RecordingEvidence, &raw); err != nil {
			return err
		}
		expected.Kind = "event"
		if err := json.Unmarshal([]byte(raw), &expected.SpotifyTimestamp); err != nil {
			return err
		}
		if !reflect.DeepEqual(expected, e) {
			return portable.ErrInvalid
		}
		return nil
	})
	if err != nil || rows.Next() || rows.Err() != nil {
		return errors.New("snapshot verification failed")
	}
	return nil
}

func main() {
	if snapshotExport() != nil {
		os.Exit(1)
	}
}
