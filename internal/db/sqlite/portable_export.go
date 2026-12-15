package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"

	"github.com/gabehf/koito/internal/portable"
)

// The kind is always one of these static projections. Their ordering also makes
// catalog definitions deterministic and available before their event references.
type portableEntity struct {
	kind, table, aliasTable, key, links string
}

var portableEntities = []portableEntity{
	{"artist", "artists", "artist_aliases", "artist_id", ""},
	{"album", "releases", "release_aliases", "release_id", "artist_releases"},
	{"track", "tracks", "track_aliases", "track_id", "artist_tracks"},
}

const portableTrackSet = `WITH owned_tracks AS (
	SELECT DISTINCT track_id FROM listens WHERE user_id=?
), owned_albums AS (
	SELECT DISTINCT release_id FROM tracks JOIN owned_tracks ON track_id=id
), owned_artists AS (
	SELECT artist_id FROM artist_tracks JOIN owned_tracks USING(track_id)
	UNION SELECT artist_id FROM artist_releases JOIN owned_albums USING(release_id)
) `

func (e portableEntity) projection() string {
	credits, properties := "'[]'", "0,0,0"
	if e.links != "" {
		credits = fmt.Sprintf(`(SELECT json_group_array(json_object('artist',CAST(artist_id AS TEXT),'primary',json(iif(is_primary<>0,'true','false'))) ORDER BY artist_id)
			FROM %s WHERE %s=t.id)`, e.links, e.key)
	}
	switch e.kind {
	case "album":
		properties = "0,t.various_artists,0"
	case "track":
		properties = "t.release_id,0,t.duration"
	}
	return fmt.Sprintf(`SELECT t.id,t.musicbrainz_id,(SELECT json_group_array(json_object('name',alias,'source',source,'primary',json(iif(is_primary<>0,'true','false'))) ORDER BY alias)
		FROM %s WHERE %s=t.id),%s,%s FROM %s t `, e.aliasTable, e.key, credits, properties, e.table)
}

type portableScanner interface{ Scan(...any) error }

func (e portableEntity) scan(row portableScanner) (portable.Catalog, error) {
	item := portable.Catalog{Kind: e.kind}
	var aliases, credits string
	var various int
	err := row.Scan(&item.Ref, &item.MBID, &aliases, &credits, &item.Album, &various, &item.Duration)
	item.Various = various != 0
	if err == nil {
		err = json.Unmarshal([]byte(aliases), &item.Aliases)
	}
	if err == nil {
		err = json.Unmarshal([]byte(credits), &item.Credits)
	}
	return item, err
}

func (s *Sqlite) ExportPortableHistory(ctx context.Context, owner int32, out io.Writer) error {
	return s.ExportPortableHistoryVersion(ctx, owner, out, portable.Version2)
}

func (s *Sqlite) ExportPortableHistoryVersion(ctx context.Context, owner int32, out io.Writer, version int) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if version < portable.Version4 {
		var hasEvidence bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM listens WHERE user_id=? AND spotify_timestamp_evidence IS NOT NULL)
			OR EXISTS(SELECT 1 FROM spotify_replay_links WHERE owner=?)`, owner, owner).Scan(&hasEvidence); err != nil {
			return err
		}
		if hasEvidence {
			return portable.ErrTimestampEvidence
		}
	}
	writer, err := portable.NewEncoderVersion(out, version)
	if err != nil {
		return err
	}
	for _, e := range portableEntities {
		owned := map[string]string{"artist": "owned_artists", "album": "owned_albums", "track": "owned_tracks"}[e.kind]
		column := map[string]string{"artist": "artist_id", "album": "release_id", "track": "track_id"}[e.kind]
		if err = exportPortableCatalog(ctx, tx, writer, e, owned, column, owner); err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT portable_origin,portable_event,track_id,listened_at,client,source,provenance,ingestion,replay_namespace,external_key,measured_ms,portable_recording_evidence,listened_at_nanos,spotify_timestamp_evidence,
		(SELECT json_group_array(json_object('occurrence',r.occurrence,'origin',r.origin) ORDER BY r.occurrence) FROM spotify_replay_links r WHERE r.event=listens.event_id AND r.owner=listens.user_id)
	  FROM listens WHERE user_id=? ORDER BY listened_at,coalesce(listened_at_nanos,0),track_id,event_id`, owner)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		item := portable.Event{Kind: "event"}
		var evidence sql.NullString
		var links string
		if err = rows.Scan(&item.Origin, &item.ID, &item.Track, &item.Second, &item.Client, &item.Source, &item.Provenance, &item.Ingestion, &item.Namespace, &item.ExternalKey, &item.MeasuredMS, &item.RecordingEvidence, &item.Nanos, &evidence, &links); err != nil {
			return err
		}
		if item.RecordingEvidence == nil || !portable.ValidOrigin(item.Origin) || !portable.ValidOrigin(*item.RecordingEvidence) || item.ID <= 0 {
			return fmt.Errorf("invalid stored portable event identity")
		}
		if links != "[]" {
			if err = json.Unmarshal([]byte(links), &item.SpotifyReplayLinks); err != nil {
				return err
			}
		}
		if evidence.Valid {
			if err := json.Unmarshal([]byte(evidence.String), &item.SpotifyTimestamp); err != nil || item.SpotifyTimestamp == nil {
				return portable.ErrInvalid
			}
		}
		if err = writer.Write(item); err != nil {
			return err
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return writer.Close()
}

func exportPortableCatalog(ctx context.Context, tx *sql.Tx, writer *portable.Encoder, e portableEntity, owned, column string, owner int32) error {
	rows, err := tx.QueryContext(ctx, portableTrackSet+e.projection()+" JOIN "+owned+" ON "+column+"=t.id ORDER BY t.id", owner)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		item, err := e.scan(rows)
		if err != nil {
			return err
		}
		if err = writer.Write(item); err != nil {
			return err
		}
	}
	return rows.Err()
}
