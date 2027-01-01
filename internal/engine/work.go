package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/core/fraud"
	"goldenhour/internal/core/ids"
	"goldenhour/internal/core/policy"
	"goldenhour/internal/library"
)

// Action types of the city.
const (
	actWatch    = "WATCH_ACCOUNT"
	actAsk      = "ASK_CALLER"
	actFreeze   = "REQUEST_FREEZE"
	actConfirm  = "CONFIRM_FREEZE"
	actRelease  = "RELEASE_FREEZE"
	actEscalate = "ESCALATE"
	actList     = "LIST_REQUESTS"
)

// request holds the fields of every action; each type uses some of them.
type request struct {
	Type      string   `json:"type"`
	AccountID string   `json:"account_id,omitempty"`
	Minutes   int      `json:"minutes,omitempty"`
	Info      string   `json:"info,omitempty"`
	MessageID string   `json:"message_id,omitempty"`
	FreezeID  string   `json:"freeze_id,omitempty"`
	Amount    int64    `json:"amount,omitempty"`
	Basis     string   `json:"basis,omitempty"`
	Reason    string   `json:"reason,omitempty"`
	Evidence  []string `json:"evidence,omitempty"`
	Channel   string   `json:"channel,omitempty"`
}

// action is a saved action with its decoded request and result.
type action struct {
	postgres.Action
	req request
	res city.Result
}

func (a action) finished() bool {
	return a.Status == "DONE" || a.Status == "REJECTED" || a.Status == "FAILED"
}

func decodeAction(a postgres.Action) action {
	out := action{Action: a}
	_ = json.Unmarshal(a.Request, &out.req) // we wrote it ourselves
	_ = json.Unmarshal(a.Result, &out.res)
	return out
}

// work is one advance of one case: everything we know about it now.
type work struct {
	e       *Engine
	run     ids.RunUID
	clock   clock
	now     time.Time
	c       postgres.Case
	msgs    []postgres.Message
	actions []action
	answers []postgres.Answer
	freezes []postgres.Freeze
	rules   []policy.Rule
	docs    []library.Document

	accounts map[string]city.Account
	payments map[string][]city.AccountTransfer
	wake     time.Duration // real time until the next look
	doubts   []string
}

const longestWait = 2 * time.Minute

// advance does the next steps of a case.
func (e *Engine) advance(ctx context.Context, run ids.RunUID, caseID int64) error {
	w, err := e.load(ctx, run, caseID)
	if err != nil || w.c.State == "CLOSED" {
		return err
	}
	if w.clock.ended() {
		w.c.State, w.c.Summary = "CLOSED", "The run ended before this case was closed."
		w.step(ctx, "RUN_ENDED", "The run ended before the case was closed", "", nil)
		return e.store.SaveCase(ctx, w.c)
	}
	err = w.next(ctx)
	if city.HasCode(err, "RUN_FINISHED") {
		return e.store.WakeCase(ctx, run, caseID, 3*time.Second) // RUN_ENDED is on its way
	}
	if w.c.State == "CLOSED" {
		return err
	}
	// What we learned is worth keeping even when a step failed.
	if saveErr := e.store.SaveCase(ctx, w.c); saveErr != nil {
		return errors.Join(err, saveErr)
	}
	if err != nil {
		return err
	}
	return e.store.WakeCase(ctx, run, caseID, w.wake)
}

func (e *Engine) load(ctx context.Context, run ids.RunUID, caseID int64) (*work, error) {
	w := &work{e: e, run: run, accounts: map[string]city.Account{}, payments: map[string][]city.AccountTransfer{}, wake: longestWait}
	var err error
	if w.c, err = e.store.Case(ctx, caseID); err != nil {
		return nil, err
	}
	if w.clock, err = e.clock(ctx, run); err != nil {
		return nil, err
	}
	w.now = w.clock.now()
	if w.msgs, err = e.store.CaseMessages(ctx, caseID); err != nil {
		return nil, err
	}
	if err := w.reload(ctx); err != nil {
		return nil, err
	}
	w.rules, w.docs, _, err = e.rulesOf(ctx, run)
	return w, err
}

// reload reads what actions have changed.
func (w *work) reload(ctx context.Context) error {
	saved, err := w.e.store.CaseActions(ctx, w.c.ID)
	if err != nil {
		return err
	}
	w.actions = nil
	for _, a := range saved {
		w.actions = append(w.actions, decodeAction(a))
	}
	if w.answers, err = w.e.store.CaseAnswers(ctx, w.c.ID); err != nil {
		return err
	}
	w.freezes, err = w.e.store.CaseFreezes(ctx, w.c.ID)
	return err
}

