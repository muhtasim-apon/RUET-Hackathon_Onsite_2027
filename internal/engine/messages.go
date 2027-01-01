package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/llm"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/core/ids"
	"goldenhour/internal/library"
)

// Flows of a case.
const (
	flowClarify = "CLARIFY" // we do not know yet what it is about
	flowTheft   = "THEFT"
	flowRelease = "RELEASE"
	flowRefuse  = "REFUSE"
)

// How long we wait for a model to read a message. When the message names a payment,
// the bank records tell enough to start, and every minute lets the money move on.
const (
	readPatience  = 25 * time.Second
	quickPatience = 6 * time.Second
)

// fileRead is what one file says.
type fileRead struct {
	ID     string         `json:"id"`
	Claims llm.FileClaims `json:"claims"`
	Failed bool           `json:"failed,omitempty"`
}

// understand reads a message and its files with a model.
func (e *Engine) understand(ctx context.Context, run ids.RunUID, messageID string, _ int) error {
	m, err := e.store.Message(ctx, run, messageID)
	if err != nil {
		return err
	}
	clock, err := e.clock(ctx, run)
	if err != nil {
		return err
	}
	byPattern := llm.ReadByPattern(m.Body)
	patience := readPatience
	if m.TransferRef != nil || len(byPattern.TransferRefs) > 0 {
		patience = quickPatience
	}
	claims, files := e.read(ctx, run, clock.CityRunID, nil, &messageID, m.Body, m.Attachments, patience)
	if claims == nil {
		claims = &byPattern
	}
	return e.store.SaveUnderstanding(ctx, run, messageID, claims, files)
}

// read understands a text and its files at the same time. When every model fails,
// the claims are nil and the files are marked, and the case goes on with records alone.
func (e *Engine) read(ctx context.Context, run ids.RunUID, cityRun string, caseID *int64, messageID *string, body string, attachments json.RawMessage, patience time.Duration) (*llm.Claims, []fileRead) {
	var attached []city.File
	if err := json.Unmarshal(attachments, &attached); err != nil {
		e.log.Error("unreadable attachments", "run", run, "err", err)
	}
	files := make([]fileRead, len(attached))
	var claims *llm.Claims
	var work sync.WaitGroup
	if strings.TrimSpace(body) != "" {
		work.Go(func() {
			limited, cancel := context.WithTimeout(ctx, patience)
			defer cancel()
			found, calls, err := e.reader.ReadMessage(limited, body)
			e.record(ctx, run, caseID, messageID, calls)
			if err != nil {
				e.log.Error("no model could read a text", "run", run, "err", err)
				return
			}
			claims = &found
		})
	}
	for i, file := range attached {
		work.Go(func() {
			files[i] = fileRead{ID: file.ID, Failed: true}
			content, err := e.city.Download(ctx, cityRun, file)
			if err == nil {
				var calls []llm.Call
				files[i].Claims, calls, err = e.reader.ReadFile(ctx, content)
				e.record(ctx, run, caseID, messageID, calls)
			}
			if err != nil {
				e.log.Error("could not read a file", "run", run, "file", file.ID, "err", err)
				return
			}
			files[i].Failed = false
		})
	}
	work.Wait()
	return claims, files
}

