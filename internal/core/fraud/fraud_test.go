package fraud

import (
	"testing"
	"time"

	"goldenhour/internal/core/policy"
)

var now = time.Date(2027, 1, 1, 23, 20, 0, 0, time.UTC)

func months(in int64) []Month {
	return []Month{{"2026-12", in, in}, {"2026-11", in, in}, {"2026-10", in, in}, {"2026-09", in, in}}
}

func paid(minutesAgo int, in bool, amount int64, other, memo string, before bool) Payment {
	return Payment{Ref: other + memo, At: now.Add(-time.Duration(minutesAgo) * time.Minute), In: in, Amount: amount, Other: other, Memo: memo, DealtBefore: before}
}

func TestJudge(t *testing.T) {
	old := now.AddDate(-5, 0, 0)
	sim := now.Add(-30 * time.Hour)
	ordinary := policy.Range{Monthly: 70000, Largest: 50000}
	stolen := paid(15, true, 60000, "V", "", false)
	tests := []struct {
		name      string
		f         Facts
		involved  bool
		certainty string
	}{
		{"money still there, nothing known", Facts{Type: "PERSONAL", Opened: old, Months: months(90000), Direct: true, Arrival: stolen, Payments: []Payment{stolen}}, true, Suspected},
		{"passed on at once", Facts{Type: "PERSONAL", Opened: old, Months: months(10000), Direct: true, Arrival: stolen,
			Payments: []Payment{stolen, paid(10, false, 58000, "X", "", false)}}, true, Supported},
		{"used for the first time in months", Facts{Type: "PERSONAL", Opened: old, Months: []Month{{"2026-06", 9000, 9000}}, Direct: true, Arrival: stolen, Payments: []Payment{stolen}}, true, Supported},
		{"old shop, regular buyer", Facts{Type: Business, Opened: old, Months: months(400000), Direct: true,
			Arrival: paid(15, true, 60000, "V", "stock baki", true)}, false, Unsupported},
		{"old shop that a thief pays", Facts{Type: Business, Opened: old, Months: months(400000), Arrival: stolen, Payments: []Payment{stolen}}, false, Unsupported},
		{"business used as a front", Facts{Type: Business, Opened: old, Months: months(5000), Direct: true, Arrival: stolen, SIMChanged: &sim,
			Payments: []Payment{stolen, paid(10, false, 58000, "X", "", false)}}, true, Supported},
		{"friend who is paid often", Facts{Type: "PERSONAL", Opened: old, Months: months(90000), Direct: true, Arrival: paid(15, true, 60000, "V", "", true)}, false, Unsupported},
		{"agent in normal trade", Facts{Type: Agent, Opened: old, Months: months(60000), Ordinary: policy.Range{Monthly: 65000, Largest: 9000}, Arrival: paid(9, true, 8000, "V", "", false),
			Payments: []Payment{paid(8, true, 4000, "A", "", false), paid(7, true, 3000, "B", "", false)}}, false, Unsupported},
		{"new SIM alone, down the trail", Facts{Type: "PERSONAL", Opened: old, Months: months(90000), Arrival: paid(15, true, 60000, "V", "", true), SIMChanged: &sim}, false, Unsupported},
		{"down the trail, nothing unusual", Facts{Type: "PERSONAL", Opened: old, Months: months(90000), Arrival: stolen}, false, Unsupported},
		{"down the trail, far above its own past", Facts{Type: "PERSONAL", Opened: old, Months: months(6000), Arrival: paid(5, true, 35000, "V", "", false)}, true, Suspected},
		{"student who pays fees", Facts{Type: Student, Opened: old, Months: months(20000), Arrival: stolen,
			Payments: []Payment{stolen, paid(5, false, 55000, "U", "semester fee", false)}}, false, Unsupported},
	}
	for _, tt := range tests {
		tt.f.Now = now
		if tt.f.Ordinary == (policy.Range{}) {
			tt.f.Ordinary = ordinary
		}
		got := Judge(tt.f)
		if got.Involved != tt.involved || got.Certainty != tt.certainty {
			t.Errorf("%s: %+v", tt.name, got)
		}
	}
}
