package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strconv"
	"time"

	"github.com/gabehf/koito/internal/db"
)

type memoryCounts struct {
	tracks, albums map[int32]wrappedCounts
	days           [367]bool
	totals         db.WrappedMemoryTotals
}

func newMemoryCounts() *memoryCounts {
	return &memoryCounts{tracks: map[int32]wrappedCounts{}, albums: map[int32]wrappedCounts{}}
}

func (m *memoryCounts) add(local time.Time, track int32, album int32, seconds int64) {
	addWrappedCount(m.tracks, track, 1, seconds)
	if album != 0 {
		addWrappedCount(m.albums, album, 1, seconds)
	}
	m.totals.Plays++
	m.totals.EstimatedSeconds += seconds
	if seconds > 0 {
		m.totals.PlaysWithKnownDuration++
	}
	day := local.YearDay()
	if !m.days[day] {
		m.days[day] = true
		m.totals.ActiveDays++
	}
}

func addWrappedCount[K comparable](counts map[K]wrappedCounts, id K, plays, seconds int64) {
	totals := counts[id]
	counts[id] = wrappedCounts{totals.plays + plays, totals.seconds + seconds}
}

func (m *memoryCounts) finish(credits map[int32][]int32) map[int32]wrappedCounts {
	artists := aggregateWrappedArtists(m.tracks, credits)
	m.totals.UniqueTracks, m.totals.UniqueArtists = len(m.tracks), len(artists)
	return artists
}

type memoryTrackHistory struct {
	id             int32
	first, last    time.Time
	prior, current time.Time
	returned       time.Time
	counts         wrappedCounts
	recentPlays    int64
	evergreenYears int
	returnGap      int
	lastDay        int64
	years          map[int]int64
}

type memoryArtistCard struct {
	db.WrappedArtistCard
	months    map[int]wrappedCounts
	years     map[int]wrappedCounts
	favorites map[int32]wrappedCounts
}

type wrappedMemoryBuilder struct {
	period                       db.WrappedPeriod
	end, recentStart             time.Time
	selectedEnd, prior, priorEnd time.Time
	years                        map[int]*memoryCounts
	selected, previous           *memoryCounts
	tracks                       map[int32]memoryTrackHistory
	firstArtist                  map[int32]time.Time
	credits                      map[int32][]int32
	cards                        map[int32]*memoryArtistCard
}

func newWrappedMemoryBuilder(report *db.WrappedYear, credits map[int32][]int32) *wrappedMemoryBuilder {
	p := report.Period
	end := time.Unix(min(p.EndExclusive.Unix(), p.AsOf.Unix()+1), 0).In(p.Start.Location())
	last := end.Add(-time.Second)
	recentStart := time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, last.Location()).AddDate(0, 0, -89)
	prior := p.Start.AddDate(-1, 0, 0)
	selectedEnd, priorEnd := p.EndExclusive, p.Start
	if !p.Complete {
		local := p.AsOf.In(p.Start.Location())
		days := local.YearDay() - 1
		selectedEnd = p.Start.AddDate(0, 0, days)
		priorEnd = prior.AddDate(0, 0, days)
	}
	if report.Sources != nil {
		loc := p.Start.Location()
		startDate := db.ChartDate(p.Start)
		priorDate := startDate.AddDate(-1, 0, 0)
		prior = db.ChartBoundary(priorDate, loc)
		recentStart = db.ChartBoundary(db.ChartDate(last).AddDate(0, 0, -89), loc)
		if !p.Complete {
			days := p.AsOf.In(loc).YearDay() - 1
			selectedEnd = db.ChartBoundary(startDate.AddDate(0, 0, days), loc)
			priorEnd = db.ChartBoundary(priorDate.AddDate(0, 0, days), loc)
		}
	}
	builder := &wrappedMemoryBuilder{
		period: p, end: end, recentStart: recentStart,
		selectedEnd: selectedEnd, prior: prior, priorEnd: priorEnd, years: map[int]*memoryCounts{},
		selected: newMemoryCounts(), previous: newMemoryCounts(), tracks: map[int32]memoryTrackHistory{},
		firstArtist: map[int32]time.Time{}, credits: credits, cards: map[int32]*memoryArtistCard{},
	}
	for i, artist := range report.Artists {
		builder.cards[artist.ID] = &memoryArtistCard{
			WrappedArtistCard: db.WrappedArtistCard{ArtistID: artist.ID, Rank: i + 1, CertifiedSongs: map[string]db.WrappedArtistAwards{
				db.CertificationPlays: {}, db.CertificationTime: {},
			}},
			months: map[int]wrappedCounts{}, years: map[int]wrappedCounts{}, favorites: map[int32]wrappedCounts{},
		}
	}
	return builder
}

