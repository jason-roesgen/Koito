package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/profile"
)

type wrappedCounts struct {
	plays, seconds int64
}

func (s *Sqlite) GetWrappedYear(ctx context.Context, period db.WrappedPeriod, rankBy string) (*db.WrappedYear, error) {
	return s.getWrappedYear(ctx, period, rankBy, nil, db.DurationEstimated)
}

func (s *Sqlite) GetScopedWrappedYear(ctx context.Context, opts db.WrappedGeneration) (*db.WrappedYear, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	return s.getWrappedYear(ctx, opts.Period, opts.RankBy, &opts.Scope, opts.DurationMode)
}

func (s *Sqlite) getWrappedYear(ctx context.Context, period db.WrappedPeriod, rankBy string, scope *db.AnalyticsScope, mode db.DurationMode) (*db.WrappedYear, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	report, err := readWrappedYear(ctx, tx, period, rankBy, scope, mode, nil)
	if err != nil {
		return nil, err
	}
	return report, tx.Commit()
}

func readWrappedYear(ctx context.Context, tx *sql.Tx, period db.WrappedPeriod, rankBy string, scope *db.AnalyticsScope, mode db.DurationMode, sourceTotals map[string]*db.DurationAccumulator) (*db.WrappedYear, error) {
	report := &db.WrappedYear{
		SchemaVersion: db.WrappedSchemaVersion, Period: period, Dataset: "recorded",
		DurationBasis: "catalog_duration_estimate", HistoryCoverage: "unknown", RankBy: rankBy,
	}
	history := newWrappedChartHistory(period.Year)
	identity := newWrappedIdentityBuilder()
	var musicalProfile *profile.Builder
	var err error
	if period.MetadataSource != "" {
		musicalProfile, err = newProfile(ctx, tx, db.ProfileOptions{
			Source: period.MetadataSource, Metric: rankBy, Credit: "fractional",
			Period: db.ProfilePeriod{Start: period.Start, End: minTime(period.EndExclusive, period.AsOf.Add(time.Second)), Timezone: period.Start.Location()},
		})
		if err != nil {
			return nil, err
		}
	}
	var durations *wrappedDurations
	if scope != nil {
		durations = &wrappedDurations{tracks: map[int32]*db.DurationAccumulator{}, releases: map[int32]int32{}, sources: sourceTotals}
		sources := scope.Sources()
		report.Sources = &sources
	}
	tracks, albums, err := scanWrappedListens(ctx, tx, report, &history, identity, musicalProfile, scope, durations)
	if err != nil {
		return nil, err
	}
	credits, err := loadWrappedArtistCredits(ctx, tx)
	if err != nil {
		return nil, err
	}
	if musicalProfile != nil {
		report.Profile, err = finishProfile(ctx, tx, musicalProfile, credits)
		if err != nil {
			return nil, err
		}
		report.AlbumScores, err = loadWrappedAlbumScores(ctx, tx, period.MetadataSource, tracks, albums)
		if err != nil {
			return nil, err
		}
	}
	artists := aggregateWrappedArtists(tracks, credits)
	report.Totals.UniqueTracks, report.Totals.UniqueArtists, report.Totals.UniqueAlbums = len(tracks), len(artists), len(albums)
	if durations == nil {
		report.Tracks = wrappedTopFive(tracks, rankBy)
		report.Artists = wrappedTopFive(artists, rankBy)
		report.Albums = wrappedTopFive(albums, rankBy)
	} else if err := durations.finish(report, credits, mode); err != nil {
		return nil, err
	}
	createWrappedSongDetails(report, history)
	if err := loadWrappedHighlights(ctx, tx, report, artists, credits, scope); err != nil {
		return nil, err
	}
	if err := identity.finish(ctx, tx, report, tracks, artists, credits); err != nil {
		return nil, err
	}
	if err := loadWrappedCharts(ctx, tx, report, history, credits); err != nil {
		return nil, err
	}
	for i, track := range report.Tracks {
		entity := report.HistoricalCharts.TrackCatalog[track.ID]
		report.Tracks[i].Name, report.Tracks[i].Image = entity.Name, entity.Image
	}
	for i, artist := range report.Artists {
		entity := report.HistoricalCharts.ArtistCatalog[artist.ID]
		report.Artists[i].Name, report.Artists[i].Image = entity.Name, entity.Image
	}
	if err := loadWrappedNames(ctx, tx, report.Albums, `
		SELECT COALESCE((SELECT MIN(alias) FROM release_aliases WHERE release_id = r.id AND is_primary = 1), 'Unknown album'), r.image
		FROM releases r WHERE r.id = ?`); err != nil {
		return nil, err
	}
	if durations != nil {
		methods := db.WrappedMethodologies(report)
		methods["wrapped_personal_scope"] = 1
		methods["listening_duration_evidence"] = 1
		report.Generation = &db.WrappedGenerationInfo{
			Scope: db.WrappedPersonalSourceScope, CutoffExclusive: period.CutoffExclusive(), DurationMode: mode,
			ChapterTimeBasis: report.DurationBasis, Methodologies: methods,
		}
	}
	return report, nil
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func scanWrappedListens(ctx context.Context, tx *sql.Tx, report *db.WrappedYear, history *wrappedChartHistory, identity *wrappedIdentityBuilder, musicalProfile *profile.Builder, scope *db.AnalyticsScope, durations *wrappedDurations) (map[int32]wrappedCounts, map[int32]wrappedCounts, error) {
	period, totals := report.Period, &report.Totals
	bookends := &report.Bookends
	end := period.CutoffExclusive().Unix()
	filter, args, err := evolutionEventFilter(scope, period.Start.Unix(), end)
	if err != nil {
		return nil, nil, err
	}
	query := `SELECT l.track_id, t.release_id, t.duration, l.listened_at`
	measuredEvidence := durations != nil
	sourceEvidence := measuredEvidence && durations.sources != nil
	if measuredEvidence {
		query += ", l.measured_ms"
	}
	if sourceEvidence {
		query += ", l.source"
	}
	rows, err := tx.QueryContext(ctx, query+` FROM listens l JOIN tracks t ON t.id = l.track_id WHERE `+filter, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	tracks, albums := map[int32]wrappedCounts{}, map[int32]wrappedCounts{}
	var days [367]bool
	var measured sql.NullInt64
	var source string
	var track, album int32
	var duration, at int64
	columns := []any{&track, &album, &duration, &at}
	if measuredEvidence {
		columns = append(columns, &measured)
	}
	if sourceEvidence {
		columns = append(columns, &source)
	}
	for rows.Next() {
		if err := rows.Scan(columns...); err != nil {
			return nil, nil, err
		}
		local := time.Unix(at, 0).In(period.Start.Location())
		if local.Year() != period.Year {
			continue
		}
		stamp := time.Unix(at, 0).UTC()
		if bookends.First == nil || stamp.Before(bookends.First.PlayedAt) ||
			(stamp.Equal(bookends.First.PlayedAt) && track < bookends.First.TrackID) {
			bookends.First = &db.WrappedTrackMoment{TrackID: track, PlayedAt: stamp}
		}
		if bookends.Last == nil || stamp.After(bookends.Last.PlayedAt) ||
			(stamp.Equal(bookends.Last.PlayedAt) && track < bookends.Last.TrackID) {
			bookends.Last = &db.WrappedTrackMoment{TrackID: track, PlayedAt: stamp}
		}
		seconds := max(duration, 0)
		if durations != nil {
			var playback *int64
			if measured.Valid {
				playback = &measured.Int64
			}
			if err := durations.add(track, album, local.Hour(), seconds, playback); err != nil {
				return nil, nil, err
			}
			if sourceEvidence {
				item := durations.sources[source]
				if item == nil {
					item = new(db.DurationAccumulator)
					durations.sources[source] = item
				}
				if err := item.Add(seconds, playback); err != nil {
					return nil, nil, err
				}
			}
		}
		history.add(local, track, seconds)
		identity.add(local, track, seconds)
		if musicalProfile != nil {
			musicalProfile.Add(track, local, seconds)
		}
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

func loadWrappedArtistCredits(ctx context.Context, tx *sql.Tx) (map[int32][]int32, error) {
	credits := map[int32][]int32{}
	rows, err := tx.QueryContext(ctx, "SELECT track_id, artist_id FROM artist_tracks")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var track, artist int32
		if err := rows.Scan(&track, &artist); err != nil {
			return nil, err
		}
		credits[track] = append(credits[track], artist)
	}
	return credits, rows.Err()
}

func aggregateWrappedArtists(tracks map[int32]wrappedCounts, credits map[int32][]int32) map[int32]wrappedCounts {
	artists := map[int32]wrappedCounts{}
	for track, counts := range tracks {
		for _, artist := range credits[track] {
			total := artists[artist]
			artists[artist] = wrappedCounts{total.plays + counts.plays, total.seconds + counts.seconds}
		}
	}
	return artists
}

func wrappedTopFive(counts map[int32]wrappedCounts, rankBy string) []db.WrappedRanking {
	rows := wrappedChartRows(counts, rankBy)
	top := make([]db.WrappedRanking, 0, min(len(rows), 5))
	for _, row := range rows[:min(len(rows), 5)] {
		top = append(top, db.WrappedRanking{ID: row.ID, Plays: row.Plays, EstimatedSeconds: row.EstimatedSeconds})
	}
	return top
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
