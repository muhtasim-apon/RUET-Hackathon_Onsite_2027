package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// User is someone who can sign in to the portal. Bank is empty for our admin.
type User struct {
	ID           int64  `json:"id"`
	Email        string `json:"email"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
	Bank         string `json:"bank"`
	Status       string `json:"status"`
	BankStatus   string `json:"bank_status"`
	BankName     string `json:"bank_name"`
}

const userQuery = `SELECT u.id, u.email, u.password_hash, u.role, COALESCE(u.bank, '') AS bank, u.status,
	COALESCE(b.status, '') AS bank_status, COALESCE(b.name, '') AS bank_name FROM users u LEFT JOIN banks b ON b.bank = u.bank `

// ErrEmailTaken means that the email already has an account.
var ErrEmailTaken = errors.New("email taken")

// SaveAdmin creates our admin, or changes the password to the configured one.
func (s *Store) SaveAdmin(ctx context.Context, email, passwordHash string) error {
	return s.exec(ctx, `INSERT INTO users (email, password_hash, role, status) VALUES ($1, $2, 'ADMIN', 'APPROVED')
		ON CONFLICT (email) DO UPDATE SET password_hash = excluded.password_hash WHERE users.role = 'ADMIN'`, email, passwordHash)
}

// SignUp creates a bank officer who waits for approval.
func (s *Store) SignUp(ctx context.Context, email, passwordHash, bank string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO users (email, password_hash, role, bank) VALUES ($1, $2, 'OFFICER', $3) ON CONFLICT DO NOTHING`, email, passwordHash, bank)
		if err != nil {
			return fmt.Errorf("sign up: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrEmailTaken
		}
		_, err = tx.Exec(ctx, `UPDATE banks SET status = 'PENDING' WHERE bank = $1 AND status = 'NONE'`, bank)
		return err
	})
}

// UserByEmail finds a user, or returns nil.
func (s *Store) UserByEmail(ctx context.Context, email string) (*User, error) {
	return first(collect[User](ctx, s, userQuery+`WHERE u.email = $1`, email))
}

// UserBySession finds the signed-in user with their present status, or returns nil.
func (s *Store) UserBySession(ctx context.Context, tokenHash string) (*User, error) {
	return first(collect[User](ctx, s, userQuery+`JOIN sessions s ON s.user_id = u.id WHERE s.token_hash = $1 AND s.expires_at > now()`, tokenHash))
}

func first[T any](items []T, err error) (*T, error) {
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}

// StartSession signs a user in.
func (s *Store) StartSession(ctx context.Context, tokenHash string, userID int64, expires time.Time) error {
	return s.exec(ctx, `INSERT INTO sessions VALUES ($1, $2, $3)`, tokenHash, userID, expires)
}

// EndSession signs a user out.
func (s *Store) EndSession(ctx context.Context, tokenHash string) error {
	return s.exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
}

// SetUserStatus approves or suspends an officer. The first approval of a bank's officer approves the bank.
func (s *Store) SetUserStatus(ctx context.Context, id int64, status string) error {
	return s.exec(ctx, `
		WITH changed AS (UPDATE users SET status = $2 WHERE id = $1 AND role = 'OFFICER' RETURNING bank)
		UPDATE banks SET status = 'APPROVED' WHERE $2 = 'APPROVED' AND status = 'PENDING' AND bank IN (SELECT bank FROM changed)`, id, status)
}

// SetBankStatus approves or suspends a bank. Approval also lets its waiting officers in.
func (s *Store) SetBankStatus(ctx context.Context, bank, status string) error {
	return s.exec(ctx, `
		WITH changed AS (UPDATE banks SET status = $2 WHERE bank = $1 AND status <> 'NONE' RETURNING bank)
		UPDATE users SET status = 'APPROVED' WHERE $2 = 'APPROVED' AND status = 'PENDING' AND bank IN (SELECT bank FROM changed)`, bank, status)
}

