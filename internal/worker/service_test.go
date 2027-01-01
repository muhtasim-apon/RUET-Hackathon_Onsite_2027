package worker_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/adapters/postgres/pgtest"
	"goldenhour/internal/fakecity"
	"goldenhour/internal/httpapi"
	"goldenhour/internal/intake"
	"goldenhour/internal/worker"
)

var (
	quiet  = slog.New(slog.NewTextHandler(io.Discard, nil))
	source = postgres.Source{Env: "test", KeyFingerprint: "abcd"}
	fast   = worker.Settings{PollEvery: 10 * time.Millisecond, RetryBase: 5 * time.Millisecond}
)

// service is the whole backend, wired as in cmd/server, around a fake city.
type service struct {
	handler http.Handler
	catchUp *worker.CatchUp
	stop    func()
}

func start(t *testing.T, db *pgtest.DB, fake *fakecity.City) *service {
	t.Helper()
	client := city.NewClient(fake.URL, fake.Key)
	events := &worker.Events{Store: db.Store, City: client, Log: quiet}
	pool := worker.NewPool(db.Store, events.Handlers(), fast, quiet)
	saver := intake.New(db.Store, source, pool.Wake)
	ctx, cancel := context.WithCancel(context.Background())
	var running sync.WaitGroup
	running.Go(func() { pool.Run(ctx) })
	s := &service{
		handler: httpapi.New(fake.Key, saver, db.Store, quiet),
		catchUp: &worker.CatchUp{Store: db.Store, City: client, Events: saver, Source: source, Log: quiet},
		stop:    func() { cancel(); running.Wait() },
	}
	t.Cleanup(s.stop)
	return s
}

func (s *service) post(key string, body []byte) int {
	req := httptest.NewRequest(http.MethodPost, "/events", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	answer := httptest.NewRecorder()
	s.handler.ServeHTTP(answer, req)
	return answer.Code
}

func eventually(t *testing.T, what string, check func() bool) {
	t.Helper()
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if check() {
			return
		}
	}
	t.Fatalf("timed out waiting: %s", what)
}

func joined(run string, n int, bank, token string) json.RawMessage {
	return fakecity.Event(run, n, "BANK_JOINED", map[string]any{"bank": bank, "name": bank, "token": token})
}

func message(run string, n int, id, text string) json.RawMessage {
	return fakecity.Event(run, n, "MESSAGE", map[string]any{
		"id": id, "bank": "BCB", "text": text, "transfer_ref": nil, "attachments": []any{},
		"customer": map[string]any{"id": "C-900", "name": "Invented Person", "accounts": []string{"BC-9001"}},
	})
}

func TestRepeatedEventIsProcessedOnce(t *testing.T) { // EV-01
	t.Parallel()
	db, fake := pgtest.New(t), fakecity.New(t)
	s := start(t, db, fake)
	event := joined("R-1", 1, "BCB", "tok")

	var senders sync.WaitGroup
	for range 20 {
		senders.Go(func() {
			if code := s.post(fake.Key, event); code != http.StatusOK {
				t.Errorf("got %d, want 200", code)
			}
		})
	}
	senders.Wait()
	eventually(t, "bank connected", func() bool { return db.Int(t, `SELECT count(connected_at) FROM run_banks`) == 1 })
	if n := db.Int(t, `SELECT count(*) FROM events`); n != 1 {
		t.Errorf("stored %d events, want 1", n)
	}
	if n := db.Int(t, `SELECT count(*) FROM jobs WHERE kind = 'event'`); n != 1 {
		t.Errorf("made %d event jobs, want 1", n)
	}
	if n := fake.Connected("R-1", "BCB"); n != 1 {
		t.Errorf("connected %d times, want 1", n)
	}
}

func TestEventAnswers(t *testing.T) { // EV-02, EV-10
	t.Parallel()
	db, fake := pgtest.New(t), fakecity.New(t)
	s := start(t, db, fake)
	check := fakecity.Event("R-0", 0, "CONNECTION_CHECK", nil)
	tests := []struct {
		name string
		key  string
		body []byte
		want int
	}{
		{"wrong key", "other", joined("R-1", 1, "BCB", "tok"), http.StatusUnauthorized},
		{"no key", "", joined("R-1", 1, "BCB", "tok"), http.StatusUnauthorized},
		{"connection check", fake.Key, check, http.StatusOK},
		{"not JSON", fake.Key, []byte("{"), http.StatusBadRequest},
		{"no kind", fake.Key, []byte(`{"run_id":"R-1","n":1}`), http.StatusBadRequest},
	}
	for _, tt := range tests {
		if got := s.post(tt.key, tt.body); got != tt.want {
			t.Errorf("%s: got %d, want %d", tt.name, got, tt.want)
		}
	}
	if n := db.Int(t, `SELECT count(*) FROM events`); n != 0 {
		t.Errorf("stored %d events, want none", n)
	}
	if got := s.post(fake.Key, fakecity.Event("R-1", 1, "SOMETHING_NEW", nil)); got != http.StatusOK {
		t.Errorf("unknown kind: got %d, want 200", got)
	}
	if n := db.Int(t, `SELECT count(*) FROM events WHERE kind = 'SOMETHING_NEW'`); n != 1 {
		t.Errorf("unknown kind was not kept")
	}
}

