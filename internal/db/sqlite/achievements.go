package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/gabehf/koito/internal/db"
)

const achievementPageSize = 20

const achievementListensSQL = achievementListensColumns + " CROSS JOIN " + achievementListensPredicate + "l.listened_at < ?" + achievementListensOrder
const achievementListensColumns = `SELECT t.id, t.release_id, t.duration, l.listened_at FROM tracks t`
const achievementListensPredicate = `listens l ON l.track_id = t.id WHERE `

const achievementListensOrder = ` ORDER BY t.id, l.listened_at`

type achievementBuilder struct {
	result  db.AchievementSummary
	start   time.Time
	metric  string
	credits map[int32][]int32
	artists map[int32]db.AchievementArtist
	page    int
	events  []db.AchievementEvent

	// State for the current track. The history scan finishes each track once.
	held      string
	earned    int64
	firstTier map[string]db.Certification
	diamond   *db.AchievementEvent
}

func newAchievements(metric string, start time.Time, credits map[int32][]int32, page int) *achievementBuilder {
	return &achievementBuilder{
		start: start, metric: metric, credits: credits, page: page,
		artists: make(map[int32]db.AchievementArtist), firstTier: make(map[string]db.Certification, 3),
		result: db.AchievementSummary{
			Methodology: "certification_analytics", Revision: 1,
			Upgrades: map[string][]db.AchievementUpgrade{"platinum": {}, "diamond": {}},
			Artists:  []db.AchievementArtist{}, Upcoming: []db.AchievementProgress{}, RoadToDiamond: []db.AchievementProgress{},
			Months: make([]db.AchievementMonth, 12), Diamonds: []db.AchievementEvent{},
		},
	}
}

// Positive comparison means a is later in the chronological timeline.
func compareAchievement(a, b db.AchievementEvent) int {
	return cmp.Or(a.Award.ReachedAt.Compare(*b.Award.ReachedAt),
		cmp.Compare(a.TrackID, b.TrackID), cmp.Compare(a.Award.Plays, b.Award.Plays), cmp.Compare(a.Award.Seconds, b.Award.Seconds))
}

func compareDiamondAchievement(a, b db.AchievementEvent) int {
	return cmp.Or(cmp.Compare(b.Award.Multiple, a.Award.Multiple), compareAchievement(a, b))
}

func keepAchievementTop[T any](list []T, item T, limit int, compare func(T, T) int) []T {
	if len(list) >= limit && compare(item, list[len(list)-1]) >= 0 {
		return list
	}
	list = append(list, item)
	slices.SortFunc(list, compare)
	return list[:min(len(list), limit)]
}

func (b *achievementBuilder) add(trackID int32, events []db.Certification) {
	for _, award := range events {
		_, seen := b.firstTier[award.Tier]
		if !seen {
			b.firstTier[award.Tier] = award
		}
		if award.ReachedAt.Before(b.start) {
			b.held = award.Tier
			continue
		}
		b.earned++
		b.result.Earned.Add(award.Tier)
		event := db.AchievementEvent{TrackID: trackID, Award: award}
		if b.result.First == nil || compareAchievement(event, *b.result.First) < 0 {
			b.result.First = &event
		}
		if award.Tier == "diamond" && (b.diamond == nil || compareDiamondAchievement(event, *b.diamond) < 0) {
			b.diamond = &event
		}
		month := &b.result.Months[int(award.ReachedAt.In(b.start.Location()).Month())-1]
		month.Counts.Add(award.Tier)
		month.Events = keepAchievementTop(month.Events, event, 3, compareAchievement)
		if b.page > 0 {
			b.events = append(b.events, event)
		}
		if seen || award.Tier == "gold" {
			continue
		}
		fromTier := "gold"
		if award.Tier == "diamond" {
			fromTier = "platinum"
		}
		if from, ok := b.firstTier[fromTier]; ok {
			upgrade := db.AchievementUpgrade{AchievementEvent: event, From: from, ElapsedSeconds: award.ReachedAt.Unix() - from.ReachedAt.Unix()}
			b.result.Upgrades[award.Tier] = keepAchievementTop(b.result.Upgrades[award.Tier], upgrade, 5, func(a, b db.AchievementUpgrade) int {
				return cmp.Or(cmp.Compare(a.ElapsedSeconds, b.ElapsedSeconds), cmp.Compare(a.TrackID, b.TrackID))
			})
		}
	}
}

func (b *achievementBuilder) finishTrack(track *db.TrackCertifications) {
	if track == nil {
		return
	}
	if b.diamond != nil {
		b.result.Diamonds = keepAchievementTop(b.result.Diamonds, *b.diamond, 5, compareDiamondAchievement)
		b.diamond = nil
	}
	b.result.HeldAtStart.Add(b.held)
	if b.earned > 0 {
		for _, id := range b.credits[track.TrackID] {
			artist := b.artists[id]
			artist.ArtistID = id
			artist.Songs++
			artist.Events += b.earned
			b.artists[id] = artist
		}
	}
	current := track.Plays
	if b.metric == db.CertificationTime {
		current = track.Seconds
	}
	if track.Next != nil {
		b.addProgress(&b.result.Upcoming, track.TrackID, current, *track.Next)
	}
	b.addProgress(&b.result.RoadToDiamond, track.TrackID, current, db.FirstDiamondTarget(b.metric))
	b.held, b.earned = "", 0
	clear(b.firstTier)
}

