package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"time"

	"github.com/gabehf/koito/internal/db"
)

type chartCareerState struct {
	db.ChartCareer
	runStart, reignStart string
}

type chartRecords struct {
	groups map[string][]db.ChartRecord
}

var chartRecordKinds = []string{"number_ones", "reign", "periods", "run", "reentries", "climb", "fall", "debut"}

func (r chartRecords) add(record db.ChartRecord) {
	if record.Value <= 0 {
		return
	}
	best := r.groups[record.Kind]
	if len(best) == 0 {
		r.groups[record.Kind] = []db.ChartRecord{record}
		return
	}
	delta := record.Value - best[0].Value
	if record.Kind == "debut" {
		delta = -delta
	}
	if delta < 0 {
		return
	}
	if delta > 0 {
		r.groups[record.Kind] = []db.ChartRecord{record}
		return
	}
	// Each caller submits a distinct event or a distinct entity.
	r.groups[record.Kind] = append(best, record)
}

func (s *Sqlite) GetPersonalCharts(ctx context.Context, o db.PersonalChartOptions) (*db.PersonalCharts, error) {
	if o.Metric != "time" || o.Duration == "" {
		o.Duration = db.DurationEstimated
	}
	if o.Scope != nil && !o.Duration.Valid() {
		return nil, db.ErrAnalyticsScope
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	current := db.ChartPeriod(db.ChartDate(o.Now.In(o.Location)), o.Frequency)
	report := &db.PersonalCharts{
		Methodology: 1, Timezone: o.Location.String(), AsOf: o.Now,
		Current: current.Format(time.DateOnly), Page: o.Page,
		Frames: []db.PersonalChartFrame{}, Catalog: map[int32]db.PersonalChartEntity{},
	}
	if o.Location == time.Local || report.Timezone == "Local" {
		// The Go local zone name can also be a filesystem path.
		report.Timezone = "Local"
		report.AsOf = o.Now.In(o.Location)
	}
	filter, args, err := personalChartEventFilter(o.Scope, -1<<63, o.Now.Unix())
	if err != nil {
		return nil, err
	}
	if o.Scope != nil {
		sources := o.Scope.Sources()
		report.Sources = &sources
		report.Duration = o.Duration
	}
	var firstUnix sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT MIN(l.listened_at) FROM listens l WHERE "+filter, args...).Scan(&firstUnix); err != nil {
		return nil, err
	}

	first := current
	if firstUnix.Valid {
		first = db.ChartPeriod(db.ChartDate(time.Unix(firstUnix.Int64, 0).In(o.Location)), o.Frequency)
		report.First = first.Format(time.DateOnly)
	}
	at := o.At
	if at.IsZero() {
		at = current
	}
	start, end := first, current
	switch o.View {
	case "standings":
		start, end = minChartDate(first, at), at
	case "race":
		start, end = o.From, o.To
		if start.IsZero() {
			start = minChartDate(end, maxChartDate(first, db.StepChartPeriod(end, o.Frequency, -23)))
		}
	case "records":
		end = db.StepChartPeriod(current, o.Frequency, -1)
	case "leaders", "history":
		if !o.To.IsZero() {
			end = o.To
		}
	}
	// Date pagination controls response size. Career calculations still begin
	// at the first recorded period so preceding appearances inform each row.
	displayFrom, displayTo := start, end
	if o.View == "history" || o.View == "leaders" {
		displayFrom = maxChartDate(first, o.From)
		report.Total = chartPeriodCount(displayFrom, end, o.Frequency)
		report.Page = min(o.Page, max(1, (report.Total+o.Limit-1)/o.Limit))
		displayTo = db.StepChartPeriod(end, o.Frequency, -(report.Page-1)*o.Limit)
		displayFrom = maxChartDate(displayFrom, db.StepChartPeriod(displayTo, o.Frequency, 1-o.Limit))
	}
	if o.View == "history" {
		report.Career = &db.ChartCareer{}
	}
	if !firstUnix.Valid && o.View != "standings" && o.View != "race" {
		report.Total = 0
		return report, nil
	}

	states := map[int32]*chartCareerState{}
	records := chartRecords{groups: map[string][]db.ChartRecord{}}
	previous := map[int32]int{}
	var previousRows []db.PersonalChartRow
	leaderID, reign := int32(0), 0
	if err := scanPersonalChartPeriods(ctx, tx, o, start, end, func(date time.Time, rows []db.PersonalChartRow) {
		key := date.Format(time.DateOnly)
		live := date.Equal(current)
		frame := db.PersonalChartFrame{Start: key, End: db.StepChartPeriod(date, o.Frequency, 1).Format(time.DateOnly), Provisional: live, Rows: []db.PersonalChartRow{}}
		ranks := make(map[int32]int, len(rows))
		show := !date.Before(displayFrom) && !date.After(displayTo)
		for i, row := range rows {
			rank := i + 1
			ranks[row.ID] = rank
			entry := row
			entry.Rank, entry.Previous = rank, previous[row.ID]
			state := states[row.ID]
			// The race needs positions and values only. The archive needs
			// just the leader and the length of its uninterrupted reign.
			if o.View != "race" && o.View != "leaders" {
				if state == nil {
					state = &chartCareerState{}
					states[row.ID] = state
				}
				entry.Movement = chartMovement(entry.Previous, rank, state.Debut != nil)
				if !live {
					updateChartCareer(state, entry, key)
					if o.View == "records" {
						recordChartMovement(records, entry, key)
						records.add(db.ChartRecord{Kind: "run", ID: row.ID, Value: state.CurrentRun, From: state.runStart, Period: key})
						records.add(db.ChartRecord{Kind: "reign", ID: row.ID, Value: state.CurrentReign, From: state.reignStart, Period: key})
					}
				}
				entry.Periods = state.Periods
				if state.Peak != nil {
					entry.Peak = state.Peak.Rank
				}
			}
			if o.View == "history" && row.ID == o.Entity {
				if live {
					state.ProvisionalAppearance = true
				}
				if rank == 1 {
					frame.Reign = state.CurrentReign
					if live {
						frame.Reign++
					}
				}
			}
			if show && (o.View == "standings" && date.Equal(at) || o.View == "history" && row.ID == o.Entity ||
				o.View == "leaders" && rank == 1 || o.View == "race" && rank <= 10) {
				frame.Rows = append(frame.Rows, entry)
			}
		}
		if !live {
			for id := range previous {
				if ranks[id] == 0 && states[id] != nil {
					states[id].CurrentRun, states[id].CurrentReign = 0, 0
				}
			}
		}
		if o.View == "leaders" {
			if len(rows) == 0 {
				leaderID, reign = 0, 0
			} else if rows[0].ID == leaderID {
				reign++
			} else {
				leaderID, reign = rows[0].ID, 1
			}
			frame.Reign = reign
		}
		if o.View == "standings" && date.Equal(at) {
			for i, row := range previousRows {
				if ranks[row.ID] == 0 {
					frame.Exits = append(frame.Exits, db.PersonalChartRow{WrappedChartEntry: row.WrappedChartEntry, Duration: row.Duration, Previous: i + 1, Movement: "exit"})
				}
			}
			report.Highlights = chartHighlights(frame)
			if o.Movement != "" {
				if o.Movement == "exit" {
					frame.Rows, frame.Exits = frame.Exits, nil
				} else {
					frame.Rows = slices.DeleteFunc(frame.Rows, func(row db.PersonalChartRow) bool { return row.Movement != o.Movement })
				}
			}
			report.Total = len(frame.Rows)
			report.Page = min(o.Page, max(1, (report.Total+o.Limit-1)/o.Limit))
			offset := (report.Page - 1) * o.Limit
			frame.Rows = frame.Rows[offset:min(offset+o.Limit, report.Total)]
			report.Frames = append(report.Frames, frame)
		}
		if show && (o.View == "history" || o.View == "leaders" || o.View == "race") {
			report.Frames = append(report.Frames, frame)
		}
		previous, previousRows = ranks, rows
	}); err != nil {
		return nil, err
	}
	if o.View == "history" && states[o.Entity] != nil {
		report.Career = &states[o.Entity].ChartCareer
	}
	if o.View == "records" {
		for id, c := range states {
			if c.Latest == nil {
				continue
			}
			totals := []db.ChartRecord{
				{Kind: "number_ones", ID: id, Value: c.NumberOnes, Period: c.FirstNumberOne},
				{Kind: "periods", ID: id, Value: c.Periods, Period: c.Latest.Period},
				{Kind: "reentries", ID: id, Value: c.Reentries, Period: c.Latest.Period},
			}
			for _, record := range totals {
				records.add(record)
			}
		}
		for _, kind := range chartRecordKinds {
			group := records.groups[kind]
			slices.SortFunc(group, func(a, b db.ChartRecord) int {
				if a.Period != b.Period {
					if a.Period < b.Period {
						return -1
					}
					return 1
				}
				return int(a.ID) - int(b.ID)
			})
			report.Records = append(report.Records, group...)
		}
		report.Total = len(report.Records)
		report.Page = min(o.Page, max(1, (report.Total+o.Limit-1)/o.Limit))
		offset := (report.Page - 1) * o.Limit
		report.Records = report.Records[offset:min(offset+o.Limit, report.Total)]
	}
	if err := loadPersonalChartCatalog(ctx, tx, report, o.Kind); err != nil {
		return nil, err
	}
	return report, tx.Commit()
}

