// Package fakecity is a small stand-in for the Byte City API, for tests. It can
// fail in the ways the real one does, and it counts what really happened.
package fakecity

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
)

// Failure is how the next request goes wrong.
type Failure int

const (
	Unavailable   Failure = iota // 503: nothing happens
	TimeoutAfter                 // 504: it happens, but the answer is lost
	TimeoutBefore                // 504: it does not happen
	SlowDown                     // 429: nothing happens
)

// City is a running fake.
type City struct {
	URL string
	Key string

	mu        sync.Mutex
	failures  []Failure
	connected map[string]int // "run/bank" -> times connected
	inbox     map[string][]json.RawMessage
	requests  []time.Time
	bank      books
}

// New starts a fake city, and stops it after the test.
func New(t *testing.T) *City {
	c := &City{Key: "test-key", connected: map[string]int{}, inbox: map[string][]json.RawMessage{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/runs/{run}/banks/{bank}/connect", c.connect)
	mux.HandleFunc("GET /v1/runs/{run}/inbox", c.readInbox)
	c.addBooks(mux)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	c.URL = server.URL
	return c
}

// FailNext makes the coming requests fail, in this order.
func (c *City) FailNext(failures ...Failure) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failures = append(c.failures, failures...)
}

// AddToInbox makes events readable, as if they had been sent.
func (c *City) AddToInbox(run string, events ...json.RawMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.inbox[run] = append(c.inbox[run], events...)
}

// Connected says how many times a bank was connected.
func (c *City) Connected(run, bank string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connected[run+"/"+bank]
}

// BusiestSecond returns the most requests in any window of one second.
func (c *City) BusiestSecond() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	most, first := 0, 0
	for last := range c.requests {
		for c.requests[last].Sub(c.requests[first]) >= time.Second {
			first++
		}
		most = max(most, last-first+1)
	}
	return most
}

func (c *City) connect(w http.ResponseWriter, r *http.Request) {
	c.serve(w, r, func() any {
		c.connected[r.PathValue("run")+"/"+r.PathValue("bank")]++
		return map[string]any{"bank": r.PathValue("bank"), "connected": true}
	})
}

func (c *City) readInbox(w http.ResponseWriter, r *http.Request) {
	c.serve(w, r, func() any {
		events, known := c.inbox[r.PathValue("run")]
		if !known {
			return nil
		}
		after, _ := strconv.Atoi(r.URL.Query().Get("after"))
		later := []json.RawMessage{}
		for _, event := range events {
			var head struct{ N int }
			_ = json.Unmarshal(event, &head)
			if head.N > after {
				later = append(later, event)
			}
		}
		return map[string]any{"events": later}
	})
}

// serve applies a planned failure, or does the work. A nil result means "no such run".
func (c *City) serve(w http.ResponseWriter, r *http.Request, work func() any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requests = append(c.requests, time.Now())
	if r.Header.Get("Authorization") != "Bearer "+c.Key {
		fail(w, http.StatusUnauthorized, "WRONG_KEY")
		return
	}
	if len(c.failures) > 0 {
		next := c.failures[0]
		c.failures = c.failures[1:]
		switch next {
		case Unavailable:
			fail(w, http.StatusServiceUnavailable, "BANK_UNAVAILABLE")
		case SlowDown:
			fail(w, http.StatusTooManyRequests, "SLOW_DOWN")
		case TimeoutAfter:
			work()
			fail(w, http.StatusGatewayTimeout, "BANK_TIMEOUT")
		case TimeoutBefore:
			fail(w, http.StatusGatewayTimeout, "BANK_TIMEOUT")
		}
		return
	}
	result := work()
	if result == nil {
		fail(w, http.StatusNotFound, "RUN_NOT_FOUND")
		return
	}
	_ = json.NewEncoder(w).Encode(result)
}

func fail(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "message": "planned failure"})
}

// Event builds an event with invented content.
func Event(run string, n int, kind string, fields map[string]any) json.RawMessage {
	event := map[string]any{"run_id": run, "n": n, "kind": kind, "at": fmt.Sprintf("2027-01-01T20:%02d:00+06:00", n%60)}
	for name, value := range fields {
		event[name] = value
	}
	raw, err := json.Marshal(event)
	if err != nil {
		panic(err)
	}
	return raw
}
