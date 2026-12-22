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

var wrappedTiers = [...]string{"gold", "platinum", "diamond"}

func loadWrappedHighlights(ctx context.Context, tx *sql.Tx, report *db.WrappedYear, artists map[int32]wrappedCounts, credits map[int32][]int32, scope *db.AnalyticsScope) error {
	period := report.Period
	start, end := period.Start.Unix(), period.CutoffExclusive().Unix()

	metadata, err := loadWrappedEvolution(ctx, tx, report, period.Start.Location(), start, end, scope)
	if err != nil {
		return err
	}
	report.Certifications = map[string]*db.WrappedAwards{
		db.CertificationPlays: newWrappedAwards(),
		db.CertificationTime:  newWrappedAwards(),
	}
	if err := scanWrappedHistory(ctx, tx, report, start, end, artists, credits, scope); err != nil {
		return err
	}
	awardTracks := map[int32]*models.SimpleTrack{}
	addAwardTrack := func(id int32) {
		if awardTracks[id] == nil {
			track := &models.SimpleTrack{ID: id}
			awardTracks[id] = track
			metadata = append(metadata, track)
		}
	}
	for _, awards := range report.Certifications {
		if awards.Representative != nil {
			addAwardTrack(awards.Representative.TrackID)
		}
		for _, fastest := range awards.Fastest {
			for _, row := range fastest {
				addAwardTrack(row.TrackID)
			}
		}
	}
	if len(metadata) > 0 {
		if err := loadListeningTrackMetadata(ctx, tx, metadata); err != nil {
			return err
		}
	}
	for _, awards := range report.Certifications {
		if row := awards.Representative; row != nil {
			row.Title = awardTracks[row.TrackID].Title
		}
		for _, fastest := range awards.Fastest {
			for i := range fastest {
				fastest[i].Title = awardTracks[fastest[i].TrackID].Title
			}
		}
	}
	if len(report.Evolution.TopRepeatSessions) > 0 {
		report.Evolution.RepeatOverview.LongestSession = &report.Evolution.TopRepeatSessions[0]
	}
	if len(report.Evolution.TopDailyLoops) > 0 {
		report.Evolution.DailyOverview.Record = &report.Evolution.TopDailyLoops[0]
	}
	return nil
}

func loadWrappedEvolution(ctx context.Context, tx *sql.Tx, report *db.WrappedYear, loc *time.Location, start, end int64, scope *db.AnalyticsScope) ([]*models.SimpleTrack, error) {
	result := &report.Evolution
	result.RepeatMinimumPlays, result.DailyMinimumPlays = db.RepeatSessionMinimumPlays, db.DailyLoopMinimumPlays
	opts := db.RepeatSessionOpts{Scope: scope}
	runs, overview, err := scanRepeatRunsBetween(ctx, tx, opts, nil, start, end, func(run repeatRun) {
		if run.count >= db.RepeatSessionMinimumPlays {
			report.Identity.RepeatSessionPlays += run.count
		}
		detail := report.SongDetails[run.trackID]
		if detail == nil {
			return
		}
		started := time.Unix(run.at, 0).UTC()
		best := detail.LongestRepeat
		if best == nil || run.count > best.Plays || (run.count == best.Plays && started.Before(best.StartedAt)) {
			detail.LongestRepeat = &db.WrappedSongRepeat{Plays: run.count, StartedAt: started}
		}
	})
	if err != nil {
		return nil, err
	}
	result.RepeatOverview = overview
	sortRepeatRuns(runs, opts)
	result.TopRepeatSessions = make([]db.RepeatSession, 0, min(len(runs), 5))
	for _, run := range runs[:min(len(runs), 5)] {
		result.TopRepeatSessions = append(result.TopRepeatSessions, run.session())
	}

	loops, err := scanDailyLoopsBetween(ctx, tx, loc, start, end, wrappedFeaturedIDs(report.Tracks), func(loop dailyLoopCount) {
		detail := report.SongDetails[loop.trackID]
		best := detail.BiggestDay
		if best == nil || loop.plays > best.Plays || (loop.plays == best.Plays && loop.date < best.Date) {
			detail.BiggestDay = &db.WrappedSongDay{Plays: loop.plays, Date: loop.date}
		}
	}, scope)
	if err != nil {
		return nil, err
	}
	tracks := map[int32]bool{}
	for _, loop := range loops {
		tracks[loop.trackID] = true
	}
	result.DailyOverview.TotalLoops = int64(len(loops))
	result.DailyOverview.UniqueSongs = len(tracks)
	slices.SortFunc(loops, func(a, b dailyLoopCount) int { return compareDailyLoops(a, b, "plays", "desc") })
	result.TopDailyLoops = make([]db.DailyLoop, 0, min(len(loops), 5))
	for _, loop := range loops[:min(len(loops), 5)] {
		result.TopDailyLoops = append(result.TopDailyLoops, loop.result(loc))
	}

	var metadata []*models.SimpleTrack
	for i := range result.TopRepeatSessions {
		metadata = append(metadata, &result.TopRepeatSessions[i].Track)
	}
	for i := range result.TopDailyLoops {
		metadata = append(metadata, &result.TopDailyLoops[i].Track)
	}
	return metadata, nil
}

