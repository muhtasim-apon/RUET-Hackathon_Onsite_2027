package city

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Views of an account.
const (
	ViewFull    = "FULL"
	ViewLimited = "LIMITED" // the bank is not connected
)

// Transfer is one payment, seen from both sides.
type Transfer struct {
	Ref         string    `json:"ref"`
	At          time.Time `json:"at"`
	Amount      int64     `json:"amount"`
	Memo        string    `json:"memo"`
	FromAccount string    `json:"from_account"`
	FromBank    string    `json:"from_bank"`
	ToAccount   string    `json:"to_account"`
	ToBank      string    `json:"to_bank"`
}

// AccountTransfer is one payment, seen from an account.
type AccountTransfer struct {
	Ref         string    `json:"ref"`
	At          time.Time `json:"at"`
	Dir         string    `json:"dir"` // IN or OUT
	Amount      int64     `json:"amount"`
	OtherBank   string    `json:"other_bank"`
	Other       string    `json:"other"`
	Memo        string    `json:"memo"`
	DealtBefore *bool     `json:"dealt_before"` // only at an unconnected bank
}

// Month is one month of an account.
type Month struct {
	Month string `json:"month"`
	In    int64  `json:"in"`
	Out   int64  `json:"out"`
	Count int    `json:"count"`
}

// Freeze is a freeze as it is now.
type Freeze struct {
	ID        string `json:"freeze_id"`
	AccountID string `json:"account_id"`
	Amount    int64  `json:"amount"`
	Kind      string `json:"kind"`
	Basis     string `json:"basis"`
	Status    string `json:"status"`
}

// Account is an account. Many fields are empty in the limited view.
type Account struct {
	ID         string     `json:"account_id"`
	Bank       string     `json:"bank"`
	View       string     `json:"view"`
	Type       string     `json:"type"`
	Opened     string     `json:"opened"`
	Monthly    []Month    `json:"monthly"`
	CustomerID string     `json:"customer_id"`
	Owner      string     `json:"owner"`
	Phone      string     `json:"phone"`
	SIMChanged *time.Time `json:"sim_changed"`
	Balance    *int64     `json:"balance"`
	Freezes    []Freeze   `json:"freezes"`
	OwnFreezes []Freeze   `json:"own_freezes"`
}

// File is a PDF.
type File struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Document is a bank document.
type Document struct {
	ID         string  `json:"id"`
	Issuer     string  `json:"issuer"`
	Title      string  `json:"title"`
	Issued     string  `json:"issued"`
	Effective  string  `json:"effective"`
	Replaces   *string `json:"replaces"`
	Body       *string `json:"body"`
	Attachment *File   `json:"attachment"`
}

// Result is what an action gave. Which fields are set depends on the action.
type Result struct {
	Status      string          `json:"status,omitempty"`
	Reason      string          `json:"reason,omitempty"`
	EvidenceID  string          `json:"evidence_id,omitempty"`
	Text        string          `json:"text,omitempty"`
	Attachments []File          `json:"attachments,omitempty"`
	FreezeID    string          `json:"freeze_id,omitempty"`
	Kind        string          `json:"kind,omitempty"`
	Renewed     bool            `json:"renewed,omitempty"`
	AccountID   string          `json:"account_id,omitempty"`
	Amount      int64           `json:"amount,omitempty"`
	Code        string          `json:"code,omitempty"`
	EndsAt      *time.Time      `json:"ends_at,omitempty"`
	Requests    []FreezeRequest `json:"requests,omitempty"`
}

// FreezeRequest is a request that a bank received.
type FreezeRequest struct {
	AccountID string    `json:"account_id"`
	Amount    int64     `json:"amount"`
	Basis     string    `json:"basis"`
	Status    string    `json:"status"`
	FreezeID  string    `json:"freeze_id"`
	Kind      string    `json:"kind"`
	Reason    string    `json:"reason"`
	SentAt    time.Time `json:"sent_at"`
}

// Started is an action that the city accepted.
type Started struct {
	ActionID string    `json:"action_id"`
	ReadyAt  time.Time `json:"ready_at"`
}

// Action is an action and its result, which is nil until it finishes.
type Action struct {
	ID      string    `json:"action_id"`
	Type    string    `json:"type"`
	ReadyAt time.Time `json:"ready_at"`
	Result  *Result   `json:"result"`
}

// Closing says how a case ended.
type Closing struct {
	Outcome         string   `json:"outcome"`
	MessageToCaller string   `json:"message_to_caller"`
	ReportToBank    string   `json:"report_to_bank"`
	Evidence        []string `json:"evidence"`
}

// Transfer looks up one payment.
func (c *Client) Transfer(ctx context.Context, run, ref string) (Transfer, error) {
	var t Transfer
	err := c.do(ctx, run, http.MethodGet, runPath(run)+"/transfers/"+url.PathEscape(ref), nil, &t)
	return t, err
}

