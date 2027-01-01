package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"goldenhour/internal/core/ids"
)

// Jobs of the case engine.
const (
	KindUnderstand = "understand" // read a message. Payload: MessageRef
	KindRoute      = "route"      // choose a reply or a case for it. Payload: MessageRef
	KindReply      = "reply"      // answer it without a case. Payload: MessageRef
	KindAdvance    = "advance"    // do the next steps of a case. Payload: CaseRef

	priorityRead    = 20
	priorityAdvance = 30
	priorityReply   = 50
)

// MessageRef points to a message of the job's run.
type MessageRef struct {
	MessageID string `json:"message_id"`
}

// CaseRef points to a case.
type CaseRef struct {
	CaseID int64 `json:"case_id"`
}

// Clock is a run's identity at the city, and its time.
type Clock struct {
	CityRunID        string
	Status           string
	StartsAt         *time.Time
	EndsAt           *time.Time
	SecondsPerMinute *float64
	ClockStartedAt   *time.Time
}

// RunClock returns a run's clock.
func (s *Store) RunClock(ctx context.Context, run ids.RunUID) (Clock, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT city_run_id, status, starts_at, ends_at, seconds_per_minute, clock_started_at FROM runs WHERE run_uid = $1`, run)
	if err != nil {
		return Clock{}, fmt.Errorf("read clock: %w", err)
	}
	clock, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Clock])
	if err != nil {
		return Clock{}, fmt.Errorf("read clock: %w", err)
	}
	return clock, nil
}

// Message is a customer's message with what we made of it.
type Message struct {
	MessageID    string
	Bank         string
	CustomerID   string
	CustomerName string
	Accounts     []string
	Body         string
	TransferRef  *string
	Attachments  json.RawMessage
	CityAt       *time.Time
	Claims       json.RawMessage
	Files        json.RawMessage
	Route        string
	CaseID       *int64
	InCity       bool
}

const messageColumns = `message_id, bank, customer_id, customer_name, accounts, body, transfer_ref, attachments, city_at, claims, files, route, case_id, in_city`

// Message returns one message.
func (s *Store) Message(ctx context.Context, run ids.RunUID, id string) (Message, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+messageColumns+` FROM messages WHERE run_uid = $1 AND message_id = $2`, run, id)
	if err != nil {
		return Message{}, fmt.Errorf("read message %s: %w", id, err)
	}
	m, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Message])
	if err != nil {
		return Message{}, fmt.Errorf("read message %s: %w", id, err)
	}
	return m, nil
}

// CaseMessages returns a case's messages, the first one first.
func (s *Store) CaseMessages(ctx context.Context, caseID int64) ([]Message, error) {
	return collect[Message](ctx, s, `SELECT `+messageColumns+` FROM messages WHERE case_id = $1 ORDER BY city_at, message_id`, caseID)
}

// SaveUnderstanding stores what a message and its files say, and queues its routing.
func (s *Store) SaveUnderstanding(ctx context.Context, run ids.RunUID, messageID string, claims, files any) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE messages SET claims = $3, files = $4 WHERE run_uid = $1 AND message_id = $2`,
			run, messageID, claims, files); err != nil {
			return fmt.Errorf("save claims of %s: %w", messageID, err)
		}
		return enqueue(ctx, tx, NewJob{RunUID: run, Kind: KindRoute, Group: "route:" + string(run),
			Dedupe: fmt.Sprintf("route:%s:%s", run, messageID), Payload: MessageRef{messageID}, Priority: priorityRead})
	})
}

