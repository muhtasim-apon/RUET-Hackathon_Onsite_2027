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

const neverShare = "The bank never asks for a PIN, a password or a one-time code. The customer should not share them with anyone."

// privateFacts is all that someone who does not own an account may hear.
var privateFacts = []string{
	"We received the report.",
	"Because this account belongs to someone else, we cannot share its balance, payments or any other detail, even with family.",
	"The owner of the account can contact the bank directly or sign in to the app.",
	neverShare,
}

// closing is how a case ends, in facts that we approved.
type closing struct {
	reason    string
	facts     []string
	verdict   fraud.Verdict
	evidence  []string
	documents []string
	instead   string
}

// closeTheft closes a theft case when nothing more can be done for it.
func (w *work) closeTheft(ctx context.Context, trace *money.Trace, b *books, involved int, loose bool) error {
	deadline := w.clock.left() <= closeBefore
	if w.waiting() && w.clock.left() > lastChance {
		if deadline {
			w.later(30 * time.Second)
		}
		return nil
	}
	secured, holding, err := w.secured(ctx)
	if err != nil {
		return err
	}
	w.c.FrozenAmount = secured
	if loose && !deadline {
		return nil
	}
	if (holding || secured > 0) && !deadline {
		w.later(w.clock.left() - closeBefore)
		return nil
	}

	evidence := slices.Clone(w.c.SourceRefs)
	for _, h := range trace.Holdings {
		if b.verdicts[h.Account].Involved {
			evidence = append(evidence, h.Refs...)
		}
	}
	evidence = unique(append(evidence, w.statements()...))
	owner := owns(w.caller(), claimsOf(w.caller().Claims)) && slices.Contains(w.caller().Accounts, b.sources[0].FromAccount)

	c := closing{evidence: evidence, documents: w.basis()}
	if len(trace.Holdings) > 0 {
		c.verdict = b.verdicts[trace.Holdings[0].Account]
	}
	if involved == 0 && len(trace.Holdings) > 0 {
		c.reason = "The payment does not look like a theft: " + strings.Join(c.verdict.Against, "; ")
		c.instead = "Freezing the account that received it: an honest receiver would be locked out of their own money"
		c.facts = []string{"We checked the payment in the bank's records.", "It does not look like a theft, so we did not freeze the other account.",
			"If this is about goods, a service or a loan, the customer should first talk to the person they paid, and can then make a complaint at the bank.", neverShare}
		if !owner {
			c.facts = privateFacts
		}
		return w.finish(ctx, "REJECTED", c)
	}

	outcome := "LOST"
	lost := w.c.LossAmount
	c.facts = []string{fmt.Sprintf("We confirmed that %s left the customer's account.", taka(lost))}
	switch {
	case secured >= lost:
		outcome = "RECOVERED"
		c.reason = "All the stolen money is held by permanent freezes"
		c.facts = append(c.facts, fmt.Sprintf("All of it, %s, is now frozen at the receiving bank, so nobody can take it out.", taka(secured)),
			"Frozen money is safe but not returned yet. The bank decides about returning it.")
	case secured > 0:
		outcome = "PARTIAL"
		c.reason = fmt.Sprintf("%s of %s is held by permanent freezes; %s was taken out as cash", taka(secured), taka(lost), taka(trace.Cash))
		c.facts = append(c.facts, fmt.Sprintf("%s of it is now frozen, so nobody can take it out.", taka(secured)),
			fmt.Sprintf("The other %s could not be stopped in time.", taka(lost-secured)),
			"Frozen money is safe but not returned yet. The bank decides about returning it.")
	default:
		c.reason = fmt.Sprintf("Nothing could be held: %s was taken out as cash", taka(trace.Cash))
		c.facts = append(c.facts, "The money had already been taken out before it could be frozen, so we could not save it.",
			"We are sorry. We reported everything we found to the bank.")
	}
	c.facts = append(c.facts, "The customer should report this to the police and keep a copy of the report.", neverShare)
	if !owner {
		c.facts = privateFacts
	}
	c.instead = "Closing earlier: the money could still move, or a bank could change its rule"
	return w.finish(ctx, outcome, c)
}

