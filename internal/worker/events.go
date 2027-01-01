package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/core/ids"
)

// RunStore is what the event handlers need from the database.
type RunStore interface {
	EventPayload(ctx context.Context, run ids.RunUID, n int) (string, json.RawMessage, error)
	CityRunID(ctx context.Context, run ids.RunUID) (string, error)
	BankJoined(ctx context.Context, run ids.RunUID, eventN int, bank, name string) error
	BankConnected(ctx context.Context, run ids.RunUID, bank string) error
	RunStarted(ctx context.Context, run ids.RunUID, eventN int, startsAt, endsAt time.Time, secondsPerMinute float64) error
	FinishRun(ctx context.Context, run ids.RunUID, status string) error
	SaveMessage(ctx context.Context, run ids.RunUID, m postgres.IncomingMessage) error
}

// BankConnector connects a bank at the city.
type BankConnector interface {
	ConnectBank(ctx context.Context, runID, bank, token string) error
}

// CaseEvents handles the events that belong to cases. It reports false for others.
type CaseEvents interface {
	CaseEvent(ctx context.Context, run ids.RunUID, n int, kind string, payload json.RawMessage) (bool, error)
}

// Events handles the jobs that come straight from events.
type Events struct {
	Store RunStore
	City  BankConnector
	Cases CaseEvents
	Log   *slog.Logger
}

// Handlers returns the handler for each kind of job.
func (e *Events) Handlers() map[string]Handler {
	return map[string]Handler{
		postgres.KindEvent:       e.process,
		postgres.KindConnectBank: e.connectBank,
	}
}

type bankJoined struct {
	Bank  string `json:"bank"`
	Name  string `json:"name"`
	Token string `json:"token"`
}

// process turns one saved event into facts and further jobs.
func (e *Events) process(ctx context.Context, job *postgres.Job) error {
	n, kind, payload, err := e.load(ctx, job)
	if err != nil {
		return err
	}
	if e.Cases != nil {
		if done, err := e.Cases.CaseEvent(ctx, job.RunUID, n, kind, payload); done || err != nil {
			return err
		}
	}
	switch kind {
	case "BANK_JOINED":
		var ev bankJoined
		if err := decode(payload, &ev); err != nil {
			return err
		}
		return e.Store.BankJoined(ctx, job.RunUID, n, ev.Bank, ev.Name)

	case "RUN_STARTED":
		var ev struct {
			StartsAt         time.Time `json:"starts_at"`
			EndsAt           time.Time `json:"ends_at"`
			SecondsPerMinute float64   `json:"seconds_per_minute"` // the city sends 9.0
		}
		if err := decode(payload, &ev); err != nil {
			return err
		}
		return e.Store.RunStarted(ctx, job.RunUID, n, ev.StartsAt, ev.EndsAt, ev.SecondsPerMinute)

	case "MESSAGE":
		var ev struct {
			ID       string    `json:"id"`
			At       time.Time `json:"at"`
			Bank     string    `json:"bank"`
			Customer struct {
				ID       string   `json:"id"`
				Name     string   `json:"name"`
				Accounts []string `json:"accounts"`
			} `json:"customer"`
			Text        string          `json:"text"`
			TransferRef *string         `json:"transfer_ref"`
			Attachments json.RawMessage `json:"attachments"`
		}
		if err := decode(payload, &ev); err != nil {
			return err
		}
		return e.Store.SaveMessage(ctx, job.RunUID, postgres.IncomingMessage{
			ID: ev.ID, Bank: ev.Bank, CustomerID: ev.Customer.ID, CustomerName: ev.Customer.Name,
			Accounts: ev.Customer.Accounts, Text: ev.Text, TransferRef: ev.TransferRef,
			Attachments: ev.Attachments, At: ev.At,
		})

	case "RUN_ENDED":
		return e.Store.FinishRun(ctx, job.RunUID, "ENDED")

	default:
		// The event itself is saved, so nothing is lost.
		e.Log.Info("no action yet for this kind of event", "run", job.RunUID, "n", n, "kind", kind)
		return nil
	}
}

// connectBank sends a bank's token back. Sending it twice does no harm, so an
// unknown outcome is simply tried again.
func (e *Events) connectBank(ctx context.Context, job *postgres.Job) error {
	_, _, payload, err := e.load(ctx, job)
	if err != nil {
		return err
	}
	var ev bankJoined
	if err := decode(payload, &ev); err != nil {
		return err
	}
	runID, err := e.Store.CityRunID(ctx, job.RunUID)
	if err != nil {
		return err
	}
	if err := e.City.ConnectBank(ctx, runID, ev.Bank, ev.Token); err != nil {
		if city.DidNotHappen(err) || city.OutcomeUnknown(err) {
			return err
		}
		return Permanent(err)
	}
	if err := e.Store.BankConnected(ctx, job.RunUID, ev.Bank); err != nil {
		return err
	}
	e.Log.Info("bank connected", "run", job.RunUID, "bank", ev.Bank)
	return nil
}

func (e *Events) load(ctx context.Context, job *postgres.Job) (n int, kind string, payload json.RawMessage, err error) {
	var ref postgres.EventRef
	if err := decode(job.Payload, &ref); err != nil {
		return 0, "", nil, err
	}
	kind, payload, err = e.Store.EventPayload(ctx, job.RunUID, ref.N)
	return ref.N, kind, payload, err
}

func decode(raw json.RawMessage, into any) error {
	if err := json.Unmarshal(raw, into); err != nil {
		return Permanent(fmt.Errorf("decode: %w", err))
	}
	return nil
}