// CaseRow is a line of the case list.
type CaseRow struct {
	ID         int64      `json:"id"`
	Run        string     `json:"run"`
	CityCaseID *string    `json:"city_case_id"`
	State      string     `json:"state"`
	Flow       string     `json:"flow"`
	Matter     string     `json:"matter"`
	Certainty  string     `json:"certainty"`
	Urgent     bool       `json:"urgent"` // money is loose, or a freeze can still end
	Unsure     bool       `json:"unsure"`
	Loss       int64      `json:"loss"`
	Frozen     int64      `json:"frozen"`
	CashedOut  int64      `json:"cashed_out"`
	Outcome    *string    `json:"outcome"`
	OpenedAt   *time.Time `json:"opened_at"`
	ClosedAt   *time.Time `json:"closed_at"`
	Banks      []string   `json:"banks"`
	CostUSD    float64    `json:"cost_usd"`
	Live       bool       `json:"live"` // its run is still going
}

const caseRowQuery = `
	SELECT c.id, r.city_run_id AS run, c.city_case_id, c.state, c.flow, c.matter, c.certainty,
	       c.state <> 'CLOSED' AND c.flow = 'THEFT' AND (c.loss_amount = 0 OR c.frozen_amount + c.cashed_out_amount < c.loss_amount OR EXISTS (
	           SELECT 1 FROM freezes f WHERE f.case_id = c.id AND (f.status = 'UNDER_REVIEW' OR f.status = 'ACTIVE' AND f.kind = 'TEMPORARY'))) AS urgent,
	       c.unsure, c.loss_amount AS loss, c.frozen_amount AS frozen, c.cashed_out_amount AS cashed_out, c.outcome, c.opened_at, c.closed_at,
	       ARRAY(SELECT bank FROM case_banks WHERE case_id = c.id ORDER BY bank) AS banks,
	       (SELECT COALESCE(sum(l.cost_usd), 0)::float8 FROM llm_calls l WHERE l.case_id = c.id
	           OR l.run_uid = c.run_uid AND l.message_id IN (SELECT message_id FROM messages WHERE case_id = c.id)) AS cost_usd,
	       r.status IN ('JOINING', 'RUNNING') AS live
	FROM cases c JOIN runs r USING (run_uid) `

// Cases lists cases, the ones that need attention first. Every bank sees only its
// own cases; an empty bank means our admin.
func (s *Store) Cases(ctx context.Context, bank string) ([]CaseRow, error) {
	return collect[CaseRow](ctx, s, caseRowQuery+`
		WHERE $1 = '' OR EXISTS (SELECT 1 FROM case_banks b WHERE b.case_id = c.id AND b.bank = $1)
		ORDER BY (c.state <> 'CLOSED' AND r.status = 'RUNNING') DESC, urgent DESC, c.id DESC LIMIT 300`, bank)
}

// StepRow is a line of the timeline.
type StepRow struct {
	Kind    string     `json:"kind"`
	Summary string     `json:"summary"`
	Result  string     `json:"result"`
	CityAt  *time.Time `json:"at"`
}

// DecisionRow is a decision with its reasons.
type DecisionRow struct {
	ID                  int64      `json:"id"`
	Choice              string     `json:"choice"`
	Certainty           string     `json:"certainty"`
	Reason              string     `json:"reason"`
	SignalsFor          []string   `json:"signals_for"`
	SignalsAgainst      []string   `json:"signals_against"`
	Evidence            []string   `json:"evidence"`
	Documents           []string   `json:"documents"`
	Doubts              []string   `json:"doubts"`
	RejectedAlternative string     `json:"rejected_alternative"`
	CityAt              *time.Time `json:"at"`
	Correction          *string    `json:"correction"` // an officer says that it was wrong
}

// MessageRow is a customer's message.
type MessageRow struct {
	MessageID    string     `json:"message_id"`
	Run          string     `json:"run"`
	Bank         string     `json:"bank"`
	CustomerName string     `json:"customer"`
	Body         string     `json:"body"`
	RouteReason  *string    `json:"route_reason"`
	Reply        *string    `json:"reply"`
	CityAt       *time.Time `json:"at"`
}

// EdgeRow is an arrow of the money map.
type EdgeRow struct {
	Ref         string    `json:"ref"`
	CityAt      time.Time `json:"at"`
	Amount      int64     `json:"amount"`
	Stolen      int64     `json:"stolen"`
	FromAccount string    `json:"from"`
	FromBank    string    `json:"from_bank"`
	ToAccount   string    `json:"to"`
	ToBank      string    `json:"to_bank"`
	Depth       int       `json:"depth"`
}

