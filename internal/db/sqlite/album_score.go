package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"slices"

	"github.com/gabehf/koito/internal/db"
)

type albumScoreLink struct {
	track   int32
	release int32
	song    string
}

func loadAlbumScores(ctx context.Context, tx *sql.Tx, source string, tracks, releases map[int32]wrappedCounts) (map[int32]db.AlbumScore, error) {
	scores := make(map[int32]db.AlbumScore)
	if len(tracks) == 0 || len(releases) == 0 {
		return scores, nil
	}
	keys := make([]int32, 0, len(releases))
	for id := range releases {
		keys = append(keys, id)
	}
	ids, err := json.Marshal(keys)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `
		WITH active_links AS (
			SELECT t.release_id, m.track_id, m.external_id, m.album_id
			FROM navidrome_track_metadata m JOIN tracks t ON t.id = m.track_id
			WHERE m.source = ? AND m.album_id IS NOT NULL
		), selected_editions AS (
			SELECT DISTINCT album_id FROM active_links WHERE release_id IN (SELECT value FROM json_each(?))
		)
		SELECT release_id, track_id, external_id, album_id FROM active_links
		WHERE album_id IN (SELECT album_id FROM selected_editions)
		ORDER BY track_id`, source, string(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byEdition := make(map[string][]albumScoreLink)
	editionByRelease := make(map[int32]string)
	conflicting := make(map[int32]bool)
	for rows.Next() {
		var link albumScoreLink
		var edition string
		if err := rows.Scan(&link.release, &link.track, &link.song, &edition); err != nil {
			return nil, err
		}
		if previous, ok := editionByRelease[link.release]; ok && previous != edition {
			conflicting[link.release] = true
		}
		editionByRelease[link.release] = edition
		byEdition[edition] = append(byEdition[edition], link)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	editions := make([]string, 0, len(byEdition))
	for edition, links := range byEdition {
		release := links[0].release
		if _, played := releases[release]; played && !conflicting[release] && !slices.ContainsFunc(links, func(link albumScoreLink) bool {
			return link.release != release
		}) {
			editions = append(editions, edition)
		}
	}
	if len(editions) == 0 {
		return scores, nil
	}
	editionIDs, err := json.Marshal(editions)
	if err != nil {
		return nil, err
	}
	metadata, err := tx.QueryContext(ctx, `
		SELECT external_id, metadata FROM navidrome_album_metadata
		WHERE source = ? AND external_id IN (SELECT value FROM json_each(?))`, source, string(editionIDs))
	if err != nil {
		return nil, err
	}
	defer metadata.Close()
	for metadata.Next() {
		var edition, document string
		if err := metadata.Scan(&edition, &document); err != nil {
			return nil, err
		}
		members := albumScoreMembers(document)
		links := byEdition[edition]
		release := links[0].release
		var counts []int64
		var matchedPlays int64
		for _, link := range links {
			plays := tracks[link.track].plays
			if plays > 0 && members[link.song] {
				counts = append(counts, plays)
				matchedPlays += plays
			}
		}
		if matchedPlays == releases[release].plays {
			if score, ok := db.CalculateAlbumScore(len(members), counts); ok {
				scores[release] = score
			}
		}
	}
	return scores, metadata.Err()
}

func albumScoreMembers(document string) map[string]bool {
	var edition struct {
		Verified bool `json:"tracklist_verified"`
		Declared int  `json:"declared_tracks"`
		Tracks   []struct {
			ID string `json:"id"`
		} `json:"tracks"`
	}
	if json.Unmarshal([]byte(document), &edition) != nil || !edition.Verified || edition.Declared == 0 || edition.Declared != len(edition.Tracks) {
		return nil
	}
	members := make(map[string]bool, edition.Declared)
	for _, track := range edition.Tracks {
		if track.ID == "" || members[track.ID] {
			return nil
		}
		members[track.ID] = true
	}
	return members
}

func (s *Sqlite) GetAlbumScore(ctx context.Context, albumID int32, source string, asOf int64) (*db.AlbumScore, error) {
	return s.albumScore(ctx, albumID, source, "l.listened_at <= ?", []any{asOf})
}

func (s *Sqlite) GetScopedAlbumScore(ctx context.Context, scope db.AnalyticsScope, albumID int32, source string, asOf int64) (*db.AlbumScore, error) {
	filter, args, err := analyticsEventFilter(scope, math.MinInt64, asOf)
	if err != nil {
		return nil, err
	}
	return s.albumScore(ctx, albumID, source, filter, args)
}

func (s *Sqlite) albumScore(ctx context.Context, albumID int32, source, filter string, args []any) (*db.AlbumScore, error) {
	var score *db.AlbumScore
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM releases WHERE id = ?)", albumID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, sql.ErrNoRows
	}
	if source != "" {
		tracks, total, err := albumScoreCounts(ctx, tx, albumID, filter, args)
		if err != nil {
			return nil, err
		}
		scores, err := loadAlbumScores(ctx, tx, source, tracks, map[int32]wrappedCounts{albumID: {plays: total}})
		if err != nil {
			return nil, err
		}
		if value, ok := scores[albumID]; ok {
			score = &value
		}
	}
	return score, tx.Commit()
}

func albumScoreCounts(ctx context.Context, tx *sql.Tx, albumID int32, filter string, args []any) (map[int32]wrappedCounts, int64, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT t.id, COUNT(*) FROM tracks t JOIN listens l ON l.track_id = t.id
		WHERE t.release_id = ? AND `+filter+`
		GROUP BY t.id`, append([]any{albumID}, args...)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	tracks := make(map[int32]wrappedCounts)
	var total int64
	for rows.Next() {
		var id int32
		var count int64
		if err := rows.Scan(&id, &count); err != nil {
			return nil, 0, err
		}
		tracks[id] = wrappedCounts{plays: count}
		total += count
	}
	return tracks, total, rows.Err()
}

func loadWrappedAlbumScores(ctx context.Context, tx *sql.Tx, source string, tracks, albums map[int32]wrappedCounts) (*db.WrappedAlbumScores, error) {
	scores, err := loadAlbumScores(ctx, tx, source, tracks, albums)
	if err != nil || len(scores) == 0 {
		return nil, err
	}
	top := make([]db.AlbumScoreEntry, 0, len(scores))
	for id, score := range scores {
		top = append(top, db.AlbumScoreEntry{AlbumID: id, AlbumScore: score})
	}
	slices.SortFunc(top, func(a, b db.AlbumScoreEntry) int {
		if order := cmp.Compare(b.Value, a.Value); order != 0 {
			return order
		}
		if order := cmp.Compare(b.Plays, a.Plays); order != 0 {
			return order
		}
		return cmp.Compare(a.AlbumID, b.AlbumID)
	})
	top = top[:min(5, len(top))]
	ids := make(map[int32]bool, len(top))
	for _, entry := range top {
		ids[entry.AlbumID] = true
	}
	catalog, err := loadWrappedChartCatalog(ctx, tx, ids, wrappedAlbumCatalogSQL)
	if err != nil {
		return nil, err
	}
	for i, entry := range top {
		entity := catalog[entry.AlbumID]
		top[i].Name, top[i].Image = entity.Name, entity.Image
	}
	return &db.WrappedAlbumScores{EligibleAlbums: len(scores), Top: top}, nil
}
