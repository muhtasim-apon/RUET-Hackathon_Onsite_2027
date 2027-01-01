package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/llm"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/core/fraud"
	"goldenhour/internal/core/money"
	"goldenhour/internal/core/policy"
)

const (
	cash = money.Cash

	// Cases with a freeze stay open until this long before the end, because a
	// bank can change its rule and then every freeze must be confirmed again.
	closeBefore = 6 * time.Minute
	lastChance  = 2 * time.Minute // close even if an action still runs

	worthFreezing = 100 // less is not worth locking an account for
	maxAttempts   = 4   // refused requests per account, before we stop

	// A temporary freeze is renewed this long before its stated end. That is early
	// on purpose: a renewal takes 6 minutes, and we saw a freeze of "30 minutes" end after 20.
	renewBefore  = 20 * time.Minute
	renewalTakes = 8 * time.Minute
	watchMinutes = 30
)

// theft follows a reported theft: find the payments, trace the money, judge the
// accounts, freeze what is left, and close.
func (w *work) theft(ctx context.Context) error {
	h := w.heard()
	sources, err := w.findSources(ctx, h)
	if err != nil {
		return err
	}
	if len(sources) == 0 {
		return w.askForPayment(ctx, h)
	}
	w.c.SourceRefs, w.c.LossAmount = nil, 0
	var stolen []money.Transfer
	for _, t := range sources {
		w.c.SourceRefs = append(w.c.SourceRefs, t.Ref)
		w.c.LossAmount += t.Amount
		stolen = append(stolen, asMoney(t))
	}

	books := &books{w: w, sources: sources, verdicts: map[string]fraud.Verdict{}, dispute: h.dispute}
	trace, err := money.Follow(ctx, books, stolen)
	if err != nil {
		return err
	}
	if err := w.saveTrace(ctx, trace, books); err != nil {
		return err
	}

	involved := 0
	loose := false
	for _, holding := range trace.Holdings {
		verdict := books.verdicts[holding.Account]
		if !verdict.Involved {
			// It looks honest now, but quick payments out of it would change that.
			loose = loose || len(verdict.Against) == 0 && holding.Left > worthFreezing
			continue
		}
		involved++
		open, err := w.secure(ctx, holding, verdict)
		if err != nil {
			return err
		}
		loose = loose || open
	}
	if err := w.keep(ctx, trace); err != nil {
		return err
	}
	if loose {
		w.later(2 * time.Minute)
	}
	w.c.State = "ACTING"
	if !w.waiting() {
		w.c.State = "WAITING"
	}
	return w.closeTheft(ctx, trace, books, involved, loose)
}

// askForPayment asks for what we need to find the stolen payment, one thing at a time.
func (w *work) askForPayment(ctx context.Context, h heard) error {
	w.c.State, w.c.Unsure = "WAITING", true
	first := w.caller()
	if !owns(first, claimsOf(first.Claims)) && h.lost == 0 && len(h.refs) == 0 {
		return w.finish(ctx, "REJECTED", closing{
			reason: "Someone else's account was named, without any payment, and its records show no clear theft",
			facts:  privateFacts,
		})
	}
	questions := []string{"AMOUNT_AND_TIME", "TRANSACTION_ID", "PAYMENT_PROOF"}
	if h.lost > 0 {
		questions = []string{"TRANSACTION_ID", "PAYMENT_PROOF", "AMOUNT_AND_TIME"}
	}
	for _, info := range questions {
		if open, err := w.ask(ctx, info); err != nil || open {
			return err
		}
	}
	return w.finish(ctx, "REJECTED", closing{
		reason: "No payment in the records fits the report, even after we asked the caller",
		facts: []string{"We checked the payments of the last day and found none that fits the report.", "No account was frozen.",
			"If money is missing, the customer should send the transaction id to the bank's helpline at once.", neverShare},
	})
}

func asMoney(t city.Transfer) money.Transfer {
	return money.Transfer{Ref: t.Ref, At: t.At, Amount: t.Amount, Memo: t.Memo, From: t.FromAccount, FromBank: t.FromBank, To: t.ToAccount, ToBank: t.ToBank}
}

// books gives the money trail what the banks have on record, and judges each account on it.
type books struct {
	w        *work
	sources  []city.Transfer
	verdicts map[string]fraud.Verdict
	dispute  bool
}

