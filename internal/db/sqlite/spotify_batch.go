package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/portable"
	"github.com/gabehf/koito/internal/spotifyhistory"
)

type spotifyCursor struct {
	group   int64
	file    string
	ordinal int64
}

type spotifyWriteItem struct {
	spotifyCursor
	occurrence, origin, candidate, fingerprint string
	second                                     int64
	nanos                                      int32
	measured                                   sql.NullInt64
	timestamp                                  sql.NullString
	possibleReplay                             sql.NullString
	decision, recording, title, artist, album  string
	track                                      sql.NullInt64
}

func (s *Sqlite) commitSpotifyBatch(ctx context.Context, plan, lease string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	now := time.Now()
	// Acquire SQLite's writer before reading approval/evidence or touching the
	// catalog. An expired or replaced worker cannot advance the cursor.
	result, err := tx.ExecContext(ctx, `UPDATE spotify_executions SET lease_until=?
		WHERE plan=? AND lease=? AND lease_until>? AND state IN ('running','cancel_requested')`,
		now.Add(spotifyLeaseDuration).Unix(), plan, lease, now.Unix())
	if err := requireSpotifyChange(result, err, spotifyhistory.ErrPlanUnavailable); err != nil {
		return errors.Is(err, spotifyhistory.ErrPlanUnavailable), err
	}
	var cursor spotifyCursor
	var owner int32
	var account, state string
	var valid bool
	var total, committed, replayed int64
	err = tx.QueryRowContext(ctx, `SELECT owner,account,e.state,e.group_cursor,e.file_cursor,e.ordinal_cursor,e.total,e.committed,e.replayed,
		approved_at IS NOT NULL AND retired=0 AND spotify_import_plans.revision=e.revision AND `+spotifyPlanUnchanged+`
		AND `+spotifyPlanAccountExists+`
		FROM spotify_import_plans JOIN spotify_executions e ON e.plan=spotify_import_plans.id WHERE e.plan=?`, plan).
		Scan(&owner, &account, &state, &cursor.group, &cursor.file, &cursor.ordinal, &total, &committed, &replayed, &valid)
	if err != nil {
		return false, err
	}
	if state == spotifyhistory.ExecutionCancelRequested {
		_, err = tx.ExecContext(ctx, "UPDATE spotify_executions SET state='paused',lease=NULL,lease_until=0,message='Paused at a committed batch boundary.' WHERE plan=?", plan)
		if err != nil {
			return false, err
		}
		return true, tx.Commit()
	}
	if !valid {
		return false, spotifyhistory.ErrPlanStale
	}
	items, err := loadSpotifyBatch(ctx, tx, plan, cursor)
	if err != nil {
		return false, err
	}
	for _, item := range items {
		inserted, err := writeSpotifyOccurrence(ctx, tx, owner, account, plan, item)
		if err != nil {
			return false, err
		}
		outcome := "replayed"
		if inserted {
			outcome = "committed"
			committed++
		} else {
			replayed++
		}
		result, err = tx.ExecContext(ctx, `UPDATE spotify_plan_occurrences SET execution_outcome=?
			WHERE group_id=? AND file_digest=? AND ordinal=? AND execution_outcome='pending'`,
			outcome, item.group, item.file, item.ordinal)
		if err := requireSpotifyChange(result, err, spotifyhistory.ErrPlanStale); err != nil {
			return false, err
		}
		cursor = item.spotifyCursor
	}
	if committed+replayed > total || len(items) == 0 && committed+replayed != total {
		return false, spotifyhistory.ErrPlanStale
	}
	complete := committed+replayed == total
	// Only our writes ran after validation acquired the SQLite writer. Keep
	// invalidation of every other plan raised by those writes.
	_, err = tx.ExecContext(ctx, "UPDATE spotify_import_plans SET catalog_stale=0,history_stale=0,retired=? WHERE id=?", complete, plan)
	if err != nil {
		return false, err
	}
	if complete {
		_, err = tx.ExecContext(ctx, `UPDATE spotify_executions SET state='completed',lease=NULL,lease_until=0,
			committed=?,replayed=?,group_cursor=?,file_cursor=?,ordinal_cursor=? WHERE plan=? AND lease=?`,
			committed, replayed, cursor.group, cursor.file, cursor.ordinal, plan, lease)
		if err == nil {
			err = releaseSpotifySnapshot(ctx, tx)
		}
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE spotify_executions SET committed=?,replayed=?,group_cursor=?,file_cursor=?,ordinal_cursor=?,lease_until=?
			WHERE plan=? AND lease=?`,
			committed, replayed, cursor.group, cursor.file, cursor.ordinal, time.Now().Add(spotifyLeaseDuration).Unix(), plan, lease)
	}
	if err != nil {
		return false, err
	}
	err = tx.Commit()
	return complete && err == nil, err
}

func loadSpotifyBatch(ctx context.Context, tx *sql.Tx, plan string, cursor spotifyCursor) ([]spotifyWriteItem, error) {
	rows, err := tx.QueryContext(ctx, `SELECT g.id,o.file_digest,o.ordinal,o.occurrence_id,o.portable_origin,
		o.candidate,o.evidence,o.second,o.nanos,o.measured_ms,o.spotify_timestamp_evidence,o.possible_replay_key,
		g.decision,g.recording,g.title,g.artist,g.album,g.selected_track
		FROM spotify_plan_groups g JOIN spotify_plan_occurrences o ON o.group_id=g.id
		WHERE g.plan=? AND g.id>=? AND g.decision IN ('keep','new_recording','replay') AND o.execution_outcome='pending'
		AND (o.group_id,o.file_digest,o.ordinal)>(?,?,?) ORDER BY g.id,o.file_digest,o.ordinal LIMIT ?`,
		plan, cursor.group, cursor.group, cursor.file, cursor.ordinal, spotifyBatchSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]spotifyWriteItem, 0, spotifyBatchSize)
	for rows.Next() {
		var o spotifyWriteItem
		if err = rows.Scan(&o.group, &o.file, &o.ordinal, &o.occurrence, &o.origin,
			&o.candidate, &o.fingerprint, &o.second, &o.nanos, &o.measured, &o.timestamp, &o.possibleReplay,
			&o.decision, &o.recording, &o.title, &o.artist, &o.album, &o.track); err != nil {
			return nil, err
		}
		items = append(items, o)
	}
	return items, rows.Err()
}

func writeSpotifyOccurrence(ctx context.Context, tx *sql.Tx, owner int32, account, plan string, o spotifyWriteItem) (bool, error) {
	occurrence, origin := spotifyhistory.PlannedOccurrenceIdentity(account, o.file, o.ordinal)
	if occurrence != o.occurrence || origin != o.origin || !o.timestamp.Valid {
		return false, spotifyhistory.ErrPlanStale
	}
	var evidence spotifyhistory.TimestampEvidence
	if json.Unmarshal([]byte(o.timestamp.String), &evidence) != nil || !evidence.ValidFor(o.second, o.nanos) {
		return false, spotifyhistory.ErrPlanStale
	}
	namespace := spotifyhistory.AccountPrefix + account
	candidate := o.candidate
	if candidate == "" {
		// Missing recording IDs can be explicitly preserved, but they have
		// no provider candidate to match by. Use an occurrence-specific key.
		candidate = spotifyTokenHash("spotify:unidentified:" + o.occurrence)
	}
	key := candidate + ":" + o.occurrence + ":" + o.fingerprint
	if !spotifyhistory.ScopedOccurrence(namespace, key) {
		return false, spotifyhistory.ErrPlanStale
	}
	found, err := spotifyExactOccurrence(ctx, tx, owner, account, o, key, evidence)
	if err != nil || found {
		return false, err
	}
	var track int64
	switch o.decision {
	case "replay":
		return false, linkApprovedSpotifyReplay(ctx, tx, owner, account, o, evidence.OfflineMS)
	case "keep":
		if !o.track.Valid {
			return false, spotifyhistory.ErrPlanStale
		}
		track = o.track.Int64
	case "new_recording":
		track, err = spotifyNewRecording(ctx, tx, plan, o)
		if err != nil {
			return false, err
		}
	default:
		return false, spotifyhistory.ErrPlanStale
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos,client,source,provenance,ingestion,
		measured_ms,replay_namespace,external_key,portable_origin,portable_event,portable_recording_evidence,spotify_timestamp_evidence)
		VALUES(?,?,?,?, 'Spotify','spotify','import_format','spotify_import',?,?,?, ?,1,?,?)`,
		track, owner, o.second, o.nanos, o.measured, namespace, key, o.origin,
		spotifyTokenHash("spotify:recording:" + o.origin + ":" + o.recording)[:32], o.timestamp.String)
	return err == nil, err
}

