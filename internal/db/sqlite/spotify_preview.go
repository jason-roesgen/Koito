package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"

	"github.com/gabehf/koito/internal/spotifyhistory"
)

const stageSpotify = `CREATE TEMP TABLE spotify_preview_observations (
	file INTEGER NOT NULL, fingerprint TEXT NOT NULL, recording TEXT NOT NULL, second INTEGER NOT NULL, measured INTEGER,
	title TEXT NOT NULL, artist TEXT NOT NULL, album TEXT NOT NULL, identifiable INTEGER NOT NULL,
	occurrences INTEGER NOT NULL DEFAULT 1, varied INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY(file,fingerprint)
) WITHOUT ROWID`

const groupSpotify = `WITH observations AS (
	SELECT fingerprint, recording, second, measured, title, artist, album, identifiable,
		SUM(occurrences) AS total, MAX(occurrences) AS multiplicity,
		(MAX(varied) OR MIN(title)<>MAX(title) OR MIN(artist)<>MAX(artist) OR MIN(album)<>MAX(album)) AS varied
	FROM temp.spotify_preview_observations GROUP BY fingerprint
)
SELECT fingerprint,recording,second,measured,title,artist,album,identifiable,total,multiplicity,
    (MAX(varied) OVER recording_rows OR MIN(title) OVER recording_rows<>MAX(title) OVER recording_rows OR
    MIN(artist) OVER recording_rows<>MAX(artist) OVER recording_rows OR MIN(album) OVER recording_rows<>MAX(album) OVER recording_rows),
	COUNT(*) OVER(PARTITION BY second)>1
FROM observations WINDOW recording_rows AS (PARTITION BY recording) ORDER BY recording,fingerprint`

func (s *Sqlite) PreviewSpotifyHistory(ctx context.Context, owner int32, policy spotifyhistory.Policy, files spotifyhistory.Files, progress func(spotifyhistory.Progress) error) (spotifyhistory.Report, error) {
	report := spotifyhistory.Report{Excluded: map[string]int64{}}
	if !policy.Valid() {
		return report, spotifyhistory.ErrFormat
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return report, err
	}
	defer conn.Close()
	// Discard this connection after rollback so SQLite also closes its
	// temporary database rather than leaving its pages in the pool.
	defer conn.Raw(func(any) error { return driver.ErrBadConn })
	if _, err = conn.ExecContext(ctx, "PRAGMA temp_store=FILE; PRAGMA temp.cache_size=-4096"); err != nil {
		return report, err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return report, err
	}
	// All writes are connection-local TEMP staging. A rollback also removes
	// staged catalog labels and measurements on cancellation or parse failure.
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, stageSpotify); err != nil {
		return report, err
	}
	if err = stageSpotifyFiles(ctx, tx, policy, files, &report); err != nil {
		return report, err
	}
	if err = analyzeSpotify(ctx, tx, owner, &report, progress); err != nil {
		return report, err
	}
	return report, tx.Rollback()
}

func stageSpotifyFiles(ctx context.Context, tx *sql.Tx, policy spotifyhistory.Policy, files spotifyhistory.Files, report *spotifyhistory.Report) error {
	stage, err := tx.PrepareContext(ctx, `INSERT INTO temp.spotify_preview_observations(file,fingerprint,recording,second,measured,title,artist,album,identifiable)
		VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(file,fingerprint) DO UPDATE SET
		occurrences=occurrences+1, varied=(varied OR title<>excluded.title OR artist<>excluded.artist OR album<>excluded.album)`)
	if err != nil {
		return err
	}
	defer stage.Close()
	err = files(func(input io.Reader) error {
		report.Files++
		if report.Files > spotifyhistory.MaxFiles {
			return spotifyhistory.ErrLimit
		}
		err := spotifyhistory.ReadFile(ctx, input, func(e spotifyhistory.Event) error {
			if report.Detected >= spotifyhistory.MaxRecords {
				return spotifyhistory.ErrLimit
			}
			report.Observe(e)
			if excluded := policy.Exclusion(e); excluded != "" {
				report.Excluded[excluded]++
				return nil
			}
			report.Eligible++
			if e.MeasuredMS != nil {
				report.MeasuredEvents++
				report.MeasuredMS += *e.MeasuredMS
			}
			if e.Skipped != nil && *e.Skipped {
				report.EligibleSkipped++
			}
			_, err := stage.ExecContext(ctx, report.Files, e.Fingerprint(), e.RecordingKey(), e.Time.Unix(), e.MeasuredMS, e.Title, e.Artist, e.Album, e.URI != "")
			return err
		})
		if err != nil {
			return fmt.Errorf("file %d: %w", report.Files, err)
		}
		return nil
	})
	if err == nil && report.Files == 0 {
		return spotifyhistory.ErrFormat
	}
	return err
}

type spotifyObservation struct {
	fingerprint, recording, title, artist, album string
	second, total, multiplicity                  int64
	measured                                     sql.NullInt64
	identifiable, varied, sameSecond             bool
}

const (
	spotifyUnmatched = iota
	spotifyMatched
	spotifyAmbiguous
)

