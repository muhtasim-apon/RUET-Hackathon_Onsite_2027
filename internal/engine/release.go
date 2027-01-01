package engine

import (
	"context"
	"fmt"
	"slices"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/core/fraud"
	"goldenhour/internal/core/money"
	"goldenhour/internal/core/policy"
)

// release decides about a customer who wants frozen money back. Only the owner
// can ask, and the bank's records must explain the money. Words are not enough.
func (w *work) release(ctx context.Context) error {
	w.c.State = "ACTING"
	caller := w.caller()
	h := w.heard()
	if slices.ContainsFunc(h.accounts, func(id string) bool { return !slices.Contains(caller.Accounts, id) }) && !overlap(h.accounts, caller.Accounts) {
		return w.finish(ctx, "RELEASE_REFUSED", closing{reason: "The caller does not own the account, so the freeze stays", facts: privateFacts, documents: []string{"CN-02"}})
	}
	var frozen []city.Freeze
	for _, id := range caller.Accounts {
		if len(h.accounts) > 0 && overlap(h.accounts, caller.Accounts) && !slices.Contains(h.accounts, id) {
			continue
		}
		account, err := w.account(ctx, id)
		if err != nil {
			return err
		}
		for _, f := range account.Freezes {
			if f.Status == "ACTIVE" || f.Status == "STARTING" || f.Status == "UNDER_REVIEW" {
				f.AccountID = id
				frozen = append(frozen, f)
			}
		}
	}
	if len(frozen) == 0 {
		if slices.ContainsFunc(w.actions, func(a action) bool { return a.Type == actRelease && a.res.Status == "ACCEPTED" }) {
			return w.released(ctx)
		}
		return w.finish(ctx, "REJECTED", closing{reason: "No freeze is active on the caller's accounts",
			facts: []string{"We checked the customer's accounts and found no active freeze on them.",
				"If a payment still fails, the customer should ask the bank's branch or helpline for the reason.", neverShare}})
	}

	for _, f := range frozen {
		account, err := w.account(ctx, f.AccountID)
		if err != nil {
			return err
		}
		payment, verdict, err := w.explains(ctx, account, f)
		if err != nil {
			return err
		}
		holding := &money.Holding{Account: f.AccountID, Bank: account.Bank}
		if payment != nil {
			holding.Refs = []string{payment.Ref}
		}
		// Hear the owner in any case: their account of the money is part of a fair decision.
		if len(w.statements()) == 0 && w.releaseNeeds(account.Bank, policy.Statement) {
			if open, err := w.ask(ctx, "SOURCE_OF_MONEY"); err != nil || open {
				return err
			}
		}
		proof := w.proof(holding)
		if verdict.Involved {
			return w.finish(ctx, "RELEASE_REFUSED", closing{
				reason:    "The records do not support the owner's story, so the freeze stays",
				verdict:   verdict,
				evidence:  proof.list([]string{policy.Trace, policy.AccountCheck, policy.Statement}, f.Amount),
				documents: w.releaseDocs(account.Bank),
				facts: []string{fmt.Sprintf("We checked the frozen %s with the bank's records.", taka(f.Amount)),
					"The records do not show where this money came from clearly enough, so the freeze stays for now. Owning the account is not enough to lift it.",
					"The customer can bring papers that show the source of the money, such as a salary letter, to the bank's branch.", neverShare},
				instead: "Lifting the freeze because the caller is upset or owns the account: possibly stolen money would leave at once",
			})
		}
		if err := w.decide(ctx, postgres.Decision{Choice: "RELEASE", Certainty: fraud.Supported, Reason: "The records explain the frozen money: " + verdict.Against[0],
			SignalsAgainst: verdict.Against, SignalsFor: verdict.For, Evidence: proof.list([]string{policy.AccountCheck, policy.Trace, policy.Statement}, f.Amount),
			Documents: w.releaseDocs(account.Bank), RejectedAlternative: "Keeping the freeze: an honest owner would stay without their money"}); err != nil {
			return err
		}
		open, err := w.lift(ctx, f.ID, holding, f.Amount, "The bank's records explain the money: "+verdict.Against[0])
		if err != nil || open {
			return err
		}
		w.c.Unsure = true
		return w.finish(ctx, "RELEASE_REFUSED", closing{reason: "The bank did not accept our request to lift the freeze", verdict: verdict,
			facts: []string{"We asked the bank to lift the freeze, but the bank did not accept it yet.", "The customer should contact the bank's branch with papers about the money.", neverShare}})
	}
	return nil
}

func (w *work) released(ctx context.Context) error {
	return w.finish(ctx, "RELEASED", closing{
		reason:    "The bank's records explained the money, so the wrong freeze was lifted",
		evidence:  unique(append(slices.Clone(w.c.SourceRefs), w.statements()...)),
		documents: []string{"CN-03"},
		facts:     []string{"We checked the frozen money with the bank's records, and the records explain it.", "The freeze is lifted. The customer can use the money again.", "We are sorry for the trouble."},
	})
}

