package llm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"goldenhour/internal/config"
)

func TestFileTypes(t *testing.T) { // LA-07
	tests := []struct {
		name, content string
		ok            bool
	}{
		{"pdf", "%PDF-1.7\n", true},
		{"png", "\x89PNG\r\n\x1a\n", true},
		{"jpeg", "\xff\xd8\xff\xe0", true},
		{"gif", "GIF89a", true},
		{"webp", "RIFF\x00\x00\x00\x00WEBPVP8 ", true},
		{"text", "We close at 2 PM", true},
		{"bangla text", "আমরা ২টায় বন্ধ করি", true},
		{"empty", "", false},
		{"mp3", "ID3\x03\x00\x00\x00\x00\x00\x00", false},
		{"mp4", "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom", false},
		{"zip", "PK\x03\x04", false},
	}
	for _, tt := range tests {
		if _, err := fileBlock([]byte(tt.content)); (err == nil) != tt.ok {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	calls, err := readFile(t, "ID3\x03\x00\x00\x00\x00\x00\x00")
	if !errors.Is(err, ErrFileType) || len(calls) > 0 {
		t.Errorf("a sound file cost %d requests, err %v", len(calls), err)
	}
}

// readFile reads a file with a model that must not be asked.
func readFile(t *testing.T, content string) ([]Call, error) {
	t.Helper()
	reader, err := NewReader(NewClaude("no-key", "no-model", Price{}))
	if err != nil {
		t.Fatal(err)
	}
	_, calls, err := reader.ReadFile(context.Background(), []byte(content))
	return calls, err
}

// TestLiveModelsReadPictures asks the real models, so it runs only with LIVE_MODELS=1.
// Every name, id and amount in testdata is invented.
func TestLiveModelsReadPictures(t *testing.T) { // LA-04, PT-05
	if os.Getenv("LIVE_MODELS") == "" {
		t.Skip("set LIVE_MODELS=1 to ask the real models")
	}
	t.Chdir("../../..") // for .env
	cfg, err := config.Load(".env")
	if err != nil {
		t.Fatal(err)
	}
	file := func(name string) []byte {
		content, err := os.ReadFile(filepath.Join("internal/adapters/llm/testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return content
	}
	models := map[string]*Model{
		"ember": NewMeta(cfg.MetaAPIKey, "muse-ember-1.1", Price{}),
		"haiku": NewClaude(cfg.ClaudeAPIKey, "claude-haiku-5-5", Price{}),
		"luna":  NewOpenAI(cfg.OpenAIAPIKey, "gpt-6-luna", Price{}),
	}
	for name, model := range models {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			reader, err := NewReader(model)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			files := []struct {
				name, kind, ref string
				amount          int64
			}{
				{"receipt_bangla.png", FilePayment, "TX-9100001", 48500},
				{"gd_scan.pdf", FilePoliceReport, "TX-9100002", 62000},
			}
			for _, f := range files {
				began := time.Now()
				got, _, err := reader.ReadFile(ctx, file(f.name))
				t.Logf("%s in %.1fs: %+v", f.name, time.Since(began).Seconds(), got)
				if err != nil || !got.Readable || got.Kind != f.kind || !slices.Equal(got.Amounts, []int64{f.amount}) || !slices.Equal(got.TransferRefs, []string{f.ref}) {
					t.Errorf("%s was misread: %v", f.name, err)
				}
			}
			draft, _, err := reader.DraftNotice(ctx, file("notice_photo.jpg"))
			t.Logf("notice: %+v", draft)
			if err != nil || !draft.Readable || !strings.Contains(draft.Body, "২টায়") || !strings.Contains(draft.Body, "৭ জানুয়ারি") {
				t.Errorf("the photo of a notice was misread: %v", err)
			}

			// The reply must follow the notice: added, replaced and removed.
			const question = "apnader branch thursday kokhon bondho hobe?"
			ask := func(notices string) Answer {
				answer, _, err := reader.AnswerQuestion(ctx, "[CN-90] Branch hours. Branches open 10 AM to 4 PM, Sunday to Thursday.", notices, Banglish, question)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("with %q: %s %v", notices, answer.Text, answer.Documents)
				return answer
			}
			if a := ask("[notice 1] " + draft.Title + ": " + draft.Body); !strings.Contains(a.Text, "2") {
				t.Errorf("the answer ignores the notice from the photo: %s", a.Text)
			}
			if a := ask("[notice 1] Hours: On Thursday our branches close at 1 PM."); !strings.Contains(a.Text, "1") {
				t.Errorf("the answer ignores the replaced notice: %s", a.Text)
			}
			if a := ask("none"); !strings.Contains(a.Text, "4") {
				t.Errorf("the answer still follows the removed notice: %s", a.Text)
			}
		})
	}
}