func (b *achievementBuilder) addProgress(list *[]db.AchievementProgress, id int32, current int64, target db.Certification) {
	total := target.Plays
	if b.metric == db.CertificationTime {
		total = target.Seconds
	}
	if current <= 0 || current >= total {
		return
	}
	progress := db.AchievementProgress{TrackID: id, Current: current, Target: target, Ratio: float64(current) / float64(total)}
	*list = keepAchievementTop(*list, progress, 5, func(a, b db.AchievementProgress) int {
		return cmp.Or(cmp.Compare(b.Ratio, a.Ratio), cmp.Compare(a.TrackID, b.TrackID))
	})
}

func (b *achievementBuilder) finish(ctx context.Context, tx *sql.Tx, timeline []db.AchievementEvent) error {
	var strongest int64
	for i := range b.result.Months {
		month := &b.result.Months[i]
		month.Month = i + 1
		if month.Counts.Total() > strongest {
			strongest = month.Counts.Total()
			b.result.GoldRush = month.Month
		}
		if month.Events == nil {
			month.Events = []db.AchievementEvent{}
		}
	}
	for _, artist := range b.artists {
		b.result.Artists = keepAchievementTop(b.result.Artists, artist, 5, func(a, b db.AchievementArtist) int {
			return cmp.Or(cmp.Compare(b.Songs, a.Songs), cmp.Compare(b.Events, a.Events), cmp.Compare(a.ArtistID, b.ArtistID))
		})
	}
	tracks, artists := map[int32]bool{}, map[int32]bool{}
	if len(b.result.Diamonds) > 0 {
		b.result.HighestDiamond = &b.result.Diamonds[0]
	}
	for _, event := range b.result.Diamonds {
		tracks[event.TrackID] = true
	}
	for _, event := range []*db.AchievementEvent{b.result.First, b.result.HighestDiamond} {
		if event != nil {
			tracks[event.TrackID] = true
		}
	}
	for _, month := range b.result.Months {
		for _, event := range month.Events {
			tracks[event.TrackID] = true
		}
	}
	for _, event := range timeline {
		tracks[event.TrackID] = true
	}
	for _, upgrades := range b.result.Upgrades {
		for _, upgrade := range upgrades {
			tracks[upgrade.TrackID] = true
		}
	}
	for _, items := range [][]db.AchievementProgress{b.result.Upcoming, b.result.RoadToDiamond} {
		for _, item := range items {
			tracks[item.TrackID] = true
		}
	}
	for _, item := range b.result.Artists {
		artists[item.ArtistID] = true
	}
	var err error
	b.result.Tracks, err = loadWrappedChartCatalog(ctx, tx, tracks, wrappedTrackCatalogSQL)
	if err != nil {
		return err
	}
	b.result.ArtistCatalog, err = loadWrappedChartCatalog(ctx, tx, artists, wrappedArtistCatalogSQL)
	return err
}

func (s *Sqlite) GetAchievementHistory(ctx context.Context, start, end time.Time, metric string, page int) (*db.AchievementHistory, error) {
	return s.getAchievementHistory(ctx, start, end, metric, page, nil)
}

func (s *Sqlite) GetScopedAchievementHistory(ctx context.Context, scope db.AnalyticsScope, start, end time.Time, metric string, page int) (*db.AchievementHistory, error) {
	return s.getAchievementHistory(ctx, start, end, metric, page, &scope)
}

func (s *Sqlite) getAchievementHistory(ctx context.Context, start, end time.Time, metric string, page int, scope *db.AnalyticsScope) (*db.AchievementHistory, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	credits, err := loadWrappedArtistCredits(ctx, tx)
	if err != nil {
		return nil, err
	}
	builder := newAchievements(metric, start, credits, max(1, page))
	if err := scanAchievementHistory(ctx, tx, builder, end, scope); err != nil {
		return nil, err
	}
	slices.SortFunc(builder.events, func(a, b db.AchievementEvent) int {
		return cmp.Or(b.Award.ReachedAt.Compare(*a.Award.ReachedAt), compareAchievement(a, b))
	})
	from := min((builder.page-1)*achievementPageSize, len(builder.events))
	to := min(from+achievementPageSize, len(builder.events))
	timeline := append([]db.AchievementEvent{}, builder.events[from:to]...)
	if err := builder.finish(ctx, tx, timeline); err != nil {
		return nil, err
	}
	return &db.AchievementHistory{
		AchievementSummary: builder.result, Metric: metric, Month: start.Format("2006-01"),
		Timezone: start.Location().String(), EndExclusive: end, Timeline: timeline,
		Page: builder.page, ItemsPerPage: achievementPageSize, NextPage: to < len(builder.events),
	}, tx.Commit()
}

func scanAchievementHistory(ctx context.Context, tx *sql.Tx, builder *achievementBuilder, end time.Time, scope *db.AnalyticsScope) error {
	query, args := achievementListensSQL, []any{end.Unix()}
	if scope != nil {
		filter, values, err := certificationEventFilter(scope, end.Unix()-1)
		if err != nil {
			return err
		}
		// A normal join lets SQLite choose the scoped event index.
		query = achievementListensColumns + " JOIN " + achievementListensPredicate + filter + achievementListensOrder
		args = values
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var state *db.TrackCertifications
	for rows.Next() {
		var track, album int32
		var at, duration int64
		if err := rows.Scan(&track, &album, &duration, &at); err != nil {
			return err
		}
		if state == nil || state.TrackID != track {
			builder.finishTrack(state)
			if builder.metric == db.CertificationTime {
				state = db.NewTrackTimeCertifications(track, "")
			} else {
				state = db.NewTrackCertifications(track, "")
			}
		}
		if builder.metric == db.CertificationTime {
			state.AddTimedListen(time.Unix(at, 0), duration)
		} else {
			state.AddListen(time.Unix(at, 0))
		}
		builder.add(track, state.History)
		state.Current = nil
		state.History = state.History[:0]
	}
	builder.finishTrack(state)
	return rows.Err()
}