func TestNoSuccessWhenTheDatabaseIsDown(t *testing.T) { // EV-03
	t.Parallel()
	db, fake := pgtest.New(t), fakecity.New(t)
	s := start(t, db, fake)
	s.stop()
	db.Store.Close()
	if got := s.post(fake.Key, joined("R-1", 1, "BCB", "tok")); got != http.StatusInternalServerError {
		t.Errorf("got %d, want 500 so that the city sends it again", got)
	}
}

func TestTwoRunsStayApart(t *testing.T) { // EV-05
	t.Parallel()
	db, fake := pgtest.New(t), fakecity.New(t)
	s := start(t, db, fake)
	s.post(fake.Key, message("R-1", 1, "MSG-1", "first run"))
	s.post(fake.Key, message("R-2", 1, "MSG-1", "second run"))
	eventually(t, "both messages", func() bool {
		return db.Int(t, `SELECT count(DISTINCT run_uid) FROM messages WHERE message_id = 'MSG-1'`) == 2
	})
}

func TestReusedRunIDStartsANewRun(t *testing.T) { // EV-06
	t.Parallel()
	db, fake := pgtest.New(t), fakecity.New(t)
	s := start(t, db, fake)
	s.post(fake.Key, joined("R-1", 1, "BCB", "old-night"))
	s.post(fake.Key, message("R-1", 2, "MSG-1", "old night"))
	eventually(t, "first run", func() bool { return db.Int(t, `SELECT count(*) FROM messages`) == 1 })

	s.post(fake.Key, joined("R-1", 1, "BCB", "new-night"))
	s.post(fake.Key, message("R-1", 2, "MSG-1", "new night"))
	eventually(t, "second run", func() bool { return db.Int(t, `SELECT count(*) FROM messages`) == 2 })
	if n := db.Int(t, `SELECT count(*) FROM messages WHERE body = 'old night'`); n != 1 {
		t.Error("the old run's message was lost")
	}
	s.post(fake.Key, joined("R-1", 1, "BCB", "new-night"))
	if n := db.Int(t, `SELECT count(*) FROM runs`); n != 2 {
		t.Errorf("got %d runs, want 2", n)
	}
}

func TestBankConnectsDespiteFailures(t *testing.T) { // EV-08
	t.Parallel()
	db, fake := pgtest.New(t), fakecity.New(t)
	fake.FailNext(fakecity.Unavailable, fakecity.TimeoutBefore, fakecity.Unavailable)
	s := start(t, db, fake)
	s.post(fake.Key, joined("R-1", 1, "NEON", "tok"))
	s.post(fake.Key, joined("R-1", 2, "NEON", "tok"))
	eventually(t, "bank connected", func() bool { return db.Int(t, `SELECT count(connected_at) FROM run_banks`) == 1 })
	if n := fake.Connected("R-1", "NEON"); n != 1 {
		t.Errorf("connected %d times, want 1", n)
	}
}

func TestEventsAreAnsweredWhileWorkIsSlow(t *testing.T) { // EV-09
	t.Parallel()
	db, fake := pgtest.New(t), fakecity.New(t)
	slow := func(ctx context.Context, _ *postgres.Job) error { <-ctx.Done(); return ctx.Err() }
	pool := worker.NewPool(db.Store, map[string]worker.Handler{postgres.KindEvent: slow}, fast, quiet)
	ctx, cancel := context.WithCancel(context.Background())
	var running sync.WaitGroup
	running.Go(func() { pool.Run(ctx) })
	defer running.Wait()
	defer cancel()
	s := &service{handler: httpapi.New(fake.Key, intake.New(db.Store, source, pool.Wake), db.Store, quiet)}

	times := make([]time.Duration, 50)
	var senders sync.WaitGroup
	for i := range times {
		senders.Go(func() {
			began := time.Now()
			if code := s.post(fake.Key, message("R-1", i+1, fmt.Sprintf("MSG-%d", i), "hello")); code != http.StatusOK {
				t.Errorf("event %d: got %d", i+1, code)
			}
			times[i] = time.Since(began)
		})
	}
	senders.Wait()
	slices.Sort(times)
	t.Logf("50 events at once: p95 %v, slowest %v", times[47], times[49])
	if times[49] > 2*time.Second {
		t.Errorf("slowest answer took %v, and the city waits only 5s", times[49])
	}
}