// lift asks the bank to end a freeze. It reports whether the answer is still open.
func (w *work) lift(ctx context.Context, freezeID string, h *money.Holding, amount int64, reason string) (open bool, err error) {
	refused := 0
	for _, a := range w.actions {
		if a.Type != actRelease || a.req.FreezeID != freezeID {
			continue
		}
		if !a.finished() {
			return true, nil
		}
		if a.res.Status == "ACCEPTED" {
			return false, nil
		}
		refused++
	}
	if refused >= 2 {
		return false, nil
	}
	proof := w.proof(h)
	needs := w.releaseRule(h.Bank).ReleaseNeeds
	if refused > 0 { // the first try lacked something, so send everything we can get
		needs = []string{policy.AccountCheck, policy.Trace, policy.Statement}
	}
	if !proof.has(needs, amount) {
		for _, needed := range needs {
			if proof.get(needed, amount) == "" {
				if open, err := w.obtain(ctx, needed, h, amount); err != nil || open {
					return open, err
				}
			}
		}
	}
	w.c.SourceRefs = unique(append(w.c.SourceRefs, h.Refs...))
	return true, w.start(ctx, request{Type: actRelease, FreezeID: freezeID, Reason: reason, Evidence: unique(proof.list(needs, amount))})
}

// explains checks where frozen money came from. The verdict is "involved" when
// the records do not explain it.
func (w *work) explains(ctx context.Context, account city.Account, f city.Freeze) (*city.AccountTransfer, fraud.Verdict, error) {
	payments, err := w.paymentsOf(ctx, account.ID)
	if err != nil {
		return nil, fraud.Verdict{}, err
	}
	// The payment of exactly this amount, or else the newest one that could hold it.
	var frozen *city.AccountTransfer
	for _, exact := range []bool{true, false} {
		for i, p := range payments {
			if frozen == nil && p.Dir == "IN" && (p.Amount == f.Amount || !exact && p.Amount > f.Amount) {
				frozen = &payments[i]
			}
		}
	}
	verdict := fraud.Verdict{Involved: true, Certainty: fraud.Suspected}
	if frozen == nil {
		verdict.For = []string{"no payment into the account explains the frozen amount"}
		return nil, verdict, nil
	}

	regular, last := 0, time.Time{}
	var others []string
	for _, p := range payments {
		if p.Dir != "IN" || frozen.At.Sub(p.At) < 24*time.Hour {
			continue
		}
		if p.Other == frozen.Other && p.Other != cash && p.Amount*4 >= frozen.Amount {
			if regular == 0 {
				last = p.At
			}
			regular++
		} else if p.Amount*4 >= frozen.Amount && p.Other != cash {
			others = append(others, p.Other)
		}
	}
	reports, err := w.e.store.OtherReports(ctx, w.run, w.c.ID, account.ID)
	if err != nil {
		return nil, verdict, err
	}
	if regular > 0 {
		verdict.Against = append(verdict.Against, fmt.Sprintf("the same payer sent similar money %d times before, last on %s", regular, last.In(dhaka).Format("2 January 2006")))
	} else {
		verdict.For = append(verdict.For, "the payer never sent similar money to this account before")
		if len(unique(others)) == 1 {
			verdict.For = append(verdict.For, "the account's regular income came from a different payer")
		}
	}
	if reports > 0 {
		verdict.For = append(verdict.For, fmt.Sprintf("%d reported thefts lead to this account", reports))
	}
	if account.Type == fraud.Business && frozen.Amount <= busiestMonth(account) && reports == 0 {
		verdict.Against = append(verdict.Against, "the payment fits the normal trade of this business")
	}
	verdict.Involved = len(verdict.Against) == 0 || reports > 0
	if !verdict.Involved {
		verdict.Certainty = fraud.Unsupported
	}
	return frozen, verdict, nil
}

func busiestMonth(a city.Account) int64 {
	var most int64
	for _, m := range a.Monthly[min(1, len(a.Monthly)):] { // the first one is this month
		most = max(most, m.In)
	}
	return most
}

func (w *work) releaseRule(bank string) policy.Rule {
	for _, r := range policy.ForBank(w.rules, bank, w.now) {
		if len(r.ReleaseNeeds) > 0 {
			return r
		}
	}
	return policy.Rule{ReleaseNeeds: []string{policy.AccountCheck, policy.Statement}}
}

func (w *work) releaseNeeds(bank, needed string) bool {
	return slices.Contains(w.releaseRule(bank).ReleaseNeeds, needed)
}

func (w *work) releaseDocs(bank string) []string {
	return unique([]string{w.releaseRule(bank).Doc, "CN-02", "CN-03"})
}
