package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"math/big"
	"sort"
	"strings"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

var analyticsRankKinds = []string{"tracks", "albums", "artists"}

type analyticsRankCandidate struct {
	id                                    int32
	plays, measured, estimates, fallbacks int64
	estimatedSeconds, fallbackSeconds     int64
	lo, mid, hi                           int64
	score                                 *big.Int
}

func (r analyticsRankCandidate) measuredMS() *big.Int {
	return exactMeasuredMS(r.lo, r.mid, r.hi)
}

func (r analyticsRankCandidate) durationScore(mode db.DurationMode) *big.Int {
	switch mode {
	case db.DurationMeasured:
		if r.measured > 0 {
			return r.measuredMS()
		}
	case db.DurationHybrid:
		if r.measured > 0 || r.fallbacks > 0 {
			fallback := new(big.Int).Mul(big.NewInt(r.fallbackSeconds), big.NewInt(1000))
			return fallback.Add(fallback, r.measuredMS())
		}
	case db.DurationEstimated:
		if r.estimates > 0 {
			return new(big.Int).Mul(big.NewInt(r.estimatedSeconds), big.NewInt(1000))
		}
	}
	return nil
}

func (s *Sqlite) GetAnalyticsRankings(ctx context.Context, scope db.AnalyticsScope, opts db.AnalyticsRankingOptions) (db.AnalyticsRankings, error) {
	result := db.AnalyticsRankings{
		Sources: scope.Sources(), RankBy: opts.RankBy, Duration: opts.Duration,
		Rankings: make(map[string]db.PaginatedResponse[db.RankedItem[db.AnalyticsRankingItem]]),
	}
	kinds := analyticsRankKinds
	if opts.Kind != "" {
		switch opts.Kind {
		case "tracks", "albums", "artists":
			kinds = []string{opts.Kind}
		case "tracks,albums":
			kinds = []string{"tracks", "albums"}
		default:
			return result, errors.New("invalid analytics ranking kind")
		}
	}
	if (opts.RankBy != "plays" && opts.RankBy != "time") || !opts.Duration.Valid() {
		return result, errors.New("invalid analytics ranking metric")
	}
	from, to := db.TimeframeToTimeRange(opts.Timeframe)
	result.From, result.To = from.Unix(), to.Unix()
	filter, args, err := analyticsEventFilter(scope, from.Unix(), to.Unix())
	if err != nil {
		return result, err
	}

	items, err := s.readAnalyticsRankingCounts(ctx, kinds, filter, args)
	if err != nil {
		return result, err
	}
	limit := max(1, min(100, opts.Limit))
	for _, kind := range kinds {
		all := items[kind]
		if opts.RankBy == "time" {
			for i := range all {
				all[i].score = all[i].durationScore(opts.Duration)
			}
		}
		sort.Slice(all, func(i, j int) bool {
			order := compareAnalyticsRank(all[i], all[j], opts.RankBy)
			if order == 0 {
				return all[i].id < all[j].id
			}
			return order > 0
		})
		page := max(1, min(opts.Page, (len(all)+limit-1)/limit))
		start := (page - 1) * limit
		end := min(start+limit, len(all))
		selected := make([]db.RankedItem[db.AnalyticsRankingItem], 0, end-start)
		var rank int64
		for i := 0; i < end; i++ {
			if i == 0 || compareAnalyticsRank(all[i-1], all[i], opts.RankBy) != 0 {
				rank = int64(i + 1)
			}
			if i < start {
				continue
			}
			raw := all[i]
			d := db.NewDurationBreakdown(raw.plays, raw.measured, raw.estimates, raw.fallbacks, raw.estimatedSeconds, raw.fallbackSeconds, raw.measuredMS())
			d.Select(opts.Duration)
			item := db.AnalyticsRankingItem{ID: raw.id, Plays: raw.plays, EstimatedSeconds: raw.estimatedSeconds, Duration: d}
			if err := s.hydrateAnalyticsRanking(ctx, kind, &item); err != nil {
				return result, err
			}
			selected = append(selected, db.RankedItem[db.AnalyticsRankingItem]{Item: item, Rank: rank})
		}
		result.Rankings[kind] = db.PaginatedResponse[db.RankedItem[db.AnalyticsRankingItem]]{
			Items: selected, TotalCount: int64(len(all)), CurrentPage: int32(page), ItemsPerPage: int32(limit), HasNextPage: end < len(all),
		}
	}
	return result, nil
}