func TestMissedEventsAreReadAfterARestart(t *testing.T) { // FA-05, the event part
	t.Parallel()
	db, fake := pgtest.New(t), fakecity.New(t)
	all := []json.RawMessage{
		joined("R-1", 1, "BCB", "tok"), message("R-1", 2, "MSG-1", "one"),
		message("R-1", 3, "MSG-2", "two"), message("R-1", 4, "MSG-3", "three"),
	}
	fake.AddToInbox("R-1", all...)
	before := start(t, db, fake)
	before.post(fake.Key, all[0])
	before.post(fake.Key, all[2]) // event 2 never arrives
	// Stopping during the connection would rightly send it again, so wait for both.
	eventually(t, "first events", func() bool {
		return db.Int(t, `SELECT count(*) FROM messages`) == 1 && db.Int(t, `SELECT count(connected_at) FROM run_banks`) == 1
	})
	before.stop()

	after := start(t, db, fake)
	for range 2 { // catching up twice changes nothing
		if err := after.catchUp.Once(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, "missed messages", func() bool { return db.Int(t, `SELECT count(*) FROM messages`) == 3 })
	if n := db.Int(t, `SELECT count(*) FROM events`); n != 4 {
		t.Errorf("stored %d events, want 4", n)
	}
	if n := fake.Connected("R-1", "BCB"); n != 1 {
		t.Errorf("bank connected %d times, want 1", n)
	}
}

func TestRunUnknownToTheCityIsAbandoned(t *testing.T) {
	t.Parallel()
	db, fake := pgtest.New(t), fakecity.New(t)
	s := start(t, db, fake)
	s.post(fake.Key, message("R-7", 1, "MSG-1", "hello"))
	if err := s.catchUp.Once(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := db.Int(t, `SELECT count(*) FROM runs WHERE status = 'ABANDONED'`); n != 1 {
		t.Error("the run is still active")
	}
}

func TestBadJobDoesNotStopOthers(t *testing.T) { // FA-08
	t.Parallel()
	db, fake := pgtest.New(t), fakecity.New(t)
	s := start(t, db, fake)
	s.post(fake.Key, fakecity.Event("R-1", 1, "MESSAGE", map[string]any{"id": 5})) // wrong type
	s.post(fake.Key, message("R-1", 2, "MSG-2", "fine"))
	eventually(t, "the good message and the parked job", func() bool {
		return db.Int(t, `SELECT count(*) FROM messages`) == 1 && db.Int(t, `SELECT count(*) FROM jobs WHERE status = 'parked' AND kind = 'event'`) == 1
	})
}

func TestRunClockIsStored(t *testing.T) { // the city sends 9.0, not 9
	t.Parallel()
	db, fake := pgtest.New(t), fakecity.New(t)
	s := start(t, db, fake)
	s.post(fake.Key, fakecity.Event("R-1", 1, "RUN_STARTED", map[string]any{
		"starts_at": "2027-01-01T20:00:00+06:00", "ends_at": "2027-01-01T21:00:00+06:00", "seconds_per_minute": json.RawMessage("9.0"),
	}))
	eventually(t, "the run to start", func() bool {
		return db.Int(t, `SELECT count(*) FROM runs WHERE status = 'RUNNING' AND seconds_per_minute = 9`) == 1
	})
}

// PostgreSQL stores neither a zero character nor half an emoji. Such an event must be
// saved all the same, on arrival and from the inbox, and must not hold up later ones.
func TestEventWithUnstorableCharacters(t *testing.T) { // EV-21
	t.Parallel()
	db, fake := pgtest.New(t), fakecity.New(t)
	odd := func(n int, id, escape string) json.RawMessage {
		return bytes.Replace(message("R-1", n, id, "taka HERE gese"), []byte("HERE"), []byte(escape), 1)
	}
	s := start(t, db, fake)
	if code := s.post(fake.Key, odd(1, "MSG-1", `\u0000`)); code != http.StatusOK {
		t.Errorf("zero character: answered %d", code)
	}
	if code := s.post(fake.Key, odd(2, "MSG-2", `\ud83d`)); code != http.StatusOK {
		t.Errorf("half an emoji: answered %d", code)
	}
	fake.AddToInbox("R-1", odd(3, "MSG-3", `\ude22\u0000`), json.RawMessage(`{"run_id":"R-1","n":4}`), message("R-1", 5, "MSG-5", "later"))
	if err := s.catchUp.Once(context.Background()); err == nil {
		t.Error("event 4 has no kind, and nobody was told")
	}
	eventually(t, "all four messages", func() bool { return db.Int(t, `SELECT count(*) FROM messages`) == 4 })
	if n := db.Int(t, `SELECT count(*) FROM messages WHERE body LIKE 'taka %�% gese'`); n != 3 {
		t.Errorf("%d messages show the replaced character, want 3", n)
	}
}
