package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/gabehf/koito/internal/db"
)

type wrappedIdentityBuilder struct {
	days      [367]wrappedCounts
	trackDays map[int32]map[int]int64
	parts     [4]map[int32]wrappedCounts
	hours     [24]int64
}

func newWrappedIdentityBuilder() *wrappedIdentityBuilder {
	b := &wrappedIdentityBuilder{trackDays: map[int32]map[int]int64{}}
	for i := range b.parts {
		b.parts[i] = map[int32]wrappedCounts{}
	}
	return b
}

func (b *wrappedIdentityBuilder) add(at time.Time, track int32, seconds int64) {
	day, hour := at.YearDay(), at.Hour()
	b.days[day].plays++
	b.days[day].seconds += seconds
	b.hours[hour]++
	if b.trackDays[track] == nil {
		b.trackDays[track] = map[int]int64{}
	}
	b.trackDays[track][day]++
	part := 3
	switch {
	case hour >= 5 && hour < 12:
		part = 0
	case hour >= 12 && hour < 17:
		part = 1
	case hour >= 17 && hour < 22:
		part = 2
	}
	addWrappedCount(b.parts[part], track, 1, seconds)
}

func identityShare(count, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(count) / float64(total)
}

func effectiveBreadth(counts map[int32]wrappedCounts) float64 {
	// Sum integer counts, so the result is independent of Go map iteration.
	var count, squares int64
	for _, row := range counts {
		count += row.plays
		squares += row.plays * row.plays
	}
	if squares == 0 {
		return 0
	}
	total := float64(count)
	return total * total / float64(squares)
}

func (b *wrappedIdentityBuilder) finish(ctx context.Context, tx *sql.Tx, report *db.WrappedYear,
	tracks, artists map[int32]wrappedCounts, credits map[int32][]int32,
) error {
	i := &report.Identity
	i.RediscoveryCandidates = report.Memories.Forgotten
	i.HourlyPlays = b.hours
	i.RepeatPlays = report.Totals.Plays - i.FirstPlays
	i.FirstShare = identityShare(i.FirstPlays, report.Totals.Plays)
	i.RepeatShare = identityShare(i.RepeatPlays, report.Totals.Plays)
	i.EffectiveTracks, i.EffectiveArtists = effectiveBreadth(tracks), effectiveBreadth(artists)
	leading := firstWrappedChartEntry(artists, "plays")
	if leading != nil {
		i.LeadingArtistShare = identityShare(leading.Plays, report.Totals.Plays)
	}
	var topPlays int64
	for _, row := range wrappedTopFive(tracks, "plays") {
		topPlays += row.Plays
	}
	i.TopFiveTrackShare = identityShare(topPlays, report.Totals.Plays)
	trackIDs, artistIDs := map[int32]bool{}, map[int32]bool{}
	for part, key := range [...]string{"morning", "afternoon", "evening", "night"} {
		counts := b.parts[part]
		p := &i.Dayparts[part]
		p.Key = key
		for _, row := range counts {
			p.Plays += row.plays
			p.EstimatedSeconds += row.seconds
		}
		p.TopTrack = firstWrappedChartEntry(counts, report.RankBy)
		p.TopArtist = firstWrappedChartEntry(aggregateWrappedArtists(counts, credits), report.RankBy)
		addMemoryEntry(trackIDs, p.TopTrack)
		addMemoryEntry(artistIDs, p.TopArtist)
	}

	loc := report.Period.Start.Location()
	asOf := report.Period.AsOf.In(loc)
	start := time.Date(report.Period.Year, 1, 1, 0, 0, 0, 0, time.UTC)
	last := min(wrappedCivilDay(asOf), wrappedCivilDay(start.AddDate(1, 0, 0))-1)
	covered := int(last-wrappedCivilDay(start)) + 1
	date := func(day int) time.Time { return start.AddDate(0, 0, day-1) }
	completed := covered
	if !report.Period.Complete {
		completed--
	}
	i.AverageEstimatedSeconds = identityShare(report.Totals.EstimatedSeconds, int64(covered))
	b.activity(i, covered, date)
	b.patterns(i, tracks, completed, date)
	for _, row := range i.Obsessions {
		trackIDs[row.TrackID] = true
	}
	for _, row := range i.RediscoveryCandidates {
		trackIDs[row.ID] = true
	}
	for _, row := range i.MostDays {
		trackIDs[row.ID] = true
	}
	for _, row := range i.Emerging {
		trackIDs[row.ID] = true
	}
	i.Classify(report.Totals.Plays)
	var err error
	i.TrackCatalog, err = loadWrappedChartCatalog(ctx, tx, trackIDs, wrappedTrackCatalogSQL)
	if err != nil {
		return err
	}
	i.ArtistCatalog, err = loadWrappedChartCatalog(ctx, tx, artistIDs, wrappedArtistCatalogSQL)
	return err
}

