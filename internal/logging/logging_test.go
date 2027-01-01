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

func TestOrdinaryValuesStayReadable(t *testing.T) {
	var out bytes.Buffer
	New(&out).Info("freeze requested", "account", "NB-9001", "transfer", "TX-5550001", "amount", 50000)
	for _, want := range []string{"NB-9001", "TX-5550001", "50000", `"level":"INFO"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("log lost %q: %s", want, out.String())
		}
	}
}
