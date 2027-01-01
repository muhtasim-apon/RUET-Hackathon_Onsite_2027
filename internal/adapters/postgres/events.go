package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"goldenhour/internal/core/ids"
)

// Source says which city server an event came from.
type Source struct {
	Env            string
	KeyFingerprint string
}

// Event is one event exactly as the city sent it.
type Event struct {
	CityRunID string
	N         int
	Kind      string
	At        *time.Time
	Payload   json.RawMessage
}

// KindEvent is the job that processes a saved event. Its payload is an EventRef.
const KindEvent = "event"

// EventRef points to a saved event.
type EventRef struct {
	N int `json:"n"`
}

// SaveEvent stores an event and the job to process it, both or neither.
// It reports false when the event was already stored.
func (s *Store) SaveEvent(ctx context.Context, src Source, ev Event) (isNew bool, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		runUID, err := findOrCreateRun(ctx, tx, src, ev)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO events (run_uid, n, kind, city_at, payload) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT DO NOTHING`, runUID, ev.N, ev.Kind, ev.At, ev.Payload)
		if err != nil {
			return fmt.Errorf("insert event: %w", err)
		}
		isNew = tag.RowsAffected() == 1
		if !isNew {
			return nil
		}
		return enqueue(ctx, tx, NewJob{
			RunUID: runUID, Kind: KindEvent, Priority: PriorityEvent,
			Group: fmt.Sprintf("event:%s:%d", runUID, ev.N), Payload: EventRef{N: ev.N},
		})
	})
	if err != nil {
		return false, fmt.Errorf("save event %s/%d: %w", ev.CityRunID, ev.N, err)
	}
	return isNew, nil
}

// findOrCreateRun maps the city's run id to our own. A bank's token belongs to
// one run only, so a different token under a known event number means that a new
// container has started counting from R-1 again.
func findOrCreateRun(ctx context.Context, tx pgx.Tx, src Source, ev Event) (ids.RunUID, error) {
	identity := src.Env + ":" + src.KeyFingerprint + ":" + ev.CityRunID
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, identity); err != nil {
		return "", fmt.Errorf("lock run: %w", err)
	}
	var runUID ids.RunUID
	var generation int
	var replaced bool
	err := tx.QueryRow(ctx, `
		SELECT r.run_uid, r.generation,
		       $4 = 'BANK_JOINED' AND EXISTS (
		           SELECT 1 FROM events e WHERE e.run_uid = r.run_uid AND e.n = $5
		           AND e.payload->>'token' IS DISTINCT FROM $6::jsonb->>'token')
		FROM runs r WHERE env = $1 AND key_fingerprint = $2 AND city_run_id = $3
		ORDER BY generation DESC LIMIT 1`,
		src.Env, src.KeyFingerprint, ev.CityRunID, ev.Kind, ev.N, ev.Payload,
	).Scan(&runUID, &generation, &replaced)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("find run: %w", err)
	}
	if err == nil && !replaced {
		return runUID, nil
	}
	generation++
	runUID = ids.RunUID(fmt.Sprintf("%s:%d", identity, generation))
	if _, err := tx.Exec(ctx, `
		INSERT INTO runs (run_uid, env, key_fingerprint, city_run_id, generation) VALUES ($1, $2, $3, $4, $5)`,
		runUID, src.Env, src.KeyFingerprint, ev.CityRunID, generation); err != nil {
		return "", fmt.Errorf("create run: %w", err)
	}
	return runUID, nil
}

// EventPayload returns a saved event's kind and original content.
func (s *Store) EventPayload(ctx context.Context, run ids.RunUID, n int) (kind string, payload json.RawMessage, err error) {
	err = s.pool.QueryRow(ctx, `SELECT kind, payload FROM events WHERE run_uid = $1 AND n = $2`, run, n).Scan(&kind, &payload)
	if err != nil {
		return "", nil, fmt.Errorf("read event %s/%d: %w", run, n, err)
	}
	return kind, payload, nil
}
