package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/google/uuid"
	modernsqlite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const (
	spotifyLeaseDuration = 30 * time.Second
	spotifyBatchSize     = 32
)

func (s *Sqlite) GetSpotifyExecution(ctx context.Context, owner int32, plan string) (spotifyhistory.Execution, error) {
	var e spotifyhistory.Execution
	var stale, invalidAccount bool
	var leaseUntil int64
	var total int64
	err := s.db.QueryRowContext(ctx, `SELECT spotify_import_plans.retired,catalog_stale OR history_stale,
		NOT `+spotifyPlanAccountExists+`,
		coalesce(e.state,'ready'),coalesce(e.lease_until,0),
		coalesce(e.total,0),coalesce(e.excluded,0),coalesce(e.committed,0),coalesce(e.replayed,0),coalesce(e.message,'')
		FROM spotify_import_plans LEFT JOIN spotify_executions e ON e.plan=spotify_import_plans.id
		WHERE spotify_import_plans.id=? AND owner=? AND approved_at IS NOT NULL`, plan, owner).
		Scan(&e.Retired, &stale, &invalidAccount, &e.State, &leaseUntil, &total, &e.Excluded, &e.Committed, &e.Replayed, &e.Message)
	if errors.Is(err, sql.ErrNoRows) {
		return e, spotifyhistory.ErrPlanUnavailable
	}
	if err != nil {
		return e, err
	}
	e.Started = e.State != spotifyhistory.ExecutionReady
	if !e.Started {
		approved, err := s.GetSpotifyPlan(ctx, owner, plan)
		if err != nil {
			return e, err
		}
		total = approved.Keep + approved.Replays
		e.Excluded = approved.Report.Detected - approved.Report.Eligible + approved.Excluded
	}
	e.Pending = total - e.Committed - e.Replayed
	active := spotifyExecutionActive(e.State) && leaseUntil > time.Now().Unix()
	if spotifyExecutionActive(e.State) && !active {
		e.State = spotifyhistory.ExecutionPaused
		e.Message = "Execution was interrupted. Resume from the last committed batch."
	}
	if !active && e.State != spotifyhistory.ExecutionCompleted && (stale || invalidAccount) {
		e.State = spotifyhistory.ExecutionReviewRequired
		e.Message = "Destination evidence changed. Keep the committed results and review a replacement plan."
	}
	if e.State == spotifyhistory.ExecutionReviewRequired {
		e.Conflicts = e.Pending
	}
	if e.State == spotifyhistory.ExecutionFailed {
		e.Failures = 1 // a batch failed, its observations remain pending
	}
	return e, nil
}

func spotifyExecutionActive(state string) bool {
	return state == spotifyhistory.ExecutionRunning || state == spotifyhistory.ExecutionCancelRequested
}

// ClaimSpotifyExecution fences old workers before allowing a replacement lease.
// The single active job per database limits competition with normal scrobbling.
func (s *Sqlite) ClaimSpotifyExecution(ctx context.Context, owner int32, plan string, revision int64) (string, error) {
	lease, err := uuid.NewRandom()
	if err != nil {
		return "", err
	}
	now := time.Now()
	result, err := s.db.ExecContext(ctx, `INSERT INTO spotify_executions(plan,revision,state,lease,lease_until,total,excluded)
		SELECT id,revision,'running',?1,?2,
			coalesce((SELECT sum(observations) FROM spotify_plan_groups WHERE plan=?3 AND decision IN ('keep','replay','new_recording')),0),
			json_extract(report,'$.detected')-json_extract(report,'$.eligible')+
			coalesce((SELECT sum(observations) FROM spotify_plan_groups WHERE plan=?3 AND decision='exclude'),0)
		FROM spotify_import_plans WHERE id=?3 AND owner=?4 AND revision=?5 AND approved_at IS NOT NULL AND retired=0
		AND `+spotifyPlanUnchanged+` AND `+spotifyPlanAccountExists+` AND `+spotifyPlanReviewReady+`
		AND NOT EXISTS(SELECT 1 FROM spotify_executions WHERE state IN ('running','cancel_requested') AND lease_until>?6)
		ON CONFLICT(plan) DO UPDATE SET state='running',lease=excluded.lease,lease_until=excluded.lease_until,message=''
		WHERE spotify_executions.revision=excluded.revision AND
			(spotify_executions.state IN ('paused','failed') OR
			 (spotify_executions.state IN ('running','cancel_requested') AND spotify_executions.lease_until<=?6))`,
		lease.String(), now.Add(spotifyLeaseDuration).Unix(), plan, owner, revision, now.Unix())
	if err := requireSpotifyChange(result, err, spotifyhistory.ErrPlanConflict); err != nil {
		if !errors.Is(err, spotifyhistory.ErrPlanConflict) {
			return "", err
		}
		e, statusErr := s.GetSpotifyExecution(ctx, owner, plan)
		if statusErr != nil {
			return "", statusErr
		}
		if e.State == spotifyhistory.ExecutionReviewRequired {
			return "", spotifyhistory.ErrPlanStale
		}
		return "", err
	}
	return lease.String(), nil
}

