package sqlite

import (
	"cmp"
	"slices"

	"github.com/gabehf/koito/internal/db"
)

// The annual and hourly evidence accumulators use the same contracts as the
// dashboard. Album and artist evidence can be composed from disjoint tracks.
type wrappedDurations struct {
	hours    [24]db.DurationAccumulator
	tracks   map[int32]*db.DurationAccumulator
	releases map[int32]int32
	sources  map[string]*db.DurationAccumulator
}

func (d *wrappedDurations) add(track, release int32, hour int, seconds int64, measured *int64) error {
	item := d.tracks[track]
	if item == nil {
		item = new(db.DurationAccumulator)
		d.tracks[track] = item
		d.releases[track] = release
	}
	if err := item.Add(seconds, measured); err != nil {
		return err
	}
	return d.hours[hour].Add(seconds, measured)
}

func (d *wrappedDurations) finish(report *db.WrappedYear, credits map[int32][]int32, mode db.DurationMode) error {
	hours := new([24]db.DurationBreakdown)
	var total db.DurationAccumulator
	for hour := range d.hours {
		if err := total.Merge(&d.hours[hour]); err != nil {
			return err
		}
		hours[hour] = d.hours[hour].Breakdown()
		hours[hour].Select(mode)
	}
	breakdown := total.Breakdown()
	breakdown.Select(mode)
	report.Duration, report.HourlyDuration = &breakdown, hours

	albums, artists := map[int32]*db.DurationAccumulator{}, map[int32]*db.DurationAccumulator{}
	add := func(groups map[int32]*db.DurationAccumulator, id int32, item *db.DurationAccumulator) error {
		if groups[id] == nil {
			groups[id] = new(db.DurationAccumulator)
		}
		return groups[id].Merge(item)
	}
	for track, item := range d.tracks {
		if err := add(albums, d.releases[track], item); err != nil {
			return err
		}
		for _, artist := range credits[track] {
			if err := add(artists, artist, item); err != nil {
				return err
			}
		}
	}
	report.Tracks = wrappedDurationRankings(d.tracks, report.RankBy, mode)
	report.Artists = wrappedDurationRankings(artists, report.RankBy, mode)
	report.Albums = wrappedDurationRankings(albums, report.RankBy, mode)
	return nil
}

func wrappedDurationRankings(items map[int32]*db.DurationAccumulator, rankBy string, mode db.DurationMode) []db.WrappedRanking {
	timeRanking := rankBy == "time"
	rows := make([]analyticsRankCandidate, 0, len(items))
	for id, item := range items {
		row := analyticsRankCandidate{id: id, plays: item.Events()}
		if timeRanking {
			row.score = item.RankingMilliseconds(mode)
			if row.score == nil {
				continue
			}
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b analyticsRankCandidate) int {
		return cmp.Or(compareAnalyticsRank(b, a, rankBy), cmp.Compare(a.id, b.id))
	})
	rankings := make([]db.WrappedRanking, 0, min(len(rows), 5))
	for _, row := range rows[:min(len(rows), 5)] {
		item := items[row.id]
		duration := item.Breakdown()
		duration.Select(mode)
		rankings = append(rankings, db.WrappedRanking{
			ID: row.id, Plays: row.plays, EstimatedSeconds: item.EstimatedSeconds(), Duration: &duration,
		})
	}
	return rankings
}