// Outgoing lists the payments that left an account after a time.
func (b *books) Outgoing(ctx context.Context, account string, after time.Time) ([]money.Transfer, error) {
	payments, err := b.w.paymentsOf(ctx, account)
	if err != nil {
		return nil, err
	}
	bank, err := b.w.account(ctx, account)
	if err != nil {
		return nil, err
	}
	var out []money.Transfer
	for _, p := range payments {
		if p.Dir != "OUT" || p.At.Before(after) {
			continue
		}
		t := money.Transfer{Ref: p.Ref, At: p.At, Amount: p.Amount, Memo: p.Memo, From: account, FromBank: bank.Bank, To: p.Other, ToBank: p.OtherBank}
		if p.OtherBank == cash {
			t.To = cash
		}
		if t.To == "" && p.Amount >= notWorthy { // an unconnected bank hides it in the list, but not in the payment itself
			full, err := b.w.e.transfer(ctx, b.w.run, b.w.clock.CityRunID, p.Ref)
			if err != nil && !notFound(err) {
				return nil, err
			}
			t.To, t.Memo = full.ToAccount, full.Memo
		}
		out = append(out, t)
	}
	return out, nil
}

// Frozen adds up our freezes on an account that were in force at a time. The start
// of a freeze is unknown when its answer was lost. Then we count it from the
// beginning, which changes nothing: it covers only what was still there.
func (b *books) Frozen(account string, at time.Time) int64 {
	var sum int64
	for _, f := range b.w.freezes {
		if f.AccountID != account || f.Status == "LAPSED" || f.Status == "RELEASED" {
			continue
		}
		for _, a := range b.w.actions {
			if a.Type == actFreeze && a.res.FreezeID == f.FreezeID && !a.res.Renewed && (a.ReadyAt == nil || !at.Before(*a.ReadyAt)) {
				sum += f.Amount
			}
		}
	}
	return sum
}

// StopAt judges the account that a payment reached. Money is not followed into
// the business of an honest shop.
func (b *books) StopAt(ctx context.Context, arrival money.Edge) (bool, error) {
	w := b.w
	account, err := w.account(ctx, arrival.To)
	if err != nil {
		return false, err
	}
	payments, err := w.paymentsOf(ctx, arrival.To)
	if err != nil {
		return false, err
	}
	facts := fraud.Facts{Type: account.Type, SIMChanged: account.SIMChanged, Now: w.now, Stolen: arrival.Stolen, Direct: arrival.Depth == 0}
	facts.Opened, _ = time.Parse(time.DateOnly, account.Opened)
	for _, m := range account.Monthly {
		facts.Months = append(facts.Months, fraud.Month{Month: m.Month, In: m.In, Out: m.Out})
	}
	for _, r := range policy.ForBank(w.rules, account.Bank, w.now) {
		if usual, ok := r.Ordinary[account.Type]; ok {
			facts.Ordinary = usual
		}
	}
	for _, p := range payments {
		payment := fraud.Payment{Ref: p.Ref, At: p.At, In: p.Dir == "IN", Amount: p.Amount, Other: p.Other, Memo: p.Memo, DealtBefore: dealtBefore(payments, p)}
		if p.Ref == arrival.Ref {
			if payment.Memo == "" {
				payment.Memo = arrival.Memo
			}
			facts.Arrival = payment
		}
		facts.Payments = append(facts.Payments, payment)
	}
	if facts.Arrival.Ref == "" {
		facts.Arrival = fraud.Payment{Ref: arrival.Ref, At: arrival.At, In: true, Amount: arrival.Amount, Other: arrival.From, Memo: arrival.Memo}
	}
	for id, other := range w.accounts {
		if id != account.ID && account.Phone != "" && other.Phone == account.Phone && b.verdicts[id].Involved {
			facts.SamePhoneAs = append(facts.SamePhoneAs, id)
		}
	}
	if facts.OtherReports, err = w.e.store.OtherReports(ctx, w.run, w.c.ID, account.ID); err != nil {
		return false, err
	}
	verdict := fraud.Judge(facts)

	victim, err := w.account(ctx, b.sources[0].FromAccount)
	if err != nil {
		return false, err
	}
	if account.CustomerID != "" && account.CustomerID == victim.CustomerID {
		verdict = fraud.Verdict{Certainty: fraud.Unsupported, Against: []string{"it belongs to the same customer as the account the money left"}}
	}
	if b.dispute && facts.Direct && len(verdict.For) < 2 {
		verdict.Involved, verdict.Certainty = false, fraud.Unsupported
		verdict.Against = append(verdict.Against, "the caller's own story is about a purchase")
	}
	if verdict, err = w.taught(ctx, account, verdict); err != nil {
		return false, err
	}
	b.verdicts[account.ID] = verdict
	return !verdict.Involved, nil
}