func (b *wrappedMemoryBuilder) add(track *memoryTrackHistory, album int32, stamp time.Time, seconds int64) {
	local := stamp.In(b.period.Start.Location())
	year := b.years[local.Year()]
	if year == nil {
		year = newMemoryCounts()
		b.years[local.Year()] = year
	}
	year.add(local, track.id, album, seconds)
	if !stamp.Before(b.period.Start) && stamp.Before(b.selectedEnd) {
		b.selected.add(local, track.id, 0, seconds)
	}
	if !stamp.Before(b.prior) && stamp.Before(b.priorEnd) {
		b.previous.add(local, track.id, 0, seconds)
	}
	if !stamp.Before(b.end) {
		return
	}
	day := wrappedCivilDay(local)
	if !stamp.Before(b.period.Start) && !track.last.IsZero() {
		days := int(day - track.lastDay)
		if days >= 180 && days > track.returnGap {
			track.returnGap, track.returned = days, stamp
		}
	}
	track.last, track.lastDay = stamp, day
	track.counts.plays++
	track.counts.seconds += seconds
	track.years[local.Year()]++
	if stamp.Before(b.period.Start) {
		track.prior = stamp
	} else if track.current.IsZero() {
		track.current = stamp
	}
	if !stamp.Before(b.recentStart) {
		track.recentPlays++
	}
	for _, artist := range b.credits[track.id] {
		if card := b.cards[artist]; card != nil {
			addWrappedCount(card.months, local.Year()*100+int(local.Month()), 1, seconds)
			addWrappedCount(card.years, local.Year(), 1, seconds)
		}
	}
}

func (b *wrappedMemoryBuilder) finishTrack(track memoryTrackHistory) {
	for _, plays := range track.years {
		if plays >= 5 {
			track.evergreenYears++
		}
	}
	track.years = nil
	b.tracks[track.id] = track
	for _, artist := range b.credits[track.id] {
		if first, ok := b.firstArtist[artist]; !ok || track.first.Before(first) {
			b.firstArtist[artist] = track.first
		}
		card := b.cards[artist]
		if card == nil || track.counts.plays == 0 {
			continue
		}
		card.favorites[track.id] = track.counts
		card.LifetimePlays += track.counts.plays
		card.LifetimeSeconds += track.counts.seconds
		if track.counts.plays >= db.CertificationPlayStep {
			recordCardTier(card, db.CertificationPlays, db.CertificationTarget(track.counts.plays).Tier)
		}
		recordCardTier(card, db.CertificationTime, db.ListeningTimeAward(track.counts.seconds).Tier)
	}
}

func recordCardTier(card *memoryArtistCard, metric, tier string) {
	counts := card.CertifiedSongs[metric]
	switch tier {
	case "gold":
		counts.Gold++
	case "platinum":
		counts.Platinum++
	case "diamond":
		counts.Diamond++
	}
	card.CertifiedSongs[metric] = counts
}

func firstWrappedChartEntry(counts map[int32]wrappedCounts, rankBy string) *db.WrappedChartEntry {
	var best db.WrappedChartEntry
	found := false
	for id, counts := range counts {
		if rankBy == "time" && counts.seconds <= 0 {
			continue
		}
		entry := db.WrappedChartEntry{ID: id, Plays: counts.plays, EstimatedSeconds: counts.seconds}
		if !found || compareWrappedChartEntries(entry, best, rankBy) < 0 {
			best, found = entry, true
		}
	}
	if !found {
		return nil
	}
	return &best
}