func (w *work) next(ctx context.Context) error {
	if err := w.open(ctx); err != nil {
		return err
	}
	blocked, err := w.settle(ctx)
	if err != nil || blocked {
		return err
	}
	if w.c.DuplicateOf != nil {
		return w.closeDuplicate(ctx)
	}
	if w.withdrawn() {
		return w.undo(ctx)
	}
	switch w.c.Flow {
	case flowClarify:
		return w.clarify(ctx)
	case flowRelease:
		return w.release(ctx)
	case flowRefuse:
		return w.refuse(ctx)
	}
	return w.theft(ctx)
}

// open makes sure that the city has our case with all its messages.
func (w *work) open(ctx context.Context) error {
	for i, m := range w.msgs {
		if m.InCity {
			continue
		}
		if w.c.CityCaseID == nil {
			id, err := w.e.city.OpenCase(ctx, w.clock.CityRunID, m.MessageID)
			if err != nil {
				return err
			}
			w.c.CityCaseID = &id
			if err := w.e.store.SaveCase(ctx, w.c); err != nil {
				return err
			}
		} else if err := w.e.city.AddMessage(ctx, w.clock.CityRunID, *w.c.CityCaseID, m.MessageID); err != nil {
			return err
		}
		if err := w.e.store.MessageInCity(ctx, w.run, m.MessageID); err != nil {
			return err
		}
		w.msgs[i].InCity = true
	}
	return nil
}

// settle finds out how earlier actions ended. It reports true when the case must
// wait, because we do not know yet whether a freeze request reached the bank.
func (w *work) settle(ctx context.Context) (blocked bool, err error) {
	changed := false
	for _, a := range w.actions {
		switch a.Status {
		case "SENT":
			if a.ReadyAt == nil || w.now.Before(a.ReadyAt.Add(time.Minute)) {
				continue
			}
			// The result event should have come by now, so ask.
			current, err := w.e.city.Action(ctx, w.clock.CityRunID, *a.CityActionID)
			if err != nil {
				return false, err
			}
			if current.Result != nil {
				if err := w.e.applyResult(ctx, w.run, w.c.ID, a, *current.Result, *a.ReadyAt); err != nil {
					return false, err
				}
				changed = true
			}
		case "INTENDED", "UNKNOWN":
			wait, err := w.reconcile(ctx, a)
			if err != nil {
				return false, err
			}
			blocked, changed = blocked || wait, true
		}
	}
	if changed {
		err = w.reload(ctx)
	}
	return blocked, err
}

// reconcile finds out whether an action happened when its answer was lost, and
// sends it again only when it did not. It reports true when we must wait.
func (w *work) reconcile(ctx context.Context, a action) (wait bool, err error) {
	atCity, err := w.e.city.CaseActions(ctx, w.clock.CityRunID, *w.c.CityCaseID)
	if err != nil {
		return false, err
	}
	for _, id := range atCity {
		if slices.ContainsFunc(w.actions, func(known action) bool { return known.CityActionID != nil && *known.CityActionID == id }) {
			continue
		}
		found, err := w.e.city.Action(ctx, w.clock.CityRunID, id)
		if err != nil {
			return false, err
		}
		if found.Type == a.Type {
			w.step(ctx, "RECONCILED", "The answer to "+a.Type+" was lost, but the city has it", id, nil)
			if err := w.e.store.ActionSent(ctx, a.ID, id, found.ReadyAt); err != nil {
				return false, err
			}
			for i := range w.actions {
				if w.actions[i].ID == a.ID {
					w.actions[i].CityActionID = &id
				}
			}
			if found.Result != nil {
				return false, w.e.applyResult(ctx, w.run, w.c.ID, a, *found.Result, found.ReadyAt)
			}
			w.later(found.ReadyAt.Sub(w.now))
			return false, nil
		}
	}
	if a.Type != actFreeze || a.Status != "UNKNOWN" {
		return false, w.send(ctx, a) // the same key again
	}

	// A freeze matters too much to rely on one list, so ask the banks as well.
	var list *action
	for i := range w.actions {
		if w.actions[i].Type == actList && w.actions[i].ID > a.ID {
			list = &w.actions[i]
		}
	}
	if list == nil {
		w.step(ctx, "RECONCILING", "We do not know if a freeze request reached the bank", "Asking the banks which requests they have", nil)
		return true, w.start(ctx, request{Type: actList})
	}
	if !list.finished() {
		w.later(time.Minute)
		return true, nil
	}
	for _, r := range list.res.Requests {
		if r.AccountID != a.req.AccountID || r.Amount != a.req.Amount || w.knownRequest(r) {
			continue
		}
		if r.Status == "PENDING" {
			w.later(time.Minute)
			return true, w.start(ctx, request{Type: actList})
		}
		w.step(ctx, "RECONCILED", "The bank has the freeze request whose answer was lost", r.Status, nil)
		return false, w.e.applyResult(ctx, w.run, w.c.ID, a, city.Result{Status: r.Status, Reason: r.Reason, FreezeID: r.FreezeID, Kind: r.Kind}, w.now)
	}
	return false, w.send(ctx, a)
}

