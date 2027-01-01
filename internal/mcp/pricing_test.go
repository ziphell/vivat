package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pricing"
)

func TestGenerateQuoteAndMaxCostMCP(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	t.Setenv("VIVAT_GEN_INLINE", "1")

	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hello"}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	pack := `{"schemaVersion":1,"name":"ds-llm","entries":{"ds/deepseek-chat":{"tiers":[{"inputPerMillion":1.0,"outputPerMillion":2.0}],"estimateTiers":[{"inputPerMillion":1.0,"outputPerMillion":2.0}]}}}`
	if _, _, err := pricing.Install(home, []byte(pack)); err != nil {
		t.Fatal(err)
	}
	base := func() map[string]any {
		return map[string]any{
			"capability": "text", "provider": "ds", "model": "deepseek-chat", "prompt": "hi",
			"extra": map[string]any{"maxTokens": float64(1000)},
		}
	}

	// dry_run returns the plan with a quote.
	args := base()
	args["dry_run"] = true
	text, isErr := handleGenerate(context.Background(), args)
	if isErr || !strings.Contains(text, `"quote"`) || !strings.Contains(text, `"estimated"`) || !strings.Contains(text, `"microcredits":2001`) {
		t.Fatalf("dry_run response = %s", text)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatal("dry_run must not call the provider")
	}

	// negative max_cost rejected before any request.
	args = base()
	args["max_cost"] = float64(-1)
	if text, isErr := handleGenerate(context.Background(), args); !isErr || !strings.Contains(text, "max_cost must be zero or positive") {
		t.Fatalf("negative max_cost = %s", text)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatal("negative max_cost must not call the provider")
	}

	// max_cost below the quote is refused before any request.
	args = base()
	args["max_cost"] = float64(0.0001)
	if text, isErr := handleGenerate(context.Background(), args); !isErr || !strings.Contains(text, "max-cost") {
		t.Fatalf("low max_cost = %s", text)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatal("--max-cost path must refuse before calling the provider")
	}

	// max_cost_currency pins the budget currency: CNY 0.001 < quote 0.002001 CNY.
	args = base()
	args["max_cost"] = float64(0.001)
	args["max_cost_currency"] = "CNY"
	if text, isErr := handleGenerate(context.Background(), args); !isErr || !strings.Contains(text, "exceeds the limit 0.001 CNY") {
		t.Fatalf("low CNY max_cost = %s", text)
	}
	// Missing exchange rate fails closed before any provider call.
	args = base()
	args["max_cost"] = float64(1)
	args["max_cost_currency"] = "EUR"
	if text, isErr := handleGenerate(context.Background(), args); !isErr || !strings.Contains(text, "no exchange rate") {
		t.Fatalf("missing rate max_cost = %s", text)
	}
	// Invalid code is rejected as an argument error.
	args = base()
	args["max_cost"] = float64(1)
	args["max_cost_currency"] = "cny1"
	if text, isErr := handleGenerate(context.Background(), args); !isErr || !strings.Contains(text, "max_cost_currency") {
		t.Fatalf("invalid max_cost_currency = %s", text)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatal("refused max_cost_currency calls must not call the provider")
	}

	// sufficient max_cost lets the request run; the job carries quote + billing.
	args = base()
	args["max_cost"] = float64(1)
	text, isErr = handleGenerate(context.Background(), args)
	if isErr || atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("generate with max_cost: isErr=%v hits=%d text=%s", isErr, hits, text)
	}
	if !strings.Contains(text, `"billing"`) || !strings.Contains(text, `"quote"`) {
		t.Fatalf("generate response missing quote/billing: %s", text)
	}
}