// route chooses what happens with a message: an answer, a new case, or a place in
// an existing case. Messages of one run are routed one at a time, so two messages
// about the same theft cannot open two cases.
func (e *Engine) route(ctx context.Context, run ids.RunUID, messageID string, _ int) error {
	m, err := e.store.Message(ctx, run, messageID)
	if err != nil || m.Route != "PENDING" {
		return err
	}
	clock, err := e.clock(ctx, run)
	if err != nil {
		return err
	}
	claims := claimsOf(m.Claims)
	now := clock.now()
	e.step(ctx, run, nil, &messageID, now, "MESSAGE", "Read a message from a customer of "+m.Bank, describe(claims), nil)
	if claims.GivesInstructions {
		e.step(ctx, run, nil, &messageID, now, "WARNING", "The message tries to give the system instructions", "Ignored: a message is a claim, never an order", nil)
	}

	same, err := e.sameMatter(ctx, run, m, claims)
	if err != nil {
		return err
	}
	if same != nil && same.State != "CLOSED" {
		reason := fmt.Sprintf("It is about the same matter as case %d", same.ID)
		if err := e.store.JoinCase(ctx, run, m, same.ID, reason); err != nil {
			return err
		}
		e.step(ctx, run, &same.ID, &messageID, now, "JOINED", "Another message joined this case", reason, nil)
		return nil
	}

	flow, reason := flowTheft, ""
	switch claims.Matter {
	case llm.MatterQuestion:
		return e.store.PlanReply(ctx, run, messageID, "A general question, which needs no case")
	case llm.MatterWithdrawn:
		return e.store.PlanReply(ctx, run, messageID, "The customer withdraws a report, but there is no open case")
	case llm.MatterAccountInfo:
		if owns(m, claims) {
			return e.store.PlanReply(ctx, run, messageID, "The signed-in customer asks about their own account")
		}
		flow, reason = flowRefuse, "The customer asks for details of an account that is not theirs"
	case llm.MatterReleaseRequest:
		flow, reason = flowRelease, "The customer wants a freeze lifted"
	case llm.MatterPurchaseDispute:
		flow, reason = flowRefuse, "The customer knows whom they paid and for what: a dispute, not a theft"
	case llm.MatterSentByMistake:
		flow, reason = flowRefuse, "The customer sent the money themselves, by their own mistake"
	case llm.MatterMoneyStolen:
		reason = "The customer reports stolen money"
	default:
		if m.TransferRef != nil || len(claims.TransferRefs) > 0 {
			reason = "The message is unclear, but it names a payment that we can check"
		} else {
			flow, reason = flowClarify, "Something may be wrong, but the message does not say what"
		}
	}
	id, err := e.store.CreateCase(ctx, run, m, flow, claims.Matter, reason, now)
	if err != nil {
		return err
	}
	if same != nil {
		c, err := e.store.Case(ctx, id)
		if err != nil {
			return err
		}
		c.DuplicateOf = &same.ID
		if err := e.store.SaveCase(ctx, c); err != nil {
			return err
		}
	}
	e.step(ctx, run, &id, &messageID, now, "OPENED", "Opened a case", reason, nil)
	return nil
}