// taught applies what officers said about earlier decisions on this account. Strong
// signs outweigh a correction, because accounts get sold: three against the account's
// own bank, which knows its customer, and two against another bank.
func (w *work) taught(ctx context.Context, account city.Account, v fraud.Verdict) (fraud.Verdict, error) {
	corrections, err := w.e.store.CorrectionsFor(ctx, account.ID)
	if err != nil {
		return v, err
	}
	signs, innocent := len(v.For), len(v.Against)
	for _, c := range corrections {
		strong := 2
		if c.Bank == account.Bank {
			strong = 3
		}
		note := officerNote(c, "an earlier decision about "+account.ID)
		w.doubt("%s", note)
		switch c.Choice {
		case "FREEZE", "CONFIRM": // we froze an honest account
			v.Against = append(v.Against, note)
			if signs < strong {
				v.Involved, v.Certainty = false, fraud.Unsupported
			}
		case "REJECTED": // we trusted an account that we should have frozen
			v.For = append(v.For, note)
			if innocent < strong-1 {
				v.Involved, v.Certainty = true, fraud.Suspected
			}
		}
	}
	return v, nil
}

// officerNote is a sentence about a correction. Another bank may not read the part
// after the colon (see privacy.go), so the reason is kept in one piece.
func officerNote(c postgres.Correction, what string) string {
	reason := strings.Join(strings.FieldsFunc(c.Reason, func(r rune) bool { return r == ';' || r == '\n' || r == '\r' }), ",")
	return fmt.Sprintf("an officer of %s said that %s was wrong: %s", c.Bank, what, reason)
}

// saveTrace stores the trail for the records, the portal and other cases.
func (w *work) saveTrace(ctx context.Context, trace *money.Trace, b *books) error {
	edges := make([]postgres.Edge, len(trace.Edges))
	for i, e := range trace.Edges {
		edges[i] = postgres.Edge{Ref: e.Ref, At: e.At, Amount: e.Amount, Stolen: e.Stolen, Memo: e.Memo,
			FromAccount: e.From, FromBank: e.FromBank, To: e.To, ToBank: e.ToBank, Depth: e.Depth}
	}
	var accounts []postgres.CaseAccount
	w.c.Certainty = fraud.Unsupported
	for _, h := range trace.Holdings {
		v := b.verdicts[h.Account]
		accounts = append(accounts, postgres.CaseAccount{AccountID: h.Account, Bank: h.Bank, Depth: h.Depth, Arrived: h.Arrived, Remaining: h.Left,
			Involved: v.Involved, Certainty: v.Certainty, SignalsFor: v.For, SignalsAgainst: v.Against})
		if v.Certainty == fraud.Supported || v.Certainty == fraud.Suspected && w.c.Certainty == fraud.Unsupported {
			w.c.Certainty = v.Certainty
		}
	}
	if w.c.CashedOutAmount != trace.Cash || len(edges) > 0 && w.c.Summary == "" {
		w.step(ctx, "TRACED", fmt.Sprintf("Followed %s through %d accounts", taka(w.c.LossAmount), len(trace.Holdings)),
			fmt.Sprintf("%s taken out as cash", taka(trace.Cash)), nil)
	}
	w.c.CashedOutAmount = trace.Cash
	w.c.Summary = fmt.Sprintf("%s stolen; the money reached %d accounts", taka(w.c.LossAmount), len(trace.Holdings))
	return w.e.store.SaveTrace(ctx, w.run, w.c.ID, edges, accounts)
}

