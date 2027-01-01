package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"goldenhour/internal/core/ids"
)

// KindConnectBank is the job that sends a bank's token back. Its payload is an EventRef.
const KindConnectBank = "connect_bank"

// ActiveRun is a run that may still receive events.
type ActiveRun struct {
	RunUID    ids.RunUID
	CityRunID string
	LastN     int // every event up to this number is stored, with no gap
}

// ActiveRuns lists the unfinished runs of one city server. Older generations of
// the same city run id are left out, because that id now means a different run.
func (s *Store) ActiveRuns(ctx context.Context, src Source) ([]ActiveRun, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.run_uid, r.city_run_id, COALESCE((
		    SELECT max(n) FROM (SELECT n, row_number() OVER (ORDER BY n) AS position
		                        FROM events WHERE run_uid = r.run_uid) numbered
		    WHERE n = position), 0)::int AS last_n
		FROM runs r
		WHERE env = $1 AND key_fingerprint = $2 AND status IN ('JOINING', 'RUNNING')
		  AND NOT EXISTS (SELECT 1 FROM runs newer WHERE newer.env = r.env AND newer.key_fingerprint = r.key_fingerprint
		                  AND newer.city_run_id = r.city_run_id AND newer.generation > r.generation)`,
		src.Env, src.KeyFingerprint)
	if err != nil {
		return nil, fmt.Errorf("list active runs: %w", err)
	}
	runs, err := pgx.CollectRows(rows, pgx.RowToStructByName[ActiveRun])
	if err != nil {
		return nil, fmt.Errorf("list active runs: %w", err)
	}
	return runs, nil
}

// CityRunID returns the id the city uses for a run.
func (s *Store) CityRunID(ctx context.Context, run ids.RunUID) (string, error) {
	var id string
	if err := s.pool.QueryRow(ctx, `SELECT city_run_id FROM runs WHERE run_uid = $1`, run).Scan(&id); err != nil {
		return "", fmt.Errorf("find run %s: %w", run, err)
	}
	return id, nil
}

// BankJoined records a bank that wants to connect, and the job to connect it.
func (s *Store) BankJoined(ctx context.Context, run ids.RunUID, eventN int, bank, name string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO run_banks (run_uid, bank, name) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, run, bank, name); err != nil {
			return fmt.Errorf("save bank %s: %w", bank, err)
		}
		key := fmt.Sprintf("connect:%s:%s", run, bank)
		return enqueue(ctx, tx, NewJob{
			RunUID: run, Kind: KindConnectBank, Group: key, Dedupe: key,
			Payload: EventRef{N: eventN}, Priority: PriorityConnect,
		})
	})
}

// BankConnected records that the city accepted a bank's token.
func (s *Store) BankConnected(ctx context.Context, run ids.RunUID, bank string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE run_banks SET connected_at = COALESCE(connected_at, now()) WHERE run_uid = $1 AND bank = $2`, run, bank)
	if err != nil {
		return fmt.Errorf("mark %s connected: %w", bank, err)
	}
	return nil
}

// RunStarted stores the run's clock. A late event never reopens an ended run.
func (s *Store) RunStarted(ctx context.Context, run ids.RunUID, eventN int, startsAt, endsAt time.Time, secondsPerMinute float64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE runs SET status = CASE WHEN status = 'JOINING' THEN 'RUNNING' ELSE status END,
		       starts_at = $3, ends_at = $4, seconds_per_minute = $5,
		       clock_started_at = (SELECT received_at FROM events WHERE run_uid = $1 AND n = $2)
		WHERE run_uid = $1`, run, eventN, startsAt, endsAt, secondsPerMinute)
	if err != nil {
		return fmt.Errorf("start run %s: %w", run, err)
	}
	return nil
}

// FinishRun marks a run as ENDED, or as ABANDONED when the city no longer knows it.
func (s *Store) FinishRun(ctx context.Context, run ids.RunUID, status string) error {
	if _, err := s.pool.Exec(ctx, `UPDATE runs SET status = $2 WHERE run_uid = $1`, run, status); err != nil {
		return fmt.Errorf("finish run %s: %w", run, err)
	}
	return nil
}

// IncomingMessage is a customer's message as it arrived.
type IncomingMessage struct {
	ID           string
	Bank         string
	CustomerID   string
	CustomerName string
	Accounts     []string
	Text         string
	TransferRef  *string
	Attachments  json.RawMessage
	At           time.Time
}

// SaveMessage stores a customer's message once, and the job to read it.
func (s *Store) SaveMessage(ctx context.Context, run ids.RunUID, m IncomingMessage) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO messages (run_uid, message_id, bank, customer_id, customer_name, accounts, body, transfer_ref, attachments, city_at)
			VALUES ($1, $2, $3, $4, $5, COALESCE($6::text[], '{}'), $7, $8, COALESCE($9::jsonb, '[]'), $10) ON CONFLICT DO NOTHING`,
			run, m.ID, m.Bank, m.CustomerID, m.CustomerName, m.Accounts, m.Text, m.TransferRef, m.Attachments, m.At); err != nil {
			return err
		}
		key := fmt.Sprintf("understand:%s:%s", run, m.ID)
		return enqueue(ctx, tx, NewJob{RunUID: run, Kind: KindUnderstand, Group: key, Dedupe: key, Payload: MessageRef{m.ID}, Priority: priorityRead})
	})
	if err != nil {
		return fmt.Errorf("save message %s: %w", m.ID, err)
	}
	return nil
}
