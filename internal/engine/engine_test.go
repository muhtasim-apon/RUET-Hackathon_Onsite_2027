package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/llm"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/adapters/postgres/pgtest"
	"goldenhour/internal/core/policy"
	"goldenhour/internal/engine"
	"goldenhour/internal/fakecity"
	"goldenhour/internal/httpapi"
	"goldenhour/internal/intake"
	"goldenhour/internal/worker"
)

var (
	quiet = slog.New(slog.NewTextHandler(io.Discard, nil))
	opens = time.Date(2027, 1, 1, 23, 0, 0, 0, time.FixedZone("+06", 6*60*60))
)

// reader stands in for the models.
type reader struct {
	matter string
	down   bool
	file   llm.FileClaims
	rules  []policy.Rule // what the models make of a rule change
	hangs  bool          // writing a reply never ends by itself
	quotes bool          // a question is answered with the notices that the model got
}

var errDown = errors.New("no model answers")

func (r reader) ReadMessage(_ context.Context, text string) (llm.Claims, []llm.Call, error) {
	claims := llm.ReadByPattern(text)
	claims.Matter, claims.WhoseAccount = r.matter, "OWN"
	if r.down {
		return claims, nil, errDown
	}
	return claims, nil, nil
}
func (r reader) ReadFile(context.Context, []byte) (llm.FileClaims, []llm.Call, error) {
	if r.file.Kind == "" {
		return llm.FileClaims{}, nil, errDown
	}
	return r.file, nil, nil
}
func (r reader) AnswerQuestion(_ context.Context, _, notices, _, _ string) (llm.Answer, []llm.Call, error) {
	if r.quotes {
		return llm.Answer{Found: true, Text: "Notices: " + notices}, nil, nil
	}
	return llm.Answer{}, nil, errDown
}
func (r reader) WriteReply(ctx context.Context, _, _ string) (string, []llm.Call, error) {
	if r.hangs {
		<-ctx.Done()
	}
	return "", nil, errDown
}
func (r reader) ReviseRules(context.Context, string, string, string, string, string, string, []byte) ([]policy.Rule, []llm.Call, error) {
	if r.rules != nil {
		return r.rules, nil, nil
	}
	return nil, nil, errDown
}

// town is a fake city with one theft of 20,000 Tk, and our service beside it.
type town struct {
	*fakecity.City
	t       *testing.T
	db      *pgtest.DB
	reader  reader
	handler http.Handler
	stop    func()
	n       int
}

func newTown(t *testing.T, r reader) *town {
	t.Parallel()
	w := &town{City: fakecity.New(t), t: t, db: pgtest.New(t), reader: r}
	w.Account("BC-9001", "BCB", "PERSONAL", "C-900")
	w.Account("NB-9002", "NEON", "PERSONAL", "C-901")
	w.Pay("TX-9000001", "BC-9001", "NB-9002", 20000, opens.Add(-5*time.Minute))
	w.start()
	for _, bank := range []string{"BCB", "NEON"} {
		w.n++
		w.post(fakecity.Event("R-1", w.n, "BANK_JOINED", map[string]any{"bank": bank, "name": bank, "token": "tok"}))
	}
	w.n++
	w.post(w.StartClock("R-1", w.n, opens, 300*time.Millisecond))
	return w
}

func (w *town) start() {
	source := postgres.Source{Env: "test", KeyFingerprint: "abcd"}
	client := city.NewClient(w.URL, w.Key)
	cases := engine.New(w.db.Store, client, w.reader, quiet)
	handlers := (&worker.Events{Store: w.db.Store, City: client, Cases: cases, Log: quiet}).Handlers()
	maps.Copy(handlers, cases.Handlers())
	pool := worker.NewPool(w.db.Store, handlers, worker.Settings{PollEvery: 20 * time.Millisecond, RetryBase: 20 * time.Millisecond}, quiet)
	ctx, cancel := context.WithCancel(context.Background())
	var running sync.WaitGroup
	running.Go(func() { pool.Run(ctx) })
	w.handler = httpapi.New(w.Key, intake.New(w.db.Store, source, pool.Wake), w.db.Store, quiet)
	w.stop = sync.OnceFunc(func() { cancel(); running.Wait() })
	w.t.Cleanup(w.stop)
}

func (w *town) post(event json.RawMessage) {
	w.t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/events", bytes.NewReader(event))
	req.Header.Set("Authorization", "Bearer "+w.Key)
	answer := httptest.NewRecorder()
	w.handler.ServeHTTP(answer, req)
	if answer.Code != http.StatusOK {
		w.t.Fatalf("event refused: %d", answer.Code)
	}
}

