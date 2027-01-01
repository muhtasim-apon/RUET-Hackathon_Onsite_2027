package fakecity

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// actionMinutes is how long each action takes in city time.
var actionMinutes = map[string]int{"REQUEST_FREEZE": 6, "ASK_CALLER": 5, "WATCH_ACCOUNT": 1, "LIST_REQUESTS": 1, "CONFIRM_FREEZE": 3}

// books holds accounts, payments, cases and actions. It serves one run.
type books struct {
	accounts  map[string]map[string]any
	transfers map[string]map[string]any
	lists     map[string][]map[string]any // account -> payments

	began     time.Time // the real time at which the city clock started
	opens     time.Time
	perMinute time.Duration

	cases          map[string]string // message -> case
	actions        []*Action
	actionFailures map[string][]Failure
	refusals       map[string][]string // action type -> reasons
	closed         map[string]string
	replies        map[string]string
}

// Action is an action that the city really carried out.
type Action struct {
	ID, Case, Key string
	Type          string   `json:"type"`
	AccountID     string   `json:"account_id"`
	Amount        int64    `json:"amount"`
	Basis         string   `json:"basis"`
	Evidence      []string `json:"evidence"`
	FreezeID      string   `json:"freeze_id"`
	Info          string   `json:"info"`
	Refused       string
	ready         time.Time
}

// Account adds an account. Every earlier month of it was quiet.
func (c *City) Account(id, bank, kind, owner string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bank.accounts[id] = map[string]any{"account_id": id, "bank": bank, "view": "FULL", "type": kind, "opened": "2024-01-01",
		"customer_id": owner, "owner": "Invented " + owner, "freezes": []any{}, "own_freezes": []any{},
		"monthly": []map[string]any{{"month": "2026-11", "in": 4000, "out": 3900, "count": 3}, {"month": "2026-12", "in": 3500, "out": 3500, "count": 3}}}
}

// Pay adds a payment between two accounts.
func (c *City) Pay(ref, from, to string, amount int64, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b := &c.bank
	fromBank, toBank := b.accounts[from]["bank"], b.accounts[to]["bank"]
	b.transfers[ref] = map[string]any{"ref": ref, "at": at, "amount": amount, "memo": "", "from_account": from, "from_bank": fromBank, "to_account": to, "to_bank": toBank}
	b.lists[from] = append([]map[string]any{{"ref": ref, "at": at, "dir": "OUT", "amount": amount, "other_bank": toBank, "other": to, "memo": ""}}, b.lists[from]...)
	b.lists[to] = append([]map[string]any{{"ref": ref, "at": at, "dir": "IN", "amount": amount, "other_bank": fromBank, "other": from, "memo": ""}}, b.lists[to]...)
}

// StartClock starts the city clock and returns the event that says so.
func (c *City) StartClock(run string, n int, opens time.Time, perMinute time.Duration) json.RawMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bank.began, c.bank.opens, c.bank.perMinute = time.Now(), opens, perMinute
	return Event(run, n, "RUN_STARTED", map[string]any{"starts_at": opens, "ends_at": opens.Add(time.Hour), "seconds_per_minute": perMinute.Seconds()})
}

// FailAction makes the coming requests for one type of action fail, in this order.
func (c *City) FailAction(kind string, failures ...Failure) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bank.actionFailures[kind] = append(c.bank.actionFailures[kind], failures...)
}

// Refuse makes banks refuse the coming requests of one type for these reasons.
func (c *City) Refuse(kind string, reasons ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bank.refusals[kind] = append(c.bank.refusals[kind], reasons...)
}

// Done lists the actions of one type that really happened.
func (c *City) Done(kind string) []Action {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []Action
	for _, a := range c.bank.actions {
		if a.Type == kind {
			out = append(out, *a)
		}
	}
	return out
}

// Reply returns our answer to a message, or "" when there is none yet.
func (c *City) Reply(messageID string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bank.replies[messageID]
}

// Closed returns the outcome of each closed case.
func (c *City) Closed() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, outcome := range c.bank.closed {
		out = append(out, outcome)
	}
	return out
}

func (b *books) now() time.Time {
	return b.opens.Add(time.Duration(float64(time.Since(b.began)) / float64(b.perMinute) * float64(time.Minute)))
}

// kind says how an account is frozen: as its first request asked, until a confirmation is done.
func (b *books) kind(account string) string {
	kind := ""
	for _, a := range b.actions {
		if a.Type == "REQUEST_FREEZE" && a.AccountID == account && kind == "" {
			kind = "PERMANENT"
			if a.Basis == "NB-C14" { // the rule for temporary freezes in the library
				kind = "TEMPORARY"
			}
		}
		if a.Type == "CONFIRM_FREEZE" && a.FreezeID == "FZ-"+account && a.Refused == "" && !b.now().Before(a.ready) {
			kind = "PERMANENT"
		}
	}
	return kind
}