// knownRequest reports that a request in the banks' list belongs to another action of ours.
func (w *work) knownRequest(r city.FreezeRequest) bool {
	return r.FreezeID != "" && slices.ContainsFunc(w.freezes, func(f postgres.Freeze) bool { return f.FreezeID == r.FreezeID })
}

// start saves an action and then sends it.
func (w *work) start(ctx context.Context, r request) error {
	saved, err := w.e.store.IntendAction(ctx, w.run, w.c.ID, r.Type, r)
	if err != nil {
		return err
	}
	a := decodeAction(saved)
	w.actions = append(w.actions, a)
	return w.send(ctx, a)
}

func (w *work) send(ctx context.Context, a action) error {
	started, err := w.e.city.Act(ctx, w.clock.CityRunID, *w.c.CityCaseID, a.IdempotencyKey, a.req)
	switch {
	case err == nil:
		if err := w.e.store.ActionSent(ctx, a.ID, started.ActionID, started.ReadyAt); err != nil {
			return err
		}
		for i := range w.actions {
			if w.actions[i].ID == a.ID {
				w.actions[i].Status, w.actions[i].CityActionID, w.actions[i].ReadyAt = "SENT", &started.ActionID, &started.ReadyAt
			}
		}
		w.step(ctx, a.Type, w.sentence(a.req), "Sent. The result is due at "+started.ReadyAt.In(dhaka).Format("15:04"), map[string]any{"action_id": started.ActionID})
		w.later(started.ReadyAt.Sub(w.now) + time.Minute)
		return nil
	case city.DidNotHappen(err):
		return err // still INTENDED: the job runs again with the same key
	case city.OutcomeUnknown(err):
		w.step(ctx, "UNKNOWN", "No answer to "+a.Type, "It may have happened, so we check before we try again", nil)
		return errors.Join(err, w.e.store.ActionFailed(ctx, a.ID, "UNKNOWN", "TIMEOUT"))
	}
	var refused *city.APIError
	if !errors.As(err, &refused) {
		return err
	}
	if refused.Code == "RUN_FINISHED" {
		return err
	}
	w.c.Unsure = true
	w.step(ctx, "REFUSED", "The city refused "+a.Type, refused.Code, nil)
	for i := range w.actions {
		if w.actions[i].ID == a.ID {
			w.actions[i].Status = "FAILED"
		}
	}
	return w.e.store.ActionFailed(ctx, a.ID, "FAILED", refused.Code)
}

func (w *work) sentence(r request) string {
	switch r.Type {
	case actFreeze:
		return fmt.Sprintf("Asked the bank to freeze %s in %s under %s", taka(r.Amount), r.AccountID, r.Basis)
	case actConfirm:
		return fmt.Sprintf("Asked to make freeze %s permanent under %s", r.FreezeID, r.Basis)
	case actRelease:
		return "Asked to lift freeze " + r.FreezeID
	case actEscalate:
		return fmt.Sprintf("Asked for approval to freeze %s in %s", taka(r.Amount), r.AccountID)
	case actAsk:
		return "Asked the caller for " + r.Info
	case actWatch:
		return fmt.Sprintf("Watching %s for %d minutes", r.AccountID, r.Minutes)
	}
	return "Asked the banks which freeze requests they have"
}