func (w *town) report(text string) {
	w.n++
	w.post(fakecity.Event("R-1", w.n, "MESSAGE", map[string]any{
		"id": "MSG-900", "bank": "BCB", "text": text, "transfer_ref": nil, "attachments": []any{},
		"customer": map[string]any{"id": "C-900", "name": "Invented Person", "accounts": []string{"BC-9001"}},
	}))
}

func (w *town) eventually(what string, check func() bool) {
	w.t.Helper()
	for deadline := time.Now().Add(12 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if check() {
			return
		}
	}
	d, err := w.db.Store.CaseDetail(context.Background(), 1, "")
	if err == nil && d != nil {
		for _, s := range d.Steps {
			w.t.Logf("%s | %s | %s", s.Kind, s.Summary, s.Result)
		}
	}
	w.t.Fatalf("timed out waiting: %s (case %v)", what, err)
}

// frozen waits until our records show the money as frozen.
func (w *town) frozen() {
	w.t.Helper()
	w.eventually("the freeze is in our records", func() bool {
		cases, err := w.db.Store.Cases(context.Background(), "")
		return err == nil && len(cases) == 1 && cases[0].Frozen == 20000
	})
}

// oneFreeze checks that the bank received exactly one request, and the right one.
func (w *town) oneFreeze() {
	w.t.Helper()
	got := w.Done("REQUEST_FREEZE")
	if len(got) != 1 || got[0].AccountID != "NB-9002" || got[0].Amount != 20000 || got[0].Basis != "NB-M03" || !slices.Contains(got[0].Evidence, "TX-9000001") {
		w.t.Errorf("freeze requests at the bank: %+v", got)
	}
}

const theft = "Money left my account without me, payment TX-9000001"

func TestTheftIsFrozenOnce(t *testing.T) {
	w := newTown(t, reader{matter: llm.MatterMoneyStolen})
	w.report(theft)
	w.frozen()
	w.oneFreeze()
}

func TestLostAnswerDoesNotFreezeTwice(t *testing.T) { // 504, but it happened
	w := newTown(t, reader{matter: llm.MatterMoneyStolen})
	w.FailAction("REQUEST_FREEZE", fakecity.TimeoutAfter)
	w.report(theft)
	w.frozen()
	w.oneFreeze()

	// The owner takes out other money. The frozen money is still there, and our records must say so.
	w.Account("CASH", "CASH", "", "")
	w.Pay("TX-9000009", "NB-9002", "CASH", 20000, opens.Add(40*time.Minute))
	w.n++
	w.post(fakecity.Event("R-1", w.n, "TRANSFER_SEEN", map[string]any{"action_id": w.Done("WATCH_ACCOUNT")[0].ID, "account_id": "NB-9002"}))
	time.Sleep(1500 * time.Millisecond)
	cases, err := w.db.Store.Cases(context.Background(), "")
	if err != nil || cases[0].Frozen != 20000 || cases[0].CashedOut != 0 {
		t.Errorf("frozen %d, taken out %d, err %v", cases[0].Frozen, cases[0].CashedOut, err)
	}
}

func TestRequestThatNeverArrivedIsSentAgain(t *testing.T) { // 504, and it did not happen; then 503
	w := newTown(t, reader{matter: llm.MatterMoneyStolen})
	w.FailAction("REQUEST_FREEZE", fakecity.TimeoutBefore, fakecity.Unavailable)
	w.report(theft)
	w.frozen()
	w.oneFreeze()
}

func TestRestartKeepsTheCase(t *testing.T) {
	w := newTown(t, reader{matter: llm.MatterMoneyStolen})
	w.report(theft)
	w.eventually("the request is sent", func() bool { return len(w.Done("REQUEST_FREEZE")) == 1 })
	w.stop()
	w.start()
	w.frozen()
	w.oneFreeze()
}

func TestWorksWithoutAnyModel(t *testing.T) {
	w := newTown(t, reader{down: true})
	w.report(theft)
	w.frozen()
	w.oneFreeze()
}

func TestMissingEvidenceIsAddedAfterARefusal(t *testing.T) {
	w := newTown(t, reader{matter: llm.MatterMoneyStolen})
	w.Refuse("REQUEST_FREEZE", "EVIDENCE_MISSING")
	w.report(theft)
	w.frozen()
	got := w.Done("REQUEST_FREEZE")
	if len(got) != 2 || len(got[1].Evidence) <= len(got[0].Evidence) {
		t.Errorf("freeze requests: %+v", got)
	}
}