// AccountRow is a box of the money map.
type AccountRow struct {
	AccountID      string   `json:"account_id"`
	Bank           string   `json:"bank"`
	Depth          int      `json:"depth"`
	Arrived        int64    `json:"arrived"`
	Remaining      int64    `json:"remaining"`
	Involved       bool     `json:"involved"`
	Certainty      string   `json:"certainty"`
	SignalsFor     []string `json:"signals_for"`
	SignalsAgainst []string `json:"signals_against"`
}

// FreezeRow is a freeze.
type FreezeRow struct {
	FreezeID  string     `json:"freeze_id"`
	AccountID string     `json:"account_id"`
	Bank      string     `json:"bank"`
	Amount    int64      `json:"amount"`
	Kind      string     `json:"kind"`
	Status    string     `json:"status"`
	Basis     *string    `json:"basis"`
	EndsAt    *time.Time `json:"ends_at"`
}

// LinkRow is another case whose money reached the same account.
type LinkRow struct {
	CaseID    int64  `json:"case_id"`
	AccountID string `json:"account_id"`
	Reason    string `json:"reason"`
}

// CaseDetail is everything on record about a case.
type CaseDetail struct {
	CaseRow
	ToCaller  string        `json:"to_caller"`
	ToBank    string        `json:"to_bank"`
	Messages  []MessageRow  `json:"messages"`
	Steps     []StepRow     `json:"steps"`
	Decisions []DecisionRow `json:"decisions"`
	Edges     []EdgeRow     `json:"edges"`
	Accounts  []AccountRow  `json:"accounts"`
	Freezes   []FreezeRow   `json:"freezes"`
	Links     []LinkRow     `json:"links"`
}