// applyResult stores the result of an action. Running it twice does no harm.
func (e *Engine) applyResult(ctx context.Context, run ids.RunUID, caseID int64, a action, res city.Result, at time.Time) error {
	if a.finished() {
		return nil
	}
	accepted := res.Status == "ACCEPTED"
	summary, outcome := "Result of "+a.Type, res.Status
	switch a.Type {
	case actAsk:
		summary = "The caller answered about " + a.req.Info
		if res.Status == "AVAILABLE" {
			outcome = res.Text
			if err := e.saveAnswer(ctx, run, caseID, a.req.Info, res.EvidenceID, res.Text, res.Attachments, at); err != nil {
				return err
			}
		}
	case actFreeze:
		summary = "The bank answered the freeze request for " + a.req.AccountID
		if accepted {
			account, err := e.accountNow(ctx, run, a.req.AccountID)
			if err != nil {
				return err
			}
			f := postgres.Freeze{FreezeID: res.FreezeID, CaseID: &caseID, AccountID: a.req.AccountID, Bank: account.Bank,
				Amount: a.req.Amount, Kind: res.Kind, Status: "ACTIVE", Basis: &a.req.Basis}
			// A renewal can finish after the same freeze was made permanent, so ask how it stands.
			known, err := e.store.CaseFreezes(ctx, caseID)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(known, func(k postgres.Freeze) bool { return k.FreezeID == res.FreezeID && k.Kind == policy.Permanent }) {
				cityRun, err := e.store.CityRunID(ctx, run)
				if err != nil {
					return err
				}
				current, err := e.city.Freeze(ctx, cityRun, res.FreezeID)
				if err != nil {
					return err
				}
				f.Kind, res.Kind = current.Kind, current.Kind
			}
			if f.Kind == policy.Temporary {
				ends, err := e.temporaryEnd(ctx, run, a.req.Basis, at)
				if err != nil {
					return err
				}
				f.EndsAt = &ends
			}
			if err := e.store.SaveFreeze(ctx, run, f); err != nil {
				return err
			}
			outcome = fmt.Sprintf("%s of %s is in force (%s)", res.Kind, taka(a.req.Amount), res.FreezeID)
		}
	case actConfirm, actRelease:
		if accepted {
			freezes, err := e.store.CaseFreezes(ctx, caseID)
			if err != nil {
				return err
			}
			for _, f := range freezes {
				if f.FreezeID != a.req.FreezeID {
					continue
				}
				if a.Type == actConfirm {
					f.Kind, f.Status, f.Basis, f.EndsAt = policy.Permanent, "ACTIVE", &a.req.Basis, nil
				} else {
					f.Status = "RELEASED"
				}
				if err := e.store.SaveFreeze(ctx, run, f); err != nil {
					return err
				}
			}
		}
	}
	if res.Reason != "" {
		outcome += ": " + res.Reason
	}
	status := "DONE"
	if res.Status == "REJECTED" || res.Status == "REFUSED" {
		status = "REJECTED"
	}
	isNew, err := e.store.ActionDone(ctx, a.ID, status, res.Compact())
	if err != nil || !isNew {
		return err
	}
	e.step(ctx, run, &caseID, nil, at, "RESULT", summary, outcome, nil)
	return nil
}

func (e *Engine) temporaryEnd(ctx context.Context, run ids.RunUID, basis string, from time.Time) (time.Time, error) {
	rules, _, _, err := e.rulesOf(ctx, run)
	if err != nil {
		return time.Time{}, err
	}
	for _, r := range rules {
		if r.Doc == basis && r.TemporaryMinutes > 0 {
			return from.Add(time.Duration(r.TemporaryMinutes) * time.Minute), nil
		}
	}
	return from.Add(20 * time.Minute), nil // unknown, so renew early
}

func (e *Engine) accountNow(ctx context.Context, run ids.RunUID, id string) (city.Account, error) {
	cityRun, err := e.store.CityRunID(ctx, run)
	if err != nil {
		return city.Account{}, err
	}
	return e.city.Account(ctx, cityRun, id)
}

// saveAnswer stores what a caller told us, and reads it.
func (e *Engine) saveAnswer(ctx context.Context, run ids.RunUID, caseID int64, info, evidenceID, body string, attachments []city.File, at time.Time) error {
	raw, err := json.Marshal(attachments)
	if err != nil {
		return err
	}
	if attachments == nil {
		raw = []byte("[]")
	}
	if _, err := e.store.SaveAnswer(ctx, run, caseID, postgres.Answer{EvidenceID: evidenceID, Info: info, Body: body, Attachments: raw, CityAt: &at}); err != nil {
		return err
	}
	cityRun, err := e.store.CityRunID(ctx, run)
	if err != nil {
		return err
	}
	claims, files := e.read(ctx, run, cityRun, &caseID, nil, body, raw, readPatience)
	return e.store.SaveAnswerClaims(ctx, run, evidenceID, claims, files)
}

