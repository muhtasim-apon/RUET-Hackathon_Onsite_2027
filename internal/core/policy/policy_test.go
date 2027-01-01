package policy

import (
	"slices"
	"testing"
	"time"
)

func at(clock string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", "2027-01-01 "+clock)
	if err != nil {
		panic(err)
	}
	return t
}

func having(held ...string) func(string) bool {
	return func(need string) bool { return slices.Contains(held, need) }
}

func TestLibraryIsValid(t *testing.T) {
	banks := map[string]bool{}
	for _, r := range Library() {
		if err := r.Validate(); err != nil {
			t.Error(err)
		}
		banks[r.Bank] = true
	}
	if len(banks) != 5 {
		t.Errorf("rules for %d banks, want 5", len(banks))
	}
}

func TestChoose(t *testing.T) {
	tests := []struct {
		name    string
		bank    string
		amount  int64
		held    []string
		doc     string
		ask     int64
		missing []string
	}{
		{"BCB at its limit", "BCB", 100000, []string{Trace}, "BC-M04", 100000, nil},
		{"BCB over its limit", "BCB", 100001, []string{Trace}, "BC-M04", 100001, []string{Approval}},
		{"Doel takes parts", "DOEL", 80000, []string{Trace}, "DW-C11", 50000, nil},
		{"Neon small", "NEON", 25000, []string{Trace}, "NB-M03", 25000, nil},
		{"Neon large, no report yet", "NEON", 25001, []string{Trace, Statement}, "NB-C14", 25001, nil},
		{"Neon large, with report", "NEON", 90000, []string{Trace, Statement, PoliceReport}, "NB-M03", 90000, nil},
		{"Old Harbour needs the check", "OHB", 9000, []string{Trace}, "OH-M05", 9000, []string{AccountCheck}},
		{"Skyline needs the statement", "SKY", 9000, []string{Trace}, "SK-M01", 9000, []string{Statement}},
	}
	for _, tt := range tests {
		plan, ok := Choose(Library(), tt.bank, tt.amount, at("23:00"), having(tt.held...))
		if !ok || plan.Rule.Doc != tt.doc || plan.Amount != tt.ask || !slices.Equal(plan.Missing, tt.missing) {
			t.Errorf("%s: got %s %d missing %v", tt.name, plan.Rule.Doc, plan.Amount, plan.Missing)
		}
	}
	if _, ok := Choose(Library(), "OTHER", 1, at("23:00"), having(Trace)); ok {
		t.Error("an unknown bank has a rule")
	}
}

func TestNightChannel(t *testing.T) {
	rule := ForBank(Library(), "OHB", at("23:00"))[0]
	for clock, want := range map[string]string{"23:29": "", "23:30": "NIGHT", "00:10": "NIGHT", "05:59": "NIGHT", "06:00": ""} {
		if got := rule.Channel(at(clock)); got != want {
			t.Errorf("%s: channel %q, want %q", clock, got, want)
		}
	}
}

func TestRuleHasNoForceBeforeItsDate(t *testing.T) {
	future := Rule{Bank: "BCB", Doc: "BC-X", Kind: Permanent, Effective: "2027-02-01"}
	if got := ForBank([]Rule{future}, "BCB", at("23:00")); len(got) != 0 {
		t.Error("a future rule is in force")
	}
}

func TestConfirmingAboveTheLimitNeedsThePolice(t *testing.T) {
	temporary := ForBank(Library(), "NEON", at("23:00"))[1]
	if got := temporary.NeedsToConfirm(25000); !slices.Equal(got, []string{Trace}) {
		t.Errorf("25000: %v", got)
	}
	if got := temporary.NeedsToConfirm(25001); !slices.Equal(got, []string{Trace, PoliceReport}) {
		t.Errorf("25001: %v", got)
	}
}

func TestTemporaryRuleNeedsADuration(t *testing.T) { // a model once read "confirm again" as "temporary"
	r := Rule{Bank: "DOEL", Doc: "DW-X1", Kind: Temporary, Needs: []string{Trace}}
	if r.Validate() == nil {
		t.Error("accepted a temporary rule without a duration")
	}
}
