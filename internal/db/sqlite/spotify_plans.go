package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/google/uuid"
)

const (
	spotifyPlanLifetime         = 24 * time.Hour
	spotifyConfirmationLifetime = 5 * time.Minute
)

const spotifyCatalogRevision = "(SELECT revision FROM spotify_plan_catalog_revision)"
const spotifyOwnerRevision = "coalesce((SELECT SUM(revision) FROM spotify_plan_history_revision WHERE owner=? AND day BETWEEN ? AND ?),0)"
const spotifyPlanUnchanged = "catalog_stale=0 AND history_stale=0"

type spotifyPlanSnapshot struct {
	catalog, history, firstDay, lastDay, firstSecond, lastSecond int64
}

const stageSpotifyPlan = `
CREATE TEMP TABLE plan_ordinals (file INTEGER, ordinal INTEGER, fingerprint TEXT NOT NULL, occurrence_id TEXT NOT NULL, portable_origin TEXT NOT NULL, spotify_timestamp_evidence TEXT, PRIMARY KEY(file,ordinal)) WITHOUT ROWID;
CREATE TEMP TABLE plan_assessments (
	fingerprint TEXT PRIMARY KEY, recording TEXT NOT NULL, flags INTEGER NOT NULL, track INTEGER NOT NULL,
	candidate TEXT NOT NULL, second INTEGER NOT NULL, nanos INTEGER NOT NULL, measured_ms INTEGER, replay_key TEXT
) WITHOUT ROWID;
CREATE TEMP TABLE plan_files (file INTEGER PRIMARY KEY, digest TEXT NOT NULL, byte_count INTEGER NOT NULL, record_count INTEGER NOT NULL);`

func (s *Sqlite) PrepareSpotifyPlan(ctx context.Context, owner int32, account string, policy spotifyhistory.Policy,
	receipts []spotifyhistory.FileReceipt, records spotifyhistory.Observations, progress func(spotifyhistory.Progress) error) (spotifyhistory.Plan, error) {
	var plan spotifyhistory.Plan
	if !policy.Valid() || len(receipts) == 0 || len(receipts) > spotifyhistory.DraftMaxFiles {
		return plan, spotifyhistory.ErrFormat
	}
	owned, err := s.HasSpotifyAccount(ctx, owner, account)
	if err != nil {
		return plan, err
	}
	if !owned {
		return plan, spotifyhistory.ErrAccount
	}
	if err := s.pruneSpotifyPlans(ctx, time.Now().Unix()); err != nil {
		return plan, err
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return plan, err
	}
	defer conn.Close()
	defer conn.Raw(func(any) error { return driver.ErrBadConn })
	if _, err := conn.ExecContext(ctx, "PRAGMA temp_store=FILE; PRAGMA temp.cache_size=-4096"); err != nil {
		return plan, err
	}
	report := spotifyhistory.Report{Excluded: map[string]int64{}}
	snapshot, err := analyzeSpotifyPlan(ctx, conn, owner, account, policy, receipts, records, &report, progress)
	if err != nil {
		return plan, err
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return plan, err
	}
	storedReport, err := json.Marshal(report)
	if err != nil {
		return plan, err
	}
	files := make([]string, len(receipts))
	for i, receipt := range receipts {
		files[i] = receipt.Digest
	}
	slices.Sort(files)
	inputDigest := spotifyTokenHash(strings.Join(files, "\n"))
	planID, err := persistSpotifyPlan(ctx, conn, owner, account, policy, id.String(), inputDigest, snapshot, storedReport)
	if err != nil {
		return plan, err
	}
	// The plan was committed on conn. Release it before reading through the
	// pool because some installations and tests use a single connection.
	if err := conn.Raw(func(any) error { return driver.ErrBadConn }); !errors.Is(err, driver.ErrBadConn) && err != nil {
		return plan, err
	}
	conn.Close()
	return s.GetSpotifyPlan(ctx, owner, planID)
}

