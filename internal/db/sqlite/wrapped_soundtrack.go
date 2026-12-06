package sqlite

import (
	"context"

	"github.com/gabehf/koito/internal/db"
)

func (s *Sqlite) GetWrappedRecording(ctx context.Context, id int32) (db.WrappedRecording, error) {
	var recording db.WrappedRecording
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(t.musicbrainz_id, ''), t.duration,
			COALESCE((SELECT MIN(alias) FROM track_aliases WHERE track_id = t.id AND is_primary = 1), ''),
			COALESCE((SELECT MIN(alias) FROM release_aliases WHERE release_id = t.release_id AND is_primary = 1), ''),
			COALESCE((SELECT CASE WHEN COUNT(DISTINCT credits.artist_id) = 1 THEN MIN(names.alias) END
				FROM artist_tracks credits LEFT JOIN artist_aliases names
				ON names.artist_id = credits.artist_id AND names.is_primary = 1
				WHERE credits.track_id = t.id), '')
		FROM tracks t WHERE t.id = ? AND EXISTS (SELECT 1 FROM listens WHERE track_id = t.id)
	`, id).Scan(&recording.MusicBrainzID, &recording.Duration, &recording.Title, &recording.Album, &recording.Artist)
	return recording, err
}