// CaseDetail returns a case, or nil when the bank has nothing to do with it.
func (s *Store) CaseDetail(ctx context.Context, id int64, bank string) (*CaseDetail, error) {
	row, err := first(collect[CaseRow](ctx, s, caseRowQuery+`
		WHERE c.id = $1 AND ($2 = '' OR EXISTS (SELECT 1 FROM case_banks b WHERE b.case_id = c.id AND b.bank = $2))`, id, bank))
	if err != nil || row == nil {
		return nil, err
	}
	d := &CaseDetail{CaseRow: *row}
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(message_to_caller, ''), COALESCE(report_to_bank, '') FROM cases WHERE id = $1`, id).Scan(&d.ToCaller, &d.ToBank); err != nil {
		return nil, err
	}
	var problems [7]error
	d.Messages, problems[0] = collect[MessageRow](ctx, s, messageRowQuery+`WHERE m.case_id = $1 ORDER BY m.city_at`, id)
	d.Steps, problems[1] = collect[StepRow](ctx, s, `
		SELECT kind, summary, result, city_at FROM case_steps s
		WHERE case_id = $1 OR case_id IS NULL AND (run_uid, message_id) IN (SELECT run_uid, message_id FROM messages WHERE case_id = $1) ORDER BY id`, id)
	d.Decisions, problems[2] = collect[DecisionRow](ctx, s, `
		SELECT id, choice, certainty, reason, signals_for, signals_against, evidence, documents, doubts, rejected_alternative, city_at,
		       (SELECT k.reason FROM corrections k WHERE k.decision_id = d.id AND ($2 = '' OR k.bank = $2) ORDER BY k.id DESC LIMIT 1) AS correction
		FROM decisions d WHERE case_id = $1 ORDER BY id`, id, bank)
	d.Edges, problems[3] = collect[EdgeRow](ctx, s, `
		SELECT t.ref, t.city_at, t.amount, e.stolen_amount AS stolen, COALESCE(t.from_account, '') AS from_account, t.from_bank,
		       COALESCE(t.to_account, '') AS to_account, t.to_bank, e.depth
		FROM trace_edges e JOIN cases c ON c.id = e.case_id JOIN transfers t ON t.run_uid = c.run_uid AND t.ref = e.transfer_ref
		WHERE e.case_id = $1 ORDER BY t.city_at, e.depth`, id)
	d.Accounts, problems[4] = collect[AccountRow](ctx, s, `
		SELECT account_id, bank, depth, arrived, remaining, involved, certainty, signals_for, signals_against
		FROM case_accounts WHERE case_id = $1 ORDER BY depth, account_id`, id)
	d.Freezes, problems[5] = collect[FreezeRow](ctx, s, `
		SELECT freeze_id, account_id, bank, amount, kind, status, basis, ends_at FROM freezes WHERE case_id = $1 ORDER BY updated_at`, id)
	d.Links, problems[6] = collect[LinkRow](ctx, s, `
		SELECT CASE WHEN case_a = $1 THEN case_b ELSE case_a END AS case_id, account_id, reason FROM case_links l
		WHERE (case_a = $1 OR case_b = $1)
		  AND ($2 = '' OR EXISTS (SELECT 1 FROM case_banks b WHERE b.bank = $2 AND b.case_id = CASE WHEN case_a = $1 THEN case_b ELSE case_a END))`, id, bank)
	return d, errors.Join(problems[:]...)
}

const messageRowQuery = `SELECT m.message_id, r.city_run_id AS run, m.bank, m.customer_name, m.body, m.route_reason, m.reply, m.city_at
	FROM messages m JOIN runs r USING (run_uid) `

// Replies lists the messages that were answered without a case.
func (s *Store) Replies(ctx context.Context, bank string) ([]MessageRow, error) {
	return collect[MessageRow](ctx, s, messageRowQuery+`WHERE m.route = 'REPLIED' AND ($1 = '' OR m.bank = $1) ORDER BY r.created_at DESC, m.city_at DESC LIMIT 200`, bank)
}

// Notice is a bank's own notice to its customers.
type Notice struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Notices lists a bank's present notices.
func (s *Store) Notices(ctx context.Context, bank string) ([]Notice, error) {
	return collect[Notice](ctx, s, `SELECT id, title, body, updated_at FROM notices WHERE bank = $1 AND removed_at IS NULL ORDER BY updated_at DESC`, bank)
}

// SaveNotice adds a notice, or replaces the text of one of the bank's own. It reports false when there is none to replace.
func (s *Store) SaveNotice(ctx context.Context, u User, id int64, title, body string) (bool, error) {
	if id == 0 {
		return true, s.exec(ctx, `INSERT INTO notices (bank, title, body, created_by) VALUES ($1, $2, $3, $4)`, u.Bank, title, body, u.ID)
	}
	tag, err := s.pool.Exec(ctx, `UPDATE notices SET title = $3, body = $4, updated_at = now() WHERE id = $1 AND bank = $2 AND removed_at IS NULL`, id, u.Bank, title, body)
	return tag.RowsAffected() == 1, err
}

// RemoveNotice takes one of the bank's own notices down.
func (s *Store) RemoveNotice(ctx context.Context, u User, id int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE notices SET removed_at = now() WHERE id = $1 AND bank = $2 AND removed_at IS NULL`, id, u.Bank)
	return tag.RowsAffected() == 1, err
}

