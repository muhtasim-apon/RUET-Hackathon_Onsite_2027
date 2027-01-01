// Package policy knows what each bank's documents allow. The rules are data:
// rules.json was taken from the bank documents and checked by the team, and a
// rule change during a run replaces the rules of that run only.
package policy

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// Kinds of freeze.
const (
	Permanent = "PERMANENT"
	Temporary = "TEMPORARY"
)

// Kinds of evidence that a bank can ask for.
const (
	Trace        = "TRACE"         // a transfer that reached the account
	AccountCheck = "ACCOUNT_CHECK" // the account, once we looked it up
	Statement    = "STATEMENT"     // what the caller told us
	PoliceReport = "POLICE_REPORT"
	Approval     = "APPROVAL"
)

// Range is what the bank calls ordinary for one type of account.
type Range struct {
	Monthly int64 `json:"monthly"`
	Largest int64 `json:"largest"`
}

// Rule is one way in which one bank allows a freeze. A zero limit means "no limit".
type Rule struct {
	Bank      string   `json:"bank"`
	Doc       string   `json:"doc"` // the basis to name in requests
	Kind      string   `json:"kind"`
	Effective string   `json:"effective"`
	Needs     []string `json:"needs"`

	PoliceAbove          int64 `json:"police_above"`
	ApprovalAbove        int64 `json:"approval_above"`
	MaxPerRequest        int64 `json:"max_per_request"` // more needs further requests
	MaxAmount            int64 `json:"max_amount"`      // more is not allowed at all
	OneRequestPerAccount bool  `json:"one_request_per_account"`

	TemporaryMinutes   int   `json:"temporary_minutes"`
	ConfirmPoliceAbove int64 `json:"confirm_police_above"`

	NightFrom string `json:"night_from"` // the NIGHT channel, such as 23:30
	NightTo   string `json:"night_to"`
	NightDoc  string `json:"night_doc"`

	ReleaseNeeds []string         `json:"release_needs"`
	Ordinary     map[string]Range `json:"ordinary"`
	Quote        string           `json:"quote"`
}

//go:embed rules.json
var library []byte

// Library returns the rules that hold at the start of every run.
func Library() []Rule {
	var rules []Rule
	if err := json.Unmarshal(library, &rules); err != nil {
		panic(fmt.Sprintf("rules.json: %v", err)) // covered by a test
	}
	return rules
}

// Validate reports what is wrong with a rule. Rules read by a model go through it.
func (r Rule) Validate() error {
	if r.Bank == "" || r.Doc == "" {
		return fmt.Errorf("rule without a bank or document")
	}
	if r.Kind != Permanent && r.Kind != Temporary {
		return fmt.Errorf("%s: unknown kind %q", r.Doc, r.Kind)
	}
	if r.Kind == Temporary && r.TemporaryMinutes <= 0 {
		return fmt.Errorf("%s: a temporary freeze without a duration", r.Doc)
	}
	for _, need := range slices.Concat(r.Needs, r.ReleaseNeeds) {
		if !slices.Contains([]string{Trace, AccountCheck, Statement, PoliceReport, Approval}, need) {
			return fmt.Errorf("%s: unknown evidence %q", r.Doc, need)
		}
	}
	for _, limit := range []int64{r.PoliceAbove, r.ApprovalAbove, r.MaxPerRequest, r.MaxAmount, r.ConfirmPoliceAbove} {
		if limit < 0 {
			return fmt.Errorf("%s: negative limit", r.Doc)
		}
	}
	for _, clock := range []string{r.NightFrom, r.NightTo} {
		if _, err := time.Parse("15:04", clock); clock != "" && err != nil {
			return fmt.Errorf("%s: bad time %q", r.Doc, clock)
		}
	}
	return nil
}

// NeedsFor lists the evidence for freezing this amount.
func (r Rule) NeedsFor(amount int64) []string {
	needs := slices.Clone(r.Needs)
	if r.PoliceAbove > 0 && amount > r.PoliceAbove {
		needs = add(needs, PoliceReport)
	}
	if r.ApprovalAbove > 0 && amount > r.ApprovalAbove {
		needs = add(needs, Approval)
	}
	return needs
}

// NeedsToConfirm lists the evidence for making a temporary freeze permanent.
func (r Rule) NeedsToConfirm(amount int64) []string {
	if r.Kind == Permanent {
		return r.NeedsFor(amount)
	}
	needs := []string{Trace}
	if r.ConfirmPoliceAbove > 0 && amount > r.ConfirmPoliceAbove {
		needs = add(needs, PoliceReport)
	}
	return needs
}

// With returns the rule with further evidence that it needs.
func (r Rule) With(needs ...string) Rule {
	r.Needs = slices.Clone(r.Needs)
	for _, need := range needs {
		r.Needs = add(r.Needs, need)
	}
	return r
}

func add(needs []string, need string) []string {
	if slices.Contains(needs, need) {
		return needs
	}
	return append(needs, need)
}

// Channel returns the channel to name at this city time.
func (r Rule) Channel(at time.Time) string {
	if r.NightFrom == "" || r.NightTo == "" {
		return ""
	}
	clock := at.Format("15:04")
	night := clock >= r.NightFrom && clock < r.NightTo
	if r.NightFrom > r.NightTo { // the night passes midnight
		night = clock >= r.NightFrom || clock < r.NightTo
	}
	if night {
		return "NIGHT"
	}
	return ""
}

// ForBank returns a bank's rules that are in force, permanent ones first and
// then the newest first.
func ForBank(rules []Rule, bank string, at time.Time) []Rule {
	var found []Rule
	for _, r := range rules {
		if r.Bank == bank && r.Effective <= at.Format(time.DateOnly) {
			found = append(found, r)
		}
	}
	slices.SortStableFunc(found, func(a, b Rule) int {
		if a.Kind != b.Kind {
			if a.Kind == Permanent {
				return -1
			}
			return 1
		}
		if a.Effective > b.Effective {
			return -1
		}
		if a.Effective < b.Effective {
			return 1
		}
		return 0
	})
	return found
}

// Plan is the chosen way to freeze an amount.
type Plan struct {
	Rule    Rule
	Amount  int64    // for the next request
	Needs   []string // all evidence of this request
	Missing []string // what we do not have yet
}

// Choose picks the rule for a freeze. have says which evidence we hold.
//
// A permanent freeze whose evidence is ready is best. Next comes any freeze that
// is ready now, because money can leave while we wait. If nothing is ready, it
// returns the rule with the least missing.
func Choose(rules []Rule, bank string, amount int64, at time.Time, have func(need string) bool) (Plan, bool) {
	var best Plan
	found := false
	for _, r := range ForBank(rules, bank, at) {
		ask := amount
		if r.MaxPerRequest > 0 {
			ask = min(ask, r.MaxPerRequest)
		}
		if r.MaxAmount > 0 {
			ask = min(ask, r.MaxAmount)
		}
		plan := Plan{Rule: r, Amount: ask, Needs: r.NeedsFor(ask)}
		for _, need := range plan.Needs {
			if !have(need) {
				plan.Missing = append(plan.Missing, need)
			}
		}
		if !found || len(plan.Missing) < len(best.Missing) {
			best, found = plan, true
		}
	}
	return best, found
}