func (s *Sqlite) CancelSpotifyExecution(ctx context.Context, owner int32, plan string, revision int64) error {
	result, err := s.db.ExecContext(ctx, `UPDATE spotify_executions SET state='cancel_requested'
		WHERE plan=? AND revision=? AND state IN ('running','cancel_requested') AND lease_until>?
		AND EXISTS(SELECT 1 FROM spotify_import_plans p WHERE p.id=plan AND p.owner=? AND p.retired=0)`,
		plan, revision, time.Now().Unix(), owner)
	return requireSpotifyChange(result, err, spotifyhistory.ErrPlanConflict)
}

// Retiring a partial job releases the account slot without deleting the ledger
// or undoing committed listens. An active lease excludes retirement.
func (s *Sqlite) RetireSpotifyExecution(ctx context.Context, owner int32, plan string, revision int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE spotify_import_plans SET retired=1
		WHERE id=? AND owner=? AND revision=? AND approved_at IS NOT NULL AND retired=0
		AND EXISTS(SELECT 1 FROM spotify_executions e WHERE e.plan=id
			AND (e.state IN ('paused','failed','review_required') OR (e.state IN ('running','cancel_requested') AND e.lease_until<=?)))`,
		plan, owner, revision, time.Now().Unix())
	if err := requireSpotifyChange(result, err, spotifyhistory.ErrPlanConflict); err != nil {
		return err
	}
	if err = releaseSpotifySnapshot(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func releaseSpotifySnapshot(ctx context.Context, tx *sql.Tx) error {
	// Permit a replacement of the exact manifest even when the retired plan
	// committed only replay links and no catalog or listening rows changed.
	_, err := tx.ExecContext(ctx, "UPDATE spotify_plan_catalog_revision SET revision=revision+1")
	return err
}

func (s *Sqlite) RunSpotifyExecution(ctx context.Context, plan, lease string) {
	for {
		done, err := s.commitSpotifyBatch(ctx, plan, lease)
		if done {
			return
		}
		if err != nil && !spotifyBusy(err) {
			state, message := spotifyhistory.ExecutionFailed, "Batch failed. Committed progress is safe to resume."
			switch {
			case errors.Is(err, spotifyhistory.ErrPlanStale):
				state, message = spotifyhistory.ExecutionReviewRequired, "Approved evidence changed. Review a replacement plan."
			case ctx.Err() != nil:
				state, message = spotifyhistory.ExecutionPaused, "Execution was interrupted. Resume from the last committed batch."
			}
			saveCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			// The fence prevents reporting a failure over a newer worker or
			// over a completion whose commit succeeded before a connection error.
			_, _ = s.db.ExecContext(saveCtx, `UPDATE spotify_executions SET state=?,message=?,lease=NULL,lease_until=0
				WHERE plan=? AND lease=? AND state IN ('running','cancel_requested')`, state, message, plan, lease)
			cancel()
			return
		}
		delay := 12 * time.Millisecond
		if err != nil {
			delay = 150 * time.Millisecond
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
}

func spotifyBusy(err error) bool {
	var sqliteError *modernsqlite.Error
	return errors.As(err, &sqliteError) && sqliteError.Code()&0xff == sqlite3.SQLITE_BUSY
}