// PlanReply records that a message needs no case, and queues its answer.
func (s *Store) PlanReply(ctx context.Context, run ids.RunUID, messageID, reason string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE messages SET route = 'REPLIED', route_reason = $3 WHERE run_uid = $1 AND message_id = $2`,
			run, messageID, reason); err != nil {
			return fmt.Errorf("plan reply to %s: %w", messageID, err)
		}
		key := fmt.Sprintf("reply:%s:%s", run, messageID)
		return enqueue(ctx, tx, NewJob{RunUID: run, Kind: KindReply, Group: key, Dedupe: key, Payload: MessageRef{messageID}, Priority: priorityReply})
	})
}

// MessageInCity records that the city knows to which case a message belongs.
func (s *Store) MessageInCity(ctx context.Context, run ids.RunUID, messageID string) error {
	return s.exec(ctx, `UPDATE messages SET in_city = true WHERE run_uid = $1 AND message_id = $2`, run, messageID)
}

// SaveReply stores the answer that a customer got.
func (s *Store) SaveReply(ctx context.Context, run ids.RunUID, messageID, text string) error {
	return s.exec(ctx, `UPDATE messages SET reply = $3 WHERE run_uid = $1 AND message_id = $2`, run, messageID, text)
}

// Case is one matter that we handle.
type Case struct {
	ID              int64
	RunUID          ids.RunUID
	CityCaseID      *string
	State           string
	Flow            string
	Matter          string
	Certainty       string
	Urgent          bool
	Unsure          bool
	Summary         string
	SourceRefs      []string
	LossAmount      int64
	FrozenAmount    int64
	CashedOutAmount int64
	Outcome         *string
	OpenedAt        *time.Time
	DuplicateOf     *int64
}

const caseColumns = `id, run_uid, city_case_id, state, flow, matter, certainty, urgent, unsure, summary, source_refs,
	loss_amount, frozen_amount, cashed_out_amount, outcome, opened_at, duplicate_of`

// CreateCase makes our record of a case, with its first message. The city's id follows.
func (s *Store) CreateCase(ctx context.Context, run ids.RunUID, m Message, flow, matter, reason string, at time.Time) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO cases (run_uid, flow, matter, victim_customer_id, opened_at, urgent) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			run, flow, matter, m.CustomerID, at, flow == "THEFT").Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE messages SET route = 'CASE', route_reason = $3, case_id = $4 WHERE run_uid = $1 AND message_id = $2`,
			run, m.MessageID, reason, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO case_banks VALUES ($1, $2, 'its customer wrote to us') ON CONFLICT DO NOTHING`, id, m.Bank); err != nil {
			return err
		}
		return enqueue(ctx, tx, advanceJob(run, id))
	})
	if err != nil {
		return 0, fmt.Errorf("create case for %s: %w", m.MessageID, err)
	}
	return id, nil
}

// JoinCase adds a message to an existing case and wakes the case.
func (s *Store) JoinCase(ctx context.Context, run ids.RunUID, m Message, caseID int64, reason string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE messages SET route = 'CASE', route_reason = $3, case_id = $4 WHERE run_uid = $1 AND message_id = $2`,
			run, m.MessageID, reason, caseID); err != nil {
			return fmt.Errorf("join case %d: %w", caseID, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO case_banks VALUES ($1, $2, 'its customer wrote to us') ON CONFLICT DO NOTHING`, caseID, m.Bank); err != nil {
			return fmt.Errorf("join case %d: %w", caseID, err)
		}
		return enqueue(ctx, tx, advanceJob(run, caseID))
	})
}

func advanceJob(run ids.RunUID, caseID int64) NewJob {
	return NewJob{RunUID: run, Kind: KindAdvance, Group: fmt.Sprintf("case:%d", caseID), Payload: CaseRef{caseID}, Priority: priorityAdvance}
}

// WakeCase queues the next step of a case after a delay. A step that is already
// waiting and due by then is enough.
func (s *Store) WakeCase(ctx context.Context, run ids.RunUID, caseID int64, delay time.Duration) error {
	j := advanceJob(run, caseID)
	payload, err := json.Marshal(j.Payload)
	if err != nil {
		return err
	}
	return s.exec(ctx, `
		INSERT INTO jobs (run_uid, kind, group_key, payload, priority, due_at)
		SELECT $1, $2, $3, $4, $5, now() + make_interval(secs => $6)
		WHERE NOT EXISTS (SELECT 1 FROM jobs WHERE group_key = $3 AND status = 'pending' AND due_at <= now() + make_interval(secs => $6))`,
		run, j.Kind, j.Group, payload, j.Priority, delay.Seconds())
}

// Case returns one case.
func (s *Store) Case(ctx context.Context, id int64) (Case, error) {
	found, err := collect[Case](ctx, s, `SELECT `+caseColumns+` FROM cases WHERE id = $1`, id)
	if err == nil && len(found) == 0 {
		err = fmt.Errorf("no case %d", id)
	}
	if err != nil {
		return Case{}, err
	}
	return found[0], nil
}

// RunCases returns every case of a run.
func (s *Store) RunCases(ctx context.Context, run ids.RunUID) ([]Case, error) {
	return collect[Case](ctx, s, `SELECT `+caseColumns+` FROM cases WHERE run_uid = $1 ORDER BY id`, run)
}

// SaveCase stores the parts of a case that its steps change.
func (s *Store) SaveCase(ctx context.Context, c Case) error {
	return s.exec(ctx, `
		UPDATE cases SET city_case_id = $2, state = $3, flow = $4, matter = $5, certainty = $6, urgent = $7, unsure = $8, summary = $9,
		       source_refs = COALESCE($10::text[], '{}'), loss_amount = $11, frozen_amount = $12, cashed_out_amount = $13, duplicate_of = $14, updated_at = now()
		WHERE id = $1`,
		c.ID, c.CityCaseID, c.State, c.Flow, c.Matter, c.Certainty, c.Urgent, c.Unsure, c.Summary, c.SourceRefs, c.LossAmount,
		c.FrozenAmount, c.CashedOutAmount, c.DuplicateOf)
}

// CloseCase records how a case ended.
func (s *Store) CloseCase(ctx context.Context, id int64, outcome, toCaller, toBank string, at time.Time) error {
	return s.exec(ctx, `
		UPDATE cases SET state = 'CLOSED', outcome = $2, message_to_caller = $3, report_to_bank = $4, closed_at = $5, updated_at = now()
		WHERE id = $1`, id, outcome, toCaller, toBank, at)
}

// Action is something we asked the city to do.
type Action struct {
	ID             int64
	Type           string
	IdempotencyKey string
	Request        json.RawMessage
	Status         string
	CityActionID   *string
	ReadyAt        *time.Time
	Result         json.RawMessage
	ErrorCode      *string
	CreatedAt      time.Time
}

// CaseActions returns a case's actions in order.
func (s *Store) CaseActions(ctx context.Context, caseID int64) ([]Action, error) {
	return collect[Action](ctx, s, `
		SELECT id, type, idempotency_key::text, request, status, city_action_id, ready_at, result, error_code, created_at
		FROM actions WHERE case_id = $1 ORDER BY id`, caseID)
}

// IntendAction saves an action before it is sent.
func (s *Store) IntendAction(ctx context.Context, run ids.RunUID, caseID int64, kind string, request any) (Action, error) {
	found, err := collect[Action](ctx, s, `
		INSERT INTO actions (run_uid, case_id, type, idempotency_key, request) VALUES ($1, $2, $3, gen_random_uuid(), $4)
		RETURNING id, type, idempotency_key::text, request, status, city_action_id, ready_at, result, error_code, created_at`,
		run, caseID, kind, request)
	if err != nil {
		return Action{}, fmt.Errorf("save intended %s: %w", kind, err)
	}
	return found[0], nil
}

// ActionSent records that the city accepted an action.
func (s *Store) ActionSent(ctx context.Context, id int64, cityActionID string, readyAt time.Time) error {
	return s.exec(ctx, `UPDATE actions SET status = 'SENT', city_action_id = $2, ready_at = $3, error_code = NULL, updated_at = now() WHERE id = $1`,
		id, cityActionID, readyAt)
}

// ActionFailed records that an action did not happen (FAILED) or that nobody knows (UNKNOWN).
func (s *Store) ActionFailed(ctx context.Context, id int64, status, code string) error {
	return s.exec(ctx, `UPDATE actions SET status = $2, error_code = $3, updated_at = now() WHERE id = $1`, id, status, code)
}

// ActionDone stores an action's result once. It reports false when it was stored before.
func (s *Store) ActionDone(ctx context.Context, id int64, status string, result json.RawMessage) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE actions SET status = $2, result = $3, updated_at = now() WHERE id = $1 AND result IS NULL`, id, status, result)
	if err != nil {
		return false, fmt.Errorf("save result of action %d: %w", id, err)
	}
	return tag.RowsAffected() == 1, nil
}