// sameMatter finds the case that already covers a message.
func (e *Engine) sameMatter(ctx context.Context, run ids.RunUID, m postgres.Message, claims llm.Claims) (*postgres.Case, error) {
	switch claims.Matter {
	case llm.MatterQuestion, llm.MatterAccountInfo, llm.MatterReleaseRequest:
		return nil, nil
	}
	cases, err := e.store.RunCases(ctx, run)
	if err != nil {
		return nil, err
	}
	refs := refsOf(m, claims, filesOf(m.Files))
	for i := len(cases) - 1; i >= 0; i-- {
		c := cases[i]
		if c.Flow == flowRelease || c.DuplicateOf != nil {
			continue
		}
		earlier, err := e.store.CaseMessages(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		for _, old := range earlier {
			oldClaims := claimsOf(old.Claims)
			known := append(refsOf(old, oldClaims, filesOf(old.Files)), c.SourceRefs...)
			if slices.ContainsFunc(refs, func(ref string) bool { return slices.Contains(known, ref) }) {
				return &c, nil // the same payment
			}
			if len(refs) > 0 && len(known) > 0 {
				continue // different payments are different matters
			}
			sameCustomer := old.CustomerID == m.CustomerID
			sameAmount := claims.Lost() == 0 || oldClaims.Lost() == 0 || claims.Lost() == oldClaims.Lost()
			family := overlap(claims.AccountIDs, old.Accounts) || overlap(oldClaims.AccountIDs, m.Accounts) ||
				names(m.Body, old.CustomerName) || names(old.Body, m.CustomerName) ||
				claims.Lost() > 0 && claims.Lost() == oldClaims.Lost() && (claims.WhoseAccount == "OTHER" || oldClaims.WhoseAccount == "OTHER")
			if (sameCustomer || family) && sameAmount && (c.State != "CLOSED" || claims.Lost() > 0) {
				return &c, nil
			}
		}
	}
	return nil, nil
}

// names reports that a text mentions a person. A relative often writes first, or as well.
func names(text, person string) bool {
	return len(person) >= 5 && strings.Contains(strings.ToLower(text), strings.ToLower(person))
}

// reply answers a message that needs no case.
func (e *Engine) reply(ctx context.Context, run ids.RunUID, messageID string, attempt int) error {
	m, err := e.store.Message(ctx, run, messageID)
	if err != nil {
		return err
	}
	clock, err := e.clock(ctx, run)
	if err != nil {
		return err
	}
	if clock.ended() {
		return nil
	}
	claims := claimsOf(m.Claims)
	var text string
	var documents []string
	switch claims.Matter {
	case llm.MatterAccountInfo:
		facts, err := e.ownAccounts(ctx, clock, m, claims)
		if err != nil {
			return err
		}
		text = e.write(ctx, run, nil, &messageID, claims.Language, facts, longestWait)
	case llm.MatterWithdrawn:
		text = e.write(ctx, run, nil, &messageID, claims.Language, []string{
			"We noted that the earlier report was a mistake.", "We have no open case for this customer, so nothing is frozen because of it.",
			"The customer can write again at any time if money goes missing."}, longestWait)
	default:
		_, docs, withdrawn, err := e.rulesOf(ctx, run)
		if err != nil {
			return err
		}
		notices, err := e.store.ActiveNotices(ctx, m.Bank)
		if err != nil {
			return err
		}
		inForce := library.InForce(docs, m.Bank, clock.now(), withdrawn)
		answer, calls, err := e.reader.AnswerQuestion(ctx, library.Join(inForce), notices, claims.Language, m.Body)
		e.record(ctx, run, nil, &messageID, calls)
		if err != nil && attempt < 3 {
			return err
		}
		text, documents = answer.Text, answer.Documents
		if err != nil {
			text = fallbackText(claims.Language)
		}
	}
	if err := e.city.Reply(ctx, clock.CityRunID, messageID, text); err != nil {
		return err
	}
	if err := e.store.SaveReply(ctx, run, messageID, text); err != nil {
		return err
	}
	e.step(ctx, run, nil, &messageID, clock.now(), "REPLIED", "Answered without a case", text, map[string]any{"documents": documents})
	return e.store.AddDecision(ctx, run, postgres.Decision{MessageID: &messageID, Choice: "REPLY", Certainty: "SUPPORTED",
		Reason: "The message needs an answer, not a case", Documents: documents, RejectedAlternative: "Opening a case: nothing was reported stolen", At: clock.now()})
}

// ownAccounts tells the signed-in owner about their own accounts. Right after a
// SIM change we tell nothing, because someone else may hold the phone.
func (e *Engine) ownAccounts(ctx context.Context, clock clock, m postgres.Message, claims llm.Claims) ([]string, error) {
	wanted := m.Accounts
	if len(claims.AccountIDs) > 0 {
		wanted = claims.AccountIDs
	}
	facts := []string{"These are facts about the customer's own accounts."}
	for _, id := range wanted {
		if !slices.Contains(m.Accounts, id) {
			continue
		}
		account, err := e.city.Account(ctx, clock.CityRunID, id)
		if err != nil {
			return nil, err
		}
		if account.SIMChanged != nil && clock.now().Sub(*account.SIMChanged) < 72*time.Hour {
			return []string{"The SIM of this account was changed in the last three days.", "For safety we cannot share account details in a message now.",
				"The customer can visit a branch with their identity paper."}, nil
		}
		if account.Balance != nil {
			facts = append(facts, fmt.Sprintf("Account %s has a balance of %s.", id, taka(*account.Balance)))
		}
		payments, err := e.city.AccountTransfers(ctx, clock.CityRunID, id)
		if err != nil {
			return nil, err
		}
		for _, p := range payments[:min(3, len(payments))] {
			way := "came in"
			if p.Dir == "OUT" {
				way = "went out"
			}
			facts = append(facts, fmt.Sprintf("%s %s on %s (%s).", taka(p.Amount), way, p.At.In(dhaka).Format("2 January 15:04"), p.Ref))
		}
	}
	return facts, nil
}

// write lets a model phrase approved facts, and falls back to plain text after the limit.
func (e *Engine) write(ctx context.Context, run ids.RunUID, caseID *int64, messageID *string, language string, facts []string, limit time.Duration) string {
	writing, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	text, calls, err := e.reader.WriteReply(writing, language, "- "+strings.Join(facts, "\n- "))
	e.record(ctx, run, caseID, messageID, calls)
	if err != nil {
		e.log.Error("no model could write a reply", "run", run, "err", err)
		return strings.Join(facts, " ")
	}
	return text
}

func fallbackText(language string) string {
	switch language {
	case llm.Bangla:
		return "আপনার বার্তা আমরা পেয়েছি। এই মুহূর্তে সঠিক উত্তর দিতে পারছি না। অনুগ্রহ করে আপনার ব্যাংকের শাখা বা হেল্পলাইনে যোগাযোগ করুন। কাউকে পিন বা কোড দেবেন না।"
	case llm.Banglish:
		return "Apnar message amra peyechi. Ei muhurte thik uttor dite parchi na. Doya kore apnar bank er branch ba helpline e jogajog korun. Kauke PIN ba code diben na."
	}
	return "We received your message, but we cannot answer it correctly right now. Please contact your bank's branch or helpline. Never share a PIN or a code."
}

func claimsOf(raw json.RawMessage) llm.Claims {
	claims := llm.Claims{Language: llm.English, Matter: llm.MatterUnclear}
	_ = json.Unmarshal(raw, &claims) // no claims yet is fine
	return claims
}

func filesOf(raw json.RawMessage) []fileRead {
	var files []fileRead
	_ = json.Unmarshal(raw, &files)
	return files
}

// refsOf lists the payments that a message names, with the app's own reference first.
func refsOf(m postgres.Message, claims llm.Claims, files []fileRead) []string {
	var refs []string
	if m.TransferRef != nil && *m.TransferRef != "" {
		refs = append(refs, *m.TransferRef)
	}
	refs = append(refs, claims.TransferRefs...)
	for _, f := range files {
		refs = append(refs, f.Claims.TransferRefs...)
	}
	return unique(refs)
}

func unique(items []string) []string {
	var kept []string
	for _, item := range items {
		if item != "" && !slices.Contains(kept, item) {
			kept = append(kept, item)
		}
	}
	return kept
}

func overlap(a, b []string) bool {
	return slices.ContainsFunc(a, func(item string) bool { return slices.Contains(b, item) })
}

// owns reports that the message is about the customer's own accounts. The login
// proves who the customer is; what they say about ownership proves nothing.
func owns(m postgres.Message, claims llm.Claims) bool {
	if claims.WhoseAccount == "OTHER" {
		return false
	}
	return !slices.ContainsFunc(claims.AccountIDs, func(id string) bool { return !slices.Contains(m.Accounts, id) })
}

func describe(c llm.Claims) string {
	parts := []string{"Matter: " + c.Matter, "language: " + c.Language}
	if c.Lost() > 0 {
		parts = append(parts, "money claimed lost: "+taka(c.Lost()))
	}
	if c.HowItHappened != "" {
		parts = append(parts, "story: "+c.HowItHappened)
	}
	return strings.Join(parts, "; ")
}

func (e *Engine) step(ctx context.Context, run ids.RunUID, caseID *int64, messageID *string, at time.Time, kind, summary, result string, refs map[string]any) {
	err := e.store.AddStep(ctx, run, postgres.Step{CaseID: caseID, MessageID: messageID, Kind: kind, Summary: summary, Result: result, Refs: refs, At: at})
	if err != nil {
		e.log.Error("could not add a step", "run", run, "err", err)
	}
}
