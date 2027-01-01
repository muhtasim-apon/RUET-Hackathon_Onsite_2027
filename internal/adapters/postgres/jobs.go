package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"goldenhour/internal/core/ids"
)

// Job priorities. Lower runs first.
const (
	PriorityConnect = 0 // the city clock waits for every bank
	PriorityEvent   = 10
)

// NewJob is work to be done later. Jobs with the same Group never overlap.
type NewJob struct {
	RunUID   ids.RunUID
	Kind     string
	Group    string
	Dedupe   string // when set, a second job with the same value is ignored
	Payload  any
	Priority int
}

// Job is work that this process holds for the length of its lease.
type Job struct {
	ID       int64
	RunUID   ids.RunUID
	Kind     string
	Payload  json.RawMessage
	Attempts int
}

// ErrLeaseLost means another worker has taken the job over.
var ErrLeaseLost = errors.New("job lease lost")

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func enqueue(ctx context.Context, db execer, j NewJob) error {
	payload, err := json.Marshal(j.Payload)
	if err != nil {
		return fmt.Errorf("encode %s job: %w", j.Kind, err)
	}
	_, err = db.Exec(ctx, `
		INSERT INTO jobs (run_uid, kind, group_key, dedupe_key, payload, priority)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6) ON CONFLICT (dedupe_key) DO NOTHING`,
		j.RunUID, j.Kind, j.Group, j.Dedupe, payload, j.Priority)
	if err != nil {
		return fmt.Errorf("add %s job: %w", j.Kind, err)
	}
	return nil
}

// ClaimJob takes the next job that is due, or returns nil when there is none.
// A job whose lease has run out belongs to a worker that died, so it is taken again.
func (s *Store) ClaimJob(ctx context.Context, lease time.Duration) (*Job, error) {
	var job *Job
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// One claim at a time. Without this, two workers could both see a group as free.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1, hashtext(current_schema()))`, claimLock); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			UPDATE jobs SET status = 'running', attempts = attempts + 1,
			       lease_until = now() + make_interval(secs => $1)
			WHERE id = (
				SELECT j.id FROM jobs j
				WHERE ((j.status = 'pending' AND j.due_at <= now()) OR (j.status = 'running' AND j.lease_until < now()))
				  AND NOT EXISTS (
				      SELECT 1 FROM jobs other
				      WHERE other.group_key = j.group_key AND other.id <> j.id
				        AND other.status = 'running' AND other.lease_until >= now())
				ORDER BY j.priority, j.due_at, j.id LIMIT 1)
			RETURNING id, COALESCE(run_uid, '') AS run_uid, kind, payload, attempts`, lease.Seconds())
		if err != nil {
			return err
		}
		job, err = pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByName[Job])
		if errors.Is(err, pgx.ErrNoRows) {
			job = nil
			return nil
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("claim job: %w", err)
	}
	return job, nil
}

// RenewJob extends the lease of a job that is taking long.
func (s *Store) RenewJob(ctx context.Context, j *Job, lease time.Duration) error {
	return s.updateHeldJob(ctx, j, `lease_until = now() + make_interval(secs => $3)`, lease.Seconds())
}

// FinishJob marks a job as done.
func (s *Store) FinishJob(ctx context.Context, j *Job) error {
	return s.updateHeldJob(ctx, j, `status = 'done', lease_until = NULL, last_error = NULL, finished_at = now()`)
}

// RetryJob puts a failed job back, to run again after the delay.
func (s *Store) RetryJob(ctx context.Context, j *Job, cause error, delay time.Duration) error {
	return s.updateHeldJob(ctx, j, `status = 'pending', lease_until = NULL, last_error = $3,
		due_at = now() + make_interval(secs => $4)`, cause.Error(), delay.Seconds())
}

// ParkJob stops retrying. Parked jobs stay visible to the admin.
func (s *Store) ParkJob(ctx context.Context, j *Job, cause error) error {
	return s.updateHeldJob(ctx, j, `status = 'parked', lease_until = NULL, last_error = $3, finished_at = now()`, cause.Error())
}

// ReleaseJob gives a job back unfinished, without counting the attempt, when the service stops.
func (s *Store) ReleaseJob(ctx context.Context, j *Job) error {
	return s.updateHeldJob(ctx, j, `status = 'pending', lease_until = NULL, attempts = attempts - 1`)
}

// updateHeldJob changes a job only while we still hold it. The attempt number
// proves that: it grows each time a worker takes the job.
func (s *Store) updateHeldJob(ctx context.Context, j *Job, set string, args ...any) error {
	tag, err := s.pool.Exec(ctx, `UPDATE jobs SET `+set+` WHERE id = $1 AND attempts = $2 AND status = 'running'`,
		append([]any{j.ID, j.Attempts}, args...)...)
	if err != nil {
		return fmt.Errorf("update job %d: %w", j.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrLeaseLost
	}
	return nil
}
