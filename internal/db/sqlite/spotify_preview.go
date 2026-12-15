package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"

	"github.com/gabehf/koito/internal/spotifyhistory"
)

const stageSpotify = `CREATE TEMP TABLE spotify_preview_observations (
	file INTEGER NOT NULL, fingerprint TEXT NOT NULL, recording TEXT NOT NULL, candidate TEXT NOT NULL,
    second INTEGER NOT NULL, nanos INTEGER NOT NULL, measured INTEGER, offline_ms INTEGER,
	occurrences INTEGER NOT NULL DEFAULT 1, PRIMARY KEY(file,fingerprint)
) WITHOUT ROWID;
CREATE TEMP TABLE spotify_preview_labels (
    recording TEXT NOT NULL, title TEXT NOT NULL, artist TEXT NOT NULL, album TEXT NOT NULL,
    identifiable INTEGER NOT NULL, track INTEGER, status INTEGER,
    PRIMARY KEY(recording,title,artist,album)
) WITHOUT ROWID;`

const groupSpotify = `WITH observations AS (
	SELECT fingerprint,recording,candidate,second,nanos,measured,offline_ms,
		SUM(occurrences) AS total, MAX(occurrences) AS multiplicity
	FROM temp.spotify_preview_observations GROUP BY fingerprint
), recordings AS (
    SELECT recording, CASE WHEN COUNT(*)>1 THEN 4 ELSE MAX(status) END AS status,
        CASE WHEN MIN(track)=MAX(track) THEN MAX(track) ELSE 0 END AS track
    FROM temp.spotify_preview_labels GROUP BY recording
)
SELECT fingerprint,observations.recording,candidate,second,nanos,measured,offline_ms,total,multiplicity,
	COUNT(*) OVER(PARTITION BY second)>1 OR multiplicity>1, (COUNT(*) OVER(PARTITION BY candidate,offline_ms)>1
        OR (COUNT(*) OVER(PARTITION BY candidate)>1 AND min(offline_ms IS NOT NULL) OVER(PARTITION BY candidate)=0)
        OR (offline_ms IS NOT NULL AND COUNT(*) OVER(PARTITION BY observations.recording,offline_ms)>1)),
    status,coalesce(track,0)
FROM observations JOIN recordings USING(recording) ORDER BY observations.recording,fingerprint`

func (s *Sqlite) PreviewSpotifyHistory(ctx context.Context, owner int32, account string, policy spotifyhistory.Policy, files spotifyhistory.Files, progress func(spotifyhistory.Progress) error) (spotifyhistory.Report, error) {
	return s.PreviewSpotifyObservations(ctx, owner, account, policy, spotifyhistory.ReadObservations(ctx, files),
		spotifyhistory.PreviewLimits{Files: spotifyhistory.MaxFiles, Records: spotifyhistory.MaxRecords}, progress)
}