func chartHighlights(frame db.PersonalChartFrame) *db.PersonalChartHighlights {
	h := &db.PersonalChartHighlights{Exited: len(frame.Exits)}
	if len(frame.Rows) == 0 {
		return h
	}
	leader := frame.Rows[0]
	h.Leader = &leader
	for _, row := range frame.Rows {
		switch row.Movement {
		case "up":
			if h.Climb == nil || row.Previous-row.Rank > h.Climb.Previous-h.Climb.Rank {
				h.Climb = &row
			}
		case "down":
			if h.Fall == nil || row.Rank-row.Previous > h.Fall.Rank-h.Fall.Previous {
				h.Fall = &row
			}
		case "new":
			h.New++
			if h.Debut == nil {
				h.Debut = &row
			}
		case "reentry":
			h.Returning++
			if h.Return == nil {
				h.Return = &row
			}
		}
	}
	return h
}

func chartMovement(previous, rank int, seen bool) string {
	switch {
	case previous == 0 && seen:
		return "reentry"
	case previous == 0:
		return "new"
	case rank < previous:
		return "up"
	case rank > previous:
		return "down"
	default:
		return "same"
	}
}

func updateChartCareer(c *chartCareerState, row db.PersonalChartRow, date string) {
	point := &db.ChartPosition{Period: date, Rank: row.Rank}
	if c.Debut == nil {
		c.Debut = point
	}
	if c.Peak == nil || row.Rank < c.Peak.Rank {
		c.Peak = point
	}
	if c.CurrentRun == 0 {
		c.runStart = date
	}
	c.Latest = point
	c.Periods++
	c.CurrentRun++
	c.LongestRun = max(c.LongestRun, c.CurrentRun)
	if row.Movement == "reentry" {
		c.Reentries++
	}
	if row.Rank != 1 {
		c.CurrentReign = 0
		return
	}
	if c.NumberOnes == 0 {
		c.FirstNumberOne = date
	}
	if c.CurrentReign == 0 {
		c.reignStart = date
	}
	c.NumberOnes++
	c.CurrentReign++
	c.LongestReign = max(c.LongestReign, c.CurrentReign)
}