func (w *work) step(ctx context.Context, kind, summary, result string, refs map[string]any) {
	w.e.step(ctx, w.run, &w.c.ID, nil, w.now, kind, summary, result, refs)
}

func (w *work) decide(ctx context.Context, d postgres.Decision) error {
	d.CaseID, d.At = &w.c.ID, w.now
	// An officer's correction in a similar case makes us less sure and is shown, but it
	// does not change what we do: one mistake would then change every later case.
	similar, err := w.e.store.SimilarCorrections(ctx, w.c.ID, d.Choice, w.c.Matter, d.SignalsFor)
	if err != nil {
		return err
	}
	for _, c := range similar {
		w.c.Unsure = true
		if d.Certainty == fraud.Supported {
			d.Certainty = fraud.Suspected
		}
		note := officerNote(c, "the same decision in a similar case")
		_, why, _ := strings.Cut(note, ": ")
		if !slices.ContainsFunc(w.doubts, func(known string) bool { return strings.HasSuffix(known, ": "+why) }) {
			w.doubt("%s", note)
		}
	}
	d.Doubts = append(d.Doubts, w.doubts...)
	return w.e.store.AddDecision(ctx, w.run, d)
}

func (w *work) doubt(format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	if !slices.Contains(w.doubts, text) {
		w.doubts = append(w.doubts, text)
	}
}

// later asks for another look after a span of city time, at the latest.
func (w *work) later(cityTime time.Duration) {
	w.wake = min(w.wake, max(w.clock.real(cityTime), time.Second))
}

// waiting reports whether any action still runs whose result matters to the case.
func (w *work) waiting() bool {
	return slices.ContainsFunc(w.actions, func(a action) bool { return !a.finished() && a.Type != actWatch && !w.needless(a) })
}

// needless reports that a renewal of a temporary freeze still runs, although that freeze is permanent by now.
func (w *work) needless(a action) bool {
	temporary := slices.ContainsFunc(w.rules, func(r policy.Rule) bool { return r.Doc == a.req.Basis && r.Kind == policy.Temporary })
	return a.Type == actFreeze && temporary && slices.ContainsFunc(w.freezes, func(f postgres.Freeze) bool {
		return f.AccountID == a.req.AccountID && f.Kind == policy.Permanent && f.Status == "ACTIVE" && f.Amount >= a.req.Amount
	})
}

func (w *work) account(ctx context.Context, id string) (city.Account, error) {
	if known, ok := w.accounts[id]; ok {
		return known, nil
	}
	a, err := w.e.city.Account(ctx, w.clock.CityRunID, id)
	if err == nil {
		w.accounts[id] = a
	}
	return a, err
}

func (w *work) paymentsOf(ctx context.Context, id string) ([]city.AccountTransfer, error) {
	if known, ok := w.payments[id]; ok {
		return known, nil
	}
	p, err := w.e.city.AccountTransfers(ctx, w.clock.CityRunID, id)
	if err == nil {
		w.payments[id] = p
	}
	return p, err
}

// asked returns the newest question of this kind.
func (w *work) asked(info string) *action {
	for i := len(w.actions) - 1; i >= 0; i-- {
		if w.actions[i].Type == actAsk && w.actions[i].req.Info == info && w.actions[i].Status != "FAILED" {
			return &w.actions[i]
		}
	}
	return nil
}

// ask asks a caller for one thing, once. It reports whether an answer may still come.
func (w *work) ask(ctx context.Context, info string) (open bool, err error) {
	if old := w.asked(info); old != nil {
		if !old.finished() {
			return true, nil
		}
		// LATER means that the answer may follow, but we do not wait for ever.
		late := old.res.Status == "LATER" && old.ReadyAt != nil && w.now.Sub(*old.ReadyAt) < 25*time.Minute
		answered := slices.ContainsFunc(w.answers, func(a postgres.Answer) bool { return a.Info == info })
		if late && !answered {
			w.later(3 * time.Minute)
			return true, nil
		}
		return false, nil
	}
	if err := w.start(ctx, request{Type: actAsk, Info: info, MessageID: w.caller().MessageID}); err != nil {
		return false, err
	}
	return true, nil
}

// caller is the person to ask: the owner of the account, or else the first who wrote.
func (w *work) caller() postgres.Message {
	for _, m := range w.msgs {
		if owns(m, claimsOf(m.Claims)) {
			return m
		}
	}
	return w.msgs[0]
}
