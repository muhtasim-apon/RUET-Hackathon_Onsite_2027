// Package fraud judges whether an account that received stolen money is part of
// the theft. It uses bank records only, and explains itself in plain words.
package fraud

import (
	"fmt"
	"regexp"
	"time"

	"goldenhour/internal/core/policy"
)

// Types of account that matter to the judgement.
const (
	Business = "BUSINESS"
	Agent    = "AGENT"
	Student  = "STUDENT"
)

// How sure we are.
const (
	Unsupported = "UNSUPPORTED"
	Suspected   = "SUSPECTED" // enough for a freeze, which can be undone
	Supported   = "SUPPORTED" // several independent signs agree
)

// Payment is one payment of the account.
type Payment struct {
	Ref         string
	At          time.Time
	In          bool
	Amount      int64
	Other       string // the other account, or empty when the bank hides it
	Memo        string
	DealtBefore bool // the two accounts had dealings before tonight
}

// Month is one month's totals.
type Month struct {
	Month   string // 2026-12
	In, Out int64
}

// Facts is what the records say about an account.
type Facts struct {
	Type         string
	Opened       time.Time
	Months       []Month
	SIMChanged   *time.Time
	Ordinary     policy.Range // what the bank calls ordinary, zero when unknown
	Payments     []Payment
	Arrival      Payment // the stolen payment that came in
	Stolen       int64   // the stolen part of it
	Direct       bool    // it came straight from the victim
	SamePhoneAs  []string
	OtherReports int // other victims whose money came here
	Now          time.Time
}

// Verdict is the judgement and its reasons.
type Verdict struct {
	Involved  bool
	Certainty string
	For       []string
	Against   []string
}

const (
	smallPayment = 1500 // below this, a payment says nothing
	quickly      = time.Hour
	simWindow    = 72 * time.Hour
	newAccount   = 90 * 24 * time.Hour
	tonight      = 18 * time.Hour
)

// purchase matches memos that people write for goods, rent, loans and fees. A
// memo is only a claim by the payer, so it never decides alone.
var (
	purchase = regexp.MustCompile(`(?i)\b(baki|advance|bill|stock|supplier|order|invoice|rent|bhara|price|dam|kisti|installment|dokan|delivery)\b|বাকি|বিল|ভাড়া|অর্ডার|দাম`)
	fees     = regexp.MustCompile(`(?i)\b(semester|tuition|admission|exam|college|university|varsity)\b|সেমিস্টার|ভর্তি|টিউশন`)
)

