package profile

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/navidrome"
)

var Dimensions = [...]string{"genres", "moods", "decades", "tempo"}
var Dayparts = [...]string{"morning", "afternoon", "evening", "night"}

const maxCategories = 40
const windowMonths = 120

type tag struct{ key, label string }

type tagSet struct {
	tags    []tag
	generic bool
}

type Tags struct {
	dimensions [4]tagSet
	year, bpm  int
}

func tagged(values []string) tagSet {
	var set tagSet
	seen := map[string]bool{}
	for _, value := range values {
		key, generic := navidrome.TagCategory(value)
		set.generic = set.generic || generic
		if key != "" && !seen[key] {
			seen[key] = true
			set.tags = append(set.tags, tag{key, strings.Join(strings.Fields(value), " ")})
		}
	}
	return set
}

func CatalogTags(track navidrome.TrackMetadata, album navidrome.AlbumMetadata) Tags {
	t := Tags{}
	t.dimensions[0], t.dimensions[1] = tagged(track.Genres), tagged(track.Moods)
	for _, date := range []string{album.OriginalReleaseDate, album.ReleaseDate} {
		if len(date) >= 4 {
			if year, err := strconv.Atoi(date[:4]); err == nil && year > 0 && year <= 9999 {
				t.year = year
				label := fmt.Sprintf("%ds", year/10*10)
				t.dimensions[2].tags = []tag{{label, label}}
				break
			}
		}
	}
	if track.BPM > 0 && track.BPM <= 999 {
		t.bpm = track.BPM
		bucket := 5
		for i, upper := range []int{80, 100, 120, 140, 160} {
			if t.bpm < upper {
				bucket = i
				break
			}
		}
		t.dimensions[3].tags = []tag{{strconv.Itoa(bucket), []string{"Under 80", "80–99", "100–119", "120–139", "140–159", "160+"}[bucket]}}
	}
	return t
}

type Builder struct {
	opts                  db.ProfileOptions
	tags                  map[int32]Tags
	result                *db.MusicalProfile
	all                   [4]dimension
	tracks                map[int32]db.ProfileWeight
	age, tempo            average
	firstMonth, lastMonth int
}

type dimension struct {
	rows        map[string]*db.ProfileCategory
	months      map[int]map[string]db.ProfileWeight
	monthTotals map[int]db.ProfileWeight
	parts       [4]map[string]db.ProfileWeight
	partTotals  [4]db.ProfileWeight
}

type average struct{ sum, total db.ProfileWeight }

func New(opts db.ProfileOptions, tags map[int32]Tags, available bool) *Builder {
	last := monthIndex(opts.Period.End.Add(-time.Nanosecond).In(opts.Period.Timezone))
	return &Builder{opts: opts, tags: tags, tracks: map[int32]db.ProfileWeight{}, firstMonth: last - windowMonths + 1, lastMonth: last,
		result: &db.MusicalProfile{SourceAvailable: available, Timezone: opts.Period.Timezone.String(), Metric: opts.Metric, Credit: opts.Credit,
			Dimensions: map[string]*db.ProfileDimension{}, Tracks: []db.WrappedRanking{}, Artists: []db.WrappedRanking{}, Catalog: map[int32]db.WrappedChartEntity{}}}
}

func monthIndex(local time.Time) int { return local.Year()*12 + int(local.Month()) - 1 }

func daypart(hour int) int {
	switch {
	case hour >= 5 && hour < 12:
		return 0
	case hour >= 12 && hour < 17:
		return 1
	case hour >= 17 && hour < 22:
		return 2
	default:
		return 3
	}
}

