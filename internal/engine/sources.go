package engine

import (
	"context"
	"slices"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/llm"
)

const (
	theftWindow  = 24 * time.Hour   // how far back a reported theft can be
	sameTheft    = 45 * time.Minute // payments of one theft are this close together
	notWorthy    = 500              // smaller payments are not looked at as thefts
	maxCandidate = 12
)

// heard gathers what the callers and their files claim.
type heard struct {
	refs     []string
	accounts []string
	lost     int64
	payments int
	withdrew bool // the owner says that nothing was stolen
	dispute  bool // the story is about a purchase
}

func (w *work) heard() heard {
	var h heard
	add := func(c llm.Claims, files []fileRead) {
		h.accounts = append(h.accounts, c.AccountIDs...)
		h.payments = max(h.payments, c.Payments)
		if c.Lost() > h.lost {
			h.lost = c.Lost()
		}
		for _, f := range files {
			h.refs = append(h.refs, f.Claims.TransferRefs...)
			if h.lost == 0 && len(f.Claims.Amounts) == 1 {
				h.lost = f.Claims.Amounts[0]
			}
		}
	}
	for _, m := range w.msgs {
		c := claimsOf(m.Claims)
		h.refs = append(h.refs, refsOf(m, c, nil)...)
		add(c, filesOf(m.Files))
		if c.Matter == llm.MatterWithdrawn && owns(m, c) {
			h.withdrew = true
		}
	}
	for _, a := range w.answers {
		c := claimsOf(a.Claims)
		h.refs = append(h.refs, c.TransferRefs...)
		if h.lost == 0 && c.Lost() == 0 && len(c.Amounts) == 1 {
			h.lost = c.Amounts[0].Taka
		}
		add(c, filesOf(a.Files))
		h.withdrew = h.withdrew || c.Matter == llm.MatterWithdrawn
		h.dispute = h.dispute || c.Matter == llm.MatterPurchaseDispute
	}
	h.refs, h.accounts = unique(h.refs), unique(h.accounts)
	return h
}

// findSources finds the stolen payments in the bank's records. Claims only point
// to them: the amount, time and receiver always come from the records.
func (w *work) findSources(ctx context.Context, h heard) ([]city.Transfer, error) {
	var own []string
	for _, m := range w.msgs {
		own = append(own, m.Accounts...)
	}
	victims := slices.Clone(own)
	for _, id := range h.accounts { // a report about someone else's account
		if a, err := w.account(ctx, id); err == nil && a.View == city.ViewFull {
			victims = append(victims, id)
		} else if err != nil && !notFound(err) {
			return nil, err
		}
	}
	victims = unique(victims)

	var found []city.Transfer
	var total int64
	for _, ref := range unique(append(slices.Clone(w.c.SourceRefs), h.refs...)) {
		t, err := w.e.transfer(ctx, w.run, w.clock.CityRunID, ref)
		if notFound(err) {
			w.doubt("The caller named payment %s, but the records do not have it", ref)
			continue
		}
		if err != nil {
			return nil, err
		}
		if slices.Contains(own, t.ToAccount) || t.ToAccount == cash && !slices.Contains(own, t.FromAccount) {
			w.doubt("Payment %s did not take money from the caller", ref)
			continue
		}
		found, total = append(found, t), total+t.Amount
	}
	if len(found) > 0 && total >= h.lost && len(found) >= h.payments {
		if h.lost > 0 && total > h.lost {
			w.doubt("The caller said %s, but the records show %s", taka(h.lost), taka(total))
		}
		return found, nil
	}

	// Look for the payments that the caller did not name.
	if len(found) > 0 {
		victims = []string{found[0].FromAccount}
	}
	type candidate struct {
		ref    string
		amount int64
		at     time.Time
		before bool
	}
	var candidates []candidate
	first := w.now
	if len(w.msgs) > 0 && w.msgs[0].CityAt != nil {
		first = *w.msgs[0].CityAt
	}
	for _, id := range victims {
		payments, err := w.paymentsOf(ctx, id)
		if notFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, p := range payments {
			if p.Dir != "OUT" || p.Amount < notWorthy || p.At.After(first.Add(5*time.Minute)) || first.Sub(p.At) > theftWindow ||
				slices.ContainsFunc(found, func(t city.Transfer) bool { return t.Ref == p.Ref }) {
				continue
			}
			if len(found) > 0 && found[0].At.Sub(p.At).Abs() > sameTheft {
				continue
			}
			if len(candidates) < maxCandidate {
				candidates = append(candidates, candidate{p.Ref, p.Amount, p.At, dealtBefore(payments, p)})
			}
		}
	}
	var chosen []string
	missing := h.lost - total
	switch {
	case h.lost > 0:
		// The payments must add up to what is missing. Strangers come before regular payees.
		slices.SortStableFunc(candidates, func(a, b candidate) int {
			if a.before != b.before {
				if b.before {
					return -1
				}
				return 1
			}
			return b.at.Compare(a.at)
		})
		amounts := make([]int64, len(candidates))
		for i, c := range candidates {
			amounts[i] = c.amount
		}
		for _, i := range addUpTo(amounts, missing) {
			chosen = append(chosen, candidates[i].ref)
		}
	case len(found) > 0: // "twice", with one payment named
		for _, c := range candidates {
			if !c.before && len(found)+len(chosen) < h.payments {
				chosen = append(chosen, c.ref)
			}
		}
	default: // nothing named at all: only a single odd payment is clear enough
		for _, c := range candidates {
			if !c.before && c.amount >= 1500 {
				chosen = append(chosen, c.ref)
			}
		}
		if len(chosen) > 1 {
			chosen = nil
		}
	}
	for _, ref := range chosen {
		t, err := w.e.transfer(ctx, w.run, w.clock.CityRunID, ref)
		if err != nil {
			return nil, err
		}
		if t.ToAccount != cash && !slices.Contains(own, t.ToAccount) {
			found = append(found, t)
			w.doubt("The caller did not name payment %s; we matched it with the records", ref)
		}
	}
	if len(found) > 0 && len(chosen) == 0 {
		w.doubt("The records do not explain the whole amount that the caller named")
	}
	return found, nil
}

// addUpTo finds the smallest set of amounts with the given sum, and prefers
// earlier items. People round what they say, so one single payment may differ by 2%.
func addUpTo(amounts []int64, sum int64) []int {
	if sum <= 0 {
		return nil
	}
	var best []int
	for set := 1; set < 1<<len(amounts); set++ {
		var total int64
		var picked []int
		for i, a := range amounts {
			if set&(1<<i) != 0 {
				total += a
				picked = append(picked, i)
			}
		}
		if total == sum && (best == nil || len(picked) < len(best)) {
			best = picked
		}
	}
	if best != nil {
		return best
	}
	for i, a := range amounts {
		if (a-sum)*50 <= sum && (sum-a)*50 <= sum {
			return []int{i}
		}
	}
	return nil
}

// dealtBefore reports that two accounts had dealings well before this payment.
func dealtBefore(payments []city.AccountTransfer, p city.AccountTransfer) bool {
	if p.DealtBefore != nil {
		return *p.DealtBefore
	}
	return slices.ContainsFunc(payments, func(old city.AccountTransfer) bool {
		return old.Other == p.Other && p.Other != "" && p.At.Sub(old.At) > 12*time.Hour
	})
}

func notFound(err error) bool {
	return err != nil && city.IsNotFound(err)
}
