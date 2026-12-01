package extractor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/januarsyah901/pocong-patrol/internal/domain"
)

func TestHTTPExtractorRequestsNonStreamingJSONSchema(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Stream         *bool `json:"stream"`
			ResponseFormat struct {
				Type string `json:"type"`
			} `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error("invalid request JSON")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if request.Stream == nil || *request.Stream || request.ResponseFormat.Type != "json_schema" {
			t.Error("expected explicit non-streaming JSON schema request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"is_report\":true,\"category\":\"lampu_jalan\",\"severity\":\"sedang\",\"summary\":\"Lampu mati\",\"location_text\":\"Kampus UII\",\"has_enough_location\":true,\"duration_hint\":null,\"confidence\":0.9}"}}]}`))
	}))
	defer server.Close()
	t.Setenv("LLM_BASE_URL", server.URL)
	t.Setenv("LLM_MODEL", "fixture")
	engine := NewHTTPJSONExtractor(false)
	engine.key = "fixture"

	got, err := engine.Extract(context.Background(), CitizenMessage{Text: "Lampu mati depan Kampus UII"})
	if err != nil || got.NeedsReview || got.Category != domain.CategoryLampuJalan {
		t.Fatalf("expected structured extraction, got %+v, err = %v", got, err)
	}
}
