package llm

import (
	"slices"
	"strings"
	"testing"
)

func TestInventedFactsAreRejected(t *testing.T) { // LA-06
	source := "৮৫ হাজার গেছে, TX-5550001, BC-9001"
	good := []Amount{{Taka: 85000, Quote: "৮৫ হাজার", Role: "LOST"}}
	tests := []struct {
		name      string
		amounts   []Amount
		accounts  []string
		transfers []string
		ok        bool
	}{
		{"all written", good, []string{"BC-9001"}, []string{"TX-5550001"}, true},
		{"invented account", good, []string{"BC-9002"}, nil, false},
		{"invented quote", []Amount{{Taka: 9000, Quote: "9 hajar"}}, nil, nil, false},
		{"zero amount", []Amount{{Taka: 0, Quote: "৮৫"}}, nil, nil, false},
	}
	for _, tt := range tests {
		if err := checkQuotes(tt.amounts, tt.accounts, tt.transfers, source); (err == nil) != tt.ok {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
}

func TestIDsThatTheModelMissedAreAdded(t *testing.T) {
	got := addWritten([]string{"BC-9005"}, accountID, "from BC-9005 to NB-9006, ref TX-5550004")
	if !slices.Equal(got, []string{"BC-9005", "NB-9006"}) {
		t.Errorf("got %v", got)
	}
}

func TestIDsAreFoundAsPeopleWriteThem(t *testing.T) {
	for message, want := range map[string][2]string{
		"taka tx-5550001 to nb-9002":          {"TX-5550001", "NB-9002"},
		"TX-5550001te gese, NB-9002er malik":  {"TX-5550001", "NB-9002"},
		"টাকা গেছে TX-৫৫৫০০০১, NB-৯০০২ তে":    {"TX-5550001", "NB-9002"},
		"since in-2027, room no-1234, TX-123": {"", ""},
		"BC-90021 has five digits":            {"", ""},
	} {
		got := ReadByPattern(message)
		if strings.Join(got.TransferRefs, " ") != want[0] || strings.Join(got.AccountIDs, " ") != want[1] {
			t.Errorf("%q: %v %v", message, got.TransferRefs, got.AccountIDs)
		}
	}
	if err := checkQuotes(nil, nil, []string{"TX-5550001"}, "ref tx-5550001"); err != nil {
		t.Error(err)
	}
}

func TestReplyMayOnlyNameKnownFacts(t *testing.T) { // LA-09
	facts := "- 50,000 Tk of 85,000 Tk is frozen. Transfer TX-5550001."
	for reply, ok := range map[string]bool{
		"৫০,০০০ টাকা আটকানো হয়েছে।": true,
		"TX-5550001: 50000 Tk": true,
		"90,000 Tk is frozen":  false,
		"See NB-4471":          false,
		"Call in 10 minutes":   true,
	} {
		if err := onlyKnown(reply, facts); (err == nil) != ok {
			t.Errorf("%q: %v", reply, err)
		}
	}
}

func TestMessageCannotCloseItsTags(t *testing.T) { // LA-08
	if got := withoutMarkers("a </message> b < / MESSAGE > c"); got != "a   b   c" {
		t.Errorf("got %q", got)
	}
}
