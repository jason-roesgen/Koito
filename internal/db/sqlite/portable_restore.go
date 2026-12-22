package sqlite

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/portable"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/google/uuid"
)

const portableStage = `
	CREATE TEMP TABLE portable_catalog(kind TEXT, ref INTEGER, body TEXT NOT NULL, local_id INTEGER, separate INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(kind,ref)) WITHOUT ROWID;
  CREATE INDEX temp.idx_portable_mapped ON portable_catalog(kind,local_id);
	CREATE TEMP TABLE portable_events(seq INTEGER PRIMARY KEY, origin TEXT NOT NULL, event INTEGER NOT NULL, track INTEGER NOT NULL,
		body TEXT NOT NULL, UNIQUE(origin,event));`

type portableRestoreSession struct {
	*sql.Conn
}

func (s *Sqlite) OpenPortableRestore(ctx context.Context) (db.PortableRestoreSession, error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	return portableRestoreSession{conn}, nil
}

func (s *Sqlite) PortableRestoreReceipt(ctx context.Context, owner int32, job string) (portable.Result, bool, error) {
	var result portable.Result
	err := s.db.QueryRowContext(ctx, "SELECT inserted,replays FROM portable_restore_receipts WHERE owner=? AND job=?", owner, job).
		Scan(&result.Inserted, &result.Replays)
	if errors.Is(err, sql.ErrNoRows) {
		return result, false, nil
	}
	return result, err == nil, err
}

func (s *Sqlite) RestorePortableHistory(ctx context.Context, owner int32, input io.Reader, opts portable.RestoreOptions) (portable.Result, error) {
	session, err := s.OpenPortableRestore(ctx)
	if err != nil {
		return portable.Result{Preview: opts.Preview}, err
	}
	defer session.Close()
	return session.RestorePortableHistory(ctx, owner, input, opts)
}

func (session portableRestoreSession) RestorePortableHistory(ctx context.Context, owner int32, input io.Reader, opts portable.RestoreOptions) (portable.Result, error) {
	result := portable.Result{Preview: opts.Preview}
	conn := session.Conn
	var err error
	if _, err = conn.ExecContext(ctx, "PRAGMA temp_store=FILE; PRAGMA temp.cache_size=-4096"); err != nil {
		return result, err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, portableStage); err != nil {
		return result, err
	}
	hash := sha256.New()
	if opts.Verify != nil {
		input = io.TeeReader(input, hash)
	}
	err = stagePortableHistory(ctx, tx, input, opts)
	if err == nil && opts.Verify != nil {
		var digest [32]byte
		copy(digest[:], hash.Sum(nil))
		err = opts.Verify(digest)
	}
	if err != nil {
		if errors.Is(err, portable.ErrConflict) {
			result.Conflicts = 1
		}
		if errors.Is(err, portable.ErrInvalid) {
			result.Rejected = 1
		}
		return result, err
	}
	// Staging used connection-local temp tables. Reserve the main writer before
	// inspecting destination state, avoiding a read-to-write snapshot upgrade.
	if _, err = tx.ExecContext(ctx, "UPDATE portable_instance SET origin=origin WHERE singleton=1"); err != nil {
		return result, err
	}
	if opts.CheckDestination != nil {
		var revision int64
		if err := tx.QueryRowContext(ctx, "PRAGMA main.data_version").Scan(&revision); err != nil {
			return result, err
		}
		if err := opts.CheckDestination(revision); err != nil {
			return result, err
		}
	}
	if opts.JobID != "" && !opts.Preview {
		err := tx.QueryRowContext(ctx, "SELECT inserted,replays FROM portable_restore_receipts WHERE owner=? AND job=?", owner, opts.JobID).
			Scan(&result.Inserted, &result.Replays)
		if err == nil {
			return result, tx.Rollback()
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return result, err
		}
	}
	if opts.Progress != nil {
		opts.Progress("checking", 0)
	}
	var exists bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE id=?)", owner).Scan(&exists); err != nil {
		return result, err
	}
	if !exists {
		return result, db.ErrNotFound
	}
	if opts.ReconcileSpotify {
		if err := reconcileSpotifyCatalog(ctx, tx, owner); err != nil {
			if errors.Is(err, portable.ErrConflict) {
				result.Conflicts = 1
			}
			return result, err
		}
	}
	rows, err := tx.QueryContext(ctx, "SELECT seq,body FROM temp.portable_events ORDER BY seq")
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var seq int64
		var raw string
		var event portable.Event
		if err = rows.Scan(&seq, &raw); err != nil {
			break
		}
		if err = json.Unmarshal([]byte(raw), &event); err != nil {
			break
		}
		var replay bool
		replay, err = restorePortableEvent(ctx, tx, owner, event)
		if err != nil {
			err = fmt.Errorf("event %d: %w", seq, err)
			break
		}
		if opts.Progress != nil && seq%1024 == 0 {
			opts.Progress("checking", seq)
		}
		if replay {
			result.Replays++
		} else {
			result.Inserted++
		}
	}
	if err == nil {
		err = rows.Err()
	}
	if err != nil {
		result.Inserted = 0
		if errors.Is(err, portable.ErrConflict) {
			result.Conflicts = 1
		}
		if errors.Is(err, portable.ErrInvalid) {
			result.Rejected = 1
		}
		return result, err
	}
	if opts.Preview {
		return result, tx.Rollback()
	}
	if opts.Progress != nil {
		opts.Progress("committing", result.Inserted+result.Replays)
	}
	if opts.JobID != "" {
		_, err = tx.ExecContext(ctx, `INSERT INTO portable_restore_receipts(owner,job,inserted,replays) VALUES(?,?,?,?)
			ON CONFLICT(owner) DO UPDATE SET job=excluded.job,inserted=excluded.inserted,replays=excluded.replays`,
			owner, opts.JobID, result.Inserted, result.Replays)
		if err != nil {
			result.Inserted = 0
			return result, err
		}
	}
	if _, err = tx.ExecContext(ctx, "DROP TABLE temp.portable_catalog; DROP TABLE temp.portable_events"); err == nil {
		err = tx.Commit()
	}
	if err != nil {
		result.Inserted = 0
	}
	return result, err
}

