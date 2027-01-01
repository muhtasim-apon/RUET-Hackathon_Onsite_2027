package llm

import (
	"slices"
	"testing"
)

func TestIDsOnAPage(t *testing.T) {
	// "TX-1234567।" can come back with the Bangla full stop read as a 1.
	got := wholeIDs([]string{"TX-12345671", "tx-1234567", "TX-7654321", "TX-76543", "TX-76**321"}, pageTransfer)
	if want := []string{"TX-1234567", "TX-7654321"}; !slices.Equal(got, want) {
		t.Errorf("transfers: got %v, want %v", got, want)
	}
	got = wholeIDs([]string{"BC-12341", "NB-43২১", "OH-53**", "SK-77"}, pageAccount)
	if want := []string{"BC-1234", "NB-4321"}; !slices.Equal(got, want) {
		t.Errorf("accounts: got %v, want %v", got, want)
	}
}

func TestHiddenIDsAreLeftOut(t *testing.T) {
	got := asRecorded([]string{"BC-12**", "nb-4321", "DW-98••"})
	if want := []string{"NB-4321"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