func newWrappedAwards() *db.WrappedAwards {
	awards := &db.WrappedAwards{Fastest: make(map[string][]db.WrappedFastestAward, len(wrappedTiers))}
	for i := range awards.Months {
		awards.Months[i].Month = i + 1
	}
	for _, tier := range wrappedTiers {
		awards.Fastest[tier] = []db.WrappedFastestAward{}
	}
	return awards
}

func scanWrappedHistory(ctx context.Context, tx *sql.Tx, report *db.WrappedYear, start, end int64,
	artists map[int32]wrappedCounts, credits map[int32][]int32, scope *db.AnalyticsScope,
) error {
	// Stream each track's history in order through the existing track/time
	// index. The archive, memories and annual crossing dates share this pass.
	query, args := achievementListensSQL, []any{report.Period.AsOf.Unix() + 1}
	if scope != nil {
		filter, values, err := analyticsEventFilter(*scope, -1<<63, report.Period.AsOf.Unix())
		if err != nil {
			return err
		}
		query, args = achievementListensColumns+" JOIN "+achievementListensPredicate+filter+achievementListensOrder, values
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	memory := newWrappedMemoryBuilder(report, credits)
	playAchievements := newAchievements(db.CertificationPlays, report.Period.Start, credits, 0)
	timeAchievements := newAchievements(db.CertificationTime, report.Period.Start, credits, 0)
	var history memoryTrackHistory
	var detail *db.WrappedSongDetail
	var plays, timed *db.TrackCertifications
	seenPlays, seenTime := make(map[string]bool, 3), make(map[string]bool, 3)
	for rows.Next() {
		var track, album int32
		var at, duration int64
		if err := rows.Scan(&track, &album, &duration, &at); err != nil {
			return err
		}
		stamp := time.Unix(at, 0).UTC()
		if history.id != track {
			if history.id != 0 {
				memory.finishTrack(history)
			}
			playAchievements.finishTrack(plays)
			timeAchievements.finishTrack(timed)
			history = memoryTrackHistory{id: track, first: stamp, years: map[int]int64{}}
			if at >= start && at < end {
				report.Identity.FirstPlays++
			}
			detail = report.SongDetails[track]
			if detail != nil {
				detail.FirstRecordedAt = &stamp
			}
			plays, timed = nil, nil
			if at < end {
				plays, timed = db.NewTrackCertifications(track, ""), db.NewTrackTimeCertifications(track, "")
				clear(seenPlays)
				clear(seenTime)
			}
		}
		memory.add(&history, album, stamp, max(duration, 0))
		if plays == nil || at >= end {
			continue
		}
		plays.AddListen(stamp)
		timed.AddTimedListen(stamp, duration)
		if len(plays.History)+len(timed.History) > 0 {
			playAchievements.add(track, plays.History)
			timeAchievements.add(track, timed.History)
			month := int(stamp.In(report.Period.Start.Location()).Month())
			if detail != nil && at >= start {
				saveWrappedSongAwards(detail.Awards[db.CertificationPlays], plays.History)
				saveWrappedSongAwards(detail.Awards[db.CertificationTime], timed.History)
			}
			elapsed := at - history.first.Unix()
			addWrappedAwards(report.Certifications[db.CertificationPlays], plays, seenPlays, at >= start, month, elapsed)
			addWrappedAwards(report.Certifications[db.CertificationTime], timed, seenTime, at >= start, month, elapsed)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if history.id != 0 {
		memory.finishTrack(history)
	}
	playAchievements.finishTrack(plays)
	timeAchievements.finishTrack(timed)
	for _, builder := range []*achievementBuilder{playAchievements, timeAchievements} {
		if err := builder.finish(ctx, tx, nil); err != nil {
			return err
		}
		report.Certifications[builder.metric].Achievements = &builder.result
	}
	var returning, credited int64
	for id, count := range artists {
		credited += count.plays
		if first, ok := memory.firstArtist[id]; ok && first.Before(report.Period.Start) {
			returning += count.plays
		}
	}
	report.Identity.ReturningArtistShare = identityShare(returning, credited)
	return memory.finish(ctx, tx, report)
}

func saveWrappedSongAwards(summary *db.WrappedSongAwards, events []db.Certification) {
	if len(events) == 0 {
		return
	}
	latest := events[len(events)-1]
	summary.Latest = &latest
	summary.Count += int64(len(events))
	best := summary.Highest
	for _, event := range events {
		if best == nil || wrappedTierRank(event.Tier) > wrappedTierRank(best.Tier) ||
			(event.Tier == best.Tier && event.Multiple > best.Multiple) {
			award := event
			best = &award
		}
	}
	summary.Highest = best
}

func wrappedTierRank(tier string) int {
	return slices.Index(wrappedTiers[:], tier)
}

func addWrappedAwards(result *db.WrappedAwards, track *db.TrackCertifications, seen map[string]bool, inYear bool, month int, elapsed int64) {
	for _, award := range track.History {
		firstOfTier := !seen[award.Tier]
		seen[award.Tier] = true
		if !inYear {
			continue
		}
		best := result.Representative
		if best == nil || cmp.Or(
			cmp.Compare(wrappedTierRank(award.Tier), wrappedTierRank(best.Award.Tier)),
			award.ReachedAt.Compare(*best.Award.ReachedAt),
			cmp.Compare(best.TrackID, track.TrackID),
		) > 0 {
			result.Representative = &db.WrappedAwardHighlight{TrackID: track.TrackID, Award: award}
		}
		counts := &result.Months[month-1]
		switch award.Tier {
		case "gold":
			counts.Gold++
		case "platinum":
			counts.Platinum++
		case "diamond":
			counts.Diamond++
		}
		if firstOfTier {
			fastest := append(result.Fastest[award.Tier], db.WrappedFastestAward{
				TrackID: track.TrackID, ElapsedSeconds: elapsed, Award: award,
			})
			slices.SortFunc(fastest, func(a, b db.WrappedFastestAward) int {
				return cmp.Or(cmp.Compare(a.ElapsedSeconds, b.ElapsedSeconds), cmp.Compare(a.TrackID, b.TrackID))
			})
			result.Fastest[award.Tier] = fastest[:min(len(fastest), 5)]
		}
	}
	// The engine's counters and next threshold survive after consuming events.
	track.Current = nil
	track.History = track.History[:0]
}
