package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"goldenhour/internal/core/clean"
)

const openAIURL = "https://api.openai.com"

// NewOpenAI returns an OpenAI model. OpenAI has its own API, so it needs its own request.
func NewOpenAI(apiKey, name string, price Price) *Model {
	return &Model{Name: name, Price: price, openAIKey: apiKey, openAIURL: openAIURL}
}

type fields = map[string]any

// askOpenAI sends one request and fills in the tokens of the call.
func (m *Model) askOpenAI(ctx context.Context, q request, call *Call) (string, error) {
	content := []fields{}
	if q.file != nil {
		part, err := openAIFile(q.file)
		if err != nil {
			return "", err
		}
		content = append(content, part)
	}
	content = append(content, fields{"type": "input_text", "text": q.user})
	body := fields{
		"model": m.Name, "max_output_tokens": maxTokens, "store": false,
		"reasoning": fields{"effort": "low"},
		"input":     []fields{{"role": "system", "content": q.system}, {"role": "user", "content": content}},
	}
	if q.schema != nil {
		body["text"] = fields{"format": fields{"type": "json_schema", "name": "answer", "strict": true, "schema": q.schema}}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.openAIURL+"/v1/responses", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+m.openAIKey)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	var answer struct {
		Status string
		Error  struct{ Type, Code string } // its message can repeat part of the key, so we leave it out
		Output []struct {
			Content []struct{ Type, Text string }
		}
		Usage struct {
			InputTokens  int64 `json:"input_tokens"` // cached ones included
			OutputTokens int64 `json:"output_tokens"`
			Details      struct {
				CachedTokens int64 `json:"cached_tokens"`
			} `json:"input_tokens_details"`
		}
	}
	err = json.NewDecoder(res.Body).Decode(&answer)
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d %s %s", res.StatusCode, answer.Error.Type, answer.Error.Code)
	}
	if err != nil {
		return "", fmt.Errorf("decode: %w", err)
	}
	call.CacheReadTokens = answer.Usage.Details.CachedTokens
	call.InputTokens = answer.Usage.InputTokens - call.CacheReadTokens
	call.OutputTokens = answer.Usage.OutputTokens
	if answer.Status != "completed" {
		return "", fmt.Errorf("stopped early: %s", answer.Status)
	}
	var text strings.Builder
	for _, item := range answer.Output {
		for _, part := range item.Content {
			if part.Type == "refusal" {
				return "", errors.New("the model refused")
			}
			if part.Type == "output_text" {
				text.WriteString(part.Text)
			}
		}
	}
	return clean.Text(text.String()), nil
}

// openAIFile prepares a file for an OpenAI model.
func openAIFile(file []byte) (fields, error) {
	kind, err := fileKind(file)
	if err != nil {
		return nil, err
	}
	data := "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(file)
	switch kind {
	case "application/pdf":
		return fields{"type": "input_file", "filename": "file.pdf", "file_data": data}, nil
	case "text/plain":
		return fields{"type": "input_text", "text": asText(file)}, nil
	}
	return fields{"type": "input_image", "image_url": data}, nil
}