// Correct records that an officer finds a decision wrong, with what we need to find
// similar decisions later: the accounts it was about, the matter and the kinds of
// signs. It reports false when the case does not concern the officer's bank.
func (s *Store) Correct(ctx context.Context, u User, decisionID int64, reason string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		WITH trail AS (
			SELECT a.account_id, position(a.account_id IN d.reason) > 0 AS named
			FROM case_accounts a JOIN decisions d ON d.case_id = a.case_id WHERE d.id = $1)
		INSERT INTO corrections (decision_id, bank, user_id, reason, pattern)
		SELECT d.id, $2, $3, $4, jsonb_build_object('choice', d.choice, 'matter', c.matter, 'signs', `+kindsOf(`d.signals_for`)+`,
		       'accounts', (SELECT COALESCE(jsonb_agg(account_id), '[]') FROM trail WHERE named OR NOT EXISTS (SELECT 1 FROM trail WHERE named)))
		FROM decisions d JOIN cases c ON c.id = d.case_id JOIN case_banks b ON b.case_id = d.case_id AND b.bank = $2
		WHERE d.id = $1`, decisionID, u.Bank, u.ID, reason)
	return tag.RowsAffected() == 1, err
}

// kindsOf turns signs into their kinds: the same words, whatever the amounts are.
func kindsOf(signs string) string {
	return `(SELECT COALESCE(jsonb_agg(DISTINCT regexp_replace(s, '[0-9]+', '#', 'g')), '[]')
		FROM unnest(` + signs + `) s WHERE s NOT LIKE 'an officer of %')`
}

// Correction is what an officer taught us about a decision.
type Correction struct {
	ID     int64
	Bank   string
	Reason string
	Choice string
}

// CorrectionsFor returns officers' corrections of decisions about an account.
func (s *Store) CorrectionsFor(ctx context.Context, account string) ([]Correction, error) {
	return collect[Correction](ctx, s, `
		SELECT id, bank, reason, pattern->>'choice' AS choice FROM corrections
		WHERE pattern->'accounts' ? $1 ORDER BY id DESC LIMIT 3`, account)
}

// SimilarCorrections returns corrections of the same choice in other cases about the
// same matter that share at least half of the kinds of signs, made by officers of a bank in this case.
func (s *Store) SimilarCorrections(ctx context.Context, caseID int64, choice, matter string, signs []string) ([]Correction, error) {
	return collect[Correction](ctx, s, `
		WITH now AS (SELECT `+kindsOf(`$4::text[]`)+` AS signs)
		SELECT k.id, k.bank, k.reason, k.pattern->>'choice' AS choice
		FROM now, corrections k JOIN decisions d ON d.id = k.decision_id
		WHERE d.case_id <> $1 AND k.pattern->>'choice' = $2 AND k.pattern->>'matter' = $3
		  AND 2 * (SELECT count(*) FROM jsonb_array_elements_text(k.pattern->'signs') s WHERE now.signs ? s)
		      >= greatest(jsonb_array_length(k.pattern->'signs'), jsonb_array_length(now.signs))
		  AND k.bank IN (SELECT bank FROM case_banks WHERE case_id = $1) ORDER BY k.id DESC LIMIT 2`, caseID, choice, matter, signs)
}

// BankRow is a bank on the admin page.
type BankRow struct {
	Bank      string `json:"bank"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Connected bool   `json:"connected"` // in the newest run
	Cases     int    `json:"cases"`
	Open      int    `json:"open"`
	Frozen    int64  `json:"frozen"`
}