// Judge weighs the signs for and against. No single sign proves anything: an
// account further down the trail needs two, or one with no innocent sign. The
// account that a victim reports directly is suspected from the start, because
// waiting can lose the money and a freeze can be undone.
func Judge(f Facts) Verdict {
	var v Verdict
	sign := func(found bool, format string, args ...any) {
		if found {
			v.For = append(v.For, fmt.Sprintf(format, args...))
		}
	}
	innocent := 0
	clears := func(found bool, weight int, format string, args ...any) {
		if found {
			innocent += weight
			v.Against = append(v.Against, fmt.Sprintf(format, args...))
		}
	}

	trades := f.Type == Business || f.Type == Agent
	past := pastMonths(f.Months, f.Now)
	busiest, average := busiestAndAverage(past)

	passed := passedOn(f)
	sign(passed*10 >= f.Arrival.Amount*7, "%d Tk of %d Tk left within an hour of arriving", passed, f.Arrival.Amount)
	in := receivedTonight(f)
	unusual := !trades && in >= smallPayment && (in > 2*busiest || in > busiest*3/2 && in > f.Ordinary.Largest) ||
		f.Type == Business && in > busiest && in > 2*average ||
		f.Type == Agent && f.Arrival.Amount > 2*f.Ordinary.Largest
	sign(unusual, "%d Tk came in tonight, but the busiest earlier month had %d Tk", in, busiest)
	age := f.Now.Sub(f.Opened)
	sign(!f.Opened.IsZero() && age < newAccount, "the account is only %d days old", int(age.Hours()/24))
	sign(asleep(past, f.Now), "the account was hardly used in the last three months")
	strangers := firstTimePayers(f)
	sign(!trades && strangers >= 2, "%d people paid it for the first time tonight", strangers)
	sign(f.SIMChanged != nil && f.Now.Sub(*f.SIMChanged) < simWindow, "its SIM was changed in the last 72 hours")
	sign(len(f.SamePhoneAs) > 0, "it shares a phone number with another account on the trail")
	sign(f.OtherReports > 0, "%d other reported thefts lead to it", f.OtherReports)

	established := age > 365*24*time.Hour
	clears(f.Arrival.DealtBefore, 2, "the payer had paid this account before tonight")
	clears(f.Type == Business && established && !unusual && passed*10 < f.Arrival.Amount*7, 2,
		"it is an established business, and the payment fits its normal trade")
	clears(f.Type == Agent && established && !unusual, 2, "it is a cash agent, and the payment fits its normal trade")
	clears(purchase.MatchString(f.Arrival.Memo) && trades, 1, "the payment's memo names a purchase")
	clears(f.Type == Student && paidFees(f), 2, "the money went on to pay study fees")

	signs := len(v.For)
	switch {
	case innocent >= 2 && signs < 3:
	case f.Direct:
		v.Involved = true
	case signs >= 2 || signs == 1 && innocent == 0:
		v.Involved = true
	}
	switch {
	case !v.Involved:
		v.Certainty = Unsupported
	case signs >= 2:
		v.Certainty = Supported
	default:
		v.Certainty = Suspected
	}
	return v
}

// passedOn is how much left within an hour of the arrival, small payments aside.
func passedOn(f Facts) int64 {
	var sum int64
	for _, p := range f.Payments {
		wait := p.At.Sub(f.Arrival.At)
		if !p.In && p.Amount >= smallPayment && wait >= 0 && wait <= quickly {
			sum += p.Amount
		}
	}
	return min(sum, f.Arrival.Amount)
}

func receivedTonight(f Facts) int64 {
	var sum int64
	for _, p := range f.Payments {
		if p.In && f.Now.Sub(p.At) < tonight {
			sum += p.Amount
		}
	}
	return max(sum, f.Arrival.Amount)
}

func firstTimePayers(f Facts) int {
	payers := map[string]bool{}
	for _, p := range f.Payments {
		if p.In && p.Amount >= smallPayment && !p.DealtBefore && f.Now.Sub(p.At) < tonight {
			key := p.Other
			if key == "" {
				key = p.Ref
			}
			payers[key] = true
		}
	}
	return len(payers)
}

func paidFees(f Facts) bool {
	for _, p := range f.Payments {
		if !p.In && p.At.After(f.Arrival.At) && p.Amount*2 >= f.Arrival.Amount && fees.MatchString(p.Memo) {
			return true
		}
	}
	return false
}

func pastMonths(months []Month, now time.Time) []Month {
	var past []Month
	for _, m := range months {
		if m.Month < now.Format("2006-01") {
			past = append(past, m)
		}
	}
	return past
}

func busiestAndAverage(past []Month) (busiest, average int64) {
	for _, m := range past {
		busiest = max(busiest, m.In)
		average += m.In
	}
	if len(past) > 0 {
		average /= int64(len(past))
	}
	return busiest, average
}

// asleep reports that the three months before this one saw almost no money. The
// records leave out months without any payment.
func asleep(past []Month, now time.Time) bool {
	from := now.AddDate(0, 0, 1-now.Day()).AddDate(0, -3, 0).Format("2006-01")
	var in int64
	for _, m := range past {
		if m.Month >= from {
			in += m.In
		}
	}
	return in < smallPayment
}