// CaseOfAction finds our case and action for the city's action id.
func (s *Store) CaseOfAction(ctx context.Context, run ids.RunUID, cityActionID string) (caseID int64, found bool, err error) {
	err = s.pool.QueryRow(ctx, `SELECT case_id FROM actions WHERE run_uid = $1 AND city_action_id = $2`, run, cityActionID).Scan(&caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return caseID, err == nil, err
}

// Freeze is a freeze that we made.
type Freeze struct {
	FreezeID  string
	CaseID    *int64
	AccountID string
	Bank      string
	Amount    int64
	Kind      string
	Status    string
	Basis     *string
	EndsAt    *time.Time
}

const freezeColumns = `freeze_id, case_id, account_id, bank, amount, kind, status, basis, ends_at`

// SaveFreeze stores a freeze as it is now.
func (s *Store) SaveFreeze(ctx context.Context, run ids.RunUID, f Freeze) error {
	return s.exec(ctx, `
		INSERT INTO freezes (run_uid, `+freezeColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (run_uid, freeze_id) DO UPDATE SET amount = excluded.amount, kind = excluded.kind, status = excluded.status,
			basis = excluded.basis, ends_at = excluded.ends_at, updated_at = now()`,
		run, f.FreezeID, f.CaseID, f.AccountID, f.Bank, f.Amount, f.Kind, f.Status, f.Basis, f.EndsAt)
}

// SetFreezeStatus changes a known freeze and returns its case.
func (s *Store) SetFreezeStatus(ctx context.Context, run ids.RunUID, freezeID, status string) (caseID *int64, err error) {
	err = s.pool.QueryRow(ctx, `
		UPDATE freezes SET status = $3, updated_at = now() WHERE run_uid = $1 AND freeze_id = $2 RETURNING case_id`, run, freezeID, status).Scan(&caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return caseID, err
}

// CaseFreezes returns a case's freezes.
func (s *Store) CaseFreezes(ctx context.Context, caseID int64) ([]Freeze, error) {
	return collect[Freeze](ctx, s, `SELECT `+freezeColumns+` FROM freezes WHERE case_id = $1 ORDER BY updated_at, freeze_id`, caseID)
}

// RunFreezes returns every freeze we made in a run.
func (s *Store) RunFreezes(ctx context.Context, run ids.RunUID) ([]Freeze, error) {
	return collect[Freeze](ctx, s, `SELECT `+freezeColumns+` FROM freezes WHERE run_uid = $1 ORDER BY freeze_id`, run)
}

// Answer is something that a caller told us after we asked.
type Answer struct {
	EvidenceID  string
	Info        string
	Body        string
	Attachments json.RawMessage
	Claims      json.RawMessage
	Files       json.RawMessage
	CityAt      *time.Time
}

const answerColumns = `evidence_id, info, body, attachments, claims, files, city_at`

// SaveAnswer stores a caller's answer once, and reports whether it was new.
func (s *Store) SaveAnswer(ctx context.Context, run ids.RunUID, caseID int64, a Answer) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO caller_answers (run_uid, case_id, evidence_id, info, body, attachments, city_at)
		VALUES ($1, $2, $3, $4, $5, COALESCE($6::jsonb, '[]'), $7) ON CONFLICT DO NOTHING`,
		run, caseID, a.EvidenceID, a.Info, a.Body, a.Attachments, a.CityAt)
	if err != nil {
		return false, fmt.Errorf("save answer %s: %w", a.EvidenceID, err)
	}
	return tag.RowsAffected() == 1, nil
}

// SaveAnswerClaims stores what an answer and its files say.
func (s *Store) SaveAnswerClaims(ctx context.Context, run ids.RunUID, evidenceID string, claims, files any) error {
	return s.exec(ctx, `UPDATE caller_answers SET claims = $3, files = $4 WHERE run_uid = $1 AND evidence_id = $2`, run, evidenceID, claims, files)
}

// CaseAnswers returns what the callers of a case told us.
func (s *Store) CaseAnswers(ctx context.Context, caseID int64) ([]Answer, error) {
	return collect[Answer](ctx, s, `SELECT `+answerColumns+` FROM caller_answers WHERE case_id = $1 ORDER BY city_at, evidence_id`, caseID)
}

// Edge is the stolen part of one payment.
type Edge struct {
	Ref                               string
	At                                time.Time
	Amount, Stolen                    int64
	Memo                              string
	FromAccount, FromBank, To, ToBank string
	Depth                             int
}

// CaseAccount is an account on the trail and our judgement of it.
type CaseAccount struct {
	AccountID      string
	Bank           string
	Depth          int
	Arrived        int64
	Remaining      int64
	Involved       bool
	Certainty      string
	SignalsFor     []string
	SignalsAgainst []string
}

// SaveTrace replaces a case's trail with the newest one.
func (s *Store) SaveTrace(ctx context.Context, run ids.RunUID, caseID int64, edges []Edge, accounts []CaseAccount) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		batch := &pgx.Batch{}
		batch.Queue(`DELETE FROM trace_edges WHERE case_id = $1`, caseID)
		batch.Queue(`DELETE FROM case_accounts WHERE case_id = $1`, caseID)
		for _, e := range edges {
			batch.Queue(`
				INSERT INTO transfers (run_uid, ref, city_at, amount, memo, from_account, from_bank, to_account, to_bank)
				VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9) ON CONFLICT DO NOTHING`,
				run, e.Ref, e.At, e.Amount, e.Memo, e.FromAccount, e.FromBank, e.To, e.ToBank)
			batch.Queue(`INSERT INTO trace_edges VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, caseID, e.Ref, e.Stolen, e.Depth)
		}
		for _, a := range accounts {
			batch.Queue(`INSERT INTO case_accounts VALUES ($1, $2, $3, $4, $5, $6, $7, $8, COALESCE($9::text[], '{}'), COALESCE($10::text[], '{}'))`,
				caseID, a.AccountID, a.Bank, a.Depth, a.Arrived, a.Remaining, a.Involved, a.Certainty, a.SignalsFor, a.SignalsAgainst)
			batch.Queue(`INSERT INTO case_banks SELECT $1, bank, 'stolen money reached an account there' FROM banks WHERE bank = $2 ON CONFLICT DO NOTHING`, caseID, a.Bank)
			if a.Involved {
				// Cases that meet at the same suspected account belong together.
				batch.Queue(`
					INSERT INTO case_links (case_a, case_b, account_id, reason)
					SELECT least($1, o.case_id), greatest($1, o.case_id), $2, 'stolen money of both cases reached this account'
					FROM case_accounts o JOIN cases c ON c.id = o.case_id
					WHERE o.account_id = $2 AND o.case_id <> $1 AND o.involved AND c.run_uid = $3 AND c.duplicate_of IS NULL
					ON CONFLICT DO NOTHING`, caseID, a.AccountID, run)
			}
		}
		return tx.SendBatch(ctx, batch).Close()
	})
	if err != nil {
		return fmt.Errorf("save trail of case %d: %w", caseID, err)
	}
	return nil
}

// OtherReports counts the other victims of a run whose money reached an account.
func (s *Store) OtherReports(ctx context.Context, run ids.RunUID, caseID int64, account string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT count(DISTINCT c.victim_customer_id) FROM case_accounts a JOIN cases c ON c.id = a.case_id
		WHERE a.account_id = $3 AND c.run_uid = $1 AND c.id <> $2 AND a.involved AND c.duplicate_of IS NULL
		  AND c.victim_customer_id IS DISTINCT FROM (SELECT victim_customer_id FROM cases WHERE id = $2)`, run, caseID, account).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count reports about %s: %w", account, err)
	}
	return n, nil
}