func (s *Sqlite) PreviewSpotifyObservations(ctx context.Context, owner int32, account string, policy spotifyhistory.Policy,
	files spotifyhistory.Observations, limits spotifyhistory.PreviewLimits, progress func(spotifyhistory.Progress) error) (spotifyhistory.Report, error) {
	report := spotifyhistory.Report{Excluded: map[string]int64{}}
	if !policy.Valid() {
		return report, spotifyhistory.ErrFormat
	}
	owned, err := s.HasSpotifyAccount(ctx, owner, account)
	if err != nil {
		return report, err
	}
	if !owned {
		return report, spotifyhistory.ErrAccount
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
	if err = stageSpotifyFiles(ctx, tx, policy, files, limits, &report, nil); err != nil {
		return report, err
	}
	if err = analyzeSpotify(ctx, tx, owner, spotifyhistory.AccountPrefix+account, &report, progress, nil); err != nil {
		return report, err
	}
	return report, tx.Rollback()
}

func stageSpotifyFiles(ctx context.Context, tx *sql.Tx, policy spotifyhistory.Policy, files spotifyhistory.Observations, limits spotifyhistory.PreviewLimits, report *spotifyhistory.Report, stageOccurrence func(file, ordinal int64, fingerprint string, evidence *spotifyhistory.TimestampEvidence) error) error {
	stage, err := tx.PrepareContext(ctx, `INSERT INTO temp.spotify_preview_observations(file,fingerprint,recording,candidate,second,nanos,measured,offline_ms)
        VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(file,fingerprint) DO UPDATE SET occurrences=occurrences+1`)
	if err != nil {
		return err
	}
	defer stage.Close()
	labels, err := tx.PrepareContext(ctx, `INSERT INTO temp.spotify_preview_labels(recording,title,artist,album,identifiable)
        VALUES(?,?,?,?,?) ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	defer labels.Close()
	err = files(func(read spotifyhistory.ObservationFile) error {
		report.Files++
		if report.Files > limits.Files {
			return spotifyhistory.ErrLimit
		}
		var ordinal int64
		err := read(func(e spotifyhistory.Event) error {
			ordinal++
			if report.Detected >= limits.Records {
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
			recording := e.RecordingKey()
			if _, err := labels.ExecContext(ctx, recording, e.Title, e.Artist, e.Album, e.URI != ""); err != nil {
				return err
			}
			fingerprint := e.Fingerprint()
			if stageOccurrence != nil {
				if err := stageOccurrence(report.Files, ordinal, fingerprint, e.TimestampEvidence); err != nil {
					return err
				}
			}
			var offlineMS *int64
			if e.TimestampEvidence != nil {
				offlineMS = e.TimestampEvidence.OfflineMS
			}
			_, err := stage.ExecContext(ctx, report.Files, fingerprint, recording, e.ReplayCandidate(), e.Time.Unix(), e.Time.Nanosecond(), e.MeasuredMS, offlineMS)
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
	fingerprint, recording, candidate  string
	second, nanos, total, multiplicity int64
	measured, offlineMS                sql.NullInt64
	sameSecond, competingEvidence      bool
}

const (
	spotifyUnmatched = iota
	spotifyMatched
	spotifyAmbiguous
	spotifyCompeting
	spotifyLabelConflict
)

func analyzeSpotify(ctx context.Context, tx *sql.Tx, owner int32, namespace string, report *spotifyhistory.Report, progress func(spotifyhistory.Progress) error, stageReview func(spotifyObservation, int, int64, spotifyAssessment) error) error {
	state := spotifyhistory.Progress{Eligible: report.Eligible}
	if err := progress(state); err != nil {
		return err
	}
	if err := stageSpotifyMatches(ctx, tx); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, groupSpotify)
	if err != nil {
		return err
	}
	defer rows.Close()
	var nextUpdate int64 = 256
	var recording string
	for rows.Next() {
		var o spotifyObservation
		var status int
		var track int64
		if err = rows.Scan(&o.fingerprint, &o.recording, &o.candidate, &o.second, &o.nanos, &o.measured, &o.offlineMS, &o.total, &o.multiplicity, &o.sameSecond, &o.competingEvidence, &status, &track); err != nil {
			return err
		}
		if o.recording != recording {
			switch status {
			case spotifyMatched:
				report.Recordings.Matched++
			case spotifyAmbiguous, spotifyCompeting, spotifyLabelConflict:
				report.Recordings.Ambiguous++
			default:
				report.Recordings.Unmatched++
			}
			recording = o.recording
		}
		assessment, err := classifySpotifyObservation(ctx, tx, owner, namespace, o, status, track, report)
		if err != nil {
			return err
		}
		if stageReview != nil {
			if err := stageReview(o, status, track, assessment); err != nil {
				return err
			}
		}
		state.Analyzed += o.total
		if state.Analyzed >= nextUpdate || state.Analyzed == state.Eligible {
			if err = progress(state); err != nil {
				return err
			}
			nextUpdate = state.Analyzed + 256
		}
	}
	return rows.Err()
}

func stageSpotifyMatches(ctx context.Context, tx *sql.Tx) error {
	// Limit host memory and close the read cursor before modifying its table.
	// Keyset paging avoids restarting the catalog scan for later batches.
	type label struct{ recording, title, artist, album string }
	var cursor label
	for {
		rows, err := tx.QueryContext(ctx, `SELECT recording,title,artist,album FROM temp.spotify_preview_labels
            WHERE (recording,title,artist,album)>(?,?,?,?) ORDER BY recording,title,artist,album LIMIT 256`,
			cursor.recording, cursor.title, cursor.artist, cursor.album)
		if err != nil {
			return err
		}
		batch := make([]label, 0, 256)
		scanErr := func() error {
			defer rows.Close()
			for rows.Next() {
				var item label
				if err := rows.Scan(&item.recording, &item.title, &item.artist, &item.album); err != nil {
					return err
				}
				batch = append(batch, item)
			}
			return rows.Err()
		}()
		if scanErr != nil {
			return scanErr
		}
		if len(batch) == 0 {
			break
		}
		for _, item := range batch {
			status, track, err := matchSpotifyRecording(ctx, tx, item.title, item.artist, item.album)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `UPDATE temp.spotify_preview_labels SET status=?,track=nullif(?,0)
                WHERE (recording,title,artist,album)=(?,?,?,?)`, status, track, item.recording, item.title, item.artist, item.album); err != nil {
				return err
			}
		}
		cursor = batch[len(batch)-1]
	}
	_, err := tx.ExecContext(ctx, `WITH competitors AS MATERIALIZED (
        SELECT track FROM temp.spotify_preview_labels WHERE identifiable AND track IS NOT NULL
        GROUP BY track HAVING COUNT(DISTINCT recording)>1
    )
    UPDATE temp.spotify_preview_labels SET status=3 WHERE identifiable AND track IN (SELECT track FROM competitors)`)
	return err
}

func matchSpotifyRecording(ctx context.Context, tx *sql.Tx, title, artist, album string) (int, int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT t.id, EXISTS(SELECT 1 FROM release_aliases ra WHERE ra.release_id=t.release_id AND ra.alias=? AND ?<>'')
		FROM tracks t JOIN track_aliases ta ON ta.track_id=t.id AND ta.alias=?
		WHERE EXISTS(SELECT 1 FROM artist_tracks ac JOIN artist_aliases aa ON aa.artist_id=ac.artist_id
			WHERE ac.track_id=t.id AND aa.alias=?)`, album, album, title, artist)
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

type spotifyAssessment struct {
	flags          int
	possibleReplay string
}

func classifySpotifyObservation(ctx context.Context, tx *sql.Tx, owner int32, namespace string, o spotifyObservation, status int, track int64, r *spotifyhistory.Report) (spotifyAssessment, error) {
	r.Repeated += o.total - o.multiplicity
	if o.sameSecond {
		r.SameSecond += o.multiplicity
	}
	var assessment spotifyAssessment
	if status == spotifyAmbiguous {
		assessment.flags |= spotifyhistory.ReviewCatalog
	}
	if status == spotifyCompeting {
		assessment.flags |= spotifyhistory.ReviewRecording
	}
	if status == spotifyLabelConflict {
		assessment.flags |= spotifyhistory.ReviewLabelConflict
	}
	if status == spotifyUnmatched {
		assessment.flags |= spotifyhistory.ReviewUnmatched
	}
	uncertain := o.candidate == "" || o.total > 1 || o.competingEvidence
	if o.candidate != "" {
		count, key, err := spotifyReplayCandidates(ctx, tx, owner, namespace, o)
		if err != nil {
			return assessment, err
		}
		if !uncertain && count == 1 && key != "" {
			assessment.flags |= spotifyhistory.ReviewPossibleReplay
			assessment.possibleReplay = key
		} else {
			uncertain = uncertain || count > 0
		}
	}

	var legacy, cross, recordingConflict, precisionConflict bool
	// Older Spotify evidence has no account scope. A matching second remains
	// a review signal even if playback evidence or its local track changed.
	err := tx.QueryRowContext(ctx, `SELECT
        EXISTS(SELECT 1 FROM listens WHERE user_id=?1 AND listened_at=?2 AND ingestion='spotify_import'
            AND replay_namespace IN (?4,'legacy'))
        OR EXISTS(SELECT 1 FROM listens WHERE user_id=?1 AND replay_namespace=?4 AND external_key=?5),
        EXISTS(SELECT 1 FROM listens WHERE user_id=?1 AND listened_at IN (?2,?12/1000) AND track_id=?3 AND ingestion<>'spotify_import'),
        EXISTS(SELECT 1 FROM listens WHERE user_id=?1 AND listened_at=?2
            AND (track_id=?3 OR replay_namespace=?11) AND listened_at_nanos IS ?6 AND ingestion='spotify_import'
            AND replay_namespace>=?7 AND replay_namespace<?8 AND external_key IS NOT NULL
            AND (external_key<?9 OR external_key>=?10)),
        EXISTS(SELECT 1 FROM listens WHERE user_id=?1 AND listened_at=?2 AND replay_namespace=?11
            AND ingestion='spotify_import' AND external_key IS NOT NULL AND
            (listened_at_nanos IS NULL OR (listened_at_nanos<>?6 AND (listened_at_nanos=0 OR ?6=0))))`,
		owner, o.second, track, spotifyhistory.ReplayNamespace, o.fingerprint, o.nanos,
		spotifyhistory.AccountPrefix, spotifyhistory.AccountPrefixEnd, o.candidate+":", o.candidate+";", namespace, o.offlineMS).Scan(&legacy, &cross, &recordingConflict, &precisionConflict)
	if err != nil {
		return assessment, err
	}
	if legacy {
		assessment.flags |= spotifyhistory.ReviewLegacy
		r.LegacyMatches += o.multiplicity
	}
	if cross {
		assessment.flags |= spotifyhistory.ReviewOverlap
		r.CrossSource += o.multiplicity
	}
	if recordingConflict {
		assessment.flags |= spotifyhistory.ReviewRecording
	}
	uncertain = uncertain || precisionConflict
	if uncertain {
		assessment.flags |= spotifyhistory.ReviewOccurrence
	}
	if uncertain || recordingConflict {
		r.EvidenceAmbiguity += o.multiplicity
	}
	if assessment.possibleReplay != "" {
		r.Recognized++
	} else if uncertain || legacy || cross || recordingConflict || status >= spotifyAmbiguous {
		r.Review += o.multiplicity
	} else {
		r.New += o.multiplicity
	}
	return assessment, nil
}

func spotifyReplayCandidates(ctx context.Context, tx *sql.Tx, owner int32, namespace string, o spotifyObservation) (int, string, error) {
	// The occurrence token is separate from the candidate and optional evidence.
	// Cap the lookup at two: any competing stored occurrences make it ambiguous.
	rows, err := tx.QueryContext(ctx, `SELECT external_key,
        listened_at=?1 AND listened_at_nanos IS ?2 AND measured_ms IS ?3 AND ingestion='spotify_import' AND spotify_offline_ms IS ?8
        FROM listens WHERE user_id=?4 AND replay_namespace=?5 AND external_key>=?6 AND external_key<?7
        AND (spotify_offline_ms IS ?8 OR spotify_offline_ms IS NULL OR ?8 IS NULL) LIMIT 2`,
		o.second, o.nanos, o.measured, owner, namespace, o.candidate+":", o.candidate+";", o.offlineMS)
	if err != nil {
		return 0, "", err
	}
	defer rows.Close()
	var count int
	var match string
	for rows.Next() {
		var key string
		var exact bool
		if err = rows.Scan(&key, &exact); err != nil {
			return 0, "", err
		}
		count++
		// A syntactically valid occurrence token and exact immutable evidence
		// are both required. Do not rely on mutable source or track assignment.
		if spotifyhistory.ScopedOccurrence(namespace, key) && key[98:] == o.fingerprint && exact {
			match = key
		}
	}
	if err := rows.Err(); err != nil || count != 0 || !o.offlineMS.Valid {
		return count, match, err
	}
	// A changed offline timestamp in the same candidate cohort, or a matching
	// offline instant with changed exported time, warrants review without a replay key.
	var possible bool
	err = tx.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM listens WHERE user_id=?1 AND replay_namespace=?2 AND external_key>=?3 AND external_key<?4)
		OR EXISTS(SELECT 1 FROM listens WHERE user_id=?1 AND replay_namespace=?2 AND spotify_offline_ms=?5)`,
		owner, namespace, o.candidate+":", o.candidate+";", o.offlineMS).Scan(&possible)
	if possible {
		count = 1
	}
	return count, "", err
}
