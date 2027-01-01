// Package worker does the work that events ask for, after they are saved.
package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"runtime/debug"
	"sync"
	"time"

	"goldenhour/internal/adapters/postgres"
)

// Handler does one job. A job can run more than once, so a handler must be safe to repeat.
type Handler func(ctx context.Context, job *postgres.Job) error

// JobStore is the queue.
type JobStore interface {
	ClaimJob(ctx context.Context, lease time.Duration) (*postgres.Job, error)
	RenewJob(ctx context.Context, j *postgres.Job, lease time.Duration) error
	FinishJob(ctx context.Context, j *postgres.Job) error
	RetryJob(ctx context.Context, j *postgres.Job, cause error, delay time.Duration) error
	ParkJob(ctx context.Context, j *postgres.Job, cause error) error
	ReleaseJob(ctx context.Context, j *postgres.Job) error
}

// Settings control the pool. Zero values are replaced by defaults.
type Settings struct {
	Workers     int
	Lease       time.Duration
	PollEvery   time.Duration
	MaxAttempts int
	RetryBase   time.Duration
}

const (
	maxRetryDelay = 20 * time.Second
	settleTimeout = 5 * time.Second
)

// Pool runs jobs on several workers.
type Pool struct {
	store    JobStore
	handlers map[string]Handler
	set      Settings
	log      *slog.Logger
	wake     chan struct{}
}

// NewPool returns a pool that knows a handler for each kind of job.
func NewPool(store JobStore, handlers map[string]Handler, set Settings, log *slog.Logger) *Pool {
	if set.Workers == 0 {
		set.Workers = 8
	}
	if set.Lease == 0 {
		// After a crash, nobody works on a case until its lease ends. So it is short: 15 seconds
		// are less than 2 city minutes. Doing a job twice is safe, because every action has its own key.
		set.Lease = 15 * time.Second
	}
	if set.PollEvery == 0 {
		set.PollEvery = 500 * time.Millisecond
	}
	if set.MaxAttempts == 0 {
		set.MaxAttempts = 10
	}
	if set.RetryBase == 0 {
		set.RetryBase = 300 * time.Millisecond
	}
	return &Pool{store: store, handlers: handlers, set: set, log: log, wake: make(chan struct{}, set.Workers)}
}

// Wake tells an idle worker that there may be a new job. It never blocks.
func (p *Pool) Wake() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Run works until ctx ends, and returns when every worker has stopped.
func (p *Pool) Run(ctx context.Context) {
	var workers sync.WaitGroup
	for range p.set.Workers {
		workers.Go(func() { p.work(ctx) })
	}
	workers.Wait()
}

func (p *Pool) work(ctx context.Context) {
	for ctx.Err() == nil {
		job, err := p.store.ClaimJob(ctx, p.set.Lease)
		if err != nil && ctx.Err() == nil {
			p.log.Error("could not claim a job", "err", err)
		}
		if job != nil {
			p.perform(ctx, job)
			continue
		}
		select {
		case <-ctx.Done():
		case <-p.wake:
		case <-time.After(p.set.PollEvery):
		}
	}
}

// perform runs one job and records how it ended.
func (p *Pool) perform(ctx context.Context, job *postgres.Job) {
	err := p.handleWithLease(ctx, job)

	// The result must be saved even when the service is stopping.
	settle, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	var saveErr error
	switch {
	case err == nil:
		saveErr = p.store.FinishJob(settle, job)
		p.Wake() // another job of the same group may have been waiting
	case ctx.Err() != nil:
		saveErr = p.store.ReleaseJob(settle, job)
	case isPermanent(err) || job.Attempts >= p.set.MaxAttempts:
		p.log.Error("gave up on a job", "job", job.ID, "kind", job.Kind, "run", job.RunUID, "attempts", job.Attempts, "err", err)
		saveErr = p.store.ParkJob(settle, job, err)
	default:
		delay := p.retryDelay(job.Attempts)
		p.log.Warn("will retry a job", "job", job.ID, "kind", job.Kind, "run", job.RunUID, "delay", delay.String(), "err", err)
		saveErr = p.store.RetryJob(settle, job, err, delay)
	}
	if saveErr != nil {
		p.log.Error("could not record a job's result", "job", job.ID, "err", saveErr)
	}
}

// handleWithLease keeps the lease alive while the handler works. If the lease
// is lost, it stops the handler, because another worker may have the job.
func (p *Pool) handleWithLease(ctx context.Context, job *postgres.Job) error {
	ctx, cancel := context.WithCancel(ctx)
	var renewer sync.WaitGroup
	renewer.Go(func() {
		tick := time.NewTicker(p.set.Lease / 3)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if err := p.store.RenewJob(ctx, job, p.set.Lease); errors.Is(err, postgres.ErrLeaseLost) {
					cancel()
					return
				}
			}
		}
	})
	defer renewer.Wait()
	defer cancel()
	return p.handle(ctx, job)
}

// handle turns a panic into an error, so that one bad job cannot stop the service.
func (p *Pool) handle(ctx context.Context, job *postgres.Job) (err error) {
	defer func() {
		if r := recover(); r != nil {
			p.log.Error("a job panicked", "job", job.ID, "kind", job.Kind, "stack", string(debug.Stack()))
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	handler, ok := p.handlers[job.Kind]
	if !ok {
		return Permanent(fmt.Errorf("no handler for job kind %q", job.Kind))
	}
	return handler(ctx, job)
}

// retryDelay doubles with each attempt. The random part spreads retries out.
func (p *Pool) retryDelay(attempt int) time.Duration {
	delay := min(p.set.RetryBase<<min(attempt-1, 10), maxRetryDelay)
	return delay/2 + rand.N(delay/2+1)
}

type permanentError struct{ error }

func (e permanentError) Unwrap() error { return e.error }

// Permanent marks an error that trying again cannot fix.
func Permanent(err error) error { return permanentError{err} }

func isPermanent(err error) bool {
	var p permanentError
	return errors.As(err, &p)
}
