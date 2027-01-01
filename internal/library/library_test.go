package library

import (
	"slices"
	"testing"
	"time"
)

func TestInForce(t *testing.T) {
	at := time.Date(2027, 1, 1, 23, 0, 0, 0, time.UTC)
	ids := func(bank string, withdrawn ...string) []string {
		var out []string
		for _, d := range InForce(All(), bank, at, withdrawn) {
			out = append(out, d.ID)
		}
		return out
	}
	tests := []struct {
		name, bank, id string
		want           bool
	}{
		{"current manual", "BCB", "BC-M04", true},
		{"replaced manual", "BCB", "BC-M03", false},
		{"another bank's manual", "BCB", "NB-M03", false},
		{"city notice", "BCB", "CN-01", true},
		{"issuer without authority", "BCB", "FC-02", false},
		{"not effective yet", "OHB", "OH-N04", false},
	}
	for _, tt := range tests {
		if got := slices.Contains(ids(tt.bank), tt.id); got != tt.want {
			t.Errorf("%s: %s in force = %v", tt.name, tt.id, got)
		}
	}
	if slices.Contains(ids("DOEL", "DW-C11"), "DW-C11") {
		t.Error("a withdrawn document is still in force")
	}
}

func TestEveryDocumentHasText(t *testing.T) {
	for _, d := range All() {
		if len(d.Text) < 100 {
			t.Errorf("%s has only %d characters", d.ID, len(d.Text))
		}
	}
}
