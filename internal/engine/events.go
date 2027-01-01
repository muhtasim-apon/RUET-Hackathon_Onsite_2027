package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/core/ids"
	"goldenhour/internal/core/policy"
	"goldenhour/internal/library"
	"goldenhour/internal/worker"
)

// CaseEvent handles the events that belong to cases. It reports false for others.
func (e *Engine) CaseEvent(ctx context.Context, run ids.RunUID, n int, kind string, payload json.RawMessage) (bool, error) {
	var ev struct {
		At          time.Time       `json:"at"`
		ActionID    string          `json:"action_id"`
		Result      city.Result     `json:"result"`
		MessageID   string          `json:"message_id"`
		Info        string          `json:"info"`
		EvidenceID  string          `json:"evidence_id"`
		Text        string          `json:"text"`
		Attachments []city.File     `json:"attachments"`
		FreezeID    string          `json:"freeze_id"`
		AccountID   string          `json:"account_id"`
		Bank        string          `json:"bank"`
		Withdrawn   string          `json:"withdrawn"`
		Document    city.Document   `json:"document"`
		UnderReview []string        `json:"freezes_under_review"`
		Transfer    json.RawMessage `json:"transfer"`
	}
	switch kind {
	case "ACTION_RESULT", "CALLER_UPDATE", "TRANSFER_SEEN", "FREEZE_LAPSED", "RULE_CHANGE", "RUN_ENDED":
	default:
		return false, nil
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return true, worker.Permanent(fmt.Errorf("decode %s: %w", kind, err))
	}
	switch kind {
	case "ACTION_RESULT":
		return true, e.actionResult(ctx, run, ev.ActionID, ev.Result, ev.At)

	case "CALLER_UPDATE":
		m, err := e.store.Message(ctx, run, ev.MessageID)
		if err != nil || m.CaseID == nil {
			return true, err
		}
		if err := e.saveAnswer(ctx, run, *m.CaseID, ev.Info, ev.EvidenceID, ev.Text, ev.Attachments, ev.At); err != nil {
			return true, err
		}
		e.step(ctx, run, m.CaseID, nil, ev.At, "CALLER_UPDATE", "The caller sent more about "+ev.Info, ev.Text, nil)
		return true, e.store.WakeCase(ctx, run, *m.CaseID, 0)

	case "TRANSFER_SEEN":
		caseID, found, err := e.store.CaseOfAction(ctx, run, ev.ActionID)
		if err != nil || !found {
			return true, err
		}
		e.step(ctx, run, &caseID, nil, ev.At, "TRANSFER_SEEN", "Money moved on "+ev.AccountID, "", map[string]any{"transfer": ev.Transfer})
		return true, e.store.WakeCase(ctx, run, caseID, 0)

	case "FREEZE_LAPSED":
		caseID, err := e.store.SetFreezeStatus(ctx, run, ev.FreezeID, "LAPSED")
		if err != nil || caseID == nil {
			return true, err
		}
		e.step(ctx, run, caseID, nil, ev.At, "FREEZE_LAPSED", "A temporary freeze ended: "+ev.FreezeID, "The money can move again", nil)
		return true, e.store.WakeCase(ctx, run, *caseID, 0)

	case "RULE_CHANGE":
		return true, e.ruleChange(ctx, run, n, ev.At, ev.Bank, ev.Withdrawn, ev.Document, ev.UnderReview)
	}
	// RUN_ENDED: let every open case write its last record.
	cases, err := e.store.RunCases(ctx, run)
	if err != nil {
		return false, err
	}
	for _, c := range cases {
		if c.State != "CLOSED" {
			if err := e.store.WakeCase(ctx, run, c.ID, 0); err != nil {
				return false, err
			}
		}
	}
	return false, nil // the run itself is finished elsewhere
}

func (e *Engine) actionResult(ctx context.Context, run ids.RunUID, cityActionID string, res city.Result, at time.Time) error {
	caseID, found, err := e.store.CaseOfAction(ctx, run, cityActionID)
	if err != nil {
		return err
	}
	if !found {
		// Its 202 answer may not be saved yet. If that answer was lost, the case finds the action itself.
		return fmt.Errorf("action %s is not known yet", cityActionID)
	}
	actions, err := e.store.CaseActions(ctx, caseID)
	if err != nil {
		return err
	}
	for _, a := range actions {
		if a.CityActionID != nil && *a.CityActionID == cityActionID {
			if err := e.applyResult(ctx, run, caseID, decodeAction(a), res, at); err != nil {
				return err
			}
		}
	}
	return e.store.WakeCase(ctx, run, caseID, 0)
}

