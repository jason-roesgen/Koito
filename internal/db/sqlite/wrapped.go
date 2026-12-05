package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type wrappedCounts struct {
	plays, seconds int64
}

func (s *Sqlite) GetWrappedYear(ctx context.Context, period db.WrappedPeriod, rankBy string) (*db.WrappedYear, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	report := &db.WrappedYear{
		SchemaVersion: db.WrappedSchemaVersion, Period: period, Dataset: "recorded",
		DurationBasis: "catalog_duration_estimate", HistoryCoverage: "unknown", RankBy: rankBy,
	}
	tracks, albums, err := scanWrappedListens(ctx, tx, period, &report.Totals)
	if err != nil {
		return nil, err
	}
	artists := map[int32]wrappedCounts{}
	if len(tracks) > 0 {
		artists, err = countWrappedArtists(ctx, tx, tracks)
		if err != nil {
			return nil, err
		}
	}
	report.Totals.UniqueTracks, report.Totals.UniqueArtists, report.Totals.UniqueAlbums = len(tracks), len(artists), len(albums)
	report.Tracks = wrappedTopFive(tracks, rankBy)
	report.Artists = wrappedTopFive(artists, rankBy)
	report.Albums = wrappedTopFive(albums, rankBy)

	if len(report.Tracks) > 0 {
		metadata := make([]*models.SimpleTrack, len(report.Tracks))
		for i, track := range report.Tracks {
			metadata[i] = &models.SimpleTrack{ID: track.ID}
		}
		if err := loadListeningTrackMetadata(ctx, tx, metadata); err != nil {
			return nil, err
		}
		for i, track := range metadata {
			report.Tracks[i].Name, report.Tracks[i].Image = track.Title, track.Image.Large
		}
	}
	if err := loadWrappedNames(ctx, tx, report.Artists, `
		SELECT COALESCE((SELECT MIN(alias) FROM artist_aliases WHERE artist_id = a.id AND is_primary = 1), 'Unknown artist'), a.image
		FROM artists a WHERE a.id = ?`); err != nil {
		return nil, err
	}
	if err := loadWrappedNames(ctx, tx, report.Albums, `
		SELECT COALESCE((SELECT MIN(alias) FROM release_aliases WHERE release_id = r.id AND is_primary = 1), 'Unknown album'), r.image
		FROM releases r WHERE r.id = ?`); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return report, nil
}

func scanWrappedListens(ctx context.Context, tx *sql.Tx, period db.WrappedPeriod, totals *db.WrappedTotals) (map[int32]wrappedCounts, map[int32]wrappedCounts, error) {
	end := min(period.EndExclusive.Unix(), period.AsOf.Unix()+1)
	rows, err := tx.QueryContext(ctx, `
		SELECT l.track_id, t.release_id, t.duration, l.listened_at
		FROM listens l JOIN tracks t ON t.id = l.track_id
		WHERE l.listened_at >= ? AND l.listened_at < ?`, period.Start.Unix(), end)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	tracks, albums := map[int32]wrappedCounts{}, map[int32]wrappedCounts{}
	var days [367]bool
	for rows.Next() {
		var track, album int32
		var duration, at int64
		if err := rows.Scan(&track, &album, &duration, &at); err != nil {
			return nil, nil, err
		}
		local := time.Unix(at, 0).In(period.Start.Location())
		if local.Year() != period.Year {
			continue
		}
		seconds := max(duration, 0)
		totals.Plays++
		totals.EstimatedSeconds += seconds
		if seconds > 0 {
			totals.PlaysWithKnownDuration++
		}
		if day := local.YearDay(); !days[day] {
			days[day] = true
			totals.ActiveDays++
		}
		trackTotal, albumTotal := tracks[track], albums[album]
		tracks[track] = wrappedCounts{trackTotal.plays + 1, trackTotal.seconds + seconds}
		albums[album] = wrappedCounts{albumTotal.plays + 1, albumTotal.seconds + seconds}
	}
	return tracks, albums, rows.Err()
}

func countWrappedArtists(ctx context.Context, tx *sql.Tx, tracks map[int32]wrappedCounts) (map[int32]wrappedCounts, error) {
	rows, err := tx.QueryContext(ctx, "SELECT track_id, artist_id FROM artist_tracks")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	artists := map[int32]wrappedCounts{}
	for rows.Next() {
		var track, artist int32
		if err := rows.Scan(&track, &artist); err != nil {
			return nil, err
		}
		if counts, ok := tracks[track]; ok {
			total := artists[artist]
			artists[artist] = wrappedCounts{total.plays + counts.plays, total.seconds + counts.seconds}
		}
	}
	return artists, rows.Err()
}

func wrappedTopFive(counts map[int32]wrappedCounts, rankBy string) []db.WrappedRanking {
	items := make([]db.WrappedRanking, 0, len(counts))
	for id, counts := range counts {
		if rankBy != "time" || counts.seconds > 0 {
			items = append(items, db.WrappedRanking{ID: id, Plays: counts.plays, EstimatedSeconds: counts.seconds})
		}
	}
	slices.SortFunc(items, func(a, b db.WrappedRanking) int {
		if rankBy == "time" {
			return cmp.Or(cmp.Compare(b.EstimatedSeconds, a.EstimatedSeconds), cmp.Compare(a.ID, b.ID))
		}
		return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.ID, b.ID))
	})
	return items[:min(len(items), 5)]
}

func loadWrappedNames(ctx context.Context, tx *sql.Tx, items []db.WrappedRanking, query string) error {
	for i := range items {
		var image sql.NullString
		if err := tx.QueryRowContext(ctx, query, items[i].ID).Scan(&items[i].Name, &image); err != nil {
			return err
		}
		items[i].Image = catalog.BuildImageList(parseNullableUUID(image)).Large
	}
	return nil
}