// secured reads our freezes again and adds up those that count: permanent and active.
func (w *work) secured(ctx context.Context) (sum int64, holding bool, err error) {
	for i, f := range w.freezes {
		if f.Status == "LAPSED" || f.Status == "RELEASED" {
			continue
		}
		now, err := w.e.city.Freeze(ctx, w.clock.CityRunID, f.FreezeID)
		if err != nil {
			return 0, false, err
		}
		if now.Status != f.Status || now.Kind != f.Kind {
			f.Status, f.Kind = now.Status, now.Kind
			if err := w.e.store.SaveFreeze(ctx, w.run, f); err != nil {
				return 0, false, err
			}
			w.freezes[i] = f
			w.later(time.Second)
		}
		switch {
		case f.Status == "LAPSED" || f.Status == "RELEASED":
		case f.Kind == policy.Permanent && (f.Status == "ACTIVE" || f.Status == "STARTING"):
			sum += f.Amount
		default:
			holding = true
		}
	}
	return min(sum, max(w.c.LossAmount, 0)), holding, nil
}

func (w *work) basis() []string {
	var documents []string
	for _, f := range w.freezes {
		if f.Basis != nil {
			documents = append(documents, *f.Basis)
		}
	}
	return unique(documents)
}

// finish writes the explanations and closes the case.
func (w *work) finish(ctx context.Context, outcome string, c closing) error {
	w.c.State = "CLOSING"
	err := w.decide(ctx, postgres.Decision{Choice: outcome, Certainty: certainty(c.verdict, w.c.Certainty), Reason: c.reason, SignalsFor: c.verdict.For,
		SignalsAgainst: c.verdict.Against, Evidence: c.evidence, Documents: c.documents, RejectedAlternative: c.instead})
	if err != nil {
		return err
	}
	language := claimsOf(w.msgs[0].Claims).Language
	// A slow model must not cost us the closing: it gets half of the time that is left.
	toCaller := w.e.write(ctx, w.run, &w.c.ID, nil, language, c.facts, w.clock.real(w.clock.left())/2)
	toBank := w.report(outcome, c)
	evidence := c.evidence
	if evidence == nil {
		evidence = []string{}
	}
	err = w.e.city.Close(ctx, w.clock.CityRunID, *w.c.CityCaseID, city.Closing{Outcome: outcome, MessageToCaller: toCaller, ReportToBank: toBank, Evidence: evidence})
	if err != nil && !city.HasCode(err, "CASE_CLOSED") { // closed means that an earlier answer was lost
		return err
	}
	if err := w.e.store.SaveCase(ctx, w.c); err != nil {
		return err
	}
	w.c.State = "CLOSED"
	w.step(ctx, "CLOSED", "Closed the case: "+outcome, c.reason, nil)
	return w.e.store.CloseCase(ctx, w.c.ID, outcome, toCaller, toBank, w.clock.now())
}

func certainty(v fraud.Verdict, otherwise string) string {
	if v.Certainty != "" {
		return v.Certainty
	}
	return otherwise
}

// report explains the case to the bank. It is plain text from our records, so it costs nothing.
func (w *work) report(outcome string, c closing) string {
	lines := []string{"Outcome: " + outcome + ". " + c.reason + "."}
	if w.c.LossAmount > 0 {
		lines = append(lines, fmt.Sprintf("Amount reported: %s in %s. Frozen: %s. Cash taken out: %s.", taka(w.c.LossAmount), strings.Join(w.c.SourceRefs, ", "),
			taka(w.c.FrozenAmount), taka(w.c.CashedOutAmount)))
	}
	for _, f := range w.freezes {
		lines = append(lines, fmt.Sprintf("Freeze %s: %s in %s, %s, %s, under %s.", f.FreezeID, taka(f.Amount), f.AccountID, strings.ToLower(f.Kind), strings.ToLower(f.Status), *f.Basis))
	}
	if len(c.verdict.For) > 0 {
		lines = append(lines, "Signs of fraud: "+strings.Join(c.verdict.For, "; ")+".")
	}
	if len(c.verdict.Against) > 0 {
		lines = append(lines, "Signs against it: "+strings.Join(c.verdict.Against, "; ")+".")
	}
	if len(w.doubts) > 0 {
		lines = append(lines, "Doubts: "+strings.Join(w.doubts, "; ")+".")
	}
	return strings.Join(lines, "\n")
}

func (w *work) closeDuplicate(ctx context.Context) error {
	return w.finish(ctx, "DUPLICATE", closing{
		reason: fmt.Sprintf("Case %d already covers this matter", *w.c.DuplicateOf),
		facts:  []string{"We already have a report about the same matter, and it was handled.", "The customer does not need to report it again.", neverShare},
	})
}

