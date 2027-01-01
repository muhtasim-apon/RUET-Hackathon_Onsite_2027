package money

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
)

type ledger struct {
	all  []Transfer
	stop []string
	hold int64 // frozen in account A from minute 4
}

func (l ledger) Frozen(account string, at time.Time) int64 {
	if account == "A" && at.Minute() >= 4 {
		return l.hold
	}
	return 0
}

func (l ledger) Outgoing(_ context.Context, account string, after time.Time) ([]Transfer, error) {
	var out []Transfer
	for _, t := range l.all {
		if t.From == account && !t.At.Before(after) {
			out = append(out, t)
		}
	}
	return out, nil
}

func (l ledger) StopAt(_ context.Context, e Edge) (bool, error) {
	return slices.Contains(l.stop, e.To), nil
}

func pay(minute int, from, to string, amount int64) Transfer {
	return Transfer{Ref: fmt.Sprintf("TX-%d-%s-%s", minute, from, to), From: from, To: to, Amount: amount,
		At: time.Date(2027, 1, 1, 22, minute, 0, 0, time.UTC)}
}

func TestFollow(t *testing.T) {
	tests := []struct {
		name   string
		later  []Transfer
		stop   []string
		left   map[string]int64
		cash   int64
		hidden int64
	}{
		{"still there", nil, nil, map[string]int64{"A": 50000}, 0, 0},
		{"two hops", []Transfer{pay(5, "A", "B", 48000), pay(9, "B", "C", 47000)}, nil,
			map[string]int64{"A": 2000, "B": 1000, "C": 47000}, 0, 0},
		{"split and cash", []Transfer{pay(5, "A", "B", 20000), pay(6, "A", "C", 15000), pay(7, "A", Cash, 10000)}, nil,
			map[string]int64{"A": 5000, "B": 20000, "C": 15000}, 10000, 0},
		{"split and merge", []Transfer{pay(5, "A", "B", 20000), pay(6, "A", "C", 30000), pay(7, "B", "D", 20000), pay(8, "C", "D", 30000), pay(9, "D", "E", 50000)}, nil,
			map[string]int64{"A": 0, "B": 0, "C": 0, "D": 0, "E": 50000}, 0, 0},
		{"circle", []Transfer{pay(5, "A", "B", 50000), pay(6, "B", "A", 50000), pay(7, "A", "C", 50000)}, nil,
			map[string]int64{"A": 0, "B": 0, "C": 50000}, 0, 0},
		{"more leaves than was stolen", []Transfer{pay(5, "A", "B", 90000)}, nil, map[string]int64{"A": 0, "B": 50000}, 0, 0},
		{"everyday payment", []Transfer{pay(5, "A", "shop", 176), pay(6, "A", Cash, 50000)}, nil, map[string]int64{"A": 0}, 50000, 0},
		{"honest shop", []Transfer{pay(5, "A", "shop", 50000), pay(6, "shop", "supplier", 50000)}, []string{"shop"},
			map[string]int64{"A": 0, "shop": 50000}, 0, 0},
		{"hidden account", []Transfer{pay(5, "A", "", 40000)}, nil, map[string]int64{"A": 10000}, 0, 40000},
		{"left before the theft", []Transfer{pay(0, "A", "B", 50000)}, nil, map[string]int64{"A": 50000}, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trace, err := Follow(context.Background(), ledger{all: tt.later, stop: tt.stop}, []Transfer{pay(1, "victim", "A", 50000)})
			if err != nil {
				t.Fatal(err)
			}
			total := trace.Cash + trace.Hidden
			for _, h := range trace.Holdings {
				total += h.Left
				if h.Left != tt.left[h.Account] {
					t.Errorf("%s holds %d, want %d", h.Account, h.Left, tt.left[h.Account])
				}
			}
			if len(trace.Holdings) != len(tt.left) || trace.Cash != tt.cash || trace.Hidden != tt.hidden {
				t.Errorf("%d holdings, cash %d, hidden %d", len(trace.Holdings), trace.Cash, trace.Hidden)
			}
			if total != 50000 {
				t.Errorf("%d in all, but 50000 was stolen", total)
			}
		})
	}
}

func TestFrozenMoneyCannotLeave(t *testing.T) {
	held := ledger{all: []Transfer{pay(3, "A", Cash, 10000), pay(6, "A", Cash, 9000)}, hold: 40000}
	trace, err := Follow(context.Background(), held, []Transfer{pay(1, "victim", "A", 50000)})
	if err != nil || trace.Cash != 10000 || trace.Find("A").Left != 40000 {
		t.Errorf("cash %d, left %d, err %v", trace.Cash, trace.Find("A").Left, err)
	}
}