func analyzeSpotifyPlan(ctx context.Context, conn *sql.Conn, owner int32, account string, policy spotifyhistory.Policy,
	receipts []spotifyhistory.FileReceipt, records spotifyhistory.Observations, report *spotifyhistory.Report,
	progress func(spotifyhistory.Progress) error) (spotifyPlanSnapshot, error) {
	var snapshot spotifyPlanSnapshot
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return snapshot, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, stageSpotify+";"+stageSpotifyPlan); err != nil {
		return snapshot, err
	}
	for i, receipt := range receipts {
		if _, err := tx.ExecContext(ctx, "INSERT INTO temp.plan_files VALUES (?,?,?,?)", i+1, receipt.Digest, receipt.Bytes, receipt.Records); err != nil {
			return snapshot, err
		}
	}
	pointer, err := tx.PrepareContext(ctx, "INSERT INTO temp.plan_ordinals VALUES (?,?,?,?,?,?)")
	if err != nil {
		return snapshot, err
	}
	defer pointer.Close()
	err = stageSpotifyFiles(ctx, tx, policy, records, spotifyhistory.PreviewLimits{Files: spotifyhistory.DraftMaxFiles, Records: spotifyhistory.DraftMaxRecords}, report,
		func(file, ordinal int64, fingerprint string, evidence *spotifyhistory.TimestampEvidence) error {
			if file < 1 || file > int64(len(receipts)) || ordinal > receipts[file-1].Records {
				return spotifyhistory.ErrFormat
			}
			occurrence, origin := spotifyhistory.PlannedOccurrenceIdentity(account, receipts[file-1].Digest, ordinal)
			var saved *string
			if evidence != nil {
				raw, err := json.Marshal(evidence)
				if err != nil {
					return err
				}
				value := string(raw)
				saved = &value
			}
			_, err := pointer.ExecContext(ctx, file, ordinal, fingerprint, occurrence, origin, saved)
			return err
		})
	if err != nil {
		return snapshot, err
	}
	// Staging touched TEMP only. Capture the destination snapshot immediately
	// before matching and restrict history invalidation to the staged UTC-day range.
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(min(min(second,coalesce(offline_ms/1000,second))/86400),0),
		coalesce(max(max(second,coalesce(offline_ms/1000,second))/86400),-1),
		coalesce(min(min(second,coalesce(offline_ms/1000,second))),0),
		coalesce(max(max(second,coalesce(offline_ms/1000,second))),-1)
		FROM temp.spotify_preview_observations`).Scan(&snapshot.firstDay, &snapshot.lastDay, &snapshot.firstSecond, &snapshot.lastSecond); err != nil {
		return snapshot, err
	}
	if err := tx.QueryRowContext(ctx, "SELECT "+spotifyCatalogRevision+","+spotifyOwnerRevision,
		owner, snapshot.firstDay, snapshot.lastDay).Scan(&snapshot.catalog, &snapshot.history); err != nil {
		return snapshot, err
	}
	review, err := tx.PrepareContext(ctx, "INSERT INTO temp.plan_assessments VALUES (?,?,?,?,?,?,?,?,nullif(?,''))")
	if err != nil {
		return snapshot, err
	}
	defer review.Close()
	err = analyzeSpotify(ctx, tx, owner, spotifyhistory.AccountPrefix+account, report, progress,
		func(o spotifyObservation, _ int, track int64, assessment spotifyAssessment) error {
			_, err := review.ExecContext(ctx, o.fingerprint, o.recording, assessment.flags, track, o.candidate, o.second, o.nanos, o.measured, assessment.possibleReplay)
			return err
		})
	if err != nil {
		return snapshot, err
	}
	if report.Files != int64(len(receipts)) {
		return snapshot, spotifyhistory.ErrFormat
	}
	if _, err := tx.ExecContext(ctx, `CREATE INDEX temp.spotify_plan_ordinal_lookup ON plan_ordinals(fingerprint);
		CREATE INDEX temp.spotify_plan_assessment_group ON plan_assessments(recording,flags,track)`); err != nil {
		return snapshot, err
	}
	return snapshot, tx.Commit()
}

func persistSpotifyPlan(ctx context.Context, conn *sql.Conn, owner int32, account string, policy spotifyhistory.Policy, id, inputDigest string,
	snapshot spotifyPlanSnapshot, report []byte) (string, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	now := time.Now()
	// The first statement acquires the writer and revalidates the snapshot.
	result, err := tx.ExecContext(ctx, `INSERT INTO spotify_import_plans
		(id,owner,account,policy,minimum_ms,catalog_revision,history_revision,first_day,last_day,first_second,last_second,created_at,expires_at,report,input_digest)
		SELECT ?,?,?,?,?,?,?,?,?,?,?,?,?,?,? WHERE `+spotifyCatalogRevision+`=? AND `+spotifyOwnerRevision+`=?
			AND NOT EXISTS(SELECT 1 FROM spotify_import_plans WHERE owner=? AND account=? AND policy=? AND minimum_ms=?
				AND input_digest=? AND retired=0 AND (approved_at IS NOT NULL OR expires_at>?) AND `+spotifyPlanUnchanged+`)
		ON CONFLICT(owner,account,policy,minimum_ms,input_digest,catalog_revision,history_revision) DO NOTHING`,
		id, owner, account, policy.Mode, policy.MinimumMS, snapshot.catalog, snapshot.history, snapshot.firstDay, snapshot.lastDay, snapshot.firstSecond, snapshot.lastSecond, now.Unix(), now.Add(spotifyPlanLifetime).Unix(), string(report), inputDigest,
		snapshot.catalog, owner, snapshot.firstDay, snapshot.lastDay, snapshot.history,
		owner, account, policy.Mode, policy.MinimumMS, inputDigest, now.Unix())
	if err := requireSpotifyChange(result, err, spotifyhistory.ErrPlanStale); err != nil {
		if !errors.Is(err, spotifyhistory.ErrPlanStale) {
			return "", err
		}
		var existing string
		err = tx.QueryRowContext(ctx, `SELECT id FROM spotify_import_plans WHERE owner=? AND account=? AND policy=? AND minimum_ms=?
			AND input_digest=? AND retired=0 AND (approved_at IS NOT NULL OR expires_at>?) AND `+spotifyPlanUnchanged+
			" ORDER BY approved_at IS NOT NULL DESC,created_at DESC,id LIMIT 1",
			owner, account, policy.Mode, policy.MinimumMS, inputDigest, now.Unix()).Scan(&existing)
		if errors.Is(err, sql.ErrNoRows) {
			err = spotifyhistory.ErrPlanStale
		}
		return existing, err
	}
	var retained int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM spotify_import_plans WHERE retired=0").Scan(&retained); err != nil {
		return "", err
	}
	if retained > 4 {
		return "", spotifyhistory.ErrPlanConflict
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO spotify_plan_files SELECT ?,digest,byte_count,record_count FROM temp.plan_files", id); err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO spotify_plan_groups
		(plan,recording,title,artist,album,flags,suggested_track,selected_track,observations,decision)
		SELECT ?, A.recording,L.title,L.artist,L.album,A.flags,nullif(A.track,0),
		    CASE WHEN A.flags=0 THEN nullif(A.track,0) END, A.observations,
		    CASE WHEN A.flags=0 AND A.track>0 THEN 'keep' ELSE 'review' END
		FROM (
		  SELECT recording,flags,track,count(*) observations FROM temp.plan_assessments JOIN temp.plan_ordinals USING(fingerprint)
		  GROUP BY recording,flags,track
		) A JOIN temp.spotify_preview_labels L ON L.recording=A.recording
		WHERE (L.title,L.artist,L.album)=(SELECT title,artist,album FROM temp.spotify_preview_labels
			WHERE recording=A.recording ORDER BY title,artist,album LIMIT 1)
		ORDER BY A.flags<>0 DESC,A.recording,A.flags,A.track`, id)
	if err != nil {
		return "", err
	}
	// The grouping key is independent of the order in which files were uploaded.
	if _, err := tx.ExecContext(ctx, `INSERT INTO spotify_plan_occurrences
		(group_id,file_digest,ordinal,occurrence_id,portable_origin,candidate,evidence,second,nanos,measured_ms,possible_replay_key,spotify_timestamp_evidence)
		SELECT G.id,F.digest,O.ordinal,O.occurrence_id,O.portable_origin,A.candidate,A.fingerprint,A.second,A.nanos,A.measured_ms,A.replay_key,O.spotify_timestamp_evidence
		FROM spotify_plan_groups G JOIN temp.plan_assessments A
			ON A.recording=G.recording AND A.flags=G.flags AND A.track=coalesce(G.suggested_track,0)
		JOIN temp.plan_ordinals O ON O.fingerprint=A.fingerprint JOIN temp.plan_files F ON F.file=O.file
		WHERE G.plan=?`, id); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func requireSpotifyChange(result sql.Result, err error, conflict error) error {
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return conflict
	}
	return err
}