func recordChartMovement(records chartRecords, row db.PersonalChartRow, date string) {
	switch row.Movement {
	case "new":
		records.add(db.ChartRecord{Kind: "debut", ID: row.ID, Value: row.Rank, Period: date, Rank: row.Rank})
	case "up":
		records.add(db.ChartRecord{Kind: "climb", ID: row.ID, Value: row.Previous - row.Rank, Period: date, Rank: row.Rank, Previous: row.Previous})
	case "down":
		records.add(db.ChartRecord{Kind: "fall", ID: row.ID, Value: row.Rank - row.Previous, Period: date, Rank: row.Rank, Previous: row.Previous})
	}
}

func personalChartEventFilter(scope *db.AnalyticsScope, from, to int64) (string, []any, error) {
	if scope != nil {
		return analyticsEventFilter(*scope, from, to)
	}
	return "l.listened_at BETWEEN ? AND ?", []any{from, to}, nil
}

func scanPersonalChartPeriods(ctx context.Context, tx *sql.Tx, o db.PersonalChartOptions, start, end time.Time, visit func(time.Time, []db.PersonalChartRow)) error {
	if start.After(end) {
		return nil
	}
	entity, join := "l.track_id", ""
	switch o.Kind {
	case "albums":
		entity = "t.release_id"
	case "artists":
		entity, join = "a.artist_id", " JOIN artist_tracks a ON a.track_id = l.track_id"
	}
	until := minChartDate(db.ChartBoundary(db.StepChartPeriod(end, o.Frequency, 1), o.Location), o.Now.Truncate(time.Second).Add(time.Second))
	filter, args, err := personalChartEventFilter(o.Scope, db.ChartBoundary(start, o.Location).Unix(), until.Unix()-1)
	if err != nil {
		return err
	}
	useDuration := o.Scope != nil && o.Metric == "time"
	playback := "NULL"
	if useDuration {
		playback = "l.measured_ms"
	}
	rows, err := tx.QueryContext(ctx, "SELECT l.listened_at, "+entity+", t.duration, "+playback+" FROM listens l JOIN tracks t ON t.id=l.track_id"+join+
		" WHERE "+filter+" ORDER BY l.listened_at", args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	period := start
	counts := map[int32]wrappedCounts{}
	durations := map[int32]*db.DurationAccumulator{}
	next := db.StepChartPeriod(period, o.Frequency, 1)
	nextUnix := db.ChartBoundary(next, o.Location).Unix()
	emit := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var ranked []db.PersonalChartRow
		if useDuration {
			ranked = rankPersonalChartDurations(durations, o.Duration)
		} else {
			legacy := wrappedChartRows(counts, o.Metric)
			ranked = make([]db.PersonalChartRow, min(len(legacy), db.PersonalChartDepth))
			for i := range ranked {
				ranked[i].WrappedChartEntry = legacy[i]
			}
		}
		visit(period, ranked)
		clear(counts)
		clear(durations)
		period = next
		next = db.StepChartPeriod(period, o.Frequency, 1)
		nextUnix = db.ChartBoundary(next, o.Location).Unix()
		return nil
	}
	for rows.Next() {
		var at, duration int64
		var id int32
		var measured sql.NullInt64
		if err := rows.Scan(&at, &id, &duration, &measured); err != nil {
			return err
		}
		for at >= nextUnix {
			if err := emit(); err != nil {
				return err
			}
		}
		if useDuration {
			acc := durations[id]
			if acc == nil {
				acc = new(db.DurationAccumulator)
				durations[id] = acc
			}
			var ms *int64
			if measured.Valid {
				ms = &measured.Int64
			}
			if err := acc.Add(duration, ms); err != nil {
				return err
			}
			continue
		}
		value := counts[id]
		counts[id] = wrappedCounts{plays: value.plays + 1, seconds: value.seconds + max(0, duration)}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for !period.After(end) {
		if err := emit(); err != nil {
			return err
		}
	}
	return nil
}

func loadPersonalChartCatalog(ctx context.Context, tx *sql.Tx, report *db.PersonalCharts, kind string) error {
	ids := map[int32]bool{}
	for _, frame := range report.Frames {
		for _, row := range frame.Rows {
			ids[row.ID] = true
		}
		for _, row := range frame.Exits {
			ids[row.ID] = true
		}
	}
	for _, record := range report.Records {
		ids[record.ID] = true
	}
	if h := report.Highlights; h != nil {
		for _, row := range []*db.PersonalChartRow{h.Leader, h.Climb, h.Fall, h.Debut, h.Return} {
			if row != nil {
				ids[row.ID] = true
			}
		}
	}
	catalogQuery := wrappedTrackCatalogSQL
	if kind == "artists" {
		catalogQuery = wrappedArtistCatalogSQL
	}
	if kind == "albums" {
		catalogQuery = wrappedAlbumCatalogSQL
	}
	items, err := loadWrappedChartCatalog(ctx, tx, ids, catalogQuery)
	if err != nil {
		return err
	}
	for id, item := range items {
		report.Catalog[id] = db.PersonalChartEntity{WrappedChartEntity: item}
	}
	if len(ids) == 0 || kind == "artists" {
		return nil
	}
	creditTable, foreign := "artist_tracks", "track_id"
	if kind == "albums" {
		creditTable, foreign = "artist_releases", "release_id"
	}
	keys := make([]int32, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	data, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT a."+foreign+", MIN(n.alias) FROM json_each(?) j JOIN "+creditTable+" a ON a."+foreign+"=j.value"+
		" JOIN artist_aliases n ON n.artist_id=a.artist_id AND n.is_primary=1 GROUP BY a."+foreign+", a.artist_id ORDER BY a."+foreign+", a.artist_id", string(data))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int32
		var credit string
		if err := rows.Scan(&id, &credit); err != nil {
			return err
		}
		item := report.Catalog[id]
		if item.Credit != "" {
			item.Credit += ", "
		}
		item.Credit += credit
		report.Catalog[id] = item
	}
	return rows.Err()
}