// Account looks up one account.
func (c *Client) Account(ctx context.Context, run, id string) (Account, error) {
	var a Account
	err := c.do(ctx, run, http.MethodGet, runPath(run)+"/accounts/"+url.PathEscape(id), nil, &a)
	return a, err
}

// AccountTransfers returns an account's latest payments, newest first.
func (c *Client) AccountTransfers(ctx context.Context, run, id string) ([]AccountTransfer, error) {
	var answer struct {
		Transfers []AccountTransfer `json:"transfers"`
	}
	err := c.do(ctx, run, http.MethodGet, runPath(run)+"/accounts/"+url.PathEscape(id)+"/transfers", nil, &answer)
	return answer.Transfers, err
}

// Freeze looks up one freeze.
func (c *Client) Freeze(ctx context.Context, run, id string) (Freeze, error) {
	var f Freeze
	err := c.do(ctx, run, http.MethodGet, runPath(run)+"/freezes/"+url.PathEscape(id), nil, &f)
	return f, err
}

// Action looks up one action.
func (c *Client) Action(ctx context.Context, run, id string) (Action, error) {
	var a Action
	err := c.do(ctx, run, http.MethodGet, runPath(run)+"/actions/"+url.PathEscape(id), nil, &a)
	return a, err
}

// CaseActions returns the ids of the actions that the city has for a case.
func (c *Client) CaseActions(ctx context.Context, run, caseID string) ([]string, error) {
	var answer struct {
		Cases []struct {
			ID      string   `json:"case_id"`
			Actions []string `json:"action_ids"`
		} `json:"cases"`
	}
	if err := c.do(ctx, run, http.MethodGet, runPath(run), nil, &answer); err != nil {
		return nil, err
	}
	for _, k := range answer.Cases {
		if k.ID == caseID {
			return k.Actions, nil
		}
	}
	return nil, nil
}

// Reply answers a customer without a case.
func (c *Client) Reply(ctx context.Context, run, messageID, text string) error {
	return c.do(ctx, run, http.MethodPost, runPath(run)+"/messages/"+url.PathEscape(messageID)+"/reply", map[string]string{"message": text}, nil)
}

// OpenCase opens a case for a message. When the message already has one, that one is returned.
func (c *Client) OpenCase(ctx context.Context, run, messageID string) (string, error) {
	var answer struct {
		CaseID string `json:"case_id"`
	}
	err := c.do(ctx, run, http.MethodPost, runPath(run)+"/cases", map[string][]string{"message_ids": {messageID}}, &answer)
	if existing, ok := caseOfMessage(err); ok {
		return existing, nil
	}
	return answer.CaseID, err
}

// AddMessage adds a message to a case. A message that is already in this case is no error.
func (c *Client) AddMessage(ctx context.Context, run, caseID, messageID string) error {
	err := c.do(ctx, run, http.MethodPost, casePath(run, caseID)+"/messages", map[string]string{"message_id": messageID}, nil)
	if existing, ok := caseOfMessage(err); ok && existing == caseID {
		return nil
	}
	return err
}

// Act starts an action. The body holds its type and fields.
func (c *Client) Act(ctx context.Context, run, caseID, idempotencyKey string, body any) (Started, error) {
	var s Started
	ctx = context.WithValue(ctx, idempotencyHeader{}, idempotencyKey)
	err := c.do(ctx, run, http.MethodPost, casePath(run, caseID)+"/actions", body, &s)
	return s, err
}

// Close ends a case.
func (c *Client) Close(ctx context.Context, run, caseID string, closing Closing) error {
	return c.do(ctx, run, http.MethodPost, casePath(run, caseID)+"/close", closing, nil)
}

// Documents returns one page of the library and whether there are more.
func (c *Client) Documents(ctx context.Context, offset int) ([]Document, bool, error) {
	var answer struct {
		Next      *string    `json:"next"`
		Documents []Document `json:"documents"`
	}
	err := c.do(ctx, "", http.MethodGet, fmt.Sprintf("/v1/documents?limit=50&offset=%d", offset), nil, &answer)
	return answer.Documents, answer.Next != nil, err
}

// Download returns a file, which so far is always a PDF. The path comes from a File of this city.
func (c *Client) Download(ctx context.Context, run string, file File) ([]byte, error) {
	if len(file.URL) < 4 || file.URL[:4] != "/v1/" {
		return nil, fmt.Errorf("file %s has an unexpected address", file.ID)
	}
	if err := c.limiter(run).Wait(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+file.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &APIError{Status: resp.StatusCode, Code: "FILE"}
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
}

type idempotencyHeader struct{}

func casePath(run, caseID string) string { return runPath(run) + "/cases/" + url.PathEscape(caseID) }

func caseOfMessage(err error) (string, bool) {
	if !HasCode(err, "MESSAGE_IN_CASE") {
		return "", false
	}
	return asAPIError(err).CaseID, true
}

// Compact returns a result as JSON without one-time codes.
func (r Result) Compact() json.RawMessage {
	r.Code = ""
	raw, _ := json.Marshal(r)
	return raw
}
