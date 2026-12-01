package extractor

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

type HTTPJSONExtractor struct {
	endpoint, model, key string
	disabled             bool
	client               *http.Client
}

func NewHTTPJSONExtractor(disabled bool) *HTTPJSONExtractor {
	base := strings.TrimRight(os.Getenv("LLM_BASE_URL"), "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	if !strings.HasSuffix(base, "/chat/completions") {
		base += "/chat/completions"
	}
	return &HTTPJSONExtractor{
		endpoint: base, model: os.Getenv("LLM_MODEL"), key: os.Getenv("LLM_API_KEY"), disabled: disabled,
		client: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

func (e *HTTPJSONExtractor) FallbackOnly() bool {
	return e.disabled || e.model == "" || e.key == ""
}

func (e *HTTPJSONExtractor) Extract(ctx context.Context, message CitizenMessage) (Extraction, error) {
	if !e.FallbackOnly() {
		body, err := json.Marshal(map[string]any{
			"model":  e.model,
			"stream": false,
			"messages": []map[string]string{
				{"role": "system", "content": systemPrompt},
				{"role": "user", "content": citizenPrompt(message.Text)},
			},
			"response_format": map[string]any{
				"type":        "json_schema",
				"json_schema": map[string]any{"name": "citizen_report", "strict": true, "schema": json.RawMessage(schema)},
			},
		})
		if err != nil {
			return Extraction{}, err
		}
		for attempt := 0; attempt < 2 && ctx.Err() == nil; attempt++ {
			result, valid, retry := e.request(ctx, body)
			if valid {
				return result, nil
			}
			if !retry {
				break
			}
		}
	}
	return (KeywordFallbackExtractor{}).Extract(message.Text), nil
}

func (e *HTTPJSONExtractor) request(ctx context.Context, body []byte) (Extraction, bool, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.endpoint, bytes.NewReader(body))
	if err != nil {
		return Extraction{}, false, false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.key)
	response, err := e.client.Do(req)
	if err != nil {
		timeout, ok := err.(net.Error)
		return Extraction{}, false, ok && timeout.Timeout()
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Extraction{}, false, false
	}
	var envelope struct {
		Choices []struct {
			Message struct{ Content string }
		}
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 128*1024)).Decode(&envelope); err != nil || len(envelope.Choices) == 0 {
		return Extraction{}, false, true
	}
	result, err := decodeExtraction(envelope.Choices[0].Message.Content)
	return result, err == nil, err != nil
}