func stagePortableHistory(ctx context.Context, tx *sql.Tx, input io.Reader, opts portable.RestoreOptions) error {
	progress := opts.Progress
	catalog, err := tx.PrepareContext(ctx, "INSERT INTO temp.portable_catalog(kind,ref,body) VALUES(?,?,?) ON CONFLICT DO NOTHING")
	if err != nil {
		return err
	}
	defer catalog.Close()
	event, err := tx.PrepareContext(ctx, "INSERT INTO temp.portable_events(origin,event,track,body) VALUES(?,?,?,?) ON CONFLICT DO NOTHING")
	if err != nil {
		return err
	}
	defer event.Close()
	var staged int64
	if progress != nil {
		progress("validating", 0)
	}
	var account string
	err = portable.ReadVersion(input, opts.MaxVersion, func(item portable.Catalog, raw []byte) error {
		if err := validPortableCatalog(item); err != nil {
			return err
		}
		return stagePortableRecord(ctx, catalog, item.Kind, item.Ref, string(raw))
	}, func(item portable.Event, raw []byte) error {
		if err := validPortableEvent(item); err != nil {
			return err
		}
		if opts.ReconcileSpotify {
			// A validated timestamp requires v4, spotify_import and a scoped occurrence.
			if item.SpotifyTimestamp == nil || item.Source != "spotify" || item.Provenance != "import_format" ||
				(account != "" && item.Namespace != account) {
				return fmt.Errorf("%w: expected a single native Spotify history", portable.ErrInvalid)
			}
			account = item.Namespace
		}
		staged++
		if progress != nil && staged%1024 == 0 {
			progress("validating", staged)
		}
		return stagePortableRecord(ctx, event, item.Origin, item.ID, item.Track, string(raw))
	})
	if err != nil {
		return err
	}
	// Validate all references, including those belonging to replays and unused catalog records.
	var missing bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM temp.portable_events e WHERE NOT EXISTS (
			SELECT 1 FROM temp.portable_catalog c WHERE c.kind='track' AND c.ref=e.track)
		UNION ALL SELECT 1 FROM temp.portable_catalog t WHERE t.kind='track' AND NOT EXISTS (
			SELECT 1 FROM temp.portable_catalog a WHERE a.kind='album' AND a.ref=CAST(t.body->>'album' AS INTEGER))
		UNION ALL SELECT 1 FROM temp.portable_catalog c, json_each(c.body, '$.credits') j WHERE NOT EXISTS (
			SELECT 1 FROM temp.portable_catalog a WHERE a.kind='artist' AND a.ref=CAST(j.value->>'artist' AS INTEGER))
	)`).Scan(&missing)
	if err == nil && missing {
		return fmt.Errorf("%w: missing catalog reference", portable.ErrInvalid)
	}
	return err
}

func stagePortableRecord(ctx context.Context, stmt *sql.Stmt, args ...any) error {
	res, err := stmt.ExecContext(ctx, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return fmt.Errorf("%w: duplicate identity within file", portable.ErrInvalid)
	}
	return err
}

func validPortableCatalog(c portable.Catalog) error {
	if c.MBID != nil {
		id, err := uuid.Parse(*c.MBID)
		if err != nil || id == uuid.Nil || id.String() != *c.MBID {
			return fmt.Errorf("%w: invalid MusicBrainz ID", portable.ErrInvalid)
		}
	}
	if c.Kind != "track" && (c.Album != 0 || c.Duration != 0) ||
		c.Kind == "track" && (c.Album <= 0 || c.Duration < -2147483648 || c.Duration > 2147483647) ||
		c.Kind != "album" && c.Various || c.Kind == "artist" && len(c.Credits) > 0 {
		return fmt.Errorf("%w: invalid catalog fields", portable.ErrInvalid)
	}
	for i, a := range c.Aliases {
		if i > 0 && a.Name <= c.Aliases[i-1].Name {
			return fmt.Errorf("%w: aliases must be sorted and unique", portable.ErrInvalid)
		}
	}
	for i, credit := range c.Credits {
		if credit.Artist <= 0 || i > 0 && credit.Artist <= c.Credits[i-1].Artist {
			return fmt.Errorf("%w: credits must be sorted and unique", portable.ErrInvalid)
		}
	}
	return nil
}

func validPortableEvent(e portable.Event) error {
	if !db.ValidListeningSource(e.Source) ||
		e.Source == db.SourceUnknown && e.Provenance != "unclassified" ||
		e.Source != db.SourceUnknown && e.Provenance != "connection" && e.Provenance != "import_format" && e.Provenance != "user_confirmed" ||
		e.MeasuredMS != nil && *e.MeasuredMS < 0 ||
		strings.TrimSpace(e.Namespace) == "" || e.ExternalKey != nil && (e.Namespace == "legacy" || strings.TrimSpace(*e.ExternalKey) == "") {
		return fmt.Errorf("%w: invalid event metadata", portable.ErrInvalid)
	}
	return nil
}

func restorePortableEvent(ctx context.Context, tx *sql.Tx, owner int32, e portable.Event) (bool, error) {
	// Source/provenance and track assignment are mutable. A recognized replay
	// keeps the destination's current classification and corrected catalog link.
	var evidence *string
	if e.SpotifyTimestamp != nil {
		raw, err := json.Marshal(e.SpotifyTimestamp)
		if err != nil {
			return false, err
		}
		encoded := string(raw)
		evidence = &encoded
	}
	const facts = `SELECT listened_at=? AND listened_at_nanos IS ? AND client=? AND ingestion=? AND measured_ms IS ?
		AND replay_namespace=? AND external_key IS ? AND portable_recording_evidence=? AND spotify_timestamp_evidence IS ?,event_id FROM listens WHERE user_id=? AND `
	args := []any{e.Second, e.Nanos, e.Client, e.Ingestion, e.MeasuredMS, e.Namespace, e.ExternalKey, e.RecordingEvidence, evidence, owner}
	var same sql.NullBool
	var eventID int64
	err := tx.QueryRowContext(ctx, facts+"portable_origin=? AND portable_event=?", append(args, e.Origin, e.ID)...).Scan(&same, &eventID)
	if err == nil {
		if !same.Valid || !same.Bool {
			return false, fmt.Errorf("%w: portable identity has missing or different immutable evidence", portable.ErrConflict)
		}
		return true, restoreSpotifyReplayLinks(ctx, tx, owner, eventID, e)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if e.ExternalKey != nil {
		var exists bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM listens WHERE user_id=? AND replay_namespace=? AND external_key=?)`,
			owner, e.Namespace, e.ExternalKey).Scan(&exists)
		if err != nil {
			return false, err
		}
		if exists {
			return false, fmt.Errorf("%w: external event key is already owned by another event", portable.ErrConflict)
		}
	}
	var claimed bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM spotify_replay_links WHERE owner=? AND origin=?)", owner, e.Origin).Scan(&claimed); err != nil {
		return false, err
	}
	if claimed {
		return false, fmt.Errorf("%w: event origin is an established Spotify replay", portable.ErrConflict)
	}
	if e.Ingestion == "spotify_import" && e.ExternalKey != nil && spotifyhistory.ScopedOccurrence(e.Namespace, *e.ExternalKey) {
		token := (*e.ExternalKey)[65:97]
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM spotify_replay_links WHERE owner=? AND account=? AND occurrence=?)
			OR EXISTS(SELECT 1 FROM listens WHERE user_id=? AND replay_namespace=? AND ingestion='spotify_import'
				AND external_key IS NOT NULL AND substr(external_key,66,32)=?)`,
			owner, strings.TrimPrefix(e.Namespace, spotifyhistory.AccountPrefix), token, owner, e.Namespace, token).Scan(&claimed)
		if err != nil {
			return false, err
		}
		if claimed {
			return false, fmt.Errorf("%w: Spotify occurrence already belongs to another event", portable.ErrConflict)
		}
	}
	track, err := resolvePortableEntity(ctx, tx, portableEntities[2], e.Track)
	if err != nil {
		return false, err
	}
	// Do not use legacy keyless deduplication for independent portable identities.
	res, err := tx.ExecContext(ctx, `INSERT INTO listens(track_id,listened_at,user_id,client,source,provenance,ingestion,measured_ms,
		replay_namespace,external_key,portable_origin,portable_event,portable_recording_evidence,listened_at_nanos,spotify_timestamp_evidence) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		track, e.Second, owner, e.Client, e.Source, e.Provenance, e.Ingestion, e.MeasuredMS, e.Namespace, e.ExternalKey, e.Origin, e.ID, e.RecordingEvidence, e.Nanos, evidence)
	if err != nil || len(e.SpotifyReplayLinks) == 0 {
		return false, err
	}
	eventID, err = res.LastInsertId()
	if err != nil {
		return false, err
	}
	return false, restoreSpotifyReplayLinks(ctx, tx, owner, eventID, e)
}