// ruleChange replaces a bank's rules for this run, and wakes the cases that use them.
func (e *Engine) ruleChange(ctx context.Context, run ids.RunUID, n int, at time.Time, bank, withdrawn string, doc city.Document, underReview []string) error {
	rules, _, gone, err := e.rulesOf(ctx, run)
	if err != nil {
		return err
	}
	// No model could read the document before: the old rules are in use under its name.
	again := slices.Contains(gone, withdrawn)
	var present []policy.Rule
	touched := len(underReview) > 0
	for _, r := range rules {
		if r.Bank == bank {
			present = append(present, r)
			touched = touched || r.Doc == withdrawn || r.NightDoc == withdrawn || again && (r.Doc == doc.ID || r.NightDoc == doc.ID)
		}
	}
	text, pdf := "", []byte(nil)
	if doc.Body != nil {
		text = *doc.Body
	} else if doc.Attachment != nil {
		cityRun, err := e.store.CityRunID(ctx, run)
		if err != nil {
			return err
		}
		if pdf, err = e.city.Download(ctx, cityRun, *doc.Attachment); err != nil {
			return err
		}
	}

	var fresh any
	var unread error
	note := "It does not change how freezes work"
	if touched {
		raw, err := json.Marshal(present)
		if err != nil {
			return err
		}
		revised, calls, err := e.reader.ReviseRules(ctx, bank, string(raw), withdrawn, doc.ID, doc.Effective, text, pdf)
		e.record(ctx, run, nil, nil, calls)
		note = "The new rule is in use for this run"
		if err != nil {
			e.log.Error("no model could read a rule change", "run", run, "bank", bank, "err", err)
			if again {
				return err // the job tries once more
			}
			unread = err
			revised = renamed(present, withdrawn, doc.ID)
			note = "No model could read it, so for now we keep the old limits under the new document's name, and try again"
		}
		for i := range revised {
			if len(revised[i].Ordinary) == 0 { // a change of procedure leaves these alone
				revised[i].Ordinary = ordinaryOf(present)
			}
		}
		fresh = revised
	}
	replaces := withdrawn
	saved := library.Document{ID: doc.ID, Issuer: doc.Issuer, Title: doc.Title, Issued: doc.Issued, Effective: doc.Effective, Replaces: replaces, Text: text}
	rawDoc, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	rawRules, err := json.Marshal(fresh)
	if err != nil {
		return err
	}
	if err := e.store.SaveRuleChange(ctx, run, n, postgres.RuleChange{Bank: bank, WithdrawnID: withdrawn, Document: rawDoc, Rules: rawRules}); err != nil {
		return err
	}
	if again { // the freezes are marked already, and may be confirmed by now
		underReview = nil
	}
	for _, id := range underReview {
		if _, err := e.store.SetFreezeStatus(ctx, run, id, "UNDER_REVIEW"); err != nil {
			return err
		}
	}
	cases, err := e.store.RunCases(ctx, run)
	if err != nil {
		return err
	}
	for _, c := range cases {
		if c.State == "CLOSED" {
			continue
		}
		e.step(ctx, run, &c.ID, nil, at, "RULE_CHANGE", fmt.Sprintf("%s replaced %s with %s", bank, withdrawn, doc.ID), note, map[string]any{"freezes_under_review": underReview})
		if err := e.store.WakeCase(ctx, run, c.ID, 0); err != nil {
			return err
		}
	}
	return unread // so that the job runs again
}

// renamed keeps rules as they are, under the id of the document that replaces theirs.
func renamed(rules []policy.Rule, from, to string) []policy.Rule {
	out := slices.Clone(rules)
	for i := range out {
		if out[i].Doc == from {
			out[i].Doc = to
		}
		if out[i].NightDoc == from {
			out[i].NightDoc = to
		}
	}
	return out
}

func ordinaryOf(rules []policy.Rule) map[string]policy.Range {
	for _, r := range rules {
		if len(r.Ordinary) > 0 {
			return r.Ordinary
		}
	}
	return nil
}