// All three dimensions share the event scan. Expand track credits after
// grouping, using the catalog's unique track/artist relationships.
func (s *Sqlite) readAnalyticsRankingCounts(ctx context.Context, kinds []string, filter string, args []any) (map[string][]analyticsRankCandidate, error) {
	projections := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		switch kind {
		case "tracks":
			projections = append(projections, `SELECT 'tracks' AS kind,track_id AS id,d.* FROM track_duration d`)
		case "albums":
			projections = append(projections, `SELECT 'albums',release_id,d.* FROM track_duration d`)
		case "artists":
			projections = append(projections, `SELECT 'artists',a.artist_id,d.* FROM track_duration d JOIN artist_tracks a ON a.track_id=d.track_id`)
		}
	}
	rows, err := s.db.QueryContext(ctx, scopedTrackDurations(filter)+`,
		track_duration AS MATERIALIZED (
			SELECT st.*, t.release_id,
				CASE WHEN t.duration>0 THEN st.plays ELSE 0 END AS estimates,
				CASE WHEN t.duration>0 THEN st.plays-st.measured ELSE 0 END AS fallbacks,
				CASE WHEN t.duration>0 THEN st.plays*t.duration ELSE 0 END AS estimate_seconds,
				CASE WHEN t.duration>0 THEN (st.plays-st.measured)*t.duration ELSE 0 END AS fallback_seconds
			FROM selected_tracks st JOIN tracks t ON t.id=st.track_id
		), attributions(kind,id,track_id,plays,measured,measured_lo,measured_mid,measured_hi,release_id,estimates,fallbacks,estimate_seconds,fallback_seconds) AS (`+
		strings.Join(projections, " UNION ALL ")+`)
		SELECT kind,id,SUM(plays),SUM(measured),SUM(estimates),SUM(fallbacks),
		       SUM(estimate_seconds),SUM(fallback_seconds),
		       COALESCE(SUM(measured_lo),0),COALESCE(SUM(measured_mid),0),COALESCE(SUM(measured_hi),0)
		FROM attributions GROUP BY kind,id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make(map[string][]analyticsRankCandidate)
	for rows.Next() {
		var kind string
		var item analyticsRankCandidate
		if err := rows.Scan(&kind, &item.id, &item.plays, &item.measured, &item.estimates, &item.fallbacks, &item.estimatedSeconds, &item.fallbackSeconds, &item.lo, &item.mid, &item.hi); err != nil {
			return nil, err
		}
		items[kind] = append(items[kind], item)
	}
	return items, rows.Err()
}

func compareAnalyticsRank(a, b analyticsRankCandidate, metric string) int {
	if metric == "plays" {
		return cmp.Compare(a.plays, b.plays)
	}
	switch {
	case a.score == nil && b.score == nil:
		return 0
	case a.score == nil:
		return -1
	case b.score == nil:
		return 1
	default:
		return a.score.Cmp(b.score)
	}
}

func (s *Sqlite) hydrateAnalyticsRanking(ctx context.Context, kind string, item *db.AnalyticsRankingItem) error {
	var image sql.NullString
	var err error
	switch kind {
	case "tracks":
		err = s.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT alias FROM track_aliases WHERE track_id=t.id AND is_primary=1 ORDER BY alias LIMIT 1),''),
			r.image FROM tracks t JOIN releases r ON r.id=t.release_id WHERE t.id=?`, item.ID).Scan(&item.Title, &image)
		if err == nil {
			item.Artists, err = s.artistsForTrack(ctx, item.ID)
		}
	case "albums":
		err = s.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT alias FROM release_aliases WHERE release_id=r.id AND is_primary=1 ORDER BY alias LIMIT 1),''),
			r.image,r.various_artists FROM releases r WHERE r.id=?`, item.ID).Scan(&item.Title, &image, &item.VariousArtists)
		if err == nil {
			item.Artists, err = s.artistsForRelease(ctx, item.ID)
		}
	case "artists":
		err = s.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT alias FROM artist_aliases WHERE artist_id=a.id AND is_primary=1 ORDER BY alias LIMIT 1),''),
			a.image FROM artists a WHERE a.id=?`, item.ID).Scan(&item.Name, &image)
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	} // Concurrent catalog deletion still leaves a consistent ranking snapshot.
	item.Image = catalog.BuildImageList(parseNullableUUID(image))
	if item.Artists == nil {
		item.Artists = []models.SimpleArtist{}
	}
	if kind == "artists" && item.Name == "" {
		item.Name = "Unknown artist"
	}
	if kind != "artists" && item.Title == "" {
		item.Title = "Untitled"
	}
	return err
}
