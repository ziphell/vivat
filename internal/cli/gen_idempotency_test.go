package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestGenLocalIdempotencyReplayCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_GEN_INLINE", "1")

	var mu sync.Mutex
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"idempotent hello"}}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	callCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return calls
	}
	type genPayload struct {
		OK       bool   `json:"ok"`
		Status   string `json:"status"`
		Text     string `json:"text"`
		Replayed bool   `json:"replayed"`
		Job      struct {
			ID string `json:"id"`
		} `json:"job"`
	}
	runGen := func(args ...string) (int, genPayload, string, string) {
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		var payload genPayload
		_ = json.Unmarshal(out.Bytes(), &payload)
		return code, payload, out.String(), errb.String()
	}
	base := []string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat", "--json"}

	code, first, out, errs := runGen(append(base, "--prompt", "hi", "--idempotency-key", "fixed-key-123456")...)
	if code != ExitOK || first.Status != "succeeded" || first.Replayed || first.Job.ID == "" || callCount() != 1 {
		t.Fatalf("first: code=%d payload=%+v out=%s err=%s calls=%d", code, first, out, errs, callCount())
	}
	code, second, out, errs := runGen(append(base, "--prompt", "hi", "--idempotency-key", "fixed-key-123456")...)
	if code != ExitOK || !second.Replayed || second.Job.ID != first.Job.ID || second.Text != "idempotent hello" || callCount() != 1 {
		t.Fatalf("replay: code=%d payload=%+v out=%s err=%s calls=%d", code, second, out, errs, callCount())
	}
	code, _, out, errs = runGen(append(base, "--prompt", "changed", "--idempotency-key", "fixed-key-123456")...)
	if code != ExitError || !strings.Contains(errs+out, "idempotency key") || callCount() != 1 {
		t.Fatalf("conflict: code=%d out=%s err=%s calls=%d", code, out, errs, callCount())
	}
	// Background replay reports the existing job without launching a helper.
	code, bg, out, errs := runGen(append(base, "--prompt", "hi", "--idempotency-key", "fixed-key-123456", "--background")...)
	if code != ExitOK || !bg.Replayed || bg.Job.ID != first.Job.ID || callCount() != 1 {
		t.Fatalf("background replay: code=%d out=%s err=%s", code, out, errs)
	}
	// auto replays identical content and runs once.
	code, a1, out, errs := runGen(append(base, "--prompt", "auto hi", "--idempotency-key", "auto")...)
	if code != ExitOK || a1.Replayed || callCount() != 2 {
		t.Fatalf("auto first: code=%d out=%s err=%s calls=%d", code, out, errs, callCount())
	}
	code, a2, out, errs := runGen(append(base, "--prompt", "auto hi", "--idempotency-key", "auto")...)
	if code != ExitOK || !a2.Replayed || a2.Job.ID != a1.Job.ID || callCount() != 2 {
		t.Fatalf("auto replay: code=%d out=%s err=%s calls=%d", code, out, errs, callCount())
	}
}
