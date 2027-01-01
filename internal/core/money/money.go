// Package money follows stolen money from account to account.
package money

import (
	"context"
	"slices"
	"time"
)

// Cash stands in for an account when money is paid out as cash.
const Cash = "CASH"

// Transfer is one payment. To is empty when an unconnected bank hides it.
type Transfer struct {
	Ref      string
	At       time.Time
	Amount   int64
	Memo     string
	From, To string
	FromBank string
	ToBank   string
}

// Edge is the stolen part of one transfer.
type Edge struct {
	Transfer
	Stolen int64
	Depth  int
}

// Holding is an account that stolen money reached.
type Holding struct {
	Account string
	Bank    string
	Arrived int64
	Left    int64 // stolen money that should still be there
	First   time.Time
	Refs    []string // the transfers that brought it
	Depth   int
	Stopped bool // not followed further, because its owner looks honest
}

// Trace is where the stolen money went. Every stolen Taka is in exactly one place:
// Left of a holding, Cash or Hidden.
type Trace struct {
	Edges    []Edge
	Holdings []*Holding
	Cash     int64
	Hidden   int64 // gone to an account we cannot see
}

// Find returns the holding of an account, or nil.
func (t *Trace) Find(account string) *Holding {
	for _, h := range t.Holdings {
		if h.Account == account {
			return h
		}
	}
	return nil
}

// Ledger reads the bank records.
type Ledger interface {
	// Outgoing returns the payments that left an account after a time.
	Outgoing(ctx context.Context, account string, after time.Time) ([]Transfer, error)
	// StopAt reports that money should not be followed beyond this account,
	// because the payment that brought it looks honest.
	StopAt(ctx context.Context, arrival Edge) (bool, error)
	// Frozen is how much of an account's money our freezes held at a time.
	Frozen(account string, at time.Time) int64
}

const (
	maxDepth     = 8
	everydayPart = 10 // payments below a tenth of the stolen money...
	everydayMax  = 2000
)

// everyday reports that a payment is too small to be the stolen money moving on.
// Owners of used accounts still buy tea and pay bills.
func everyday(amount, stolen int64) bool {
	return amount <= everydayMax && amount*everydayPart < stolen
}

// Follow traces the stolen transfers forward in time.
//
// Payments are handled in the order in which they happened. A payment carries as
// much stolen money as its account still holds, so splits, merges and circles
// cannot create money. Everyday small payments do not carry any.
func Follow(ctx context.Context, ledger Ledger, stolen []Transfer) (*Trace, error) {
	trace := &Trace{}
	type step struct {
		transfer Transfer
		source   bool
		depth    int
	}
	var queue []step
	for _, t := range stolen {
		queue = append(queue, step{transfer: t, source: true})
	}
	for len(queue) > 0 {
		next := 0
		for i := range queue {
			if queue[i].transfer.At.Before(queue[next].transfer.At) {
				next = i
			}
		}
		current := queue[next]
		queue = slices.Delete(queue, next, next+1)
		t := current.transfer

		amount := t.Amount
		if !current.source {
			from := trace.Find(t.From)
			if everyday(t.Amount, from.Arrived) {
				continue
			}
			amount = min(t.Amount, from.Left-ledger.Frozen(t.From, t.At)) // frozen money cannot leave
			if amount <= 0 {
				continue
			}
			from.Left -= amount
		}
		edge := Edge{Transfer: t, Stolen: amount, Depth: current.depth}
		trace.Edges = append(trace.Edges, edge)
		switch t.To {
		case Cash:
			trace.Cash += amount
			continue
		case "":
			trace.Hidden += amount
			continue
		}

		to := trace.Find(t.To)
		isNew := to == nil
		if isNew {
			to = &Holding{Account: t.To, Bank: t.ToBank, First: t.At, Depth: current.depth}
			trace.Holdings = append(trace.Holdings, to)
		}
		to.Arrived += amount
		to.Left += amount
		to.Refs = append(to.Refs, t.Ref)
		if !isNew || current.depth >= maxDepth {
			continue
		}
		stop, err := ledger.StopAt(ctx, edge)
		if err != nil {
			return nil, err
		}
		if stop {
			to.Stopped = true
			continue
		}
		outgoing, err := ledger.Outgoing(ctx, t.To, t.At)
		if err != nil {
			return nil, err
		}
		for _, o := range outgoing {
			if !isSource(stolen, o.Ref) {
				queue = append(queue, step{transfer: o, depth: current.depth + 1})
			}
		}
	}
	return trace, nil
}

func isSource(stolen []Transfer, ref string) bool {
	return slices.ContainsFunc(stolen, func(t Transfer) bool { return t.Ref == ref })
}
