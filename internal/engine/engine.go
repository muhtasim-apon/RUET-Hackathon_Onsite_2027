// Package engine handles customers' messages and cases from start to end. Each
// job reloads what it needs from the database and does the next steps, so a
// restart at any point loses nothing.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/llm"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/core/ids"
	"goldenhour/internal/core/policy"
	"goldenhour/internal/library"
	"goldenhour/internal/worker"
)

// Engine connects the city, the models, the rules and the records.
type Engine struct {
	store  *postgres.Store
	city   *city.Client
	reader Reader
	log    *slog.Logger
	docs   []library.Document
	rules  []policy.Rule

	transfers sync.Map // "run/ref" -> city.Transfer; payments never change
}

// Reader turns language into facts and facts into language. Its answers are claims.
type Reader interface {
	ReadMessage(ctx context.Context, message string) (llm.Claims, []llm.Call, error)
	ReadFile(ctx context.Context, file []byte) (llm.FileClaims, []llm.Call, error)
	AnswerQuestion(ctx context.Context, documents, notices, language, question string) (llm.Answer, []llm.Call, error)
	WriteReply(ctx context.Context, language, facts string) (string, []llm.Call, error)
	ReviseRules(ctx context.Context, bank, present, withdrawn, newID, effective, document string, pdf []byte) ([]policy.Rule, []llm.Call, error)
}

// New returns an engine that knows the bank documents.
func New(store *postgres.Store, cityClient *city.Client, reader Reader, log *slog.Logger) *Engine {
	return &Engine{store: store, city: cityClient, reader: reader, log: log, docs: library.All(), rules: policy.Library()}
}

// Handlers returns the handler for each job of the engine.
func (e *Engine) Handlers() map[string]worker.Handler {
	return map[string]worker.Handler{
		postgres.KindUnderstand: onMessage(e.understand),
		postgres.KindRoute:      onMessage(e.route),
		postgres.KindReply:      onMessage(e.reply),
		postgres.KindAdvance: func(ctx context.Context, job *postgres.Job) error {
			var ref postgres.CaseRef
			if err := json.Unmarshal(job.Payload, &ref); err != nil {
				return worker.Permanent(err)
			}
			err := e.advance(ctx, job.RunUID, ref.CaseID)
			if err != nil && job.Attempts >= 8 && ctx.Err() == nil {
				// A case must never be given up, so it starts afresh a little later.
				e.log.Error("a case keeps failing", "case", ref.CaseID, "err", err)
				return e.store.WakeCase(ctx, job.RunUID, ref.CaseID, 15*time.Second)
			}
			return err
		},
	}
}

func onMessage(handle func(ctx context.Context, run ids.RunUID, messageID string, attempt int) error) worker.Handler {
	return func(ctx context.Context, job *postgres.Job) error {
		var ref postgres.MessageRef
		if err := json.Unmarshal(job.Payload, &ref); err != nil {
			return worker.Permanent(err)
		}
		return handle(ctx, job.RunUID, ref.MessageID, job.Attempts)
	}
}

// clock tells a run's city time.
type clock struct {
	postgres.Clock
	perMinute time.Duration // real time of one city minute
}

func (e *Engine) clock(ctx context.Context, run ids.RunUID) (clock, error) {
	c, err := e.store.RunClock(ctx, run)
	if err != nil {
		return clock{}, err
	}
	if c.StartsAt == nil || c.EndsAt == nil || c.SecondsPerMinute == nil || c.ClockStartedAt == nil {
		return clock{}, errors.New("the run's clock has not started")
	}
	return clock{Clock: c, perMinute: time.Duration(*c.SecondsPerMinute * float64(time.Second))}, nil
}

var dhaka = time.FixedZone("+06", 6*60*60)

// now is the city time, never after the end of the run.
func (c clock) now() time.Time {
	minutes := time.Since(*c.ClockStartedAt).Seconds() / c.perMinute.Seconds()
	at := c.StartsAt.Add(time.Duration(minutes * float64(time.Minute)))
	if at.After(*c.EndsAt) {
		at = *c.EndsAt
	}
	return at.In(dhaka)
}

func (c clock) left() time.Duration { return c.EndsAt.Sub(c.now()) }

func (c clock) ended() bool { return c.Status == "ENDED" || c.Status == "ABANDONED" }

// real turns a span of city time into real time.
func (c clock) real(city time.Duration) time.Duration {
	return time.Duration(city.Minutes() * float64(c.perMinute))
}

// rulesOf returns the rules and documents of a run, with its changes applied.
func (e *Engine) rulesOf(ctx context.Context, run ids.RunUID) (rules []policy.Rule, docs []library.Document, withdrawn []string, err error) {
	changes, err := e.store.RuleChanges(ctx, run)
	if err != nil {
		return nil, nil, nil, err
	}
	rules, docs = e.rules, e.docs
	for _, change := range changes {
		withdrawn = append(withdrawn, change.WithdrawnID)
		var doc library.Document
		if err := json.Unmarshal(change.Document, &doc); err != nil {
			return nil, nil, nil, fmt.Errorf("read changed document: %w", err)
		}
		docs = append(docs[:len(docs):len(docs)], doc)
		if string(change.Rules) == "null" || len(change.Rules) == 0 {
			continue
		}
		var fresh []policy.Rule
		if err := json.Unmarshal(change.Rules, &fresh); err != nil {
			return nil, nil, nil, fmt.Errorf("read changed rules: %w", err)
		}
		var kept []policy.Rule
		for _, r := range rules {
			if r.Bank != change.Bank {
				kept = append(kept, r)
			}
		}
		rules = append(kept, fresh...)
	}
	return rules, docs, withdrawn, nil
}

// record stores what model requests cost.
func (e *Engine) record(ctx context.Context, run ids.RunUID, caseID *int64, messageID *string, calls []llm.Call) {
	for _, c := range calls {
		err := e.store.AddModelCall(context.WithoutCancel(ctx), run, postgres.ModelCall{
			CaseID: caseID, MessageID: messageID, Purpose: c.Purpose, Model: c.Model, Status: c.Status,
			InputTokens: c.InputTokens, CachedTokens: c.CacheReadTokens, OutputTokens: c.OutputTokens,
			CostUSD: c.CostUSD, Duration: c.Duration,
		})
		if err != nil {
			e.log.Error("could not store a model request", "run", run, "err", err)
		}
	}
}

// transfer looks a payment up once.
func (e *Engine) transfer(ctx context.Context, run ids.RunUID, cityRun, ref string) (city.Transfer, error) {
	key := string(run) + "/" + ref
	if known, ok := e.transfers.Load(key); ok {
		return known.(city.Transfer), nil
	}
	t, err := e.city.Transfer(ctx, cityRun, ref)
	if err == nil {
		e.transfers.Store(key, t)
	}
	return t, err
}

func taka(amount int64) string {
	digits := fmt.Sprint(amount)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String() + " Tk"
}