// After a rule change, a freeze must meet the new rule in full, also when a model misreads the document.
func TestRuleChangeIsConfirmedWithItsEvidence(t *testing.T) {
	for name, needs := range map[string][]string{
		"read as temporary":     {policy.Trace, policy.Statement},
		"new evidence not seen": {policy.Trace},
	} {
		t.Run(name, func(t *testing.T) {
			w := newTown(t, reader{matter: llm.MatterMoneyStolen, rules: []policy.Rule{{Bank: "NEON", Doc: "NB-X9", Kind: policy.Temporary, TemporaryMinutes: 30, Needs: needs}}})
			if len(needs) == 1 {
				w.Refuse("CONFIRM_FREEZE", "EVIDENCE_MISSING")
			}
			w.report(theft)
			w.frozen()
			w.n++
			w.post(fakecity.Event("R-1", w.n, "RULE_CHANGE", map[string]any{"bank": "NEON", "withdrawn": "NB-M03", "freezes_under_review": []string{"FZ-NB-9002"},
				"document": map[string]any{"id": "NB-X9", "issuer": "NEON", "title": "Change", "issued": "2027-01-01", "effective": "2027-01-01", "format": "TEXT", "body": "A statement is needed now."}}))
			w.eventually("the freeze is confirmed with a statement", func() bool {
				for _, a := range w.Done("CONFIRM_FREEZE") {
					if a.Refused == "" && a.Basis == "NB-X9" && slices.ContainsFunc(a.Evidence, func(id string) bool { return strings.HasPrefix(id, "ST-") }) {
						return true
					}
				}
				return false
			})
		})
	}
}

// The run ends 18 seconds after it starts. A model that hangs must not keep the case open until then.
func TestCaseClosesInTimeWhenTheModelHangs(t *testing.T) {
	w := newTown(t, reader{matter: llm.MatterMoneyStolen, hangs: true})
	w.report(theft)
	w.frozen()
	time.Sleep(8 * time.Second)
	w.eventually("the case is closed", func() bool { return len(w.Closed()) == 1 })
	if got := w.Closed()[0]; got != "RECOVERED" {
		t.Errorf("closed as %s", got)
	}
}

func TestQuestionNeverFreezes(t *testing.T) {
	w := newTown(t, reader{matter: llm.MatterPurchaseDispute})
	w.report("The goods I bought are bad, payment TX-9000001")
	w.eventually("the case is closed", func() bool { return len(w.Closed()) == 1 })
	if got := w.Done("REQUEST_FREEZE"); len(got) != 0 {
		t.Errorf("froze an account in a dispute: %+v", got)
	}
}

// A police report can come while a renewal is on its way. The confirmation must not wait for it.
func TestReportDuringRenewalIsUsedAtOnce(t *testing.T) {
	report := llm.FileClaims{Readable: true, Kind: llm.FilePoliceReport, TransferRefs: []string{"TX-9000002"}, Amounts: []int64{60000}}
	w := newTown(t, reader{matter: llm.MatterMoneyStolen, file: report})
	w.Account("NB-9003", "NEON", "PERSONAL", "C-902")
	w.Pay("TX-9000002", "BC-9001", "NB-9003", 60000, opens.Add(-4*time.Minute))
	w.report("Money left my account without me, payment TX-9000002")
	w.eventually("the renewal is sent", func() bool { return len(w.Done("REQUEST_FREEZE")) == 2 })
	w.n++
	w.post(fakecity.Event("R-1", w.n, "CALLER_UPDATE", map[string]any{"message_id": "MSG-900", "info": "POLICE_REPORT", "evidence_id": "ST-900",
		"text": "Here is the report", "attachments": []any{map[string]any{"id": "F-900", "name": "report.pdf", "url": "/v1/runs/R-1/files/F-900"}}}))
	w.eventually("the freeze is being confirmed", func() bool { return len(w.Done("CONFIRM_FREEZE")) == 1 })
	w.eventually("the freeze is permanent in our records", func() bool {
		d, err := w.db.Store.CaseDetail(context.Background(), 1, "")
		return err == nil && d != nil && d.Frozen == 60000
	})
	time.Sleep(time.Second) // the renewal ends after the confirmation, and must not undo it
	d, err := w.db.Store.CaseDetail(context.Background(), 1, "")
	if err != nil || len(d.Freezes) != 1 || d.Freezes[0].Kind != policy.Permanent {
		t.Errorf("freezes: %+v, err %v", d.Freezes, err)
	}
}