func analyzeSpotify(ctx context.Context, tx *sql.Tx, owner int32, report *spotifyhistory.Report, progress func(spotifyhistory.Progress) error) error {
	rows, err := tx.QueryContext(ctx, groupSpotify)
	if err != nil {
		return err
	}
	defer rows.Close()
	state := spotifyhistory.Progress{Eligible: report.Eligible}
	if err = progress(state); err != nil {
		return err
	}
	var nextUpdate int64 = 256
	var recording, title, artist, album string
	var recordingStatus, status int
	var track int64
	var recordingStarted bool
	finishRecording := func() {
		if !recordingStarted {
			return
		}
		switch recordingStatus {
		case spotifyMatched:
			report.Recordings.Matched++
		case spotifyUnmatched:
			report.Recordings.Unmatched++
		case spotifyAmbiguous:
			report.Recordings.Ambiguous++
		}
	}
	for rows.Next() {
		var o spotifyObservation
		if err = rows.Scan(&o.fingerprint, &o.recording, &o.second, &o.measured, &o.title, &o.artist, &o.album, &o.identifiable, &o.total, &o.multiplicity, &o.varied, &o.sameSecond); err != nil {
			return err
		}
		if o.recording != recording || o.title != title || o.artist != artist || o.album != album {
			changed := recordingStarted && o.recording == recording
			if !changed {
				finishRecording()
			}
			var matchErr error
			status, track, matchErr = matchSpotifyRecording(ctx, tx, o)
			if matchErr != nil {
				return matchErr
			}
			recordingStatus = status
			if changed {
				recordingStatus = spotifyAmbiguous
			}
			recording, title, artist, album = o.recording, o.title, o.artist, o.album
			recordingStarted = true
		}
		if o.varied {
			recordingStatus = spotifyAmbiguous
		}
		if err = classifySpotifyObservation(ctx, tx, owner, o, status, track, report); err != nil {
			return err
		}
		state.Analyzed += o.total
		if state.Analyzed >= nextUpdate || state.Analyzed == state.Eligible {
			if err = progress(state); err != nil {
				return err
			}
			nextUpdate = state.Analyzed + 256
		}
	}
	finishRecording()
	return rows.Err()
}

func matchSpotifyRecording(ctx context.Context, tx *sql.Tx, o spotifyObservation) (int, int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT t.id, EXISTS(SELECT 1 FROM release_aliases ra WHERE ra.release_id=t.release_id AND ra.alias=? AND ?<>'')
		FROM tracks t JOIN track_aliases ta ON ta.track_id=t.id AND ta.alias=?
		WHERE EXISTS(SELECT 1 FROM artist_tracks ac JOIN artist_aliases aa ON aa.artist_id=ac.artist_id
			WHERE ac.track_id=t.id AND aa.alias=?)`, o.album, o.album, o.title, o.artist)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	var matched, plausible int
	var selected int64
	for rows.Next() {
		var candidate int64
		var albumMatches bool
		if err = rows.Scan(&candidate, &albumMatches); err != nil {
			return 0, 0, err
		}
		plausible++
		if albumMatches {
			matched++
			selected = candidate
		}
		if matched > 1 {
			return spotifyAmbiguous, 0, nil
		}
	}
	if err = rows.Err(); err != nil {
		return 0, 0, err
	}
	if matched == 1 {
		return spotifyMatched, selected, nil
	}
	if plausible > 0 {
		return spotifyAmbiguous, 0, nil
	}
	return spotifyUnmatched, 0, nil
}

func classifySpotifyObservation(ctx context.Context, tx *sql.Tx, owner int32, o spotifyObservation, status int, track int64, r *spotifyhistory.Report) error {
	r.Repeated += o.total - o.multiplicity
	if o.sameSecond {
		r.SameSecond += o.multiplicity
	}
	remaining := o.multiplicity
	// Known keys get credit for exactly one occurrence. The key binds the full
	// Spotify evidence; check the stored timestamp, duration and ingress too.
	var replay bool
	err := tx.QueryRowContext(ctx, `SELECT listened_at=? AND measured_ms IS ? AND ingestion='spotify_import'
		FROM listens WHERE user_id=? AND replay_namespace=? AND external_key=?`, o.second, o.measured, owner, spotifyhistory.ReplayNamespace, o.fingerprint).Scan(&replay)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	keyConflict := err == nil && !replay
	if replay {
		r.Recognized++
		remaining--
	}
	var legacy, cross bool
	if track != 0 {
		err = tx.QueryRowContext(ctx, `SELECT
			EXISTS(SELECT 1 FROM listens WHERE user_id=? AND listened_at=? AND track_id=? AND
				ingestion='spotify_import' AND replay_namespace='legacy' AND measured_ms IS ?),
			EXISTS(SELECT 1 FROM listens WHERE user_id=? AND listened_at=? AND track_id=? AND
				ingestion<>'spotify_import' AND source<>'spotify')`,
			owner, o.second, track, o.measured, owner, o.second, track).Scan(&legacy, &cross)
		if err != nil {
			return err
		}
	}
	if legacy {
		r.LegacyMatches += remaining
	}
	if cross {
		r.CrossSource += remaining
	}
	uncertain := !o.identifiable || o.total > 1 || o.varied || keyConflict
	if uncertain {
		r.EvidenceAmbiguity += remaining
	}
	if uncertain || legacy || cross || status == spotifyAmbiguous {
		r.Review += remaining
	} else {
		r.New += remaining
	}
	return nil
}