func add(a *db.ProfileWeight, w db.ProfileWeight) {
	a.Plays += w.Plays
	a.Seconds += w.Seconds
}
func put[K comparable](m map[K]db.ProfileWeight, key K, w db.ProfileWeight) {
	count := m[key]
	add(&count, w)
	m[key] = count
}
func divided(w db.ProfileWeight, n float64) db.ProfileWeight {
	return db.ProfileWeight{Plays: w.Plays / n, Seconds: w.Seconds / n}
}
func (a *average) add(value int, w db.ProfileWeight) {
	add(&a.total, w)
	add(&a.sum, db.ProfileWeight{Plays: float64(value) * w.Plays, Seconds: float64(value) * w.Seconds})
}
func (a average) value() db.ProfileAverage {
	var result db.ProfileAverage
	if a.total.Plays > 0 {
		v := a.sum.Plays / a.total.Plays
		result.Plays = &v
	}
	if a.total.Seconds > 0 {
		v := a.sum.Seconds / a.total.Seconds
		result.Time = &v
	}
	return result
}

func (b *Builder) Add(track int32, local time.Time, seconds int64) {
	weight := db.ProfileWeight{Plays: 1, Seconds: float64(max(seconds, 0))}
	add(&b.result.Totals, weight)
	tags, ok := b.tags[track]
	if !ok {
		return
	}
	put(b.tracks, track, weight)
	if tags.year > 0 && local.Year() >= tags.year {
		b.age.add(local.Year()-tags.year, weight)
	}
	if tags.bpm > 0 {
		b.tempo.add(tags.bpm, weight)
	}
	for i, set := range tags.dimensions {
		group := b.result.Dimensions[Dimensions[i]]
		if group == nil {
			group = &db.ProfileDimension{}
			b.result.Dimensions[Dimensions[i]] = group
		}
		switch {
		case len(set.tags) > 0:
			add(&group.Coverage.Covered, weight)
		case set.generic:
			add(&group.Coverage.Generic, weight)
			continue
		default:
			add(&group.Coverage.Missing, weight)
			continue
		}
		d := &b.all[i]
		if d.rows == nil {
			d.rows = map[string]*db.ProfileCategory{}
			d.months = map[int]map[string]db.ProfileWeight{}
			d.monthTotals = map[int]db.ProfileWeight{}
		}
		share := divided(weight, float64(len(set.tags)))
		month, part := monthIndex(local), daypart(local.Hour())
		trend := i < 2 && month >= b.firstMonth && month <= b.lastMonth
		if trend {
			if d.months[month] == nil {
				d.months[month] = map[string]db.ProfileWeight{}
			}
			put(d.monthTotals, month, weight)
		}
		if i < 2 {
			if d.parts[part] == nil {
				d.parts[part] = map[string]db.ProfileWeight{}
			}
			add(&d.partTotals[part], weight)
		}
		for _, tag := range set.tags {
			row := d.rows[tag.key]
			if row == nil {
				row = &db.ProfileCategory{Key: tag.key, Label: tag.label}
				d.rows[tag.key] = row
			}
			add(&row.Fraction, share)
			add(&row.Full, weight)
			if trend {
				put(d.months[month], tag.key, share)
			}
			if i < 2 {
				put(d.parts[part], tag.key, share)
			}
		}
	}
}

func (b *Builder) score(w db.ProfileWeight) float64 {
	if b.opts.Metric == "time" {
		return w.Seconds
	}
	return w.Plays
}

func (b *Builder) ranked(rows []db.ProfileCategory, full bool) {
	score := func(row db.ProfileCategory) float64 {
		if full {
			return b.score(row.Full)
		}
		return b.score(row.Fraction)
	}
	slices.SortFunc(rows, func(a, c db.ProfileCategory) int {
		return cmp.Or(cmp.Compare(score(c), score(a)), cmp.Compare(a.Key, c.Key))
	})
}

