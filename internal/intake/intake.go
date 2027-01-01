// Package intake saves events from the city, whether the city sent them to us
// or we read them from its inbox.
package intake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/core/clean"
)

// ErrBadEvent means that the content is not an event.
var ErrBadEvent = errors.New("not a valid event")

const kindConnectionCheck = "CONNECTION_CHECK"

// Store is what intake needs from the database.
type Store interface {
	SaveEvent(ctx context.Context, src postgres.Source, ev postgres.Event) (isNew bool, err error)
}

// Intake saves events of one city server.
type Intake struct {
	store  Store
	source postgres.Source
	wake   func()
}

// New returns an Intake. It calls wake after saving a new event.
func New(store Store, source postgres.Source, wake func()) *Intake {
	return &Intake{store: store, source: source, wake: wake}
}

// Save stores one event as it came, but without characters that the database refuses.
// An event we already have is no error.
func (in *Intake) Save(ctx context.Context, raw json.RawMessage) error {
	raw = clean.JSON(raw)
	var head struct {
		RunID string `json:"run_id"`
		N     *int   `json:"n"`
		Kind  string `json:"kind"`
		At    string `json:"at"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return fmt.Errorf("%w: %v", ErrBadEvent, err)
	}
	if head.RunID == "" || head.N == nil || head.Kind == "" {
		return fmt.Errorf("%w: run_id, n or kind is missing", ErrBadEvent)
	}
	if head.Kind == kindConnectionCheck {
		return nil
	}
	event := postgres.Event{CityRunID: head.RunID, N: *head.N, Kind: head.Kind, Payload: raw}
	if at, err := time.Parse(time.RFC3339, head.At); err == nil {
		event.At = &at
	}
	isNew, err := in.store.SaveEvent(ctx, in.source, event)
	if err != nil {
		return err
	}
	if isNew {
		in.wake()
	}
	return nil
}