func spotifyExactOccurrence(ctx context.Context, tx *sql.Tx, owner int32, account string, o spotifyWriteItem, key string, evidence spotifyhistory.TimestampEvidence) (bool, error) {
	var exact bool
	var count int
	var stored sql.NullString
	namespace := spotifyhistory.AccountPrefix + account
	err := tx.QueryRowContext(ctx, `SELECT count(*),coalesce(min(
		replay_namespace=? AND ingestion='spotify_import' AND external_key=?
		AND portable_origin=? AND portable_event=1 AND listened_at=? AND listened_at_nanos IS ? AND measured_ms IS ?),0),
		min(spotify_timestamp_evidence)
		FROM listens WHERE event_id IN (
			SELECT event_id FROM listens WHERE user_id=? AND portable_origin=? AND portable_event=1
			UNION SELECT event_id FROM listens WHERE user_id=? AND replay_namespace=? AND ingestion='spotify_import'
				AND external_key IS NOT NULL AND substr(external_key,66,32)=?
		)`, namespace, key, o.origin, o.second, o.nanos, o.measured, owner, o.origin, owner, namespace, o.occurrence).Scan(&count, &exact, &stored)
	if err != nil {
		return false, err
	}
	if count != 0 {
		if count != 1 || !exact {
			return false, spotifyhistory.ErrPlanStale
		}
		if stored.Valid {
			var previous spotifyhistory.TimestampEvidence
			if json.Unmarshal([]byte(stored.String), &previous) != nil || !reflect.DeepEqual(previous, evidence) {
				return false, spotifyhistory.ErrPlanStale
			}
		} else if evidence.Offline != nil || evidence.Status != "missing" {
			// Older portable files omit Spotify metadata. Their key and known
			// playback facts can prove a replay only if no offline facts are needed.
			return false, spotifyhistory.ErrPlanStale
		}
		return true, nil
	}
	// The link memorializes an explicit review of a different archive row.
	// Compare the playback facts shared by both observations, allowing different
	// raw timestamp representations that resolved to the same instant.
	err = tx.QueryRowContext(ctx, `SELECT r.account=? AND r.occurrence=? AND r.origin=? AND l.user_id=r.owner
		AND l.replay_namespace=? AND l.ingestion='spotify_import' AND l.listened_at=?
		AND l.listened_at_nanos IS ? AND l.measured_ms IS ? AND l.spotify_offline_ms IS ?
		FROM spotify_replay_links r JOIN listens l ON l.event_id=r.event
		WHERE r.owner=? AND (r.origin=? OR (r.account=? AND r.occurrence=?)) LIMIT 1`,
		account, o.occurrence, o.origin, namespace, o.second, o.nanos, o.measured, evidence.OfflineMS,
		owner, o.origin, account, o.occurrence).Scan(&exact)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err == nil && !exact {
		err = spotifyhistory.ErrPlanStale
	}
	return err == nil, err
}