func memoryPeak(counts map[int]wrappedCounts, rankBy string, monthly bool) *db.WrappedArtistPeak {
	var bestKey int
	var best wrappedCounts
	for key, count := range counts {
		a, b := count.plays, best.plays
		if rankBy == "time" {
			a, b = count.seconds, best.seconds
		}
		if a > b || (a > 0 && a == b && key < bestKey) {
			bestKey, best = key, count
		}
	}
	if bestKey == 0 {
		return nil
	}
	period := strconv.Itoa(bestKey)
	if monthly {
		period = time.Date(bestKey/100, time.Month(bestKey%100), 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
	}
	return &db.WrappedArtistPeak{Period: period, Plays: best.plays, EstimatedSeconds: best.seconds}
}

func (b *wrappedMemoryBuilder) finish(ctx context.Context, tx *sql.Tx, report *db.WrappedYear) error {
	output := &report.Memories
	output.LifetimeEndExclusive = b.end
	output.Years = []db.WrappedMemoryYear{}
	output.ArtistCards = []db.WrappedArtistCard{}
	trackIDs, artistIDs, albumIDs := map[int32]bool{}, map[int32]bool{}, map[int32]bool{}
	for year, counts := range b.years {
		artists := counts.finish(b.credits)
		row := db.WrappedMemoryYear{Year: year, Partial: year == b.period.AsOf.Year(), Totals: counts.totals,
			TopTrack: firstWrappedChartEntry(counts.tracks, report.RankBy), TopArtist: firstWrappedChartEntry(artists, report.RankBy),
			TopAlbum: firstWrappedChartEntry(counts.albums, report.RankBy)}
		addMemoryEntry(trackIDs, row.TopTrack)
		addMemoryEntry(artistIDs, row.TopArtist)
		addMemoryEntry(albumIDs, row.TopAlbum)
		output.Years = append(output.Years, row)
	}
	slices.SortFunc(output.Years, func(a, b db.WrappedMemoryYear) int { return cmp.Compare(a.Year, b.Year) })
	for _, artist := range report.Artists {
		card := b.cards[artist.ID]
		if first, ok := b.firstArtist[artist.ID]; ok {
			card.FirstRecordedAt = &first
		}
		card.FavoriteTrack = firstWrappedChartEntry(card.favorites, report.RankBy)
		card.PeakMonth = memoryPeak(card.months, report.RankBy, true)
		card.PeakYear = memoryPeak(card.years, report.RankBy, false)
		addMemoryEntry(trackIDs, card.FavoriteTrack)
		artistIDs[artist.ID] = true
		output.ArtistCards = append(output.ArtistCards, card.WrappedArtistCard)
	}
	b.encounters(report, trackIDs, artistIDs)
	b.favorites(report, trackIDs)
	output.Comparison = b.comparison(report.RankBy, trackIDs, artistIDs)
	var err error
	output.TrackCatalog, err = loadWrappedChartCatalog(ctx, tx, trackIDs, wrappedTrackCatalogSQL)
	if err != nil {
		return err
	}
	output.ArtistCatalog, err = loadWrappedChartCatalog(ctx, tx, artistIDs, wrappedArtistCatalogSQL)
	if err != nil {
		return err
	}
	output.AlbumCatalog, err = loadWrappedChartCatalog(ctx, tx, albumIDs, wrappedAlbumCatalogSQL)
	return err
}

func addMemoryEntry(ids map[int32]bool, row *db.WrappedChartEntry) {
	if row != nil {
		ids[row.ID] = true
	}
}

func (b *wrappedMemoryBuilder) encounters(report *db.WrappedYear, trackIDs, artistIDs map[int32]bool) {
	memories := &report.Memories
	favorite := func(rows []db.WrappedRanking, first func(int32) time.Time) []db.WrappedEncounter {
		result := make([]db.WrappedEncounter, 0, len(rows))
		for _, row := range rows {
			if at := first(row.ID); !at.IsZero() {
				result = append(result, db.WrappedEncounter{
					WrappedChartEntry: db.WrappedChartEntry{ID: row.ID, Plays: row.Plays, EstimatedSeconds: row.EstimatedSeconds},
					FirstRecordedAt:   at,
				})
			}
		}
		return result
	}
	firstTrack := func(id int32) time.Time { return b.tracks[id].first }
	firstArtist := func(id int32) time.Time { return b.firstArtist[id] }
	memories.FavoriteTracks = favorite(report.Tracks, firstTrack)
	memories.FavoriteArtists = favorite(report.Artists, firstArtist)

	newcomers := func(counts map[int32]wrappedCounts, first func(int32) time.Time) []db.WrappedEncounter {
		candidates := map[int32]wrappedCounts{}
		for id, counts := range counts {
			if at := first(id); !at.IsZero() && !at.Before(b.period.Start) {
				candidates[id] = counts
			}
		}
		return favorite(wrappedTopFive(candidates, report.RankBy), first)
	}
	memories.FirstRecordedTracks, memories.FirstRecordedArtists = []db.WrappedEncounter{}, []db.WrappedEncounter{}
	if annual := b.years[b.period.Year]; annual != nil {
		memories.FirstRecordedTracks = newcomers(annual.tracks, firstTrack)
		memories.FirstRecordedArtists = newcomers(aggregateWrappedArtists(annual.tracks, b.credits), firstArtist)
	}
	for _, rows := range [][]db.WrappedEncounter{memories.FavoriteTracks, memories.FirstRecordedTracks} {
		for _, row := range rows {
			trackIDs[row.ID] = true
		}
	}
	for _, rows := range [][]db.WrappedEncounter{memories.FavoriteArtists, memories.FirstRecordedArtists} {
		for _, row := range rows {
			artistIDs[row.ID] = true
		}
	}
}

func (b *wrappedMemoryBuilder) favorites(report *db.WrappedYear, ids map[int32]bool) {
	memories := &report.Memories
	memories.Evergreens, memories.InRotation = []db.WrappedMemoryFavorite{}, []db.WrappedMemoryFavorite{}
	memories.Forgotten, memories.Rediscovered = []db.WrappedMemoryFavorite{}, []db.WrappedMemoryFavorite{}
	for id, track := range b.tracks {
		if track.counts.plays == 0 {
			continue
		}
		last := track.last
		item := db.WrappedMemoryFavorite{ID: id, LastPlayedAt: &last}
		if track.evergreenYears >= 3 {
			item.Plays, item.Years = track.counts.plays, track.evergreenYears
			memories.Evergreens = append(memories.Evergreens, item)
			item.Years = 0
		}
		if !track.prior.IsZero() && !track.current.IsZero() && track.recentPlays >= 3 {
			item.Plays = track.recentPlays
			memories.InRotation = append(memories.InRotation, item)
		}
		if track.current.IsZero() && track.counts.plays >= 10 && localDayGap(last, b.end.Add(-time.Second), b.period.Start.Location()) >= 365 {
			item.Plays = track.counts.plays
			memories.Forgotten = append(memories.Forgotten, item)
		}
		if track.returnGap >= 180 {
			plays := b.years[b.period.Year].tracks[id].plays
			if plays >= 3 {
				returned := track.returned
				item.Plays, item.GapDays, item.ReturnedAt = plays, track.returnGap, &returned
				memories.Rediscovered = append(memories.Rediscovered, item)
			}
		}
	}
	for _, list := range []*[]db.WrappedMemoryFavorite{&memories.Evergreens, &memories.InRotation, &memories.Forgotten, &memories.Rediscovered} {
		slices.SortFunc(*list, func(a, b db.WrappedMemoryFavorite) int {
			return cmp.Or(cmp.Compare(b.Years, a.Years), cmp.Compare(b.GapDays, a.GapDays), cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.ID, b.ID))
		})
		*list = slices.Clone((*list)[:min(5, len(*list))])
		for _, item := range *list {
			ids[item.ID] = true
		}
	}
}