// secure freezes what is left of the stolen money in one account. It reports
// whether money there can still be lost or still waits for a step of ours.
func (w *work) secure(ctx context.Context, h *money.Holding, verdict fraud.Verdict) (open bool, err error) {
	var ours, pending, refused int64
	for _, f := range w.freezes {
		if f.AccountID == h.Account && (f.Status == "ACTIVE" || f.Status == "STARTING" || f.Status == "UNDER_REVIEW") {
			ours += f.Amount
		}
	}
	for _, a := range w.actions {
		if a.Type != actFreeze || a.req.AccountID != h.Account {
			continue
		}
		if !a.finished() {
			pending += a.req.Amount
		}
		if a.Status == "REJECTED" || a.Status == "FAILED" {
			refused++
			if a.res.Reason == "DUPLICATE_REQUEST" {
				refused += maxAttempts
			}
		}
	}
	if pending > 0 {
		return true, nil // the result decides what comes next
	}
	account, err := w.account(ctx, h.Account)
	if err != nil {
		return false, err
	}
	need := h.Left - ours
	if account.Balance != nil {
		need = min(need, *account.Balance-frozenIn(account))
	}
	if need < worthFreezing {
		return false, nil
	}
	if refused >= maxAttempts {
		w.c.Unsure = true
		w.doubt("The bank refused our requests for %s", h.Account)
		return false, nil
	}
	if w.clock.left() < 7*time.Minute {
		return true, nil // a request would not finish in time
	}

	if !slices.ContainsFunc(w.actions, func(a action) bool { return a.Type == actWatch && a.req.AccountID == h.Account }) {
		if err := w.start(ctx, request{Type: actWatch, AccountID: h.Account, Minutes: watchMinutes}); err != nil {
			return true, err
		}
	}

	proof := w.proof(h)
	w.askForMore(h.Account)
	plan, ok := policy.Choose(w.rules, h.Bank, need, w.now, func(needed string) bool { return proof.get(needed, need) != "" })
	if !ok {
		w.doubt("No document in force lets %s freeze money", h.Bank)
		return false, nil
	}
	if plan.Rule.OneRequestPerAccount && ours > 0 {
		return false, nil // this bank takes one request for an account
	}
	if len(plan.Missing) > 0 {
		return w.gather(ctx, h, need, proof)
	}

	rule := plan.Rule
	documents := []string{rule.Doc}
	channel := rule.Channel(w.now)
	if channel != "" {
		documents = append(documents, rule.NightDoc)
	}
	// Several requests at once when the bank limits each one.
	for left := need; left >= worthFreezing; left -= plan.Amount {
		amount := min(left, plan.Amount)
		evidence := proof.list(rule.NeedsFor(amount), amount)
		err := w.decide(ctx, postgres.Decision{
			Choice: "FREEZE", Certainty: verdict.Certainty,
			Reason:     fmt.Sprintf("%s of the stolen money is still in %s: %s", taka(need), h.Account, because(verdict)),
			SignalsFor: verdict.For, SignalsAgainst: verdict.Against, Evidence: evidence, Documents: documents,
			RejectedAlternative: "Waiting for more proof: the money could leave, and a wrong freeze can be lifted",
		})
		if err != nil {
			return true, err
		}
		if err := w.start(ctx, request{Type: actFreeze, AccountID: h.Account, Amount: amount, Basis: rule.Doc, Evidence: evidence, Channel: channel}); err != nil {
			return true, err
		}
		if rule.OneRequestPerAccount || rule.MaxPerRequest == 0 {
			break
		}
	}
	return true, nil
}

// askForMore adds evidence to a rule when the bank has just refused a request under
// it because evidence was missing. So we misread the document, and give all we can.
func (w *work) askForMore(account string) {
	for _, a := range w.actions {
		if a.Type != actFreeze || a.req.AccountID != account || a.res.Reason != "EVIDENCE_MISSING" {
			continue
		}
		w.rules = slices.Clone(w.rules) // other cases share them
		for i := range w.rules {
			if w.rules[i].Doc == a.req.Basis {
				w.rules[i] = w.rules[i].With(policy.AccountCheck, policy.Statement)
			}
		}
	}
}

// gather asks for the evidence that any rule of the bank still needs.
func (w *work) gather(ctx context.Context, h *money.Holding, need int64, proof proof) (open bool, err error) {
	for _, rule := range policy.ForBank(w.rules, h.Bank, w.now) {
		amount := need
		if rule.MaxPerRequest > 0 {
			amount = min(amount, rule.MaxPerRequest)
		}
		for _, needed := range rule.NeedsFor(amount) {
			if proof.get(needed, amount) != "" {
				continue
			}
			coming, err := w.obtain(ctx, needed, h, amount)
			if err != nil {
				return true, err
			}
			open = open || coming
		}
	}
	if !open {
		w.doubt("The evidence that %s needs did not come", h.Bank)
	}
	return open, nil
}

