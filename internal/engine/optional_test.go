package engine_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"goldenhour/internal/adapters/llm"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/fakecity"
	"goldenhour/internal/httpapi"
)

// reportOf sends the message of any customer.
func (w *town) reportOf(message, customer, account, text string) {
	w.n++
	w.post(fakecity.Event("R-1", w.n, "MESSAGE", map[string]any{
		"id": message, "bank": "BCB", "text": text, "transfer_ref": nil, "attachments": []any{},
		"customer": map[string]any{"id": customer, "name": "Customer " + customer, "accounts": []string{account}},
	}))
}

func (w *town) caseOf(id int64) *postgres.CaseDetail {
	d, err := w.db.Store.CaseDetail(context.Background(), id, "")
	if err != nil {
		w.t.Fatal(err)
	}
	return d
}

// Two victims who do not know each other sent money to one account.
func TestVictimsOfOneAccountAreLinked(t *testing.T) {
	w := newTown(t, reader{matter: llm.MatterMoneyStolen})
	w.Account("BC-9003", "BCB", "PERSONAL", "C-903")
	w.Pay("TX-9000002", "BC-9003", "NB-9002", 7000, opens.Add(-4*time.Minute))
	w.report(theft)
	w.reportOf("MSG-903", "C-903", "BC-9003", "I did not make payment TX-9000002")
	w.eventually("the two cases are linked", func() bool {
		a, b := w.caseOf(1), w.caseOf(2)
		return a != nil && b != nil && len(a.Links) == 1 && len(b.Links) == 1
	})
	if got := w.caseOf(1).Links[0]; got.CaseID != 2 || got.AccountID != "NB-9002" {
		t.Errorf("link: %+v", got)
	}
}

// An officer of the receiving bank says that the account is honest. The next case uses that and shows it.
func TestCorrectionIsUsedInTheNextCase(t *testing.T) {
	w := newTown(t, reader{matter: llm.MatterMoneyStolen})
	w.report(theft)
	w.frozen()
	mux := http.NewServeMux()
	(&httpapi.Portal{Store: w.db.Store, Log: quiet}).Routes(mux, "no-pages")
	officer := &browser{t: t, pages: mux}
	officer.do("POST", "/signup", map[string]string{"email": "neon@officer.test", "password": "a long test password", "bank": "NEON"})
	if err := w.db.Store.SetBankStatus(t.Context(), "NEON", "APPROVED"); err != nil {
		t.Fatal(err)
	}
	decisions := w.caseOf(1).Decisions
	i := slices.IndexFunc(decisions, func(d postgres.DecisionRow) bool { return d.Choice == "FREEZE" })
	if i < 0 {
		t.Fatal("no decision to freeze")
	}
	const why = "This is a known shop of ours"
	if code, body := officer.do("POST", fmt.Sprintf("/decisions/%d/correction", decisions[i].ID), map[string]string{"reason": why}); code != http.StatusOK {
		t.Fatalf("correction: %d %s", code, body)
	}
	w.Account("BC-9003", "BCB", "PERSONAL", "C-903")
	w.Pay("TX-9000002", "BC-9003", "NB-9002", 7000, opens.Add(-4*time.Minute))
	w.reportOf("MSG-903", "C-903", "BC-9003", "I did not make payment TX-9000002")
	w.eventually("the second case shows the correction", func() bool {
		d := w.caseOf(2)
		return d != nil && len(d.Accounts) > 0 && strings.Contains(strings.Join(d.Accounts[0].SignalsAgainst, " "), why)
	})
}

// draftReader stands in for the model that reads notice files.
type draftReader struct{}

func (draftReader) DraftNotice(_ context.Context, file []byte) (llm.NoticeDraft, []llm.Call, error) {
	if !strings.HasPrefix(string(file), "\x89PNG") {
		return llm.NoticeDraft{}, nil, llm.ErrFileType
	}
	return llm.NoticeDraft{Readable: true, Title: "Hours", Body: "We close at 2 PM"}, []llm.Call{{Purpose: "read notice file", Model: "m", Status: "OK", CostUSD: 0.5}}, nil
}

func TestNoticeIsDraftedFromAPicture(t *testing.T) {
	w := newTown(t, reader{matter: llm.MatterQuestion})
	mux := http.NewServeMux()
	(&httpapi.Portal{Store: w.db.Store, Log: quiet, Reader: draftReader{}}).Routes(mux, "no-pages")
	b := &browser{t: t, pages: mux}
	b.do("POST", "/signup", map[string]string{"email": "bcb@officer.test", "password": "a long test password", "bank": "BCB"})
	send := func(file string) (int, string) {
		req := httptest.NewRequest("POST", "/api/notices/draft", strings.NewReader(file))
		for _, c := range b.cookies {
			req.AddCookie(c)
		}
		answer := httptest.NewRecorder()
		mux.ServeHTTP(answer, req)
		return answer.Code, answer.Body.String()
	}
	if code, _ := send("\x89PNG"); code != http.StatusForbidden {
		t.Errorf("before approval: %d, want 403", code)
	}
	if err := w.db.Store.SetBankStatus(t.Context(), "BCB", "APPROVED"); err != nil {
		t.Fatal(err)
	}
	if code, body := send("\x89PNG"); code != http.StatusOK || !strings.Contains(body, "We close at 2 PM") {
		t.Errorf("picture: %d %s", code, body)
	}
	if code, _ := send("ID3 sound"); code != http.StatusUnsupportedMediaType {
		t.Errorf("sound: %d, want 415", code)
	}
	if code, _ := send("\x89PNG" + strings.Repeat("x", 4<<20)); code != http.StatusRequestEntityTooLarge {
		t.Errorf("too large: %d, want 413", code)
	}
	if _, body := b.do("GET", "/notices", nil); strings.TrimSpace(body) != "[]" {
		t.Errorf("a draft was published by itself: %s", body)
	}
	if n := w.db.Int(t, `SELECT count(*) FROM llm_calls WHERE run_uid IS NULL AND cost_usd > 0`); n != 1 {
		t.Errorf("%d costs stored, want 1", n)
	}
}
