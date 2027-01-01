package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeOpenAI answers every request with the given status and body, and keeps the last request.
func fakeOpenAI(t *testing.T, status int, body string) (*Model, *string) {
	t.Helper()
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		got = r.URL.Path + " " + r.Header.Get("Authorization") + " " + string(raw)
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	m := NewOpenAI("test-key", "small", Price{Input: 1, CacheRead: 0.1, Output: 5})
	m.openAIURL = server.URL
	return m, &got
}

const goodAnswer = `{"status":"completed","output":[{"type":"reasoning"},{"type":"message","content":[{"type":"output_text","text":"Hello"}]}],
	"usage":{"input_tokens":1000,"input_tokens_details":{"cached_tokens":600},"output_tokens":100}}`

func TestOpenAIRequestAndCost(t *testing.T) {
	m, got := fakeOpenAI(t, 200, goodAnswer)
	answer, call, err := m.send(context.Background(), request{purpose: "read file", system: "rules", user: "read", file: []byte("%PDF-1.7\n"), schema: claimsSchema})
	if err != nil || answer != "Hello" {
		t.Fatalf("got %q, %v", answer, err)
	}
	for _, want := range []string{"/v1/responses Bearer test-key ", `"store":false`, `"type":"input_file"`, "data:application/pdf;base64,", `"strict":true`, `"role":"system"`} {
		if !strings.Contains(*got, want) {
			t.Errorf("the request lacks %s", want)
		}
	}
	// 400 new tokens, 600 cached ones and 100 written ones
	if call.InputTokens != 400 || call.CacheReadTokens != 600 || call.CostUSD != (400*1+600*0.1+100*5)/1e6 {
		t.Errorf("call %+v", call)
	}
}

func TestOpenAIProblemsAreErrors(t *testing.T) {
	for name, tt := range map[string]struct {
		status int
		body   string
	}{
		"wrong key":  {401, `{"error":{"message":"Incorrect API key: test-key","type":"invalid_request_error","code":"invalid_api_key"}}`},
		"no credit":  {429, `{"error":{"code":"insufficient_quota"}}`},
		"incomplete": {200, `{"status":"incomplete","output":[]}`},
		"refusal":    {200, `{"status":"completed","output":[{"content":[{"type":"refusal","refusal":"no"}]}]}`},
		"not JSON":   {200, `<html>`},
	} {
		m, _ := fakeOpenAI(t, tt.status, tt.body)
		_, _, err := m.send(context.Background(), request{user: "hi"})
		if err == nil || strings.Contains(err.Error(), "test-key") {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

// The third model is asked only when the two before it failed, and every call is recorded under its own name.
func TestThirdModelIsTheLastResort(t *testing.T) {
	bad, _ := fakeOpenAI(t, 500, `{}`)
	good, asked := fakeOpenAI(t, 200, goodAnswer)
	first, second, third := *bad, *bad, *good
	first.Name, second.Name, third.Name = "first", "second", "third"
	accept := func(string) error { return nil }

	reader, _ := NewReader(&first, &second, &third)
	calls, err := reader.ask(context.Background(), request{user: "hi"}, accept)
	if err != nil || len(calls) != 3 || calls[2].Model != "third" || calls[2].Status != "OK" {
		t.Errorf("calls %+v, err %v", calls, err)
	}

	*asked = ""
	reader, _ = NewReader(good, &second, &third)
	if calls, err = reader.ask(context.Background(), request{user: "hi"}, accept); err != nil || len(calls) != 1 {
		t.Errorf("calls %+v, err %v", calls, err)
	}
}

// A slow first model is the abandoned one, also when the second failed and the third answered.
func TestAbandonedCallHasTheRightName(t *testing.T) {
	stop := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stop }))
	defer server.Close()
	defer close(stop)
	slow := NewOpenAI("k", "slow", Price{})
	slow.openAIURL = server.URL
	bad, _ := fakeOpenAI(t, 500, `{}`)
	good, _ := fakeOpenAI(t, 200, goodAnswer)
	bad.Name = "bad"
	reader, _ := NewReader(slow, bad, good)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	calls, err := reader.ask(ctx, request{user: "hi"}, func(string) error { return nil })
	raw, _ := json.Marshal(calls)
	if err != nil || len(calls) != 3 || calls[2].Model != "slow" || calls[2].Status != "ABANDONED" {
		t.Errorf("calls %s, err %v", raw, err)
	}
}
