package engine

import (
	"testing"

	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/core/policy"
)

// A renewal that still runs after its freeze became permanent must not hold up the closing.
func TestNeedlessRenewalIsNotWaitedFor(t *testing.T) {
	rules := []policy.Rule{{Doc: "NB-T", Kind: policy.Temporary}, {Doc: "NB-P", Kind: policy.Permanent}}
	for name, c := range map[string]struct {
		basis, kind string
		amount      int64
		waits       bool
	}{
		"renewal of a permanent freeze":      {"NB-T", policy.Permanent, 50000, false},
		"renewal of a temporary freeze":      {"NB-T", policy.Temporary, 50000, true},
		"request for more money":             {"NB-T", policy.Permanent, 60000, true},
		"second part under a permanent rule": {"NB-P", policy.Permanent, 50000, true},
	} {
		w := &work{rules: rules, freezes: []postgres.Freeze{{AccountID: "NB-1", Kind: c.kind, Status: "ACTIVE", Amount: 50000}}}
		w.actions = []action{{Action: postgres.Action{Type: actFreeze, Status: "SENT"}, req: request{AccountID: "NB-1", Basis: c.basis, Amount: c.amount}}}
		if got := w.waiting(); got != c.waits {
			t.Errorf("%s: waiting is %v", name, got)
		}
	}
}