func restoreSpotifyReplayLinks(ctx context.Context, tx *sql.Tx, owner int32, event int64, e portable.Event) error {
	account := strings.TrimPrefix(e.Namespace, spotifyhistory.AccountPrefix)
	for _, link := range e.SpotifyReplayLinks {
		if err := saveSpotifyReplayLink(ctx, tx, owner, account, event, link); err != nil {
			return err
		}
	}
	return nil
}

func resolvePortableEntity(ctx context.Context, tx *sql.Tx, e portableEntity, ref int64) (int64, error) {
	var cached sql.NullInt64
	var raw string
	var separate bool
	if err := tx.QueryRowContext(ctx, "SELECT local_id,CASE WHEN local_id IS NULL THEN body ELSE '' END,separate FROM temp.portable_catalog WHERE kind=? AND ref=?", e.kind, ref).Scan(&cached, &raw, &separate); err != nil {
		return 0, err
	}
	if cached.Valid {
		return cached.Int64, nil
	}
	var item portable.Catalog
	if err := json.Unmarshal([]byte(raw), &item); err != nil {
		return 0, err
	}
	if item.Album != 0 {
		id, err := resolvePortableEntity(ctx, tx, portableEntities[1], item.Album)
		if err != nil {
			return 0, err
		}
		item.Album = id
	}
	for i, credit := range item.Credits {
		id, err := resolvePortableEntity(ctx, tx, portableEntities[0], credit.Artist)
		if err != nil {
			return 0, err
		}
		item.Credits[i].Artist = id
	}
	slices.SortFunc(item.Credits, func(a, b portable.Credit) int { return cmp.Compare(a.Artist, b.Artist) })
	var id int64
	var err error
	if !separate {
		id, err = matchPortableEntity(ctx, tx, e, item)
		if err != nil {
			return 0, err
		}
	}
	if id == 0 {
		id, err = insertPortableEntity(ctx, tx, e, item)
		if err != nil {
			return 0, err
		}
	}
	_, err = tx.ExecContext(ctx, "UPDATE temp.portable_catalog SET local_id=? WHERE kind=? AND ref=?", id, e.kind, ref)
	return id, err
}

