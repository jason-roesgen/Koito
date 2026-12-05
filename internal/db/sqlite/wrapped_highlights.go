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

func loadWrappedHighlights(ctx context.Context, tx *sql.Tx, report *db.WrappedYear) error {
	period := report.Period
	start, end := period.Start.Unix(), min(period.EndExclusive.Unix(), period.AsOf.Unix()+1)

	metadata, err := loadWrappedEvolution(ctx, tx, report, period.Start.Location(), start, end)
	if err != nil {
		return err
	}
	report.Certifications = map[string]*db.WrappedAwards{
		db.CertificationPlays: newWrappedAwards(),
		db.CertificationTime:  newWrappedAwards(),
	}
	if report.Totals.Plays > 0 {
		if err := scanWrappedAwards(ctx, tx, report, start, end); err != nil {
			return err
		}
	}
	awardTracks := map[int32]*models.SimpleTrack{}
	for _, awards := range report.Certifications {
		for _, fastest := range awards.Fastest {
			for _, row := range fastest {
				if awardTracks[row.TrackID] == nil {
					track := &models.SimpleTrack{ID: row.TrackID}
					awardTracks[row.TrackID] = track
					metadata = append(metadata, track)
				}
			}
		}
	}
	if len(metadata) > 0 {
		if err := loadListeningTrackMetadata(ctx, tx, metadata); err != nil {
			return err
		}
	}
	for _, awards := range report.Certifications {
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

func loadWrappedEvolution(ctx context.Context, tx *sql.Tx, report *db.WrappedYear, loc *time.Location, start, end int64) ([]*models.SimpleTrack, error) {
	result := &report.Evolution
	result.RepeatMinimumPlays, result.DailyMinimumPlays = db.RepeatSessionMinimumPlays, db.DailyLoopMinimumPlays
	opts := db.RepeatSessionOpts{}
	runs, overview, err := scanRepeatRunsBetween(ctx, tx, opts, nil, start, end, func(run repeatRun) {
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
	})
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

func scanWrappedAwards(ctx context.Context, tx *sql.Tx, report *db.WrappedYear, start, end int64) error {
	// Only tracks played this year can cross a threshold in the window. Their
	// older listens establish the first play and the thresholds already earned.
	rows, err := tx.QueryContext(ctx, `
		WITH annual_tracks AS (
			SELECT DISTINCT track_id FROM listens WHERE listened_at >= ? AND listened_at < ?
		)
		SELECT l.track_id, l.listened_at, t.duration
		FROM annual_tracks a JOIN tracks t ON t.id = a.track_id
		JOIN listens l ON l.track_id = a.track_id AND l.listened_at < ?
		ORDER BY l.track_id, l.listened_at`, start, end, end)
	if err != nil {
		return err
	}
	defer rows.Close()

	var current int32
	var first int64
	var detail *db.WrappedSongDetail
	var plays, timed *db.TrackCertifications
	var seenPlays, seenTime map[string]bool
	for rows.Next() {
		var track int32
		var at, duration int64
		if err := rows.Scan(&track, &at, &duration); err != nil {
			return err
		}
		if plays == nil || track != current {
			current, first = track, at
			detail = report.SongDetails[track]
			if detail != nil {
				stamp := time.Unix(at, 0).UTC()
				detail.FirstRecordedAt = &stamp
			}
			plays, timed = db.NewTrackCertifications(track, ""), db.NewTrackTimeCertifications(track, "")
			seenPlays, seenTime = map[string]bool{}, map[string]bool{}
		}
		stamp := time.Unix(at, 0).UTC()
		plays.AddListen(stamp)
		timed.AddTimedListen(stamp, duration)
		if len(plays.History)+len(timed.History) > 0 {
			month := int(stamp.In(report.Period.Start.Location()).Month())
			if detail != nil && at >= start {
				saveWrappedSongAwards(detail.Awards[db.CertificationPlays], plays.History)
				saveWrappedSongAwards(detail.Awards[db.CertificationTime], timed.History)
			}
			addWrappedAwards(report.Certifications[db.CertificationPlays], plays, seenPlays, at >= start, month, at-first)
			addWrappedAwards(report.Certifications[db.CertificationTime], timed, seenTime, at >= start, month, at-first)
		}
	}
	return rows.Err()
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