// RunRow is a run on the admin page.
type RunRow struct {
	RunUID    string     `json:"-"`
	Run       string     `json:"run"`
	Env       string     `json:"env"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	StartsAt  *time.Time `json:"starts_at"`
	Banks     []string   `json:"banks"`
	Messages  int        `json:"messages"`
	Cases     int        `json:"cases"`
	Loss      int64      `json:"loss"`
	Frozen    int64      `json:"frozen"`
	CostUSD   float64    `json:"cost_usd"`
}

// ModelRow is what one model cost.
type ModelRow struct {
	Model   string  `json:"model"`
	Purpose string  `json:"purpose"`
	Calls   int     `json:"calls"`
	Failed  int     `json:"failed"`
	Tokens  int64   `json:"tokens"`
	AvgMS   int     `json:"avg_ms"`
	CostUSD float64 `json:"cost_usd"`
}

// FailureRow is something that went wrong, and how it stands.
type FailureRow struct {
	At     time.Time `json:"at"`
	Run    string    `json:"run"`
	What   string    `json:"what"`
	Detail string    `json:"detail"`
	State  string    `json:"state"`
}

// Overview is the admin page.
type Overview struct {
	Banks    []BankRow    `json:"banks"`
	Users    []User       `json:"users"`
	Runs     []RunRow     `json:"runs"`
	Models   []ModelRow   `json:"models"`
	Failures []FailureRow `json:"failures"`
}

// Overview returns what our admin sees.
func (s *Store) Overview(ctx context.Context) (Overview, error) {
	var o Overview
	var problems [5]error
	o.Banks, problems[0] = collect[BankRow](ctx, s, `
		SELECT b.bank, b.name, b.status,
		       EXISTS (SELECT 1 FROM run_banks rb WHERE rb.bank = b.bank AND rb.connected_at IS NOT NULL
		               AND rb.run_uid = (SELECT run_uid FROM runs ORDER BY created_at DESC LIMIT 1)) AS connected,
		       (SELECT count(*)::int FROM case_banks cb WHERE cb.bank = b.bank) AS cases,
		       (SELECT count(*)::int FROM case_banks cb JOIN cases c ON c.id = cb.case_id WHERE cb.bank = b.bank AND c.state <> 'CLOSED') AS open,
		       (SELECT COALESCE(sum(amount), 0)::bigint FROM freezes f WHERE f.bank = b.bank AND f.kind = 'PERMANENT' AND f.status = 'ACTIVE') AS frozen
		FROM banks b ORDER BY b.bank`)
	o.Users, problems[1] = collect[User](ctx, s, userQuery+`WHERE u.role = 'OFFICER' ORDER BY u.status = 'PENDING' DESC, u.id DESC`)
	o.Runs, problems[2] = collect[RunRow](ctx, s, `
		SELECT r.run_uid, r.city_run_id AS run, r.env, r.status, r.created_at, r.starts_at,
		       ARRAY(SELECT bank FROM run_banks b WHERE b.run_uid = r.run_uid AND connected_at IS NOT NULL ORDER BY bank) AS banks,
		       (SELECT count(*)::int FROM messages m WHERE m.run_uid = r.run_uid) AS messages,
		       (SELECT count(*)::int FROM cases c WHERE c.run_uid = r.run_uid) AS cases,
		       (SELECT COALESCE(sum(loss_amount), 0)::bigint FROM cases c WHERE c.run_uid = r.run_uid) AS loss,
		       (SELECT COALESCE(sum(frozen_amount), 0)::bigint FROM cases c WHERE c.run_uid = r.run_uid) AS frozen,
		       (SELECT COALESCE(sum(cost_usd), 0)::float8 FROM llm_calls l WHERE l.run_uid = r.run_uid) AS cost_usd
		FROM runs r ORDER BY r.created_at DESC LIMIT 30`)
	o.Models, problems[3] = collect[ModelRow](ctx, s, `
		SELECT model, purpose, count(*)::int AS calls, (count(*) FILTER (WHERE status = 'FAILED'))::int AS failed,
		       sum(input_tokens + cached_tokens + output_tokens)::bigint AS tokens,
		       COALESCE(avg(duration_ms) FILTER (WHERE status = 'OK'), 0)::int AS avg_ms, sum(cost_usd)::float8 AS cost_usd
		FROM llm_calls GROUP BY model, purpose ORDER BY cost_usd DESC`)
	o.Failures, problems[4] = collect[FailureRow](ctx, s, `
		SELECT * FROM (
			SELECT COALESCE(j.finished_at, j.due_at) AS at, COALESCE(r.city_run_id, '') AS run, 'Job ' || j.kind AS what, j.last_error AS detail,
			       CASE j.status WHEN 'parked' THEN 'Gave up' WHEN 'done' THEN 'Solved' ELSE 'Trying again' END AS state
			FROM jobs j LEFT JOIN runs r USING (run_uid) WHERE j.last_error IS NOT NULL
			UNION ALL
			SELECT a.updated_at, r.city_run_id, 'Action ' || a.type, COALESCE(a.error_code, a.result->>'reason', ''),
			       CASE a.status WHEN 'UNKNOWN' THEN 'Checking' ELSE 'Refused' END
			FROM actions a JOIN runs r USING (run_uid) WHERE a.status IN ('UNKNOWN', 'FAILED', 'REJECTED')
			UNION ALL
			SELECT l.created_at, r.city_run_id, 'Model ' || l.model, l.purpose, 'Another model was asked'
			FROM llm_calls l JOIN runs r USING (run_uid) WHERE l.status = 'FAILED') f
		ORDER BY at DESC LIMIT 60`)
	return o, errors.Join(problems[:]...)
}

// DocumentsOfRuns returns the documents that arrived during runs, for the library page.
func (s *Store) DocumentsOfRuns(ctx context.Context, bank string) ([]json.RawMessage, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT ON (document->>'id') document FROM run_policy_changes WHERE $1 = '' OR bank = $1`, bank)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
}
