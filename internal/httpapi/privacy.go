package httpapi

import (
	"regexp"
	"strings"

	"goldenhour/internal/adapters/postgres"
)

const hidden = "Only the customer's own bank can read this."

// officerSaid finds what an officer wrote about a decision, up to the end of that note.
var officerSaid = regexp.MustCompile(`(an officer of (\w+) said [^:;\n]*): [^;\n]*`)

// forBank removes what an officer may not see. A bank sees the whole route of the
// money, but of another bank's customers only the bank, the amount, the time and
// whether the money is frozen.
func forBank(d *postgres.CaseDetail, bank string) {
	// Other banks' accounts get a name that says nothing about their owner.
	names := map[string]string{}
	var replace []string
	hide := func(account, itsBank string) string {
		if account == "" || itsBank == bank || itsBank == "CASH" {
			return account
		}
		if names[account] == "" {
			names[account] = itsBank + " account " + string(rune('A'+len(names)%26))
			replace = append(replace, account, names[account])
		}
		return names[account]
	}
	for i := range d.Edges {
		e := &d.Edges[i]
		e.FromAccount, e.ToAccount = hide(e.FromAccount, e.FromBank), hide(e.ToAccount, e.ToBank)
	}
	for i := range d.Accounts {
		a := &d.Accounts[i]
		if a.Bank != bank {
			a.AccountID = hide(a.AccountID, a.Bank)
			a.SignalsFor, a.SignalsAgainst = nil, nil // they describe the account's history
		}
	}
	for i := range d.Freezes {
		d.Freezes[i].AccountID = hide(d.Freezes[i].AccountID, d.Freezes[i].Bank)
	}
	rename := strings.NewReplacer(replace...).Replace
	clean := func(text string) string {
		return rename(officerSaid.ReplaceAllStringFunc(text, func(note string) string {
			if part := officerSaid.FindStringSubmatch(note); part[2] != bank {
				return part[1] + ". Only that bank can read why"
			}
			return note
		}))
	}
	cleanAll := func(texts []string) {
		for i := range texts {
			texts[i] = clean(texts[i])
		}
	}
	for i := range d.Accounts {
		cleanAll(d.Accounts[i].SignalsFor)
		cleanAll(d.Accounts[i].SignalsAgainst)
	}

	ownCustomer := false
	for i := range d.Messages {
		m := &d.Messages[i]
		if m.Bank == bank {
			ownCustomer = true
			continue
		}
		m.CustomerName, m.Body, m.Reply = "A customer of "+m.Bank, hidden, nil
	}
	if !ownCustomer {
		d.ToCaller = hidden
	}
	for i := range d.Steps {
		s := &d.Steps[i]
		s.Summary, s.Result = clean(s.Summary), clean(s.Result)
		fromCaller := s.Kind == "MESSAGE" || s.Kind == "CALLER_UPDATE" || strings.HasPrefix(s.Summary, "The caller answered")
		if fromCaller && !ownCustomer {
			s.Result = hidden
		}
	}
	for i := range d.Decisions {
		x := &d.Decisions[i]
		x.Reason = clean(x.Reason)
		if !describesOwn(d, x, bank) {
			x.SignalsFor, x.SignalsAgainst = nil, nil
			x.Reason, _, _ = strings.Cut(x.Reason, ": ")
		}
		cleanAll(x.SignalsFor)
		cleanAll(x.SignalsAgainst)
		cleanAll(x.Evidence)
		cleanAll(x.Doubts)
	}
	lines := strings.Split(clean(d.ToBank), "\n")
	kept := lines[:0]
	for _, line := range lines {
		if strings.HasPrefix(line, "Signs ") && !(len(d.Accounts) > 0 && d.Accounts[0].Bank == bank || len(d.Accounts) == 0 && ownCustomer) {
			continue
		}
		kept = append(kept, line)
	}
	d.ToBank = strings.Join(kept, "\n")
	d.CostUSD = 0
	for i := range d.Links {
		if name := names[d.Links[i].AccountID]; name != "" {
			d.Links[i].AccountID = name
		}
	}
}

// describesOwn reports that a decision speaks about an account of this bank, or
// about its own customer when no account is on the trail.
func describesOwn(d *postgres.CaseDetail, x *postgres.DecisionRow, bank string) bool {
	if x.Choice == "FREEZE" || x.Choice == "CONFIRM" {
		for _, a := range d.Accounts {
			if a.Bank == bank && strings.Contains(x.Reason, a.AccountID) {
				return true
			}
		}
		return false
	}
	if len(d.Accounts) > 0 {
		return d.Accounts[0].Bank == bank
	}
	return true
}