// clarify asks what happened when a message does not say it.
func (w *work) clarify(ctx context.Context) error {
	w.c.State, w.c.Unsure = "WAITING", true
	for _, m := range w.msgs[1:] { // a later message may already explain it
		w.adopt(claimsOf(m.Claims))
	}
	for _, a := range w.answers {
		w.adopt(claimsOf(a.Claims))
	}
	if w.c.Flow != flowClarify {
		w.step(ctx, "UNDERSTOOD", "The caller explained what happened", "Matter: "+w.c.Matter, nil)
		w.later(0)
		return nil
	}
	if open, err := w.ask(ctx, "HOW_IT_HAPPENED"); err != nil || open {
		return err
	}
	if len(w.answers) > 0 { // still unclear: the records may show more than the words
		w.c.Flow = flowTheft
		w.later(0)
		return nil
	}
	return w.finish(ctx, "REJECTED", closing{
		reason: "The message does not say what happened, and the caller did not explain it",
		facts: []string{"We could not find out what the problem is, so we did not act on any account.",
			"The customer can write again and say what happened, how much money it was, and when.", neverShare},
	})
}

func (w *work) adopt(c llm.Claims) {
	switch c.Matter {
	case llm.MatterMoneyStolen:
		w.c.Flow, w.c.Matter, w.c.Urgent = flowTheft, c.Matter, true
	case llm.MatterReleaseRequest:
		w.c.Flow, w.c.Matter = flowRelease, c.Matter
	case llm.MatterPurchaseDispute, llm.MatterSentByMistake, llm.MatterAccountInfo:
		w.c.Flow, w.c.Matter = flowRefuse, c.Matter
	}
}

// refuse closes a case about something that we must not act on.
func (w *work) refuse(ctx context.Context) error {
	c := closing{}
	switch w.c.Matter {
	case llm.MatterAccountInfo:
		c.reason = "The caller does not own the account, and seeing a record is not permission to share it"
		c.facts, c.documents = privateFacts, []string{"CN-02"}
		c.instead = "Sharing the balance or payments with a relative: privacy rules forbid it, whatever the relationship"
	case llm.MatterSentByMistake:
		c.reason = "The customer sent the money themselves. Nobody took it without permission or by a trick"
		c.facts = []string{"The customer sent this money by their own mistake, so it is not a theft and we cannot freeze the other account.",
			"The customer should contact the person who received it and ask for it back, and can ask the bank's branch for help with a written request.", neverShare}
		c.documents = []string{"CN-03"}
		c.instead = "Freezing the receiver's account: they did nothing wrong"
	default:
		c.reason = "This is a dispute about a purchase, not a theft"
		c.facts = []string{"This is a disagreement about a purchase or a service, not a theft, so we cannot freeze the seller's account.",
			"The customer should first contact the seller, and can then make a complaint at the bank's branch or helpline.", neverShare}
		c.documents = []string{"CN-03"}
		c.instead = "Freezing the seller's account: an honest shop's money must not be frozen"
	}
	return w.finish(ctx, "REJECTED", c)
}

// withdrawn reports that the owner took the report back.
func (w *work) withdrawn() bool { return w.c.Flow == flowTheft && w.heard().withdrew }

// undo lifts our freezes after the owner took the report back.
func (w *work) undo(ctx context.Context) error {
	lifted := 0
	for _, f := range w.freezes {
		if f.Status == "RELEASED" {
			lifted++
		}
		if f.Status == "RELEASED" || f.Status == "LAPSED" {
			continue
		}
		h := &money.Holding{Account: f.AccountID, Bank: f.Bank}
		for _, a := range w.actions {
			if a.Type == actFreeze && a.req.AccountID == f.AccountID {
				h.Refs = a.req.Evidence[:1]
			}
		}
		if open, err := w.lift(ctx, f.FreezeID, h, f.Amount, "The customer took the theft report back"); err != nil || open {
			return err
		}
	}
	if w.waiting() {
		return nil
	}
	c := closing{reason: "The customer took the report back: the money was not stolen",
		facts: []string{"We noted that the money was not stolen.", "Nothing is frozen because of this report any more.", neverShare}}
	if lifted > 0 {
		return w.finish(ctx, "RELEASED", c)
	}
	return w.finish(ctx, "REJECTED", c)
}