func (s *Sqlite) pruneSpotifyPlans(ctx context.Context, now int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM spotify_import_plans WHERE approved_at IS NULL AND expires_at<=?", now)
	return err
}

func spotifyTokenHash(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

const spotifyPlanAccountExists = `(EXISTS(SELECT 1 FROM spotify_import_accounts a WHERE a.owner=spotify_import_plans.owner
		AND a.id=spotify_import_plans.account)
	OR EXISTS(SELECT 1 FROM listens l WHERE l.user_id=spotify_import_plans.owner
		AND l.replay_namespace='spotify:account:v1:'||spotify_import_plans.account
		AND l.ingestion='spotify_import' AND l.external_key IS NOT NULL))`

func (s *Sqlite) ListSpotifyPlans(ctx context.Context, owner int32) ([]string, error) {
	if err := s.pruneSpotifyPlans(ctx, time.Now().Unix()); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id FROM spotify_import_plans WHERE owner=? ORDER BY retired,created_at DESC,id DESC LIMIT 20", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Sqlite) GetSpotifyPlan(ctx context.Context, owner int32, id string) (spotifyhistory.Plan, error) {
	plan := spotifyhistory.Plan{ID: id}
	var report string
	err := s.db.QueryRowContext(ctx, `SELECT account,policy,minimum_ms,revision,expires_at,approved_at IS NOT NULL,
		NOT (`+spotifyPlanUnchanged+` AND `+spotifyPlanAccountExists+`),report,
		coalesce(SUM(CASE WHEN decision='review' THEN observations END),0),
		coalesce(SUM(CASE WHEN decision IN ('keep','new_recording') THEN observations END),0),
		coalesce(SUM(CASE WHEN decision='replay' THEN observations END),0),
		coalesce(SUM(CASE WHEN decision='exclude' THEN observations END),0)
		FROM spotify_import_plans LEFT JOIN spotify_plan_groups g ON g.plan=spotify_import_plans.id
		WHERE spotify_import_plans.id=? AND owner=? AND (approved_at IS NOT NULL OR expires_at>?) GROUP BY spotify_import_plans.id`,
		id, owner, time.Now().Unix()).Scan(&plan.Account, &plan.Policy.Mode, &plan.Policy.MinimumMS, &plan.Revision,
		&plan.ExpiresAt, &plan.Approved, &plan.Stale, &report, &plan.Unresolved, &plan.Keep, &plan.Replays, &plan.Excluded)
	if errors.Is(err, sql.ErrNoRows) {
		err = spotifyhistory.ErrPlanUnavailable
	}
	if err != nil {
		return plan, err
	}
	return plan, json.Unmarshal([]byte(report), &plan.Report)
}

func (s *Sqlite) requireSpotifyPlanAccess(ctx context.Context, owner int32, id string) error {
	var exists bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM spotify_import_plans WHERE id=? AND owner=? AND (approved_at IS NOT NULL OR expires_at>?))",
		id, owner, time.Now().Unix()).Scan(&exists)
	if err == nil && !exists {
		return spotifyhistory.ErrPlanUnavailable
	}
	return err
}