func (b *books) result(a *Action) any {
	if b.now().Before(a.ready) {
		return nil
	}
	if a.Refused != "" {
		return map[string]any{"status": "REJECTED", "reason": a.Refused}
	}
	switch a.Type {
	case "REQUEST_FREEZE":
		return map[string]any{"status": "ACCEPTED", "freeze_id": "FZ-" + a.AccountID, "kind": b.kind(a.AccountID)}
	case "ASK_CALLER":
		if a.Info == "POLICE_REPORT" {
			return map[string]any{"status": "LATER"}
		}
		return map[string]any{"status": "AVAILABLE", "evidence_id": "ST-" + a.ID, "text": "Someone phoned me and asked for a code", "attachments": []any{}}
	case "LIST_REQUESTS":
		requests := []map[string]any{}
		for _, f := range b.actions {
			if f.Type != "REQUEST_FREEZE" {
				continue
			}
			r := map[string]any{"account_id": f.AccountID, "amount": f.Amount, "basis": f.Basis, "status": "PENDING"}
			if done, ok := b.result(f).(map[string]any); ok {
				for k, v := range done {
					r[k] = v
				}
			}
			requests = append(requests, r)
		}
		return map[string]any{"requests": requests}
	}
	return map[string]any{"status": "ACCEPTED"}
}

func (c *City) addBooks(mux *http.ServeMux) {
	b := &c.bank
	b.accounts, b.transfers, b.lists = map[string]map[string]any{}, map[string]map[string]any{}, map[string][]map[string]any{}
	b.cases, b.closed, b.actionFailures = map[string]string{}, map[string]string{}, map[string][]Failure{}
	b.refusals, b.replies = map[string][]string{}, map[string]string{}

	get := func(path string, find func(id string) any) {
		mux.HandleFunc("GET /v1/runs/{run}"+path, func(w http.ResponseWriter, r *http.Request) {
			c.serve(w, r, func() any { return find(r.PathValue("id")) })
		})
	}
	get("/accounts/{id}", func(id string) any {
		if a, ok := b.accounts[id]; ok {
			return a
		}
		return nil
	})
	get("/accounts/{id}/transfers", func(id string) any { return map[string]any{"transfers": b.lists[id]} })
	get("/transfers/{id}", func(id string) any {
		if t, ok := b.transfers[id]; ok {
			return t
		}
		return nil
	})
	get("/actions/{id}", func(id string) any {
		for _, a := range b.actions {
			if a.ID == id {
				return map[string]any{"action_id": a.ID, "type": a.Type, "ready_at": a.ready, "result": b.result(a)}
			}
		}
		return nil
	})
	get("/freezes/{id}", func(id string) any {
		for _, a := range b.actions {
			if a.Type == "REQUEST_FREEZE" && "FZ-"+a.AccountID == id {
				return map[string]any{"freeze_id": id, "account_id": a.AccountID, "amount": a.Amount, "kind": b.kind(a.AccountID), "basis": a.Basis, "status": "ACTIVE"}
			}
		}
		return nil
	})
	get("", func(string) any {
		cases := []map[string]any{}
		for _, id := range b.cases {
			var ids []string
			for _, a := range b.actions {
				if a.Case == id && a.Type != "REQUEST_FREEZE" { // the hard case: the list is behind
					ids = append(ids, a.ID)
				}
			}
			cases = append(cases, map[string]any{"case_id": id, "action_ids": ids})
		}
		return map[string]any{"cases": cases}
	})
	get("/files/{id}", func(id string) any { return map[string]any{"pdf": id} })
	mux.HandleFunc("POST /v1/runs/{run}/cases", func(w http.ResponseWriter, r *http.Request) {
		c.serve(w, r, func() any {
			var in struct {
				MessageIDs []string `json:"message_ids"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			id := "K-" + in.MessageIDs[0]
			b.cases[in.MessageIDs[0]] = id
			return map[string]any{"case_id": id}
		})
	})
	mux.HandleFunc("POST /v1/runs/{run}/messages/{id}/reply", func(w http.ResponseWriter, r *http.Request) {
		c.serve(w, r, func() any {
			var in struct{ Message string }
			_ = json.NewDecoder(r.Body).Decode(&in)
			b.replies[r.PathValue("id")] = in.Message
			return map[string]any{"status": "SENT"}
		})
	})
	mux.HandleFunc("POST /v1/runs/{run}/cases/{case}/close", func(w http.ResponseWriter, r *http.Request) {
		c.serve(w, r, func() any {
			var in struct{ Outcome string }
			_ = json.NewDecoder(r.Body).Decode(&in)
			b.closed[r.PathValue("case")] = in.Outcome
			return map[string]any{"status": "CLOSED"}
		})
	})
	mux.HandleFunc("POST /v1/runs/{run}/cases/{case}/actions", c.act)
}

func (c *City) act(w http.ResponseWriter, r *http.Request) {
	a := &Action{Case: r.PathValue("case"), Key: r.Header.Get("Idempotency-Key")}
	_ = json.NewDecoder(r.Body).Decode(a)
	c.mu.Lock()
	if planned := c.bank.actionFailures[a.Type]; len(planned) > 0 {
		c.failures = append([]Failure{planned[0]}, c.failures...)
		c.bank.actionFailures[a.Type] = planned[1:]
	}
	c.mu.Unlock()
	c.serve(w, r, func() any {
		b := &c.bank
		for _, old := range b.actions {
			if old.Key == a.Key {
				return map[string]any{"action_id": old.ID, "ready_at": old.ready}
			}
		}
		if planned := b.refusals[a.Type]; len(planned) > 0 {
			a.Refused, b.refusals[a.Type] = planned[0], planned[1:]
		}
		a.ID = fmt.Sprintf("A-%d", len(b.actions)+1)
		a.ready = b.now().Add(time.Duration(actionMinutes[a.Type]) * time.Minute)
		b.actions = append(b.actions, a)
		return map[string]any{"action_id": a.ID, "ready_at": a.ready}
	})
}
