package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/pricing"
)

func TestGenDryRunQuoteAndMaxCost(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)

	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hello text"}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ds": {Protocol: "deepseek-chat", APIKey: "dk", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	pack := `{"schemaVersion":1,"name":"ds-llm","entries":{"ds/deepseek-chat":{"tiers":[{"inputPerMillion":1.0,"outputPerMillion":2.0}],"estimateTiers":[{"inputPerMillion":1.0,"outputPerMillion":2.0}]}}}`
	if _, _, err := pricing.Install(home, []byte(pack)); err != nil {
		t.Fatal(err)
	}

	// --dry-run includes the quote (estimated, complete thanks to maxTokens).
	var out, errb bytes.Buffer
	if code := run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat",
		"--prompt", "hi", "--extra", "maxTokens=1000", "--dry-run", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("dry-run exit = %d: %s", code, errb.String())
	}
	var planPayload struct {
		Plan struct {
			Quote *pricing.QuoteResult `json:"quote"`
		} `json:"plan"`
		BaseCurrency string `json:"baseCurrency"`
	}
	if err := json.Unmarshal(out.Bytes(), &planPayload); err != nil {
		t.Fatalf("decode plan: %v\n%s", err, out.String())
	}
	if planPayload.BaseCurrency != "USD" {
		t.Fatalf("plan baseCurrency = %q, want USD", planPayload.BaseCurrency)
	}
	q := planPayload.Plan.Quote
	if q == nil || q.Status != pricing.QuoteEstimated || q.Microcredits != 2001 {
		t.Fatalf("plan quote = %+v", q)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatal("dry-run must not call the provider")
	}

	// text-mode dry-run prints the quote line.
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat",
		"--prompt", "hi", "--extra", "maxTokens=1000", "--dry-run"}, &out, &errb); code != ExitOK {
		t.Fatalf("dry-run text exit = %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "quote:") || !strings.Contains(out.String(), "estimated") {
		t.Fatalf("dry-run text output = %s", out.String())
	}

	// --max-cost below the quote refuses before any upstream request.
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat",
		"--prompt", "hi", "--extra", "maxTokens=1000", "--max-cost", "0.0001", "--json"}, &out, &errb); code != ExitError {
		t.Fatalf("max-cost exit = %d, want %d (out=%s)", code, ExitError, out.String())
	}
	if !strings.Contains(out.String(), "max-cost") {
		t.Fatalf("max-cost output = %s", out.String())
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatal("--max-cost must refuse before calling the provider")
	}

	// --max-cost-currency pins the budget currency: quote is 0.002001 CNY, so a
	// CNY 0.001 limit is refused while the default base (USD) would have allowed it.
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat",
		"--prompt", "hi", "--extra", "maxTokens=1000", "--max-cost", "0.001", "--max-cost-currency", "CNY", "--json"}, &out, &errb); code != ExitError {
		t.Fatalf("CNY max-cost exit = %d, want %d (out=%s)", code, ExitError, out.String())
	}
	if !strings.Contains(out.String(), "exceeds the limit 0.001 CNY") {
		t.Fatalf("CNY max-cost output = %s", out.String())
	}
	// A currency without an exchange rate fails closed before any upstream call.
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat",
		"--prompt", "hi", "--extra", "maxTokens=1000", "--max-cost", "1", "--max-cost-currency", "EUR", "--json"}, &out, &errb); code != ExitError {
		t.Fatalf("EUR max-cost exit = %d, want %d (out=%s)", code, ExitError, out.String())
	}
	if !strings.Contains(out.String(), "no exchange rate") || !strings.Contains(out.String(), "EUR") {
		t.Fatalf("EUR max-cost output = %s", out.String())
	}
	// Invalid flag combinations are rejected as usage errors before any call.
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat",
		"--prompt", "hi", "--dry-run", "--max-cost-currency", "cny1", "--json"}, &out, &errb); code != ExitUsage {
		t.Fatalf("invalid max-cost-currency exit = %d, want %d", code, ExitUsage)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatal("budget refusals must not call the provider")
	}

	// A sufficient budget lets the request through; the job records both the
	// quote and the post-run billing. The explicit CNY limit (0.003 CNY) is
	// converted through the USD anchor for the gate.
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat",
		"--prompt", "hi", "--extra", "maxTokens=1000", "--max-cost", "0.003", "--max-cost-currency", "CNY", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("gen exit = %d: %s", code, errb.String())
	}
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("provider hits = %d, want 1", hits)
	}
	list, err := jobs.NewStore(home).List()
	if err != nil {
		t.Fatalf("jobs: %v", err)
	}
	var job jobs.Job
	found := false
	for _, candidate := range list {
		if candidate.Status == jobs.StatusSucceeded {
			job = candidate
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no succeeded job in %v", list)
	}
	if job.Quote == nil || job.Quote.Status != pricing.QuoteEstimated || job.Quote.Microcredits != 2001 {
		t.Fatalf("job quote = %+v", job.Quote)
	}
	if job.Billing == nil || job.Billing.Status != pricing.StatusComputed {
		t.Fatalf("job billing = %+v", job.Billing)
	}
	// 10 input tokens × 1 元/M + 5 output tokens × 2 元/M = 0.00002 元 = 20 microcredits
	if job.Billing.CostMicros != 20 {
		t.Fatalf("job billing cost = %d, want 20", job.Billing.CostMicros)
	}

	// task show prints the quote and the billed-vs-quote variance.
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "show", job.ID}, &out, &errb); code != ExitOK {
		t.Fatalf("task show exit = %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "quote:") || !strings.Contains(out.String(), "variance:") {
		t.Fatalf("task show output = %s", out.String())
	}
}