func wrappedCivilDay(at time.Time) int64 {
	year, month, day := at.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Unix() / 86400
}

func localDayGap(from, until time.Time, loc *time.Location) int {
	return int(wrappedCivilDay(until.In(loc)) - wrappedCivilDay(from.In(loc)))
}

func (b *wrappedMemoryBuilder) comparison(rankBy string, trackIDs, artistIDs map[int32]bool) *db.WrappedComparison {
	if b.previous.totals.Plays == 0 {
		return nil
	}
	side := func(year int, end time.Time, counts *memoryCounts) db.WrappedComparisonSide {
		artists := counts.finish(b.credits)
		top := func(counts map[int32]wrappedCounts, ids map[int32]bool) []int32 {
			result := []int32{}
			for _, row := range wrappedTopFive(counts, rankBy) {
				result = append(result, row.ID)
				ids[row.ID] = true
			}
			return result
		}
		return db.WrappedComparisonSide{
			Year: year, EndExclusive: end.Format(time.DateOnly), Totals: counts.totals,
			TopTracks: top(counts.tracks, trackIDs), TopArtists: top(artists, artistIDs),
		}
	}
	selected := side(b.period.Year, b.selectedEnd, b.selected)
	previous := side(b.period.Year-1, b.priorEnd, b.previous)
	shared := func(a, b []int32) []int32 {
		matches := []int32{}
		for _, id := range a {
			if slices.Contains(b, id) {
				matches = append(matches, id)
			}
		}
		return matches
	}
	return &db.WrappedComparison{
		MatchedDays: !b.period.Complete, Selected: selected, Previous: previous,
		SharedTracks: shared(selected.TopTracks, previous.TopTracks), SharedArtists: shared(selected.TopArtists, previous.TopArtists),
	}
}
