package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
)

// Dates are civil dates encoded at UTC midnight for calendar arithmetic only.
// Listen membership uses the report timezone and its actual offsets.
type wrappedChartBucket struct {
	start, end time.Time
	tracks     map[int32]wrappedCounts
}

type wrappedChartHistory struct {
	months, weeks []wrappedChartBucket
	weekOffset    int
}

func newWrappedChartHistory(year int) wrappedChartHistory {
	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(1, 0, 0)
	history := wrappedChartHistory{weekOffset: (int(start.Weekday()) + 6) % 7}
	for month := 0; month < 12; month++ {
		history.months = append(history.months, wrappedChartBucket{
			start.AddDate(0, month, 0), start.AddDate(0, month+1, 0), map[int32]wrappedCounts{},
		})
	}
	for day := start; day.Before(end); {
		next := day.AddDate(0, 0, 7-(int(day.Weekday())+6)%7)
		if end.Before(next) {
			next = end
		}
		history.weeks = append(history.weeks, wrappedChartBucket{day, next, map[int32]wrappedCounts{}})
		day = next
	}
	return history
}

func (h *wrappedChartHistory) add(local time.Time, track int32, seconds int64) {
	for _, bucket := range []*wrappedChartBucket{
		&h.months[local.Month()-1], &h.weeks[(local.YearDay()-1+h.weekOffset)/7],
	} {
		total := bucket.tracks[track]
		bucket.tracks[track] = wrappedCounts{total.plays + 1, total.seconds + seconds}
	}
}

func createWrappedSongDetails(report *db.WrappedYear, history wrappedChartHistory) {
	report.SongDetails = make(map[int32]*db.WrappedSongDetail, len(report.Tracks))
	for _, track := range report.Tracks {
		detail := &db.WrappedSongDetail{TrackID: track.ID, Awards: map[string]*db.WrappedSongAwards{
			db.CertificationPlays: {}, db.CertificationTime: {},
		}}
		for month, bucket := range history.months {
			counts := bucket.tracks[track.ID]
			detail.Months[month] = db.WrappedSongMonth{Month: month + 1, Plays: counts.plays, EstimatedSeconds: counts.seconds}
		}
		report.SongDetails[track.ID] = detail
	}
}

type wrappedChartTracker struct {
	highlights db.WrappedChartHighlights
	previous   map[int32]int
	leader     int32
	reign      db.WrappedChartReign
}

func newWrappedChartTracker() wrappedChartTracker {
	return wrappedChartTracker{highlights: db.WrappedChartHighlights{
		Peaks: map[int32]db.WrappedChartPeak{}, TopClimbs: []db.WrappedChartClimb{}, LeaderChanges: []db.WrappedChartLeadChange{},
	}}
}

func (tracker *wrappedChartTracker) add(start string, rows []db.WrappedChartEntry, featured map[int32]bool) {
	current := make(map[int32]int, len(rows))
	for i, entry := range rows {
		rank := i + 1
		current[entry.ID] = rank
		if rank <= db.WrappedChartSize || featured[entry.ID] {
			peak, exists := tracker.highlights.Peaks[entry.ID]
			if !exists || rank < peak.Rank {
				tracker.highlights.Peaks[entry.ID] = db.WrappedChartPeak{Rank: rank, PeriodStart: start}
			}
		}
		previous := tracker.previous[entry.ID]
		if rank > db.WrappedChartSize || previous <= rank {
			continue
		}
		climbs := append(tracker.highlights.TopClimbs, db.WrappedChartClimb{ID: entry.ID, FromRank: previous, ToRank: rank, PeriodStart: start})
		slices.SortFunc(climbs, func(a, b db.WrappedChartClimb) int {
			return cmp.Or(cmp.Compare(b.FromRank-b.ToRank, a.FromRank-a.ToRank),
				cmp.Compare(a.PeriodStart, b.PeriodStart), cmp.Compare(a.ToRank, b.ToRank), cmp.Compare(a.ID, b.ID))
		})
		tracker.highlights.TopClimbs = climbs[:min(len(climbs), 5)]
	}
	tracker.previous = current
	if len(rows) == 0 {
		tracker.leader = 0
		tracker.reign = db.WrappedChartReign{}
		return
	}
	leader := rows[0].ID
	if leader == tracker.leader {
		tracker.reign.Periods++
		tracker.reign.LastPeriodStart = start
	} else {
		if tracker.leader != 0 {
			tracker.highlights.LeaderChanges = append(tracker.highlights.LeaderChanges, db.WrappedChartLeadChange{
				PreviousID: tracker.leader, NewID: leader, PeriodStart: start,
			})
		}
		tracker.reign = db.WrappedChartReign{ID: leader, Periods: 1, FirstPeriodStart: start, LastPeriodStart: start}
	}
	tracker.leader = leader
	if best := tracker.highlights.LongestReign; best == nil || tracker.reign.Periods > best.Periods {
		reign := tracker.reign
		tracker.highlights.LongestReign = &reign
	}
}

func wrappedChartRows(counts map[int32]wrappedCounts, rankBy string) []db.WrappedChartEntry {
	rows := make([]db.WrappedChartEntry, 0, len(counts))
	for id, counts := range counts {
		if rankBy != "time" || counts.seconds > 0 {
			rows = append(rows, db.WrappedChartEntry{ID: id, Plays: counts.plays, EstimatedSeconds: counts.seconds})
		}
	}
	slices.SortFunc(rows, func(a, b db.WrappedChartEntry) int {
		return compareWrappedChartEntries(a, b, rankBy)
	})
	return rows
}