func linkApprovedSpotifyReplay(ctx context.Context, tx *sql.Tx, owner int32, account string, o spotifyWriteItem, offlineMS *int64) error {
	key := o.possibleReplay.String
	namespace := spotifyhistory.AccountPrefix + account
	if !o.possibleReplay.Valid || !spotifyhistory.ScopedOccurrence(namespace, key) ||
		key[:64] != o.candidate || key[98:] != o.fingerprint {
		return spotifyhistory.ErrPlanStale
	}
	var event int64
	err := tx.QueryRowContext(ctx, `SELECT event_id FROM listens WHERE user_id=? AND replay_namespace=? AND external_key=?
		AND ingestion='spotify_import' AND listened_at=? AND listened_at_nanos IS ? AND measured_ms IS ? AND spotify_offline_ms IS ?`,
		owner, namespace, key, o.second, o.nanos, o.measured, offlineMS).Scan(&event)
	if errors.Is(err, sql.ErrNoRows) {
		return spotifyhistory.ErrPlanStale
	}
	if err != nil {
		return err
	}
	if err = saveSpotifyReplayLink(ctx, tx, owner, account, event, spotifyhistory.ReplayLink{Occurrence: o.occurrence, Origin: o.origin}); errors.Is(err, portable.ErrConflict) {
		return spotifyhistory.ErrPlanStale
	}
	return err
}

