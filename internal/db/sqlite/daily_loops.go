package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type dailyLoopCount struct {
	trackID, userID int32
	date            string
	dailyLoopActivity
}

type dailyLoopActivity struct {
	plays, first, last int64
	hours              [24]int64
}

func (count dailyLoopCount) result(loc *time.Location) db.DailyLoop {
	return db.DailyLoop{
		Track: models.SimpleTrack{ID: count.trackID}, Date: count.date, PlayCount: count.plays,
		FirstPlay: time.Unix(count.first, 0).In(loc), LastPlay: time.Unix(count.last, 0).In(loc), Hours: count.hours,
	}
}

func (s *Sqlite) GetDailyLoops(ctx context.Context, opts db.DailyLoopOpts) (*db.DailyLoopPage, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	loc := opts.Timezone
	if loc == nil {
		loc = time.UTC
	}
	var matches map[int32]bool
	if query := strings.ToLower(strings.TrimSpace(opts.Query)); query != "" {
		matches, err = matchListeningTracks(ctx, tx, query)
		if err != nil {
			return nil, err
		}
	}
	counts, err := scanDailyLoops(ctx, tx, loc)
	if err != nil {
		return nil, err
	}
	overview := db.DailyLoopOverview{TotalLoops: int64(len(counts))}
	songs := map[int32]struct{}{}
	var record dailyLoopCount
	filtered := counts[:0]
	for _, count := range counts {
		songs[count.trackID] = struct{}{}
		if compareDailyLoops(count, record, "", "") < 0 {
			record = count
		}
		if (matches == nil || matches[count.trackID]) &&
			(opts.From == "" || count.date >= opts.From) && (opts.To == "" || count.date <= opts.To) {
			filtered = append(filtered, count)
		}
	}
	overview.UniqueSongs = len(songs)
	counts = filtered
	slices.SortFunc(counts, func(a, b dailyLoopCount) int {
		return compareDailyLoops(a, b, opts.Sort, opts.Order)
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	last := max(1, (len(counts)+defaultItemsPerPage-1)/defaultItemsPerPage)
	page := min(max(opts.Page, 1), last)
	start := (page - 1) * defaultItemsPerPage
	selected := counts[start:min(start+defaultItemsPerPage, len(counts))]
	items := make([]db.DailyLoop, len(selected))
	tracks := make([]*models.SimpleTrack, 0, len(selected)+1)
	for i, count := range selected {
		items[i] = count.result(loc)
		tracks = append(tracks, &items[i].Track)
	}
	if record.plays > 0 {
		loop := record.result(loc)
		overview.Record = &loop
		tracks = append(tracks, &loop.Track)
	}
	if len(tracks) > 0 {
		if err := loadListeningTrackMetadata(ctx, tx, tracks); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &db.DailyLoopPage{
		PaginatedResponse: db.PaginatedResponse[db.DailyLoop]{
			Items: items, TotalCount: int64(len(counts)), ItemsPerPage: defaultItemsPerPage,
			CurrentPage: int32(page), HasNextPage: page < last,
		},
		MinimumPlays: db.DailyLoopMinimumPlays, Timezone: loc.String(), Overview: overview,
	}, nil
}

func compareDailyLoops(a, b dailyLoopCount, sort, order string) int {
	primary := cmp.Compare(b.plays, a.plays)
	if sort == "date" {
		primary = cmp.Compare(b.date, a.date)
	}
	if order == "asc" {
		primary = -primary
	}
	return cmp.Or(primary, cmp.Compare(b.date, a.date), cmp.Compare(b.plays, a.plays),
		cmp.Compare(a.trackID, b.trackID), cmp.Compare(a.userID, b.userID))
}

func scanDailyLoops(ctx context.Context, tx *sql.Tx, loc *time.Location) ([]dailyLoopCount, error) {
	return scanDailyLoopsBetween(ctx, tx, loc, -1<<63, time.Now().Unix()+1, nil, nil)
}

func scanDailyLoopsBetween(ctx context.Context, tx *sql.Tx, loc *time.Location, start, end int64, observedTracks map[int32]bool, observe func(dailyLoopCount)) ([]dailyLoopCount, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT track_id, user_id, listened_at FROM listens
		WHERE listened_at >= ? AND listened_at < ? ORDER BY track_id`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// Keep day counters for one track at a time. Group with the offset at
	// each listen, including DST and historical timezone changes.
	type listenerDay struct {
		userID    int32
		year, day int
		month     time.Month
	}
	var results []dailyLoopCount
	days := map[listenerDay]dailyLoopActivity{}
	var track int32
	flush := func() {
		for key, activity := range days {
			qualifies := activity.plays >= db.DailyLoopMinimumPlays
			observed := observedTracks[track]
			if !qualifies && !observed {
				continue
			}
			date := time.Date(key.year, key.month, key.day, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
			loop := dailyLoopCount{trackID: track, userID: key.userID, date: date, dailyLoopActivity: activity}
			if observed {
				observe(loop)
			}
			if qualifies {
				results = append(results, loop)
			}
		}
		clear(days)
	}
	for rows.Next() {
		var trackID, userID int32
		var timestamp int64
		if err := rows.Scan(&trackID, &userID, &timestamp); err != nil {
			return nil, err
		}
		if trackID != track {
			flush()
			track = trackID
		}
		local := time.Unix(timestamp, 0).In(loc)
		year, month, day := local.Date()
		key := listenerDay{userID: userID, year: year, month: month, day: day}
		activity := days[key]
		if activity.plays == 0 {
			activity.first, activity.last = timestamp, timestamp
		}
		activity.first = min(activity.first, timestamp)
		activity.last = max(activity.last, timestamp)
		activity.plays++
		activity.hours[local.Hour()]++
		days[key] = activity
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	flush()
	return results, nil
}
