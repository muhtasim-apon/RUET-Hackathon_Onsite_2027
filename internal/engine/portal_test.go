package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"goldenhour/internal/adapters/llm"
	"goldenhour/internal/httpapi"
)

// browser is one person with their own cookies.
type browser struct {
	t       *testing.T
	pages   http.Handler
	cookies []*http.Cookie
}

func (b *browser) do(method, path string, body any) (int, string) {
	b.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		b.t.Fatal(err)
	}
	req := httptest.NewRequest(method, "/api"+path, bytes.NewReader(raw))
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	answer := httptest.NewRecorder()
	b.pages.ServeHTTP(answer, req)
	if set := answer.Result().Cookies(); len(set) > 0 {
		b.cookies = set
	}
	return answer.Code, answer.Body.String()
}

func TestBanksSeeOnlyWhatTheyMay(t *testing.T) {
	w := newTown(t, reader{matter: llm.MatterMoneyStolen})
	w.report(theft)
	w.frozen()

	mux := http.NewServeMux()
	(&httpapi.Portal{Store: w.db.Store, Log: quiet}).Routes(mux, "no-pages")
	ctx := context.Background()
	officer := func(bank string) *browser {
		b := &browser{t: t, pages: mux}
		signUp := map[string]string{"email": strings.ToLower(bank) + "@officer.test", "password": "a long test password", "bank": bank}
		if code, body := b.do("POST", "/signup", signUp); code != http.StatusOK {
			t.Fatalf("%s could not sign up: %d %s", bank, code, body)
		}
		if code, _ := b.do("GET", "/cases", nil); code != http.StatusForbidden {
			t.Errorf("%s got %d before approval, want 403", bank, code)
		}
		if err := w.db.Store.SetBankStatus(ctx, bank, "APPROVED"); err != nil {
			t.Fatal(err)
		}
		return b
	}
	victims, receivers, strangers := officer("BCB"), officer("NEON"), officer("DOEL")

	if code, body := victims.do("GET", "/cases/1", nil); code != http.StatusOK || !strings.Contains(body, theft) {
		t.Errorf("the victim's bank cannot read its own customer's message: %d", code)
	}
	code, body := receivers.do("GET", "/cases/1", nil)
	if code != http.StatusOK || !strings.Contains(body, "NB-9002") {
		t.Errorf("the receiving bank cannot see its own account: %d", code)
	}
	for _, secret := range []string{theft, "BC-9001", "Invented Person"} {
		if strings.Contains(body, secret) {
			t.Errorf("the receiving bank can read %q of another bank's customer", secret)
		}
	}
	if code, _ := strangers.do("GET", "/cases/1", nil); code != http.StatusNotFound {
		t.Errorf("a bank outside the case got %d, want 404", code)
	}
	if _, body := strangers.do("GET", "/cases", nil); strings.TrimSpace(body) != "[]" {
		t.Errorf("a bank outside the case sees a list: %s", body)
	}
	if code, _ := victims.do("GET", "/admin/overview", nil); code != http.StatusForbidden {
		t.Errorf("an officer got %d for the admin page, want 403", code)
	}

	// A notice belongs to the bank that wrote it.
	victims.do("POST", "/notices", map[string]string{"title": "Hours", "body": "We open at ten"})
	var notices []struct{ ID int64 }
	_, body = victims.do("GET", "/notices", nil)
	if err := json.Unmarshal([]byte(body), &notices); err != nil || len(notices) != 1 {
		t.Fatalf("notices: %s", body)
	}
	if code, _ := receivers.do("DELETE", fmt.Sprintf("/notices/%d", notices[0].ID), nil); code != http.StatusNotFound {
		t.Errorf("another bank removed a notice: %d", code)
	}

	// A suspension works at the next click.
	if err := w.db.Store.SetBankStatus(ctx, "BCB", "SUSPENDED"); err != nil {
		t.Fatal(err)
	}
	if code, _ := victims.do("GET", "/cases", nil); code != http.StatusForbidden {
		t.Errorf("a suspended bank got %d, want 403", code)
	}
}
