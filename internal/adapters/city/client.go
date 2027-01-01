// Package city talks to the Byte City API: the Test Runner or the Evaluator.
package city

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"goldenhour/internal/core/clean"
)

// The city allows 10 requests a second for each run. With this rate and burst,
// no one-second window can hold more than 10.
const (
	requestsPerSecond = 8
	requestBurst      = 2
	slowDownRetries   = 3
	requestTimeout    = 10 * time.Second
	maxAnswerBytes    = 20 << 20
)

// Client sends requests to one city server.
type Client struct {
	baseURL string
	key     string
	http    *http.Client

	mu       sync.Mutex
	limiters map[string]*rate.Limiter // one for each run
}

// NewClient returns a client for the server at baseURL.
func NewClient(baseURL, key string) *Client {
	return &Client{
		baseURL:  baseURL,
		key:      key,
		http:     &http.Client{Timeout: requestTimeout},
		limiters: map[string]*rate.Limiter{},
	}
}

// ConnectBank sends a bank's token back, which connects the bank.
func (c *Client) ConnectBank(ctx context.Context, runID, bank, token string) error {
	path := runPath(runID) + "/banks/" + url.PathEscape(bank) + "/connect"
	return c.do(ctx, runID, http.MethodPost, path, map[string]string{"token": token}, nil)
}

// Inbox returns every event after number n, in order and as the city sent it.
func (c *Client) Inbox(ctx context.Context, runID string, n int) ([]json.RawMessage, error) {
	var answer struct {
		Events []json.RawMessage `json:"events"`
	}
	path := fmt.Sprintf("%s/inbox?after=%d", runPath(runID), n)
	if err := c.do(ctx, runID, http.MethodGet, path, nil, &answer); err != nil {
		return nil, err
	}
	return answer.Events, nil
}

func runPath(runID string) string { return "/v1/runs/" + url.PathEscape(runID) }

// do sends one request. It repeats it only after SLOW_DOWN, because then the
// city did nothing. Every other failure is for the caller to judge.
func (c *Client) do(ctx context.Context, runID, method, path string, body, answer any) error {
	var encoded []byte
	if body != nil {
		var err error
		if encoded, err = json.Marshal(body); err != nil {
			return fmt.Errorf("encode %s %s: %w", method, path, err)
		}
	}
	for try := 0; ; try++ {
		if err := c.limiter(runID).Wait(ctx); err != nil {
			return fmt.Errorf("wait to send %s %s: %w", method, path, err)
		}
		err := c.send(ctx, method, path, encoded, answer)
		if err == nil {
			return nil
		}
		if !HasCode(err, "SLOW_DOWN") || try == slowDownRetries {
			return fmt.Errorf("%s %s: %w", method, path, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func (c *Client) send(ctx context.Context, method, path string, body []byte, answer any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key, ok := ctx.Value(idempotencyHeader{}).(string); ok {
		req.Header.Set("Idempotency-Key", key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	content, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return fmt.Errorf("read answer: %w", err)
	}
	content = clean.JSON(content)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		apiErr := &APIError{}
		_ = json.Unmarshal(content, apiErr) // a proxy may answer with something that is not JSON
		apiErr.Status = resp.StatusCode
		return apiErr
	}
	if answer == nil {
		return nil
	}
	if err := json.Unmarshal(content, answer); err != nil {
		return fmt.Errorf("decode answer: %w", err)
	}
	return nil
}

func (c *Client) limiter(runID string) *rate.Limiter {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, ok := c.limiters[runID]
	if !ok {
		l = rate.NewLimiter(requestsPerSecond, requestBurst)
		c.limiters[runID] = l
	}
	return l
}