// Step is one line of the timeline.
type Step struct {
	CaseID    *int64
	MessageID *string
	Kind      string
	Summary   string
	Result    string
	Refs      map[string]any
	At        time.Time
}

// AddStep adds a line to the timeline.
func (s *Store) AddStep(ctx context.Context, run ids.RunUID, step Step) error {
	if step.Refs == nil {
		step.Refs = map[string]any{}
	}
	return s.exec(ctx, `
		INSERT INTO case_steps (run_uid, case_id, message_id, kind, summary, result, refs, city_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		run, step.CaseID, step.MessageID, step.Kind, step.Summary, step.Result, step.Refs, step.At)
}

// Decision is a choice with its reasons.
type Decision struct {
	CaseID              *int64
	MessageID           *string
	Choice              string
	Certainty           string
	Reason              string
	SignalsFor          []string
	SignalsAgainst      []string
	Evidence            []string
	Documents           []string
	Doubts              []string
	RejectedAlternative string
	At                  time.Time
}

// AddDecision stores a decision, unless the case's last one of this kind says the same.
func (s *Store) AddDecision(ctx context.Context, run ids.RunUID, d Decision) error {
	return s.exec(ctx, `
		INSERT INTO decisions (run_uid, case_id, message_id, choice, certainty, reason, signals_for, signals_against, evidence, documents, doubts, rejected_alternative, city_at)
		SELECT $1, $2::bigint, $3, $4::text, $5, $6::text, COALESCE($7::text[], '{}'), COALESCE($8::text[], '{}'), COALESCE($9::text[], '{}'),
		       COALESCE($10::text[], '{}'), COALESCE($11::text[], '{}'), $12, $13
		WHERE NOT EXISTS (SELECT 1 FROM decisions WHERE case_id = $2 AND choice = $4 AND reason = $6)`,
		run, d.CaseID, d.MessageID, d.Choice, d.Certainty, d.Reason, d.SignalsFor, d.SignalsAgainst, d.Evidence, d.Documents, d.Doubts, d.RejectedAlternative, d.At)
}

// ModelCall is one request to a model.
type ModelCall struct {
	CaseID                                  *int64
	MessageID                               *string
	Purpose, Model, Status                  string
	InputTokens, CachedTokens, OutputTokens int64
	CostUSD                                 float64
	Duration                                time.Duration
}

// AddModelCall stores what a model request cost.
func (s *Store) AddModelCall(ctx context.Context, run ids.RunUID, c ModelCall) error {
	return s.exec(ctx, `
		INSERT INTO llm_calls (run_uid, case_id, message_id, purpose, model, status, input_tokens, cached_tokens, output_tokens, cost_usd, duration_ms)
		VALUES (NULLIF($1, ''), $2, $3, $4, $5, $6, $7, $8, $9, $10::float8, $11)`,
		run, c.CaseID, c.MessageID, c.Purpose, c.Model, c.Status, c.InputTokens, c.CachedTokens, c.OutputTokens, c.CostUSD, c.Duration.Milliseconds())
}

// RuleChange is a bank's new document during a run.
type RuleChange struct {
	Bank        string
	WithdrawnID string
	Document    json.RawMessage
	Rules       json.RawMessage // all rules of the bank from now on, or null when none changed
}

// SaveRuleChange stores a change. A later reading of the same document replaces an earlier one.
func (s *Store) SaveRuleChange(ctx context.Context, run ids.RunUID, eventN int, c RuleChange) error {
	return s.exec(ctx, `INSERT INTO run_policy_changes VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (run_uid, event_n) DO UPDATE SET rules = EXCLUDED.rules`,
		run, eventN, c.Bank, c.WithdrawnID, c.Document, c.Rules)
}

// RuleChanges returns a run's changes in order.
func (s *Store) RuleChanges(ctx context.Context, run ids.RunUID) ([]RuleChange, error) {
	return collect[RuleChange](ctx, s, `SELECT bank, withdrawn_id, document, rules FROM run_policy_changes WHERE run_uid = $1 ORDER BY event_n`, run)
}

// ActiveNotices returns a bank's own notices as one text.
func (s *Store) ActiveNotices(ctx context.Context, bank string) (string, error) {
	var text string
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(string_agg('Notice ' || id || ', updated ' || to_char(updated_at, 'YYYY-MM-DD HH24:MI') || ': ' || title || E'\n' || body, E'\n\n' ORDER BY updated_at DESC), '')
		FROM notices WHERE bank = $1 AND removed_at IS NULL`, bank).Scan(&text)
	if err != nil {
		return "", fmt.Errorf("read notices: %w", err)
	}
	return text, nil
}

func (s *Store) exec(ctx context.Context, sql string, args ...any) error {
	if _, err := s.pool.Exec(ctx, sql, args...); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	return nil
}

func collect[T any](ctx context.Context, s *Store, sql string, args ...any) ([]T, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[T])
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	return found, nil
}