func (s *Sqlite) ListSpotifyPlanGroups(ctx context.Context, owner int32, id string, after int64) (spotifyhistory.PlanPage, error) {
	if err := s.requireSpotifyPlanAccess(ctx, owner, id); err != nil {
		return spotifyhistory.PlanPage{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT g.id,g.recording,g.title,g.artist,g.album,g.flags|g.target_flags,g.target_flags,g.suggested_track,g.selected_track,g.observations,g.decision,
		(SELECT json_group_array(json(evidence)) FROM (
			SELECT o.spotify_timestamp_evidence AS evidence FROM spotify_plan_occurrences o
			WHERE o.group_id=g.id AND o.spotify_timestamp_evidence IS NOT NULL
			ORDER BY coalesce(date(o.second,'unixepoch')<>date(o.offline_second,'unixepoch'),0) DESC,
				(json_extract(o.spotify_timestamp_evidence,'$.offline_status') IN ('negative','malformed','overflow','out_of_range')) DESC,
				o.offline_second IS NOT NULL DESC, o.file_digest,o.ordinal LIMIT 3))
		FROM spotify_plan_groups g JOIN spotify_import_plans p ON p.id=g.plan
		WHERE p.id=? AND p.owner=? AND g.id>? ORDER BY g.id LIMIT ?`,
		id, owner, after, spotifyhistory.PlanPageSize+1)
	if err != nil {
		return spotifyhistory.PlanPage{}, err
	}
	defer rows.Close()
	page := spotifyhistory.PlanPage{Groups: []spotifyhistory.PlanGroup{}}
	for rows.Next() {
		if len(page.Groups) == spotifyhistory.PlanPageSize {
			page.Next = page.Groups[len(page.Groups)-1].ID
			break
		}
		var g spotifyhistory.PlanGroup
		var samples string
		if err := rows.Scan(&g.ID, &g.Recording, &g.Title, &g.Artist, &g.Album, &g.Flags, &g.TargetFlags, &g.SuggestedTrack, &g.SelectedTrack, &g.Observations, &g.Decision, &samples); err != nil {
			return page, err
		}
		if err := json.Unmarshal([]byte(samples), &g.TimestampSamples); err != nil {
			return page, err
		}
		page.Groups = append(page.Groups, g)
	}
	return page, rows.Err()
}

func (s *Sqlite) ListSpotifyPlanFiles(ctx context.Context, owner int32, id string) ([]spotifyhistory.FileReceipt, error) {
	if err := s.requireSpotifyPlanAccess(ctx, owner, id); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT digest,byte_count,record_count FROM spotify_plan_files f
		JOIN spotify_import_plans p ON p.id=f.plan WHERE p.id=? AND p.owner=? ORDER BY digest`, id, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := []spotifyhistory.FileReceipt{}
	for rows.Next() {
		var file spotifyhistory.FileReceipt
		if err := rows.Scan(&file.Digest, &file.Bytes, &file.Records); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

func (s *Sqlite) spotifyPlanMutationError(ctx context.Context, owner int32, id string) error {
	plan, err := s.GetSpotifyPlan(ctx, owner, id)
	if err != nil {
		return err
	}
	if !plan.Approved && plan.Stale {
		return spotifyhistory.ErrPlanStale
	}
	return spotifyhistory.ErrPlanConflict
}

func (s *Sqlite) DecideSpotifyPlanGroup(ctx context.Context, owner int32, id string, group int64, decision spotifyhistory.Decision) (spotifyhistory.Plan, error) {
	switch decision.Action {
	case "keep":
		if decision.Track == nil || *decision.Track <= 0 {
			return spotifyhistory.Plan{}, spotifyhistory.ErrPlanDecision
		}
	case "review", "exclude", "new_recording", "replay":
		if decision.Track != nil {
			return spotifyhistory.Plan{}, spotifyhistory.ErrPlanDecision
		}
	default:
		return spotifyhistory.Plan{}, spotifyhistory.ErrPlanDecision
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return spotifyhistory.Plan{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE spotify_import_plans SET revision=revision+1,challenge_hash=NULL,challenge_expires=NULL
		WHERE id=? AND owner=? AND revision=? AND approved_at IS NULL AND expires_at>?
		AND `+spotifyPlanUnchanged+` AND `+spotifyPlanAccountExists,
		id, owner, decision.Revision, time.Now().Unix())
	if err := requireSpotifyChange(result, err, spotifyhistory.ErrPlanConflict); err != nil {
		tx.Rollback()
		if errors.Is(err, spotifyhistory.ErrPlanConflict) {
			err = s.spotifyPlanMutationError(ctx, owner, id)
		}
		return spotifyhistory.Plan{}, err
	}
	targetFlags, err := reassessSpotifyTarget(ctx, tx, owner, id, group, &decision)
	if err != nil {
		return spotifyhistory.Plan{}, err
	}
	result, err = tx.ExecContext(ctx, `UPDATE spotify_plan_groups SET decision=?1,selected_track=?2,target_flags=?9 WHERE id=?3 AND plan=?4 AND
		(?1 IN ('review','exclude') OR
		(?1='keep' AND flags & ?8 = 0 AND EXISTS(SELECT 1 FROM tracks WHERE id=?2)) OR
		(?1='new_recording' AND flags & ?5 <> 0 AND flags & ?6 = 0 AND title<>'' AND artist<>'') OR
		(?1='replay' AND flags & ?7 <> 0))`,
		decision.Action, decision.Track, group, id, spotifyhistory.ReviewUnmatched,
		spotifyhistory.ReviewCatalog|spotifyhistory.ReviewRecording|spotifyhistory.ReviewLabelConflict, spotifyhistory.ReviewPossibleReplay, spotifyhistory.ReviewLabelConflict, targetFlags)
	if err := requireSpotifyChange(result, err, spotifyhistory.ErrPlanDecision); err != nil {
		return spotifyhistory.Plan{}, err
	}
	if err := tx.Commit(); err != nil {
		return spotifyhistory.Plan{}, err
	}
	return s.GetSpotifyPlan(ctx, owner, id)
}

// Reassess the actual target before a keep decision can take effect. Matching
// the same target and flags on a later revision explicitly accepts the evidence.
func reassessSpotifyTarget(ctx context.Context, tx *sql.Tx, owner int32, id string, group int64, decision *spotifyhistory.Decision) (int, error) {
	if decision.Action != "keep" {
		return 0, nil
	}
	var selected sql.NullInt64
	var sourceFlags, previousFlags int
	err := tx.QueryRowContext(ctx, `SELECT selected_track,flags,target_flags FROM spotify_plan_groups
		WHERE id=? AND plan=? AND EXISTS(SELECT 1 FROM tracks WHERE id=?)`, group, id, *decision.Track).
		Scan(&selected, &sourceFlags, &previousFlags)
	if errors.Is(err, sql.ErrNoRows) || err == nil && sourceFlags&spotifyhistory.ReviewLabelConflict != 0 {
		return 0, spotifyhistory.ErrPlanDecision
	}
	if err != nil {
		return 0, err
	}
	var overlap, recording, replay bool
	err = tx.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM spotify_plan_occurrences o JOIN listens l ON l.listened_at IN (o.second,o.offline_second)
			WHERE o.group_id=?1 AND l.user_id=?2 AND l.track_id=?3 AND l.ingestion<>'spotify_import'),
		EXISTS(SELECT 1 FROM spotify_plan_occurrences o JOIN listens l ON l.listened_at=o.second
			WHERE o.group_id=?1 AND l.user_id=?2 AND l.track_id=?3 AND l.ingestion='spotify_import'
				AND l.replay_namespace>=?4 AND l.replay_namespace<?5 AND l.external_key IS NOT NULL
				AND l.listened_at_nanos=o.nanos
				AND (l.external_key<o.candidate||':' OR l.external_key>=o.candidate||';')),
		EXISTS(SELECT 1 FROM spotify_plan_occurrences o JOIN listens l ON l.listened_at=o.second
			WHERE o.group_id=?1 AND l.user_id=?2 AND l.ingestion='spotify_import' AND (
				(l.track_id=?3 AND l.replay_namespace>=?4 AND l.replay_namespace<?5 AND l.external_key IS NOT NULL AND
					(l.listened_at_nanos IS NULL OR (l.listened_at_nanos<>o.nanos AND (l.listened_at_nanos=0 OR o.nanos=0)))) OR
				(l.replay_namespace=(SELECT ?4||account FROM spotify_import_plans WHERE id=?6) AND l.external_key=o.possible_replay_key
					AND l.listened_at_nanos IS o.nanos AND l.measured_ms IS o.measured_ms)))`,
		group, owner, *decision.Track, spotifyhistory.AccountPrefix, spotifyhistory.AccountPrefixEnd, id).
		Scan(&overlap, &recording, &replay)
	if err != nil {
		return 0, err
	}
	var flags int
	if overlap {
		flags |= spotifyhistory.ReviewOverlap
	}
	// Manual choices can create conflicts between groups which had no
	// shared catalog candidate during analysis.
	const competingGroups = `plan=?1 AND selected_track=?2 AND id<>?3
		AND recording LIKE 'spotify:track:%' AND recording<>(SELECT recording FROM spotify_plan_groups WHERE id=?3)
		AND (SELECT recording FROM spotify_plan_groups WHERE id=?3) LIKE 'spotify:track:%'`
	var competing bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM spotify_plan_groups WHERE "+competingGroups+")",
		id, *decision.Track, group).Scan(&competing); err != nil {
		return 0, err
	}
	if recording || competing {
		flags |= spotifyhistory.ReviewRecording
	}
	if competing && (!selected.Valid || selected.Int64 != *decision.Track) {
		if _, err := tx.ExecContext(ctx, `UPDATE spotify_plan_groups SET decision='review',target_flags=target_flags|?4
			WHERE decision='keep' AND `+competingGroups, id, *decision.Track, group, spotifyhistory.ReviewRecording); err != nil {
			return 0, err
		}
	}
	if replay {
		flags |= spotifyhistory.ReviewOccurrence
	}
	if (!selected.Valid || selected.Int64 != *decision.Track || previousFlags != flags) && flags != 0 {
		decision.Action = "review"
	}
	return flags, nil
}

const spotifyPlanReviewReady = `NOT EXISTS(SELECT 1 FROM spotify_plan_groups g WHERE g.plan=spotify_import_plans.id AND
	(g.decision='review' OR (g.decision='keep' AND NOT EXISTS(SELECT 1 FROM tracks t WHERE t.id=g.selected_track))))`

func (s *Sqlite) ChallengeSpotifyPlan(ctx context.Context, owner int32, id string, revision int64) (spotifyhistory.Confirmation, error) {
	return s.challengeSpotifyPlan(ctx, owner, id, revision, time.Now())
}

func (s *Sqlite) challengeSpotifyPlan(ctx context.Context, owner int32, id string, revision int64, now time.Time) (spotifyhistory.Confirmation, error) {
	token, err := uuid.NewRandom()
	if err != nil {
		return spotifyhistory.Confirmation{}, err
	}
	challenge := spotifyhistory.Confirmation{Revision: revision, Token: token.String(), ExpiresAt: now.Add(spotifyConfirmationLifetime).Unix()}
	result, err := s.db.ExecContext(ctx, `UPDATE spotify_import_plans SET challenge_hash=?,challenge_expires=min(?,expires_at)
		WHERE id=? AND owner=? AND revision=? AND approved_at IS NULL AND expires_at>?
			AND `+spotifyPlanReviewReady+`
			AND `+spotifyPlanUnchanged+` AND `+spotifyPlanAccountExists,
		spotifyTokenHash(challenge.Token), challenge.ExpiresAt, id, owner, revision, now.Unix())
	if err := requireSpotifyChange(result, err, spotifyhistory.ErrPlanConflict); err != nil {
		if errors.Is(err, spotifyhistory.ErrPlanConflict) {
			err = s.spotifyPlanMutationError(ctx, owner, id)
		}
		return spotifyhistory.Confirmation{}, err
	}
	// Report the effective expiry, including a plan close to its expiry.
	err = s.db.QueryRowContext(ctx, "SELECT challenge_expires FROM spotify_import_plans WHERE id=? AND owner=? AND challenge_hash=?",
		id, owner, spotifyTokenHash(challenge.Token)).Scan(&challenge.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = spotifyhistory.ErrPlanConflict
	}
	return challenge, err
}

func (s *Sqlite) ConfirmSpotifyPlan(ctx context.Context, owner int32, id string, confirmation spotifyhistory.Confirmation) (spotifyhistory.Plan, error) {
	return s.confirmSpotifyPlan(ctx, owner, id, confirmation, time.Now())
}

func (s *Sqlite) confirmSpotifyPlan(ctx context.Context, owner int32, id string, confirmation spotifyhistory.Confirmation, now time.Time) (spotifyhistory.Plan, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE spotify_import_plans SET approved_at=?1,challenge_hash=NULL,challenge_expires=NULL
		WHERE id=?2 AND owner=?3 AND revision=?4 AND challenge_hash=?5 AND challenge_expires>?1
			AND approved_at IS NULL AND expires_at>?1
			AND `+spotifyPlanReviewReady+`
			AND NOT EXISTS(SELECT 1 FROM spotify_import_plans a WHERE a.owner=?3 AND a.account=spotify_import_plans.account AND a.approved_at IS NOT NULL AND a.retired=0)
			AND `+spotifyPlanUnchanged+` AND `+spotifyPlanAccountExists,
		now.Unix(), id, owner, confirmation.Revision, spotifyTokenHash(confirmation.Token))
	if err := requireSpotifyChange(result, err, spotifyhistory.ErrPlanConflict); err != nil {
		if errors.Is(err, spotifyhistory.ErrPlanConflict) {
			err = s.spotifyPlanMutationError(ctx, owner, id)
		}
		return spotifyhistory.Plan{}, err
	}
	return s.GetSpotifyPlan(ctx, owner, id)
}

func (s *Sqlite) DeleteSpotifyPlan(ctx context.Context, owner int32, id string) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM spotify_import_plans WHERE id=? AND owner=? AND approved_at IS NULL", id, owner)
	if err := requireSpotifyChange(result, err, spotifyhistory.ErrPlanUnavailable); err != nil {
		return err
	}
	return nil
}

// AbandonSpotifyPlan discards only approvals that never acquired a lease.
// Started jobs can be retired while retaining their reconciliation ledger.
func (s *Sqlite) AbandonSpotifyPlan(ctx context.Context, owner int32, id string, revision int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM spotify_import_plans WHERE id=? AND owner=? AND revision=? AND approved_at IS NOT NULL
		AND NOT EXISTS(SELECT 1 FROM spotify_executions e WHERE e.plan=spotify_import_plans.id)`,
		id, owner, revision)
	return requireSpotifyChange(result, err, spotifyhistory.ErrPlanUnavailable)
}
