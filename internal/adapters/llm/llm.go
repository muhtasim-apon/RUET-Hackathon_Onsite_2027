// Package llm turns language into facts and facts into language. It never
// decides anything: its output is claims, which the rest of the service checks.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"goldenhour/internal/core/clean"
)

const (
	metaURL = "https://api.meta.ai"

	// maxTokens leaves room for the thinking that the models do before answering.
	maxTokens = 4000

	// A second model starts when the first is this slow. The first good answer wins.
	hedgeAfter  = 3500 * time.Millisecond
	callTimeout = 25 * time.Second
)

// Price is in dollars for a million tokens.
type Price struct{ Input, CacheRead, Output float64 }

// Model is one model at one provider.
type Model struct {
	Name   string
	Price  Price
	client anthropic.Client // Meta and Claude

	openAIKey, openAIURL string // set for an OpenAI model only
}

// NewMeta returns a Meta model. Meta offers a Messages API like Claude's.
func NewMeta(apiKey, name string, price Price) *Model {
	return &Model{Name: name, Price: price, client: anthropic.NewClient(
		option.WithoutEnvironmentDefaults(), // never send a Claude key to Meta
		option.WithBaseURL(metaURL), option.WithAuthToken(apiKey), option.WithMaxRetries(0))}
}

// NewClaude returns a Claude model.
func NewClaude(apiKey, name string, price Price) *Model {
	return &Model{Name: name, Price: price, client: anthropic.NewClient(
		option.WithoutEnvironmentDefaults(), option.WithAPIKey(apiKey), option.WithMaxRetries(0))}
}

// Call is what one request took. Failed and abandoned requests count too.
type Call struct {
	Purpose, Model, Status                     string // Status is OK, FAILED or ABANDONED
	InputTokens, CacheReadTokens, OutputTokens int64
	CostUSD                                    float64
	Duration                                   time.Duration
}

// Reader asks the models, the best one first.
type Reader struct{ models []*Model }

// NewReader returns a Reader. It needs at least one model.
func NewReader(models ...*Model) (*Reader, error) {
	if len(models) == 0 {
		return nil, errors.New("no model key is set: fill in MODEL_API_KEY, CLAUDE_API_KEY or OPENAI_API_KEY")
	}
	return &Reader{models: models}, nil
}

type request struct {
	purpose string
	system  string
	user    string
	file    []byte         // a PDF, a picture or plain text
	schema  map[string]any // nil asks for plain text
}

// ask returns the first answer that accept finds good. It starts the next model
// when the one before fails, or when it is slow.
func (r *Reader) ask(ctx context.Context, q request, accept func(answer string) error) ([]Call, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	type attempt struct {
		answer string
		call   Call
		err    error
	}
	results := make(chan attempt, len(r.models))
	started := 0
	startNext := func() {
		if started == len(r.models) {
			return
		}
		model := r.models[started]
		started++
		go func() {
			answer, call, err := model.send(ctx, q)
			results <- attempt{answer, call, err}
		}()
	}
	startNext()
	hedge := time.NewTimer(hedgeAfter)
	defer hedge.Stop()
	var calls []Call
	var problems []error
	for len(calls) < started {
		select {
		case <-hedge.C:
			startNext()
		case a := <-results:
			if a.err == nil {
				if a.err = accept(a.answer); a.err != nil {
					a.err = fmt.Errorf("answer of %s: %w", a.call.Model, a.err)
				}
			}
			if a.err == nil {
				calls = append(calls, a.call)
				for _, m := range r.models[:started] {
					if !slices.ContainsFunc(calls, func(c Call) bool { return c.Model == m.Name }) {
						calls = append(calls, Call{Purpose: q.purpose, Model: m.Name, Status: "ABANDONED"})
					}
				}
				return calls, nil
			}
			a.call.Status = "FAILED"
			calls = append(calls, a.call)
			problems = append(problems, a.err)
			startNext()
		}
	}
	return calls, errors.Join(problems...)
}

func (r *Reader) askJSON(ctx context.Context, q request, into any, check func() error) ([]Call, error) {
	return r.ask(ctx, q, func(answer string) error {
		if err := json.Unmarshal(clean.JSON([]byte(answer)), into); err != nil {
			return fmt.Errorf("decode: %w", err)
		}
		return check()
	})
}

// send asks the model once, and works out what that cost.
func (m *Model) send(ctx context.Context, q request) (string, Call, error) {
	call := Call{Purpose: q.purpose, Model: m.Name, Status: "OK"}
	ask := m.askMessages
	if m.openAIKey != "" {
		ask = m.askOpenAI
	}
	began := time.Now()
	answer, err := ask(ctx, q, &call)
	call.Duration = time.Since(began)
	call.CostUSD = (float64(call.InputTokens)*m.Price.Input +
		float64(call.CacheReadTokens)*m.Price.CacheRead +
		float64(call.OutputTokens)*m.Price.Output) / 1e6
	if err != nil {
		return "", call, fmt.Errorf("ask %s: %w", m.Name, err)
	}
	return answer, call, nil
}

// askMessages sends one request to Meta or Claude and fills in the tokens of the call.
func (m *Model) askMessages(ctx context.Context, q request, call *Call) (string, error) {
	content := []anthropic.ContentBlockParamUnion{}
	if q.file != nil {
		block, err := fileBlock(q.file)
		if err != nil {
			return "", err
		}
		content = append(content, block)
	}
	content = append(content, anthropic.NewTextBlock(q.user))
	params := anthropic.MessageNewParams{
		Model:        anthropic.Model(m.Name),
		MaxTokens:    maxTokens,
		System:       []anthropic.TextBlockParam{{Text: q.system, CacheControl: anthropic.NewCacheControlEphemeralParam()}},
		Messages:     []anthropic.MessageParam{anthropic.NewUserMessage(content...)},
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortLow},
	}
	if q.schema != nil {
		params.OutputConfig.Format = anthropic.JSONOutputFormatParam{Schema: q.schema}
	}
	answer, err := m.client.Messages.New(ctx, params)
	if err != nil {
		return "", err
	}
	call.InputTokens = answer.Usage.InputTokens + answer.Usage.CacheCreationInputTokens
	call.CacheReadTokens = answer.Usage.CacheReadInputTokens
	call.OutputTokens = answer.Usage.OutputTokens
	if answer.StopReason != anthropic.StopReasonEndTurn {
		return "", fmt.Errorf("stopped early: %s", answer.StopReason)
	}
	var text strings.Builder
	for _, block := range answer.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	return clean.Text(text.String()), nil
}
