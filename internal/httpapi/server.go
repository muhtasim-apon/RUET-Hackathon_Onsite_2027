// Package httpapi answers HTTP requests from the city and from the portal.
package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"goldenhour/internal/intake"
)

const (
	maxEventBytes = 5 << 20
	saveTimeout   = 4 * time.Second // the city waits 5 seconds
	healthTimeout = 2 * time.Second
)

// EventSaver stores an event from the city.
type EventSaver interface {
	Save(ctx context.Context, raw json.RawMessage) error
}

// Pinger reports whether the database answers.
type Pinger interface {
	Ping(ctx context.Context) error
}

// New returns the routes that the city and the host use. The portal adds its own.
func New(cityKey string, events EventSaver, db Pinger, log *slog.Logger) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("POST /events", receiveEvent(cityKey, events, log))
	mux.Handle("GET /healthz", health(db))
	return mux
}

// receiveEvent saves the event and answers. All other work happens later, in a worker.
// Any answer but 200 makes the city send the event again.
func receiveEvent(cityKey string, events EventSaver, log *slog.Logger) http.HandlerFunc {
	want := sha256.Sum256([]byte("Bearer " + cityKey))
	return func(w http.ResponseWriter, r *http.Request) {
		got := sha256.Sum256([]byte(r.Header.Get("Authorization")))
		if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			http.Error(w, "wrong key", http.StatusUnauthorized)
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEventBytes))
		if err != nil {
			http.Error(w, "cannot read the event", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), saveTimeout)
		defer cancel()
		switch err := events.Save(ctx, raw); {
		case errors.Is(err, intake.ErrBadEvent):
			log.Warn("rejected an event", "err", err)
			http.Error(w, "not a valid event", http.StatusBadRequest)
		case err != nil:
			log.Error("could not save an event", "err", err)
			http.Error(w, "could not save the event", http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}
}

func health(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, "ok")
	}
}