func chartPeriodCount(start, end time.Time, period string) int {
	if start.After(end) {
		return 0
	}
	switch period {
	case "weekly":
		return int((end.Unix()-start.Unix())/(7*86400)) + 1
	case "monthly":
		return (end.Year()-start.Year())*12 + int(end.Month()-start.Month()) + 1
	default:
		return end.Year() - start.Year() + 1
	}
}

func minChartDate(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func maxChartDate(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func rankPersonalChartDurations(durations map[int32]*db.DurationAccumulator, mode db.DurationMode) []db.PersonalChartRow {
	ranked := make([]analyticsRankCandidate, 0, len(durations))
	for id, acc := range durations {
		score := acc.RankingMilliseconds(mode)
		// Charts preserve positive estimate eligibility. In the measured
		// and hybrid series a known zero remains eligible evidence.
		if score != nil && (mode != db.DurationEstimated || score.Sign() > 0) {
			ranked = append(ranked, analyticsRankCandidate{id: id, score: score})
		}
	}
	slices.SortFunc(ranked, func(a, b analyticsRankCandidate) int {
		return cmp.Or(compareAnalyticsRank(b, a, "time"), cmp.Compare(a.id, b.id))
	})
	result := make([]db.PersonalChartRow, min(len(ranked), db.PersonalChartDepth))
	for i, row := range ranked[:len(result)] {
		acc := durations[row.id]
		duration := acc.Breakdown()
		duration.Select(mode)
		result[i] = db.PersonalChartRow{
			WrappedChartEntry: db.WrappedChartEntry{ID: row.id, Plays: acc.Events(), EstimatedSeconds: acc.EstimatedSeconds()},
			Duration:          &duration,
		}
	}
	return result
}
