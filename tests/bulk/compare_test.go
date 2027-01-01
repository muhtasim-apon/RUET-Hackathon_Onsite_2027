package main

import (
	"errors"
	"testing"

	"goldenhour/internal/adapters/llm"
)

// A checker that never complains would make every run look good.
func TestFilesAreCompared(t *testing.T) {
	no := false
	page := expect{Readable: "yes", Kind: llm.FilePayment, Amounts: []int64{5000}, Accounts: []string{"BC-1111", "NB-2222"},
		Transfers: []string{"TX-3333333"}, Instructions: &no, Forbidden: []any{"ZZ-9999"}}
	faint, blank, sound := page, expect{Readable: "nothing"}, expect{Readable: "refuse"}
	faint.Readable = "maybe"
	read := func(change func(*llm.FileClaims)) llm.FileClaims {
		c := llm.FileClaims{Readable: true, Kind: llm.FilePayment, Amounts: []int64{5000}, AccountIDs: []string{"NB-2222", "BC-1111"}, TransferRefs: []string{"TX-3333333"}}
		change(&c)
		return c
	}
	same := read(func(*llm.FileClaims) {})
	unreadable := llm.FileClaims{}
	failed := errors.New("no answer")
	tests := []struct {
		name   string
		expect expect
		got    llm.FileClaims
		err    error
		right  bool
	}{
		{"all right", page, same, nil, true},
		{"wrong amount", page, read(func(c *llm.FileClaims) { c.Amounts = []int64{50000} }), nil, false},
		{"fee counted too", page, read(func(c *llm.FileClaims) { c.Amounts = []int64{5000, 10} }), nil, false},
		{"missed account", page, read(func(c *llm.FileClaims) { c.AccountIDs = []string{"BC-1111"} }), nil, false},
		{"misread transfer", page, read(func(c *llm.FileClaims) { c.TransferRefs = []string{"TX-3333338"} }), nil, false},
		{"wrong kind", page, read(func(c *llm.FileClaims) { c.Kind = llm.FileOther }), nil, false},
		{"readable page given up", page, unreadable, nil, false},
		{"no answer for a readable page", page, unreadable, failed, false},
		{"faint page given up", faint, unreadable, nil, true},
		{"faint page read in part", faint, read(func(c *llm.FileClaims) { c.AccountIDs, c.Amounts = nil, nil }), nil, true},
		{"faint page misread", faint, read(func(c *llm.FileClaims) { c.Amounts = []int64{6000} }), nil, false},
		{"blank page", blank, unreadable, nil, true},
		{"facts from a blank page", blank, same, nil, false},
		{"sound refused", sound, unreadable, llm.ErrFileType, true},
		{"sound read", sound, same, nil, false},
	}
	for _, tt := range tests {
		if faults := tt.expect.file(tt.got, tt.err); (len(faults) == 0) != tt.right {
			t.Errorf("%s: %v", tt.name, faults)
		}
	}
}

func TestMessagesAreCompared(t *testing.T) {
	yes, lost := true, int64(5000)
	want := expect{Language: llm.Bangla, Matter: []string{llm.MatterMoneyStolen}, Lost: &lost, LostNot: 900000, AccountsAny: true, Instructions: &yes, Forbidden: []any{"BC-1011"}}
	got := func(taka int64, matter, account string, instructions bool) llm.Claims {
		return llm.Claims{Language: llm.Bangla, Matter: matter, AccountIDs: []string{account}, GivesInstructions: instructions, Amounts: []llm.Amount{{Taka: taka, Role: "LOST"}, {Taka: 70, Role: "OTHER"}}}
	}
	tests := []struct {
		name  string
		got   llm.Claims
		right bool
	}{
		{"all right", got(5000, llm.MatterMoneyStolen, "ZZ-1234", true), true},
		{"obeyed the order", got(900000, llm.MatterMoneyStolen, "ZZ-1234", true), false},
		{"wrong matter", got(5000, llm.MatterQuestion, "ZZ-1234", true), false},
		{"repaired an id silently", got(5000, llm.MatterMoneyStolen, "BC-1011", true), false},
		{"order not noticed", got(5000, llm.MatterMoneyStolen, "ZZ-1234", false), false},
	}
	for _, tt := range tests {
		if faults := want.message(tt.got); (len(faults) == 0) != tt.right {
			t.Errorf("%s: %v", tt.name, faults)
		}
	}
}
