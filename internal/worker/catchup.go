package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/core/ids"
)

// CatchUp reads the city's inbox to find events that never reached us, for
// example while the service was stopped.
type CatchUp struct {
	Store interface {
		ActiveRuns(ctx context.Context, src postgres.Source) ([]postgres.ActiveRun, error)
		FinishRun(ctx context.Context, run ids.RunUID, status string) error
	}
	City interface {
		Inbox(ctx context.Context, runID string, after int) ([]json.RawMessage, error)
	}
	Events interface {
		Save(ctx context.Context, raw json.RawMessage) error
	}
	Source postgres.Source
	Log    *slog.Logger
}

// Run catches up at once, and then again at every interval until ctx ends.
func (c *CatchUp) Run(ctx context.Context, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if err := c.Once(ctx); err != nil && ctx.Err() == nil {
			c.Log.Error("could not catch up", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Once reads the missing events of every active run. A problem with one run
// does not hold up the others.
func (c *CatchUp) Once(ctx context.Context) error {
	runs, err := c.Store.ActiveRuns(ctx, c.Source)
	if err != nil {
		return err
	}
	var problems []error
	for _, run := range runs {
		if err := c.catchUpRun(ctx, run); err != nil {
			problems = append(problems, fmt.Errorf("run %s: %w", run.RunUID, err))
		}
	}
	return errors.Join(problems...)
}

func (c *CatchUp) catchUpRun(ctx context.Context, run postgres.ActiveRun) error {
	events, err := c.City.Inbox(ctx, run.CityRunID, run.LastN)
	if city.HasCode(err, "RUN_NOT_FOUND") {
		c.Log.Warn("the city no longer knows this run", "run", run.RunUID)
		return c.Store.FinishRun(ctx, run.RunUID, "ABANDONED")
	}
	if err != nil {
		return err
	}
	var problems []error
	for _, event := range events { // one event that cannot be saved must not hold up the later ones
		if err := c.Events.Save(ctx, event); err != nil {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}