// Store replay decisions independently of the plan. The referenced event
// owns the link and can carry it into a portable backup.
func saveSpotifyReplayLink(ctx context.Context, tx *sql.Tx, owner int32, account string, event int64, link spotifyhistory.ReplayLink) error {
	var knownEvent int64
	var exact bool
	err := tx.QueryRowContext(ctx, `SELECT event,account=? AND occurrence=? AND origin=? FROM spotify_replay_links
		WHERE owner=? AND (origin=? OR (account=? AND occurrence=?)) LIMIT 1`,
		account, link.Occurrence, link.Origin, owner, link.Origin, account, link.Occurrence).Scan(&knownEvent, &exact)
	if err == nil {
		if exact && knownEvent == event {
			return nil
		}
		return portable.ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var allowed bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM listens WHERE event_id=? AND user_id=? AND replay_namespace=? AND ingestion='spotify_import')
		AND NOT EXISTS(SELECT 1 FROM listens WHERE user_id=? AND portable_origin=? AND portable_event=1)
		AND NOT EXISTS(SELECT 1 FROM listens WHERE user_id=? AND replay_namespace=? AND ingestion='spotify_import'
			AND external_key IS NOT NULL AND substr(external_key,66,32)=?)
		AND (SELECT count(*) FROM spotify_replay_links WHERE event=?)<?`,
		event, owner, spotifyhistory.AccountPrefix+account, owner, link.Origin,
		owner, spotifyhistory.AccountPrefix+account, link.Occurrence, event, spotifyhistory.MaxReplayLinks).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return portable.ErrConflict
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO spotify_replay_links(owner,account,occurrence,origin,event) VALUES(?,?,?,?,?)`,
		owner, account, link.Occurrence, link.Origin, event)
	return err
}

func spotifyNewRecording(ctx context.Context, tx *sql.Tx, plan string, o spotifyWriteItem) (int64, error) {
	var track int64
	err := tx.QueryRowContext(ctx, "SELECT track FROM spotify_execution_recordings WHERE plan=? AND recording=?", plan, o.recording).Scan(&track)
	if err == nil {
		return track, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	var conflict bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM spotify_plan_groups WHERE plan=? AND recording=? AND decision='keep')`,
		plan, o.recording).Scan(&conflict)
	if err != nil {
		return 0, err
	}
	if conflict || o.title == "" || o.artist == "" {
		return 0, spotifyhistory.ErrPlanStale
	}
	makeAlias := func(name string) []portable.Alias {
		if strings.TrimSpace(name) == "" {
			return nil
		}
		return []portable.Alias{{Name: name, Source: "spotify", Primary: true}}
	}
	artist, err := spotifyUniqueCatalogMatch(ctx, tx, `SELECT artist_id FROM artist_aliases WHERE alias=? LIMIT 2`, o.artist)
	if err != nil {
		return 0, err
	}
	if artist == 0 {
		artist, err = insertPortableEntity(ctx, tx, portableEntities[0], portable.Catalog{Aliases: makeAlias(o.artist)})
		if err != nil {
			return 0, err
		}
	}
	var album int64
	if o.album != "" {
		album, err = spotifyUniqueCatalogMatch(ctx, tx, `SELECT r.release_id FROM release_aliases r JOIN artist_releases a USING(release_id)
			WHERE r.alias=? AND a.artist_id=? LIMIT 2`, o.album, artist)
		if err != nil {
			return 0, err
		}
	}
	credits := []portable.Credit{{Artist: artist, Primary: true}}
	if album == 0 {
		album, err = insertPortableEntity(ctx, tx, portableEntities[1], portable.Catalog{Aliases: makeAlias(o.album), Credits: credits})
		if err != nil {
			return 0, err
		}
	}
	// Measured playback belongs to the event. The catalog duration is unknown.
	track, err = insertPortableEntity(ctx, tx, portableEntities[2], portable.Catalog{Album: album, Aliases: makeAlias(o.title), Credits: credits})
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO spotify_execution_recordings(plan,recording,track) VALUES(?,?,?)", plan, o.recording, track)
	return track, err
}

func spotifyUniqueCatalogMatch(ctx context.Context, tx *sql.Tx, query string, args ...any) (int64, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var id int64
	if rows.Next() {
		if err = rows.Scan(&id); err != nil {
			return 0, err
		}
		if rows.Next() {
			return 0, fmt.Errorf("%w: ambiguous artist or release for separate recording", spotifyhistory.ErrPlanStale)
		}
	}
	return id, rows.Err()
}
