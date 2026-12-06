package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/gabehf/koito/internal/db"
)

func readMetadataIdentities(ctx context.Context, tx *sql.Tx) ([]db.MetadataIdentity, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT t.id, COALESCE(t.musicbrainz_id, ''), COALESCE(r.musicbrainz_id, ''), t.duration,
		  COALESCE((SELECT CASE WHEN COUNT(*)=1 THEN MIN(alias) END FROM track_aliases WHERE track_id=t.id AND is_primary=1),''),
		  COALESCE((SELECT CASE WHEN COUNT(*)=1 THEN MIN(alias) END FROM release_aliases WHERE release_id=r.id AND is_primary=1),''),
		  COALESCE((SELECT CASE WHEN COUNT(*)=1 THEN MIN(a.alias) END
		    FROM artist_tracks c JOIN artist_aliases a ON a.artist_id=c.artist_id AND a.is_primary=1
		    WHERE c.track_id=t.id AND (SELECT COUNT(*) FROM artist_tracks WHERE track_id=t.id)=1),'')
		FROM tracks t JOIN releases r ON r.id=t.release_id ORDER BY t.id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tracks []db.MetadataIdentity
	for rows.Next() {
		var t db.MetadataIdentity
		if err := rows.Scan(&t.ID, &t.RecordingMBID, &t.ReleaseMBID, &t.Duration, &t.Title, &t.Album, &t.Artist); err != nil {
			return nil, err
		}
		tracks = append(tracks, t)
	}
	return tracks, rows.Err()
}

func (s *Sqlite) LoadMetadataCatalog(ctx context.Context, source string) (db.MetadataCatalog, error) {
	catalog := db.MetadataCatalog{Weights: map[int64]db.MetadataWeight{}, Previous: map[string]db.MetadataLink{}}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return catalog, err
	}
	defer tx.Rollback()
	catalog.Tracks, err = readMetadataIdentities(ctx, tx)
	if err != nil {
		return catalog, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT track_id, COUNT(*) FROM listens GROUP BY track_id")
	if err != nil {
		return catalog, err
	}
	for rows.Next() {
		var id, plays int64
		if err := rows.Scan(&id, &plays); err != nil {
			rows.Close()
			return catalog, err
		}
		catalog.Weights[id] = db.MetadataWeight{Plays: plays}
	}
	if err := rows.Err(); err != nil {
		return catalog, err
	}
	for _, track := range catalog.Tracks {
		weight := catalog.Weights[track.ID]
		weight.Seconds = weight.Plays * max(track.Duration, 0)
		if weight.Plays > 0 {
			catalog.Weights[track.ID] = weight
		}
	}
	rows, err = tx.QueryContext(ctx, "SELECT track_id, external_id, method, metadata FROM navidrome_track_metadata WHERE source=?", source)
	if err != nil {
		return catalog, err
	}
	defer rows.Close()
	for rows.Next() {
		var link db.MetadataLink
		if err := rows.Scan(&link.TrackID, &link.ExternalID, &link.Method, &link.JSON); err != nil {
			return catalog, err
		}
		catalog.Previous[link.ExternalID] = link
	}
	return catalog, rows.Err()
}

func (s *Sqlite) GetMetadataReport(ctx context.Context, source string) (string, error) {
	var report string
	err := s.db.QueryRowContext(ctx, "SELECT report FROM navidrome_metadata_sync WHERE source=?", source).Scan(&report)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return report, err
}

func (s *Sqlite) SaveMetadataSnapshot(ctx context.Context, snap db.MetadataSnapshot) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := readMetadataIdentities(ctx, tx)
	if err != nil {
		return err
	}
	if !slices.Equal(current, snap.Catalog) {
		return db.ErrMetadataCatalogChanged
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO navidrome_metadata_sync VALUES (?, ?, ?)
		ON CONFLICT(source) DO UPDATE SET observed_at=excluded.observed_at, report=excluded.report`,
		snap.Source, snap.ObservedAt, snap.Report)
	if err != nil {
		return err
	}

	// Remove obsolete links before upserting so the unique external ID cannot collide.
	keepTracks := make(map[int64]string, len(snap.Tracks))
	for _, row := range snap.Tracks {
		keepTracks[row.TrackID] = row.ExternalID
	}
	rows, err := tx.QueryContext(ctx, "SELECT track_id, external_id FROM navidrome_track_metadata WHERE source=?", snap.Source)
	if err != nil {
		return err
	}
	var dropTracks []int64
	for rows.Next() {
		var id int64
		var external string
		if err := rows.Scan(&id, &external); err != nil {
			rows.Close()
			return err
		}
		if keepTracks[id] != external {
			dropTracks = append(dropTracks, id)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range dropTracks {
		if _, err := tx.ExecContext(ctx, "DELETE FROM navidrome_track_metadata WHERE source=? AND track_id=?", snap.Source, id); err != nil {
			return err
		}
	}

	albumStmt, err := tx.PrepareContext(ctx, `INSERT INTO navidrome_album_metadata VALUES (?, ?, ?, ?)
		ON CONFLICT(source, external_id) DO UPDATE SET metadata=excluded.metadata, updated_at=excluded.updated_at
		WHERE metadata<>excluded.metadata`)
	if err != nil {
		return err
	}
	defer albumStmt.Close()
	keepAlbums := make(map[string]bool, len(snap.Albums))
	for _, album := range snap.Albums {
		keepAlbums[album.ExternalID] = true
		if _, err := albumStmt.ExecContext(ctx, snap.Source, album.ExternalID, album.JSON, snap.ObservedAt); err != nil {
			return err
		}
	}
	linkStmt, err := tx.PrepareContext(ctx, `INSERT INTO navidrome_track_metadata VALUES (?, ?, ?, NULLIF(?, ''), ?, ?, ?)
		ON CONFLICT(source, track_id) DO UPDATE SET album_id=excluded.album_id, method=excluded.method,
		metadata=excluded.metadata, updated_at=excluded.updated_at
		WHERE album_id IS NOT excluded.album_id OR method<>excluded.method OR metadata<>excluded.metadata`)
	if err != nil {
		return err
	}
	defer linkStmt.Close()
	for _, row := range snap.Tracks {
		if _, err := linkStmt.ExecContext(ctx, snap.Source, row.TrackID, row.ExternalID, row.AlbumID, row.Method, row.JSON, snap.ObservedAt); err != nil {
			return err
		}
	}
	rows, err = tx.QueryContext(ctx, "SELECT external_id FROM navidrome_album_metadata WHERE source=?", snap.Source)
	if err != nil {
		return err
	}
	var dropAlbums []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		if !keepAlbums[id] {
			dropAlbums = append(dropAlbums, id)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range dropAlbums {
		if _, err := tx.ExecContext(ctx, "DELETE FROM navidrome_album_metadata WHERE source=? AND external_id=?", snap.Source, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