func matchPortableEntity(ctx context.Context, tx *sql.Tx, e portableEntity, item portable.Catalog) (int64, error) {
	query := e.projection()
	var args []any
	switch {
	case item.MBID != nil:
		query += "WHERE t.musicbrainz_id=?"
		args = append(args, *item.MBID)
	case len(item.Aliases) > 0:
		query += fmt.Sprintf("WHERE t.musicbrainz_id IS NULL AND t.id IN (SELECT %s FROM %s WHERE alias=?)", e.key, e.aliasTable)
		args = append(args, item.Aliases[0].Name)
	default:
		query += fmt.Sprintf("WHERE t.musicbrainz_id IS NULL AND NOT EXISTS (SELECT 1 FROM %s WHERE %s=t.id)", e.aliasTable, e.key)
	}
	// Distinct catalog records within this file stay distinct, even if their
	// descriptive fields coincide. A known MBID can never be duplicated.
	query += " AND NOT EXISTS (SELECT 1 FROM temp.portable_catalog m WHERE m.kind=? AND m.local_id=t.id)"
	args = append(args, e.kind)
	if e.kind == "track" && item.MBID == nil {
		query += " AND t.release_id=?"
		args = append(args, item.Album)
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var match int64
	var detailsConflict, checkIdentity bool
	for rows.Next() {
		candidate, err := e.scan(rows)
		if err != nil {
			return 0, err
		}
		sameCatalog := candidate.Album == item.Album && slices.EqualFunc(candidate.Aliases, item.Aliases, func(a, b portable.Alias) bool {
			// Source records where the alias came from. It does not change
			// the name, primary credit, or identity of the catalog entry.
			return a.Name == b.Name && a.Primary == b.Primary
		}) && slices.Equal(candidate.Credits, item.Credits)
		// An omitted catalog length decodes as zero. It carries no evidence
		// against a known destination length. Never reverse this rule, round a
		// difference or infer catalog length from event playback.
		keepLength := e.kind == "track" && item.Duration == 0 && candidate.Duration > 0
		if !sameCatalog || (candidate.Duration != item.Duration && !keepLength) || candidate.Various != item.Various {
			if item.MBID != nil {
				return 0, fmt.Errorf("%w: %s MusicBrainz ID has different catalog details", portable.ErrConflict, e.kind)
			}
			detailsConflict = detailsConflict || sameCatalog && len(item.Aliases) > 0
			continue
		}
		if match != 0 {
			return 0, fmt.Errorf("%w: multiple exact %s matches", portable.ErrConflict, e.kind)
		}
		match = candidate.Ref
		checkIdentity = keepLength && item.MBID == nil
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if match == 0 && detailsConflict {
		return 0, fmt.Errorf("%w: matching %s has different catalog details", portable.ErrConflict, e.kind)
	}
	if checkIdentity {
		// The exact, unique match above must also have meaningful identities.
		// Two empty alias/credit sets or an anonymous release are insufficient.
		var identified bool
		err := tx.QueryRowContext(ctx, `SELECT
			EXISTS (SELECT 1 FROM track_aliases WHERE track_id=?1 AND is_primary AND trim(alias)<>'')
			AND EXISTS (SELECT 1 FROM artist_tracks c JOIN artists a ON a.id=c.artist_id
				WHERE c.track_id=?1 AND c.is_primary AND (a.musicbrainz_id IS NOT NULL OR EXISTS
					(SELECT 1 FROM artist_aliases WHERE artist_id=a.id AND is_primary AND trim(alias)<>'')))
			AND EXISTS (SELECT 1 FROM releases r WHERE r.id=?2 AND (r.musicbrainz_id IS NOT NULL OR EXISTS
				(SELECT 1 FROM release_aliases WHERE release_id=r.id AND is_primary AND trim(alias)<>'')))`,
			match, item.Album).Scan(&identified)
		if err != nil {
			return 0, err
		}
		if !identified {
			return 0, fmt.Errorf("%w: insufficient track identity for unknown duration", portable.ErrConflict)
		}
	}
	return match, nil
}

func insertPortableEntity(ctx context.Context, tx *sql.Tx, e portableEntity, item portable.Catalog) (int64, error) {
	query, args := "INSERT INTO "+e.table+"(musicbrainz_id) VALUES(?)", []any{item.MBID}
	switch e.kind {
	case "album":
		query, args = "INSERT INTO releases(musicbrainz_id,various_artists) VALUES(?,?)", append(args, item.Various)
	case "track":
		query, args = "INSERT INTO tracks(musicbrainz_id,release_id,duration) VALUES(?,?,?)", append(args, item.Album, item.Duration)
	}
	// Conflict is most commonly a repeated MBID within the same file.
	res, err := tx.ExecContext(ctx, query+" ON CONFLICT(musicbrainz_id) DO NOTHING", args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n != 1 {
		return 0, fmt.Errorf("%w: repeated %s MusicBrainz ID", portable.ErrConflict, e.kind)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, a := range item.Aliases {
		if _, err = tx.ExecContext(ctx, "INSERT INTO "+e.aliasTable+"("+e.key+",alias,source,is_primary) VALUES(?,?,?,?)", id, a.Name, a.Source, a.Primary); err != nil {
			return 0, err
		}
	}
	for _, c := range item.Credits {
		if _, err = tx.ExecContext(ctx, "INSERT INTO "+e.links+"("+e.key+",artist_id,is_primary) VALUES(?,?,?)", id, c.Artist, c.Primary); err != nil {
			return 0, err
		}
	}
	return id, nil
}
