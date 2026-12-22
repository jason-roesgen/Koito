package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/navidrome"
	"github.com/gabehf/koito/internal/profile"
)

func newProfile(ctx context.Context, tx *sql.Tx, opts db.ProfileOptions) (*profile.Builder, error) {
	tags := map[int32]profile.Tags{}
	if opts.Source == "" {
		return profile.New(opts, tags, false), nil
	}
	var available bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM navidrome_metadata_sync WHERE source=?)", opts.Source).Scan(&available)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT t.track_id,t.metadata,COALESCE(json_extract(a.metadata,'$.release_date'),''),
		       COALESCE(json_extract(a.metadata,'$.original_release_date'),'')
		FROM navidrome_track_metadata t LEFT JOIN navidrome_album_metadata a
		ON t.source=a.source AND t.album_id=a.external_id WHERE t.source=?`, opts.Source)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int32
		var songRaw string
		var album navidrome.AlbumMetadata
		if err := rows.Scan(&id, &songRaw, &album.ReleaseDate, &album.OriginalReleaseDate); err != nil {
			return nil, err
		}
		var song navidrome.TrackMetadata
		if err := json.Unmarshal([]byte(songRaw), &song); err != nil {
			return nil, err
		}
		tags[id] = profile.CatalogTags(song, album)
	}
	return profile.New(opts, tags, available), rows.Err()
}

func finishProfile(ctx context.Context, tx *sql.Tx, b *profile.Builder, credits map[int32][]int32) (*db.MusicalProfile, error) {
	result, selected := b.Finish()
	if len(selected) > 0 {
		if credits == nil {
			var err error
			credits, err = loadWrappedArtistCredits(ctx, tx)
			if err != nil {
				return nil, err
			}
		}
		tracks := make(map[int32]wrappedCounts, len(selected))
		for id, w := range selected {
			tracks[id] = wrappedCounts{int64(w.Plays), int64(w.Seconds)}
		}
		result.Tracks = wrappedTopFive(tracks, result.Metric)
		result.Artists = wrappedTopFive(aggregateWrappedArtists(tracks, credits), result.Metric)
	}
	trackIDs, artistIDs := map[int32]bool{}, map[int32]bool{}
	for _, dimension := range result.Dimensions {
		for _, category := range dimension.Categories {
			if category.TrackID != 0 {
				trackIDs[category.TrackID] = true
			}
		}
	}
	for _, t := range result.Tracks {
		trackIDs[t.ID] = true
	}
	for _, a := range result.Artists {
		artistIDs[a.ID] = true
	}
	var err error
	result.Catalog, err = loadWrappedChartCatalog(ctx, tx, trackIDs, wrappedTrackCatalogSQL)
	if err != nil {
		return nil, err
	}
	artists, err := loadWrappedChartCatalog(ctx, tx, artistIDs, wrappedArtistCatalogSQL)
	if err != nil {
		return nil, err
	}
	for i, t := range result.Tracks {
		entity := result.Catalog[t.ID]
		result.Tracks[i].Name, result.Tracks[i].Image = entity.Name, entity.Image
	}
	for i, a := range result.Artists {
		entity := artists[a.ID]
		result.Artists[i].Name, result.Artists[i].Image = entity.Name, entity.Image
	}
	return result, nil
}

func (s *Sqlite) GetMusicalProfile(ctx context.Context, opts db.ProfileOptions) (*db.MusicalProfile, error) {
	filter := "l.listened_at < ?"
	args := []any{opts.Period.End.Unix()}
	if !opts.Period.Start.IsZero() {
		filter += " AND l.listened_at >= ?"
		args = append(args, opts.Period.Start.Unix())
	}
	return s.musicalProfile(ctx, opts, filter, args)
}

func (s *Sqlite) GetScopedMusicalProfile(ctx context.Context, scope db.AnalyticsScope, opts db.ProfileOptions) (*db.MusicalProfile, error) {
	start := int64(math.MinInt64)
	if !opts.Period.Start.IsZero() {
		start = opts.Period.Start.Unix()
	}
	filter, args, err := analyticsEventFilter(scope, start, opts.Period.End.Unix()-1)
	if err != nil {
		return nil, err
	}
	return s.musicalProfile(ctx, opts, filter, args)
}

func (s *Sqlite) musicalProfile(ctx context.Context, opts db.ProfileOptions, filter string, args []any) (*db.MusicalProfile, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	builder, err := newProfile(ctx, tx, opts)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT l.track_id,t.duration,l.listened_at FROM listens l
		JOIN tracks t ON t.id=l.track_id WHERE `+filter, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var track int32
		var duration, at int64
		if err := rows.Scan(&track, &duration, &at); err != nil {
			return nil, err
		}
		builder.Add(track, time.Unix(at, 0).In(opts.Period.Timezone), duration)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return finishProfile(ctx, tx, builder, nil)
}
