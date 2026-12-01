package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type dailyLoopCount struct {
	trackID, userID int32
	date            string
	plays           int64
}

func (s *Sqlite) GetDailyLoops(ctx context.Context, loc *time.Location, page int) (*db.DailyLoopPage, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	counts, err := scanDailyLoops(ctx, tx, loc)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(counts, func(a, b dailyLoopCount) int {
		return cmp.Or(cmp.Compare(b.plays, a.plays), cmp.Compare(b.date, a.date),
			cmp.Compare(a.trackID, b.trackID), cmp.Compare(a.userID, b.userID))
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	last := max(1, (len(counts)+defaultItemsPerPage-1)/defaultItemsPerPage)
	page = min(max(page, 1), last)
	start := (page - 1) * defaultItemsPerPage
	selected := counts[start:min(start+defaultItemsPerPage, len(counts))]
	items := make([]db.DailyLoop, len(selected))
	tracks := make([]*models.SimpleTrack, len(selected))
	for i, count := range selected {
		items[i] = db.DailyLoop{Track: models.SimpleTrack{ID: count.trackID}, Date: count.date, PlayCount: count.plays}
		tracks[i] = &items[i].Track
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
		MinimumPlays: db.DailyLoopMinimumPlays, Timezone: loc.String(),
	}, nil
}

func scanDailyLoops(ctx context.Context, tx *sql.Tx, loc *time.Location) ([]dailyLoopCount, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT track_id, user_id, listened_at FROM listens
		WHERE listened_at <= ? ORDER BY track_id`, time.Now().Unix())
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
	days := map[listenerDay]int64{}
	var track int32
	flush := func() {
		for key, plays := range days {
			if plays >= db.DailyLoopMinimumPlays {
				date := time.Date(key.year, key.month, key.day, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
				results = append(results, dailyLoopCount{trackID: track, userID: key.userID, date: date, plays: plays})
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
		year, month, day := time.Unix(timestamp, 0).In(loc).Date()
		days[listenerDay{userID: userID, year: year, month: month, day: day}]++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	flush()
	return results, nil
}