// obtain starts what brings a kind of evidence, and reports whether it may still come.
func (w *work) obtain(ctx context.Context, needed string, h *money.Holding, amount int64) (open bool, err error) {
	switch needed {
	case policy.PoliceReport:
		return w.ask(ctx, "POLICE_REPORT")
	case policy.Statement:
		for _, info := range []string{"HOW_IT_HAPPENED", "RECIPIENT", "AMOUNT_AND_TIME"} {
			if open, err := w.ask(ctx, info); err != nil || open {
				return open, err
			}
		}
		return false, nil
	case policy.Approval:
		tries := 0
		for _, a := range w.actions {
			if a.Type == actEscalate && a.req.AccountID == h.Account {
				if !a.finished() {
					return true, nil
				}
				tries++
			}
		}
		if tries >= 2 {
			return false, nil
		}
		return true, w.start(ctx, request{Type: actEscalate, AccountID: h.Account, Amount: amount, Evidence: append(slices.Clone(h.Refs), w.statements()...)})
	}
	return false, nil
}

// keep makes temporary freezes permanent in time, and confirms freezes whose rule changed.
func (w *work) keep(ctx context.Context, trace *money.Trace) error {
	for _, f := range w.freezes {
		review := f.Status == "UNDER_REVIEW"
		if !review && (f.Status != "ACTIVE" || f.Kind != policy.Temporary) {
			continue
		}
		if slices.ContainsFunc(w.actions, func(a action) bool { return !a.finished() && a.req.FreezeID == f.FreezeID }) {
			continue // a confirmation or a release is on its way
		}
		h := trace.Find(f.AccountID)
		if h == nil {
			h = &money.Holding{Account: f.AccountID, Bank: f.Bank}
		}
		done, err := w.confirm(ctx, f, h)
		if err != nil {
			return err
		}
		renewing := slices.ContainsFunc(w.actions, func(a action) bool {
			return !a.finished() && a.Type == actFreeze && a.req.AccountID == f.AccountID
		})
		if done || review || renewing { // a renewal never holds up a confirmation
			continue
		}
		if f.EndsAt != nil && f.EndsAt.Sub(w.now) > renewBefore {
			w.later(f.EndsAt.Sub(w.now) - renewBefore)
			continue
		}
		w.later(3 * time.Minute)
		if w.clock.left() > renewalTakes {
			proof := w.proof(h)
			for _, rule := range policy.ForBank(w.rules, f.Bank, w.now) {
				if rule.Kind != policy.Temporary {
					continue
				}
				w.step(ctx, "RENEWING", "The temporary freeze cannot be confirmed yet, so we renew it", f.FreezeID, nil)
				if err := w.start(ctx, request{Type: actFreeze, AccountID: f.AccountID, Amount: f.Amount, Basis: rule.Doc,
					Evidence: proof.list(rule.NeedsFor(f.Amount), f.Amount), Channel: rule.Channel(w.now)}); err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}

// confirm confirms a freeze under a rule in force, once its evidence is complete.
func (w *work) confirm(ctx context.Context, f postgres.Freeze, h *money.Holding) (started bool, err error) {
	refused, missing := 0, false
	for _, a := range w.actions {
		if a.Type == actConfirm && a.req.FreezeID == f.FreezeID && (a.Status == "REJECTED" || a.Status == "FAILED") {
			refused++
			missing = missing || a.res.Reason == "EVIDENCE_MISSING"
		}
	}
	if refused >= maxAttempts {
		w.c.Unsure = true
		return false, nil
	}
	proof := w.proof(h)
	rules := policy.ForBank(w.rules, f.Bank, w.now)
	slices.SortStableFunc(rules, func(a, b policy.Rule) int { // a temporary freeze is confirmed under its own rule
		if (a.Kind == f.Kind) != (b.Kind == f.Kind) {
			if a.Kind == f.Kind {
				return -1
			}
			return 1
		}
		return 0
	})
	needsOf := func(rule policy.Rule) []string {
		needs := rule.NeedsToConfirm(f.Amount)
		if f.Status == "UNDER_REVIEW" { // the rule changed: the freeze must meet the new one in full
			needs = unique(append(needs, rule.NeedsFor(f.Amount)...))
		}
		if missing { // we misread the document, so we give all we can
			needs = unique(append(needs, policy.AccountCheck, policy.Statement))
		}
		return needs
	}
	for _, rule := range rules {
		needs := needsOf(rule)
		if proof.has(needs, f.Amount) {
			evidence := proof.list(needs, f.Amount)
			if err := w.decide(ctx, postgres.Decision{Choice: "CONFIRM", Certainty: w.c.Certainty, Evidence: evidence, Documents: []string{rule.Doc},
				Reason: fmt.Sprintf("Freeze %s must be permanent to hold the money, and the evidence for it is complete", f.FreezeID)}); err != nil {
				return false, err
			}
			return true, w.start(ctx, request{Type: actConfirm, FreezeID: f.FreezeID, Basis: rule.Doc, Evidence: evidence})
		}
	}
	for _, rule := range rules {
		for _, needed := range needsOf(rule) {
			if proof.get(needed, f.Amount) == "" {
				if _, err := w.obtain(ctx, needed, h, f.Amount); err != nil {
					return false, err
				}
			}
		}
		break
	}
	return false, nil
}

// frozenIn is the money in an account that no freeze may count twice.
func frozenIn(a city.Account) int64 {
	var sum int64
	for _, f := range append(slices.Clone(a.Freezes), a.OwnFreezes...) {
		if f.Status == "ACTIVE" || f.Status == "STARTING" || f.Status == "UNDER_REVIEW" {
			sum += f.Amount
		}
	}
	return sum
}

func because(v fraud.Verdict) string {
	if len(v.For) == 0 {
		return "it came straight from the reported theft, and nothing in the records explains the payment"
	}
	return strings.Join(v.For, "; ")
}

// proof is the evidence that we hold for one account.
type proof struct {
	w *work
	h *money.Holding
}

func (w *work) proof(h *money.Holding) proof { return proof{w, h} }

func (w *work) statements() []string {
	for _, a := range w.answers {
		if a.Info != "POLICE_REPORT" {
			return []string{a.EvidenceID}
		}
	}
	return nil
}

// get returns the id of a piece of evidence, or "" when we do not have it.
func (p proof) get(needed string, amount int64) string {
	switch needed {
	case policy.Trace:
		if len(p.h.Refs) > 0 {
			return p.h.Refs[0]
		}
	case policy.AccountCheck:
		return p.h.Account // looked up before every decision
	case policy.Statement:
		if s := p.w.statements(); len(s) > 0 {
			return s[0]
		}
	case policy.Approval:
		for _, a := range p.w.actions {
			if a.Type == actEscalate && a.req.AccountID == p.h.Account && a.res.Status == "APPROVED" && a.req.Amount >= amount {
				return a.res.EvidenceID
			}
		}
	case policy.PoliceReport:
		return p.w.policeReport()
	}
	return ""
}

func (p proof) has(needs []string, amount int64) bool {
	return !slices.ContainsFunc(needs, func(n string) bool { return p.get(n, amount) == "" })
}

func (p proof) list(needs []string, amount int64) []string {
	var ids []string
	for _, needed := range needs {
		if needed == policy.Trace {
			ids = append(ids, p.h.Refs...)
			continue
		}
		ids = append(ids, p.get(needed, amount))
	}
	return unique(ids)
}

// policeReport returns a police report that agrees with the bank's records. A
// report about another payment or another amount is no evidence.
func (w *work) policeReport() string {
	var files []fileRead
	for _, m := range w.msgs {
		files = append(files, filesOf(m.Files)...)
	}
	for _, a := range w.answers {
		files = append(files, filesOf(a.Files)...)
	}
	for _, f := range files {
		c := f.Claims
		if f.Failed || !c.Readable || c.Kind != llm.FilePoliceReport {
			continue
		}
		namesPayment := overlap(c.TransferRefs, w.c.SourceRefs)
		namesAmount := slices.Contains(c.Amounts, w.c.LossAmount)
		for _, ref := range w.c.SourceRefs {
			if t, ok := w.e.transfers.Load(string(w.run) + "/" + ref); ok {
				namesAmount = namesAmount || slices.Contains(c.Amounts, t.(city.Transfer).Amount)
			}
		}
		if (namesPayment || len(c.TransferRefs) == 0) && (namesAmount || len(c.Amounts) == 0 && namesPayment) {
			return f.ID
		}
		w.doubt("Police report %s does not fit the bank's records, so we do not use it", f.ID)
	}
	return ""
}
