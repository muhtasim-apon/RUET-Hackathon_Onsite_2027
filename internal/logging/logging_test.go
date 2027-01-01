package logging

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestPrivateValuesNeverReachTheLog(t *testing.T) {
	var out bytes.Buffer
	log := New(&out)
	log.Info("call 01712-345678", "note", "from +8801712345678", "bangla", "০১৭১২৩৪৫৬৭৮", "partly", "01XXX-345678")
	log.Error("failed", "err", errors.New("sent Bearer abc.def to 01712345678"), "bank_token", "tok-999", "text", "amar taka")

	for _, private := range []string{"345678", "৩৪৫৬৭৮", "abc.def", "tok-999", "amar taka"} {
		if strings.Contains(out.String(), private) {
			t.Errorf("log contains %q:\n%s", private, out.String())
		}
	}
}

func TestPhonesAreHiddenHoweverTheyAreWritten(t *testing.T) {
	for _, number := range []string{"+880 1712345678", "+880 1712-345678", "017-1234-5678", "01712 345 678", "0 1712 345678", "1712345678", "+88 01712 345678", "০১৭১২ ৩৪৫ ৬৭৮", "১৭১২৩৪৫৬৭৮"} {
		if got := mask("call " + number + " now"); strings.ContainsAny(got, "5678৫৬৭৮") {
			t.Errorf("%s became %q", number, got)
		}
	}
	for _, plain := range []string{"TX-1712345", "1,45,000 Tk", "2027-01-01 12:30:45", "cost 0.13456789012", "test-runner:cfca4ebc:R-47:1", "case 13 of 45 in run 6789"} {
		if got := mask(plain); got != plain {
			t.Errorf("%q became %q", plain, got)
		}
	}
}

func TestOrdinaryValuesStayReadable(t *testing.T) {
	var out bytes.Buffer
	New(&out).Info("freeze requested", "account", "NB-9001", "transfer", "TX-5550001", "amount", 50000)
	for _, want := range []string{"NB-9001", "TX-5550001", "50000", `"level":"INFO"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("log lost %q: %s", want, out.String())
		}
	}
}