func (b *wrappedIdentityBuilder) activity(i *db.WrappedIdentity, covered int, date func(int) time.Time) {
	i.Days = make([]db.WrappedIdentityDay, 0, max(0, covered))
	for m := range i.Months {
		i.Months[m].Month = m + 1
	}
	streakStart, longest := 1, 0
	for d := 1; d <= covered; d++ {
		at, count := date(d), b.days[d]
		row := db.WrappedIdentityDay{Date: at.Format(time.DateOnly), Plays: count.plays, EstimatedSeconds: count.seconds}
		i.Days = append(i.Days, row)
		month := &i.Months[at.Month()-1]
		month.Plays += row.Plays
		month.EstimatedSeconds += row.EstimatedSeconds
		if row.Plays == 0 {
			streakStart = d + 1
			continue
		}
		if days := d - streakStart + 1; days > longest {
			longest = days
			i.LongestStreak = &db.WrappedIdentityStreak{Start: date(streakStart).Format(time.DateOnly), End: row.Date, Days: days}
		}
		if i.MostPlayedDay == nil || row.Plays > i.MostPlayedDay.Plays {
			i.MostPlayedDay = &row
		}
		if row.EstimatedSeconds > 0 && (i.LongestListeningDay == nil || row.EstimatedSeconds > i.LongestListeningDay.EstimatedSeconds) {
			i.LongestListeningDay = &row
		}
	}
	for m := range i.Months {
		month := &i.Months[m]
		if month.Plays > 0 && (i.BusiestMonth == nil || month.Plays > i.BusiestMonth.Plays) {
			i.BusiestMonth = month
		}
	}
}

func (b *wrappedIdentityBuilder) patterns(i *db.WrappedIdentity, tracks map[int32]wrappedCounts, completed int, date func(int) time.Time) {
	i.MostDays, i.Obsessions, i.Emerging = []db.WrappedTrackDays{}, []db.WrappedObsession{}, []db.WrappedEmergingTrack{}
	if completed >= 180 {
		i.EmergingWindowDays = 90
	}
	for id, counts := range b.trackDays {
		i.MostDays = append(i.MostDays, db.WrappedTrackDays{ID: id, Days: len(counts), Plays: tracks[id].plays})
		days := []int{}
		var recent, prior int64
		for day, plays := range counts {
			if plays >= 2 {
				days = append(days, day)
			}
			if i.EmergingWindowDays == 0 || day > completed {
				continue
			}
			if day > completed-90 {
				recent += plays
			} else if day > completed-180 {
				prior += plays
			}
		}
		if recent >= 5 && recent >= 2*prior {
			i.Emerging = append(i.Emerging, db.WrappedEmergingTrack{ID: id, Recent: recent, Previous: prior})
		}
		slices.Sort(days)
		for a := 0; a < len(days); {
			z, plays := a+1, counts[days[a]]
			for z < len(days) && days[z] == days[z-1]+1 {
				plays += counts[days[z]]
				z++
			}
			if z-a >= 3 && plays >= 9 {
				i.Obsessions = append(i.Obsessions, db.WrappedObsession{
					TrackID: id, Start: date(days[a]).Format(time.DateOnly), End: date(days[z-1]).Format(time.DateOnly),
					Days: z - a, Plays: plays,
				})
				for _, day := range days[a:z] {
					i.Months[date(day).Month()-1].ObsessionDays++
				}
			}
			a = z
		}
	}
	i.ObsessionCount = len(i.Obsessions)
	for m := range i.Months {
		month := &i.Months[m]
		if month.ObsessionDays > 0 && (i.MostObsessiveMonth == nil || month.ObsessionDays > i.MostObsessiveMonth.ObsessionDays) {
			i.MostObsessiveMonth = month
		}
	}
	slices.SortFunc(i.Obsessions, func(a, b db.WrappedObsession) int {
		return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(b.Days, a.Days), cmp.Compare(a.Start, b.Start), cmp.Compare(a.TrackID, b.TrackID))
	})
	slices.SortFunc(i.MostDays, func(a, b db.WrappedTrackDays) int {
		return cmp.Or(cmp.Compare(b.Days, a.Days), cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.ID, b.ID))
	})
	slices.SortFunc(i.Emerging, func(a, b db.WrappedEmergingTrack) int {
		return cmp.Or(cmp.Compare(b.Recent-b.Previous, a.Recent-a.Previous), cmp.Compare(b.Recent, a.Recent), cmp.Compare(a.ID, b.ID))
	})
	i.Obsessions = slices.Clone(i.Obsessions[:min(5, len(i.Obsessions))])
	i.MostDays = slices.Clone(i.MostDays[:min(5, len(i.MostDays))])
	i.Emerging = slices.Clone(i.Emerging[:min(5, len(i.Emerging))])
}