func (b *Builder) Finish() (*db.MusicalProfile, map[int32]db.ProfileWeight) {
	b.result.ReleaseAge, b.result.Tempo = b.age.value(), b.tempo.value()
	selected := map[int32]db.ProfileWeight{}
	for i, key := range Dimensions {
		d := &b.all[i]
		group := b.result.Dimensions[key]
		if group == nil {
			group = &db.ProfileDimension{}
			b.result.Dimensions[key] = group
		}
		c := &group.Coverage
		c.Unknown = db.ProfileWeight{
			Plays:   b.result.Totals.Plays - c.Covered.Plays - c.Missing.Plays - c.Generic.Plays,
			Seconds: b.result.Totals.Seconds - c.Covered.Seconds - c.Missing.Seconds - c.Generic.Seconds,
		}
		var sums db.ProfileWeight
		keys := make([]string, 0, len(d.rows))
		for key := range d.rows {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		group.Categories = make([]db.ProfileCategory, 0, len(keys))
		for _, key := range keys {
			row := d.rows[key]
			sums.Plays += row.Fraction.Plays * row.Fraction.Plays
			sums.Seconds += row.Fraction.Seconds * row.Fraction.Seconds
			group.Categories = append(group.Categories, *row)
		}
		if sums.Plays > 0 {
			group.EffectiveCategories.Plays = c.Covered.Plays * c.Covered.Plays / sums.Plays
		}
		if sums.Seconds > 0 {
			group.EffectiveCategories.Seconds = c.Covered.Seconds * c.Covered.Seconds / sums.Seconds
		}
		group.CategoryCount = len(group.Categories)
		b.ranked(group.Categories, b.opts.Credit == "full")
		if len(group.Categories) > maxCategories {
			active := group.Categories[:maxCategories]
			if b.opts.Dimension == key {
				for _, category := range group.Categories[maxCategories:] {
					if category.Key == b.opts.Category {
						active = append(active, category)
						break
					}
				}
			}
			group.Categories = active
		}
		group.Months = []db.ProfileMonth{}
		group.Dayparts = []db.ProfileDaypart{}
		leaders := map[string]*db.ProfileCategory{}
		for n := range group.Categories {
			row := &group.Categories[n]
			leaders[row.Key] = row
		}
		for track, w := range b.tracks {
			set := b.tags[track].dimensions[i]
			for _, tag := range set.tags {
				if b.opts.Dimension == key && b.opts.Category == tag.key {
					selected[track] = w
				}
				row := leaders[tag.key]
				if row == nil || b.score(w) <= 0 {
					continue
				}
				old := b.score(b.tracks[row.TrackID])
				if score := b.score(w); score > old || score == old && track < row.TrackID {
					row.TrackID = track
				}
			}
		}
		if i >= 2 {
			continue
		}
		start := b.firstMonth
		if !b.opts.Period.Start.IsZero() {
			start = max(start, monthIndex(b.opts.Period.Start.In(b.opts.Period.Timezone)))
		} else {
			start = b.lastMonth
			for m := range d.months {
				start = min(start, m)
			}
		}
		if len(d.months) > 0 {
			for m := start; m <= b.lastMonth; m++ {
				values := map[string]db.ProfileWeight{}
				for key, w := range d.months[m] {
					if leaders[key] != nil {
						values[key] = w
					}
				}
				group.Months = append(group.Months, db.ProfileMonth{Month: fmt.Sprintf("%04d-%02d", m/12, m%12+1), Categories: values, Covered: d.monthTotals[m]})
			}
		}
		for p, key := range Dayparts {
			part := db.ProfileDaypart{Key: key, Covered: d.partTotals[p], Leaders: []db.ProfileCategory{}}
			for tag, w := range d.parts[p] {
				if b.score(w) > 0 {
					part.Leaders = append(part.Leaders, db.ProfileCategory{Key: tag, Label: d.rows[tag].Label, Fraction: w})
				}
			}
			b.ranked(part.Leaders, false)
			part.Leaders = part.Leaders[:min(3, len(part.Leaders))]
			group.Dayparts = append(group.Dayparts, part)
		}
	}
	return b.result, selected
}
