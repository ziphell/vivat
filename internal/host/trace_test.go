package host

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/trace"
)

func TestHostTraceRedactsSecretsAndSummarizesMedia(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"data":"` + strings.Repeat("QUJD", 400) + `","usage":{"prompt_tokens":12,"total_tokens":34}}`))
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "trace.jsonl")
	logger, err := trace.New(path)
	if err != nil {
		t.Fatal(err)
	}
	h := New()
	h.SetTrace(logger)
	_, _, _, err = h.do(context.Background(),
		Provider{ID: "p", ProtocolID: "p", BaseURL: srv.URL, APIKey: "sk-secret-key"},
		protocol.RequestSpec{
			Method: "POST", Path: "/v1/things", ContentType: "application/json",
			Query: map[string][]string{"api_key": {"secret-query"}, "model_name": {"m1"}},
			Body: map[string]any{
				"prompt": "hello",
				"apiKey": "sk-body-secret",
				"audio":  "data:audio/mpeg;base64," + strings.Repeat("A", 5000),
			},
			Auth: protocol.ManifestAuth{Type: "bearer", Header: "Authorization"},
		})
	if err != nil {
		t.Fatal(err)
	}
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("trace lines = %d: %s", len(lines), string(data))
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["kind"] != "http" || entry["status"] != float64(200) || entry["method"] != "POST" {
		t.Fatalf("trace header = %#v", entry)
	}
	raw := string(data)
	if strings.Contains(raw, "sk-secret-key") || strings.Contains(raw, "sk-body-secret") || strings.Contains(raw, "secret-query") {
		t.Fatalf("trace leaked a secret: %s", raw)
	}
	if !strings.Contains(raw, `"Authorization":"<redacted>"`) || !strings.Contains(raw, `"apiKey":"<redacted>"`) {
		t.Fatalf("secrets not redacted: %s", raw)
	}
	if !strings.Contains(raw, "model_name=m1") {
		t.Fatalf("non-sensitive query value missing: %s", raw)
	}
	reqBody := entry["requestBody"].(map[string]any)
	if !strings.HasPrefix(reqBody["audio"].(string), "data:audio/mpeg;base64,…") {
		t.Fatalf("data URL not summarized: %#v", reqBody["audio"])
	}
	respBody := entry["responseBody"].(map[string]any)
	if !strings.Contains(respBody["data"].(string), "…(") {
		t.Fatalf("long response body not truncated: %#v", respBody["data"])
	}
	usage := respBody["usage"].(map[string]any)
	if usage["total_tokens"] != float64(34) || usage["prompt_tokens"] != float64(12) {
		t.Fatalf("token usage counters were altered: %#v", usage)
	}
	if _, ok := entry["durationMs"]; !ok {
		t.Fatalf("duration missing: %#v", entry)
	}
}