func compareWrappedChartEntries(a, b db.WrappedChartEntry, rankBy string) int {
	if rankBy == "time" {
		return cmp.Or(cmp.Compare(b.EstimatedSeconds, a.EstimatedSeconds), cmp.Compare(a.ID, b.ID))
	}
	return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.ID, b.ID))
}

func wrappedChartSeries(buckets []wrappedChartBucket, report *db.WrappedYear, credits map[int32][]int32, tracks, artists map[int32]bool) db.WrappedChartSeries {
	trackTracker, artistTracker := newWrappedChartTracker(), newWrappedChartTracker()
	featuredTracks, featuredArtists := wrappedFeaturedIDs(report.Tracks), wrappedFeaturedIDs(report.Artists)
	period := report.Period
	year, month, day := period.AsOf.In(period.Start.Location()).Date()
	asOfDate := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	frames := make([]db.WrappedChartPeriod, 0, len(buckets))
	for _, bucket := range buckets {
		if bucket.start.After(asOfDate) {
			break
		}
		start := bucket.start.Format(time.DateOnly)
		endYear, endMonth, endDay := bucket.end.Date()
		end := time.Date(endYear, endMonth, endDay, 0, 0, 0, 0, period.Start.Location())
		if report.Sources != nil {
			end = db.ChartBoundary(bucket.end, period.Start.Location())
		}
		trackRows := wrappedChartRows(bucket.tracks, report.RankBy)
		artistRows := wrappedChartRows(aggregateWrappedArtists(bucket.tracks, credits), report.RankBy)
		trackTracker.add(start, trackRows, featuredTracks)
		artistTracker.add(start, artistRows, featuredArtists)
		trackRows, artistRows = trackRows[:min(len(trackRows), db.WrappedChartSize)], artistRows[:min(len(artistRows), db.WrappedChartSize)]
		for _, row := range trackRows {
			tracks[row.ID] = true
		}
		for _, row := range artistRows {
			artists[row.ID] = true
		}
		frames = append(frames, db.WrappedChartPeriod{
			Start: start, EndExclusive: bucket.end.Format(time.DateOnly),
			Partial: period.AsOf.Add(time.Second).Before(end), Tracks: slices.Clone(trackRows), Artists: slices.Clone(artistRows),
		})
	}
	return db.WrappedChartSeries{Periods: frames, TrackHighlights: trackTracker.highlights, ArtistHighlights: artistTracker.highlights}
}

func wrappedFeaturedIDs(rows []db.WrappedRanking) map[int32]bool {
	ids := make(map[int32]bool, len(rows))
	for _, row := range rows {
		ids[row.ID] = true
	}
	return ids
}

func loadWrappedCharts(ctx context.Context, tx *sql.Tx, report *db.WrappedYear, history wrappedChartHistory, credits map[int32][]int32) error {
	tracks, artists := wrappedFeaturedIDs(report.Tracks), wrappedFeaturedIDs(report.Artists)
	for _, moment := range []*db.WrappedTrackMoment{report.Bookends.First, report.Bookends.Last} {
		if moment != nil {
			tracks[moment.TrackID] = true
		}
	}
	result := &report.HistoricalCharts
	result.Limit = db.WrappedChartSize
	result.Monthly = wrappedChartSeries(history.months, report, credits, tracks, artists)
	result.Weekly = wrappedChartSeries(history.weeks, report, credits, tracks, artists)
	var err error
	result.TrackCatalog, err = loadWrappedChartCatalog(ctx, tx, tracks, wrappedTrackCatalogSQL)
	if err != nil {
		return err
	}
	result.ArtistCatalog, err = loadWrappedChartCatalog(ctx, tx, artists, wrappedArtistCatalogSQL)
	return err
}

const wrappedTrackCatalogSQL = `
	SELECT t.id, COALESCE((SELECT MIN(alias) FROM track_aliases WHERE track_id = t.id AND is_primary = 1), 'Unknown track'), r.image
	FROM json_each(?) j JOIN tracks t ON t.id = j.value JOIN releases r ON r.id = t.release_id`

const wrappedArtistCatalogSQL = `
	SELECT a.id, COALESCE((SELECT MIN(alias) FROM artist_aliases WHERE artist_id = a.id AND is_primary = 1), 'Unknown artist'), a.image
	FROM json_each(?) j JOIN artists a ON a.id = j.value`

const wrappedAlbumCatalogSQL = `
	SELECT r.id, COALESCE((SELECT MIN(alias) FROM release_aliases WHERE release_id = r.id AND is_primary = 1), 'Unknown album'), r.image
	FROM json_each(?) j JOIN releases r ON r.id = j.value`

func loadWrappedChartCatalog(ctx context.Context, tx *sql.Tx, ids map[int32]bool, query string) (map[int32]db.WrappedChartEntity, error) {
	result := make(map[int32]db.WrappedChartEntity, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	keys := make([]int32, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	value, err := json.Marshal(keys)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, query, string(value))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int32
		var name string
		var image sql.NullString
		if err := rows.Scan(&id, &name, &image); err != nil {
			return nil, err
		}
		result[id] = db.WrappedChartEntity{Name: name, Image: catalog.BuildImageList(parseNullableUUID(image)).Large}
	}
	return result, rows.Err()
}
