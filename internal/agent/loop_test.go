package agent

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/agentllm"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/host"
	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func testAgentConfig() *config.Config {
	return &config.Config{
		Providers: map[string]config.Provider{
			"p": {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"m"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "p/m"}},
	}
}

func toolCallResult(id, name, argsJSON string, text string) *agentllm.Result {
	res := &agentllm.Result{Text: text, Provider: "p", Model: "m", Protocol: "deepseek-chat"}
	res.ToolCalls = []agentllm.ToolCall{{ID: id, Name: name, Arguments: argsJSON}}
	return res
}

func TestLoopToolCallMemorySkillReport(t *testing.T) {
	home := t.TempDir()
	s, err := CreateSession(home)
	if err != nil {
		t.Fatal(err)
	}
	var seen [][]agentllm.Message
	calls := 0
	fakeChat := func(_ context.Context, _ *config.Config, req agentllm.Request) (*agentllm.Result, error) {
		seen = append(seen, req.Messages)
		calls++
		switch calls {
		case 1:
			return toolCallResult("call_1", "memory", `{"action":"append","text":"user prefers Seed Audio for music"}`, ""), nil
		case 2:
			return toolCallResult("call_2", "skill", `{"name":"vivat-workflow"}`, ""), nil
		default:
			return toolCallResult("call_3", "report", `{"status":"ok","summary":"saved preference and read the workflow"}`, ""), nil
		}
	}
	var events []Event
	res, err := Run(context.Background(), testAgentConfig(), Options{
		Home: home, Session: s, Chat: fakeChat,
		Approver: AutoApprover{Allow: true},
		Emit:     func(ev Event) { events = append(events, ev) },
	}, "I like Seed Audio for music; remember that")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Status != "ok" || !strings.Contains(res.Text, "saved preference") {
		t.Fatalf("result = %+v", res)
	}
	if res.Steps != 3 || res.ToolCalls != 3 {
		t.Fatalf("steps/toolCalls = %d/%d", res.Steps, res.ToolCalls)
	}
	// System prompt carries the skill catalog and the run rules.
	sys := seen[0][0]
	if sys.Role != "system" || !strings.Contains(sys.Content, "Skills (catalog)") || !strings.Contains(sys.Content, "vivat-workflow") {
		t.Fatalf("system prompt missing skill catalog: %q", sys.Content)
	}
	// The memory write landed on disk; the system prompt stays stable within the
	// turn (memory/skills are snapshotted when the prompt starts).
	mem, _ := ReadMemory(home)
	if !strings.Contains(mem, "Seed Audio") {
		t.Fatalf("memory = %q", mem)
	}
	if seen[1][0].Content != seen[0][0].Content {
		t.Fatalf("system prompt changed mid-turn")
	}
	if p := BuildSystemPrompt(PromptOptions{Memory: mem}); !strings.Contains(p, "Seed Audio") {
		t.Fatalf("memory not injected into a new prompt")
	}
	// The skill tool returned the bundled body as a tool message.
	foundSkill := false
	for _, m := range seen[2] {
		if m.Role == "tool" && m.Name == "skill" && strings.Contains(m.Content, "Assets are the currency") {
			foundSkill = true
		}
	}
	if !foundSkill {
		t.Fatalf("skill body missing from messages: %+v", seen[2])
	}
	// Final event emitted with the envelope format.
	last := events[len(events)-1]
	if last.Type != "final" || last.Format != "vivat.cli-agent@1" || last.Status != "ok" || last.Session != s.ID {
		t.Fatalf("final event = %+v", last)
	}
	// Session recorded the full sequence.
	loaded, _ := LoadSession(home, s.ID)
	if len(loaded.Entries) != 7 { // user + 3*(assistant + result) ... report result added then break -> 1+2+2+2 = 7
		t.Fatalf("entries = %d: %+v", len(loaded.Entries), loaded.Entries)
	}
}

func TestLoopMaxSteps(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	fakeChat := func(_ context.Context, _ *config.Config, _ agentllm.Request) (*agentllm.Result, error) {
		return toolCallResult("c", "skill", `{"name":"vivat-workflow"}`, ""), nil
	}
	res, err := Run(context.Background(), testAgentConfig(), Options{Home: home, Session: s, MaxSteps: 2, Chat: fakeChat}, "loop forever")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "max_steps" || res.Steps != 2 {
		t.Fatalf("result = %+v", res)
	}
}

func TestLoopInterrupted(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	ctx, cancel := context.WithCancel(context.Background())
	fakeChat := func(c context.Context, _ *config.Config, _ agentllm.Request) (*agentllm.Result, error) {
		cancel()
		<-c.Done()
		return nil, c.Err()
	}
	res, err := Run(ctx, testAgentConfig(), Options{Home: home, Session: s, Chat: fakeChat}, "cancel me")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Status != "interrupted" {
		t.Fatalf("status = %q", res.Status)
	}
}

func TestLoopApprovalDenyAndAllow(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	var execCount int32
	spendTool := &toolBinding{
		Name:     "vivat_fake_spend",
		Classify: func(map[string]any) toolbox.Kind { return toolbox.KindSpend },
		Execute: func(context.Context, map[string]any) (string, bool) {
			atomic.AddInt32(&execCount, 1)
			return `{"ok":true,"billing":{"status":"computed","costMicrocredits":100}}`, false
		},
	}
	step := 0
	fakeChat := func(_ context.Context, _ *config.Config, _ agentllm.Request) (*agentllm.Result, error) {
		step++
		if step == 1 {
			return toolCallResult("c1", "vivat_fake_spend", `{"prompt":"x"}`, ""), nil
		}
		return &agentllm.Result{Text: "done"}, nil
	}
	mkRunner := func(a Approver) *runner {
		return &runner{
			cfg: testAgentConfig(), home: home, session: s,
			opts:     Options{Home: home, Session: s, Approver: a},
			table:    map[string]*toolBinding{"vivat_fake_spend": spendTool},
			order:    []string{"vivat_fake_spend"},
			maxSteps: 5, chatFn: fakeChat, providerID: "p", modelID: "m",
		}
	}
	// Denied: tool not executed, denial returned to the model, loop still ends.
	res, err := mkRunner(AutoApprover{Allow: false}).loop(context.Background(), "sys")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "ok" || atomic.LoadInt32(&execCount) != 0 {
		t.Fatalf("denied run status=%s exec=%d", res.Status, execCount)
	}
	if !strings.Contains(res.Text, "done") {
		t.Fatalf("text = %q", res.Text)
	}
	// The denial was recorded as an error tool result.
	loaded, _ := LoadSession(home, s.ID)
	foundDenied := false
	for _, e := range loaded.Entries {
		if e.Type == EntryToolResult && e.IsError && strings.Contains(e.Content, "approval denied") {
			foundDenied = true
		}
	}
	if !foundDenied {
		t.Fatalf("approval denial not recorded: %+v", loaded.Entries)
	}

	// Allowed: tool executed.
	s2, _ := CreateSession(home)
	step = 0
	r2 := mkRunner(AutoApprover{Allow: true})
	r2.session = s2
	r2.opts.Session = s2
	if _, err := r2.loop(context.Background(), "sys"); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&execCount) != 1 {
		t.Fatalf("allowed exec count = %d", execCount)
	}
}

func TestLoopBudgetExhaustion(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	var execCount int32
	spendTool := &toolBinding{
		Name:     "vivat_fake_spend",
		Classify: func(map[string]any) toolbox.Kind { return toolbox.KindSpend },
		Execute: func(context.Context, map[string]any) (string, bool) {
			atomic.AddInt32(&execCount, 1)
			return `{"ok":true,"billing":{"status":"computed","costMicrocredits":600000}}`, false
		},
	}
	step := 0
	fakeChat := func(_ context.Context, _ *config.Config, _ agentllm.Request) (*agentllm.Result, error) {
		step++
		if step <= 3 {
			return toolCallResult("c", "vivat_fake_spend", `{}`, ""), nil
		}
		return &agentllm.Result{Text: "done"}, nil
	}
	r := &runner{
		cfg: testAgentConfig(), home: home, session: s,
		opts:     Options{Home: home, Session: s, Approver: AutoApprover{Allow: true}, MaxCost: 1},
		table:    map[string]*toolBinding{"vivat_fake_spend": spendTool},
		order:    []string{"vivat_fake_spend"},
		maxSteps: 6, chatFn: fakeChat, providerID: "p", modelID: "m", maxMicros: 1_000_000,
	}
	res, err := r.loop(context.Background(), "sys")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "ok" {
		t.Fatalf("status = %q", res.Status)
	}
	// Call 1: 600k spent. Call 2: 600k spent (1.2M total). Call 3: blocked pre-call.
	if got := atomic.LoadInt32(&execCount); got != 2 {
		t.Fatalf("exec count = %d, want 2 (third call blocked by budget)", got)
	}
	loaded, _ := LoadSession(home, s.ID)
	foundExhausted := false
	for _, e := range loaded.Entries {
		if e.Type == EntryToolResult && e.IsError && strings.Contains(e.Content, "budget exhausted") {
			foundExhausted = true
		}
	}
	if !foundExhausted {
		t.Fatalf("budget exhaustion not recorded: %+v", loaded.Entries)
	}
}

func TestLoopParallelToolOrder(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	readTool := func(name, out string, delay time.Duration) *toolBinding {
		return &toolBinding{
			Name:     name,
			Classify: func(map[string]any) toolbox.Kind { return toolbox.KindRead },
			Execute: func(context.Context, map[string]any) (string, bool) {
				time.Sleep(delay)
				return out, false
			},
		}
	}
	step := 0
	fakeChat := func(_ context.Context, _ *config.Config, _ agentllm.Request) (*agentllm.Result, error) {
		step++
		if step == 1 {
			return &agentllm.Result{ToolCalls: []agentllm.ToolCall{
				{ID: "c1", Name: "slow", Arguments: `{}`},
				{ID: "c2", Name: "fast", Arguments: `{}`},
			}}, nil
		}
		return &agentllm.Result{Text: "done"}, nil
	}
	r := &runner{
		cfg: testAgentConfig(), home: home, session: s,
		opts: Options{Home: home, Session: s, Approver: AutoApprover{Allow: true}},
		table: map[string]*toolBinding{
			"slow": readTool("slow", "slow-out", 60*time.Millisecond),
			"fast": readTool("fast", "fast-out", 5*time.Millisecond),
		},
		order: []string{"slow", "fast"}, maxSteps: 4, chatFn: fakeChat, providerID: "p", modelID: "m",
	}
	if _, err := r.loop(context.Background(), "sys"); err != nil {
		t.Fatal(err)
	}
	loaded, _ := LoadSession(home, s.ID)
	var results []string
	for _, e := range loaded.Entries {
		if e.Type == EntryToolResult {
			results = append(results, e.Name+":"+e.Content)
		}
	}
	if len(results) != 2 || results[0] != "slow:slow-out" || results[1] != "fast:fast-out" {
		t.Fatalf("tool results order = %v", results)
	}
}

func TestExtractCostMicros(t *testing.T) {
	cases := []struct {
		text string
		want int64
	}{
		{`{"ok":true,"billing":{"costMicrocredits":123}}`, 123},
		{`{"job":{"billing":{"costMicrocredits":456}}}`, 456},
		{`{"job":{"quote":{"microcredits":789}}}`, 789},
		{`{"nope":true}`, 0},
		{`not json`, 0},
	}
	for _, tc := range cases {
		if got := extractCostMicros(tc.text); got != tc.want {
			t.Errorf("extractCostMicros(%s) = %d, want %d", tc.text, got, tc.want)
		}
	}
}

func TestMemoryToolAndSkillToolViaLoop(t *testing.T) {
	home := t.TempDir()
	tbl, order, err := buildToolTable(testAgentConfig(), home, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, n := range order {
		found[n] = true
	}
	for _, want := range []string{"memory", "skill", "note", "session_search", "report", "vivat_generate", "vivat_models"} {
		if !found[want] {
			t.Errorf("tool table missing %s (has %v)", want, order)
		}
	}
	// memory read -> append -> read
	out, isErr := tbl["memory"].Execute(context.Background(), map[string]any{"action": "read"})
	if isErr || !strings.Contains(out, "memoryLimit") {
		t.Fatalf("memory read = %s %v", out, isErr)
	}
	if _, isErr := tbl["memory"].Execute(context.Background(), map[string]any{"action": "append", "text": "likes timelines"}); isErr {
		t.Fatal("memory append failed")
	}
	out, _ = tbl["memory"].Execute(context.Background(), map[string]any{"action": "read"})
	var parsed map[string]any
	_ = json.Unmarshal([]byte(out), &parsed)
	if !strings.Contains(parsed["memory"].(string), "likes timelines") {
		t.Fatalf("memory read after append = %s", out)
	}
	// unknown skill errors with the available list
	out, isErr = tbl["skill"].Execute(context.Background(), map[string]any{"name": "nope"})
	if !isErr || !strings.Contains(out, "vivat-workflow") {
		t.Fatalf("unknown skill = %s %v", out, isErr)
	}
	// policy classification for catalog tools comes from the toolbox policy
	if k := tbl["vivat_generate"].Classify(map[string]any{}); k != toolbox.KindSpend {
		t.Fatalf("generate kind = %s", k)
	}
	if k := tbl["vivat_asset"].Classify(map[string]any{"action": "list"}); k != toolbox.KindRead {
		t.Fatalf("asset list kind = %s", k)
	}
}

func TestLoopTimeoutStatusAndEntry(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	fakeChat := func(c context.Context, _ *config.Config, _ agentllm.Request) (*agentllm.Result, error) {
		<-c.Done()
		return nil, c.Err()
	}
	res, err := Run(ctx, testAgentConfig(), Options{Home: home, Session: s, Chat: fakeChat, FixedPrompt: "sys"}, "slow task")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Status != "timeout" {
		t.Fatalf("status = %q, want timeout", res.Status)
	}
	if len(res.Usage) == 0 || res.Usage["estimated"] != true {
		t.Fatalf("usage = %#v", res.Usage)
	}
	loaded, _ := LoadSession(home, s.ID)
	found := false
	for _, e := range loaded.Entries {
		if e.Type == EntryInterrupted {
			found = true
			if e.UsageSource != "estimated" || len(e.Usage) == 0 {
				t.Fatalf("interrupted entry = %+v", e)
			}
			if input, _ := pricingInput(e.Usage); input <= 0 {
				t.Fatalf("interrupted entry should record estimated input tokens: %+v", e.Usage)
			}
		}
	}
	if !found {
		t.Fatalf("no interrupted entry recorded: %+v", loaded.Entries)
	}
}

func pricingInput(usage map[string]any) (int64, int64) {
	u := pricing.NormalizeUsage(usage)
	return u.TotalInputTokens(), u.OutputTokens
}

func TestLoopUsageReportedVsEstimated(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	var events []Event
	reported := func(_ context.Context, _ *config.Config, _ agentllm.Request) (*agentllm.Result, error) {
		return &agentllm.Result{
			Text: "hello", Usage: map[string]any{"prompt_tokens": float64(100), "completion_tokens": float64(20), "total_tokens": float64(120)},
		}, nil
	}
	res, err := Run(context.Background(), testAgentConfig(), Options{
		Home: home, Session: s, Chat: reported, FixedPrompt: "sys",
		Emit: func(ev Event) { events = append(events, ev) },
	}, "say hi")
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage["inputTokens"] != int64(100) || res.Usage["outputTokens"] != int64(20) || res.Usage["estimated"] != false {
		t.Fatalf("reported usage = %#v", res.Usage)
	}
	// session assistant entry records usage + source
	loaded, _ := LoadSession(home, s.ID)
	assistantFound := false
	for _, e := range loaded.Entries {
		if e.Type == EntryMessage && e.Role == "assistant" {
			assistantFound = true
			if e.UsageSource != "reported" || e.Usage["prompt_tokens"] != float64(100) {
				t.Fatalf("assistant entry usage = %+v", e)
			}
		}
	}
	if !assistantFound {
		t.Fatal("no assistant entry")
	}
	// usage event emitted with source reported, and final event carries totals
	sawUsage, sawTotals := false, false
	for _, ev := range events {
		if ev.Type == "usage" && ev.UsageSource == "reported" {
			sawUsage = true
		}
		if ev.Type == "final" && ev.Totals != nil {
			sawTotals = true
		}
	}
	if !sawUsage || !sawTotals {
		t.Fatalf("events missing usage/totals: %+v", events)
	}

	// Estimated when the provider returns no usage.
	home2 := t.TempDir()
	s2, _ := CreateSession(home2)
	noUsage := func(_ context.Context, _ *config.Config, _ agentllm.Request) (*agentllm.Result, error) {
		return &agentllm.Result{Text: "made up answer"}, nil
	}
	res2, err := Run(context.Background(), testAgentConfig(), Options{Home: home2, Session: s2, Chat: noUsage, FixedPrompt: "sys"}, "say hi")
	if err != nil {
		t.Fatal(err)
	}
	if res2.Usage["estimated"] != true {
		t.Fatalf("estimated usage = %#v", res2.Usage)
	}
	if in, _ := res2.Usage["inputTokens"].(int64); in <= 0 {
		t.Fatalf("estimated input tokens missing: %#v", res2.Usage)
	}
	loaded2, _ := LoadSession(home2, s2.ID)
	for _, e := range loaded2.Entries {
		if e.Type == EntryMessage && e.Role == "assistant" && e.UsageSource != "estimated" {
			t.Fatalf("assistant entry source = %q", e.UsageSource)
		}
	}
}

func TestLoopReportPairsRemainingToolCalls(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	tbl, order, err := buildToolTable(testAgentConfig(), home, s)
	if err != nil {
		t.Fatal(err)
	}
	var spendCount int32
	tbl["vivat_fake_spend"] = &toolBinding{
		Name:     "vivat_fake_spend",
		Classify: func(map[string]any) toolbox.Kind { return toolbox.KindSpend },
		Execute: func(context.Context, map[string]any) (string, bool) {
			atomic.AddInt32(&spendCount, 1)
			return `{"ok":true}`, false
		},
	}
	order = append(order, "vivat_fake_spend")
	step := 0
	fakeChat := func(_ context.Context, _ *config.Config, _ agentllm.Request) (*agentllm.Result, error) {
		step++
		if step == 1 {
			return &agentllm.Result{ToolCalls: []agentllm.ToolCall{
				{ID: "c1", Name: "report", Arguments: `{"status":"ok","summary":"finished early"}`},
				{ID: "c2", Name: "vivat_fake_spend", Arguments: `{}`},
			}}, nil
		}
		return &agentllm.Result{Text: "should not be called"}, nil
	}
	r := &runner{
		cfg: testAgentConfig(), home: home, session: s,
		opts:  Options{Home: home, Session: s, Approver: AutoApprover{Allow: true}},
		table: tbl, order: order, maxSteps: 4, chatFn: fakeChat, providerID: "p", modelID: "m",
	}
	res, err := r.loop(context.Background(), "sys")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "ok" || !strings.Contains(res.Text, "finished early") {
		t.Fatalf("result = %+v", res)
	}
	if res.ReportStatus != "ok" {
		t.Fatalf("report status = %q", res.ReportStatus)
	}
	if atomic.LoadInt32(&spendCount) != 0 {
		t.Fatalf("spend tool should be skipped after report, calls=%d", spendCount)
	}
	loaded, _ := LoadSession(home, s.ID)
	assistantCalls := 0
	results := 0
	sawSkipped := false
	for _, e := range loaded.Entries {
		if e.Type == EntryMessage && e.Role == "assistant" {
			assistantCalls += len(e.ToolCalls)
		}
		if e.Type == EntryToolResult {
			results++
			if e.ToolCallID == "c2" && strings.Contains(e.Content, "skipped") {
				sawSkipped = true
			}
		}
	}
	if assistantCalls != 2 || results != 2 || !sawSkipped {
		t.Fatalf("dangling tool calls: calls=%d results=%d skipped=%v entries=%+v", assistantCalls, results, sawSkipped, loaded.Entries)
	}
}

func TestLoopRetriesTransientModelError(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	oldDelay := modelRetryDelay
	modelRetryDelay = time.Millisecond
	defer func() { modelRetryDelay = oldDelay }()
	var calls int32
	fakeChat := func(_ context.Context, _ *config.Config, _ agentllm.Request) (*agentllm.Result, error) {
		if atomic.AddInt32(&calls, 1) == 1 {
			return nil, &host.HTTPError{StatusCode: 429, Message: "rate limited"}
		}
		return &agentllm.Result{Text: "recovered"}, nil
	}
	var events []Event
	res, err := Run(context.Background(), testAgentConfig(), Options{
		Home: home, Session: s, Chat: fakeChat, FixedPrompt: "sys",
		Emit: func(ev Event) { events = append(events, ev) },
	}, "hi")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Text != "recovered" || atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("text=%q calls=%d", res.Text, calls)
	}
	sawRetry := false
	for _, ev := range events {
		if ev.Type == "retry" {
			sawRetry = true
		}
	}
	if !sawRetry {
		t.Fatalf("no retry event: %+v", events)
	}
}

func TestLoopDoesNotRetryClientError(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	var calls int32
	fakeChat := func(_ context.Context, _ *config.Config, _ agentllm.Request) (*agentllm.Result, error) {
		atomic.AddInt32(&calls, 1)
		return nil, &host.HTTPError{StatusCode: 400, Message: "bad request"}
	}
	if _, err := Run(context.Background(), testAgentConfig(), Options{Home: home, Session: s, Chat: fakeChat, FixedPrompt: "sys"}, "hi"); err == nil {
		t.Fatal("expected error")
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("400 must not be retried; calls=%d", calls)
	}
}

func TestLoopToolTimeout(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	slowTool := &toolBinding{
		Name:     "slow_tool",
		Classify: func(map[string]any) toolbox.Kind { return toolbox.KindRead },
		Execute: func(ctx context.Context, _ map[string]any) (string, bool) {
			<-ctx.Done()
			return `{"error":"gave up"}`, true
		},
	}
	step := 0
	fakeChat := func(_ context.Context, _ *config.Config, _ agentllm.Request) (*agentllm.Result, error) {
		step++
		if step == 1 {
			return &agentllm.Result{ToolCalls: []agentllm.ToolCall{{ID: "c1", Name: "slow_tool", Arguments: "{}"}}}, nil
		}
		return &agentllm.Result{Text: "done"}, nil
	}
	r := &runner{
		cfg: testAgentConfig(), home: home, session: s,
		opts:  Options{Home: home, Session: s, Approver: AutoApprover{Allow: true}, ToolTimeout: 25 * time.Millisecond},
		table: map[string]*toolBinding{"slow_tool": slowTool}, order: []string{"slow_tool"},
		maxSteps: 3, chatFn: fakeChat, providerID: "p", modelID: "m",
	}
	res, err := r.loop(context.Background(), "sys")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "ok" {
		t.Fatalf("status = %q", res.Status)
	}
	loaded, _ := LoadSession(home, s.ID)
	foundTimeout := false
	for _, e := range loaded.Entries {
		if e.Type == EntryToolResult && e.IsError && strings.Contains(e.Content, "timed out") {
			foundTimeout = true
		}
	}
	if !foundTimeout {
		t.Fatalf("tool timeout not recorded: %+v", loaded.Entries)
	}
}

func TestLoopContextCompaction(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	// Seed enough old conversation to exceed a small budget.
	for i := 0; i < 16; i++ {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		_, _ = s.Append(Entry{Type: EntryMessage, Role: role, Content: "OLDMARKER " + strings.Repeat("padding text ", 300)})
	}
	var calls int32
	var lastNormal []agentllm.Message
	fakeChat := func(_ context.Context, _ *config.Config, req agentllm.Request) (*agentllm.Result, error) {
		atomic.AddInt32(&calls, 1)
		if len(req.Tools) == 0 {
			// summarization call
			return &agentllm.Result{
				Text:  "SUMMARY_KEEP_ASSET asset_abc123",
				Usage: map[string]any{"prompt_tokens": float64(50), "completion_tokens": float64(10)},
			}, nil
		}
		lastNormal = req.Messages
		return &agentllm.Result{Text: "final answer"}, nil
	}
	var events []Event
	res, err := Run(context.Background(), testAgentConfig(), Options{
		Home: home, Session: s, Chat: fakeChat, FixedPrompt: "sys",
		ContextBudgetTokens: 12000,
		Emit:                func(ev Event) { events = append(events, ev) },
	}, "continue the work")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "ok" || res.Text != "final answer" {
		t.Fatalf("result = %+v", res)
	}
	sawCompaction := false
	for _, ev := range events {
		if ev.Type == "compaction" {
			sawCompaction = true
		}
	}
	if !sawCompaction {
		t.Fatalf("no compaction event: %+v", events)
	}
	loaded, _ := LoadSession(home, s.ID)
	summaryFound := false
	for _, e := range loaded.Entries {
		if e.Type == EntrySummary && strings.Contains(e.Content, "SUMMARY_KEEP_ASSET") {
			summaryFound = true
			if e.UsageSource != "reported" {
				t.Fatalf("summary usage source = %q", e.UsageSource)
			}
		}
	}
	if !summaryFound {
		t.Fatalf("summary entry missing: %d entries", len(loaded.Entries))
	}
	// The next model request starts from the summary, not the old entries.
	if len(lastNormal) == 0 {
		t.Fatal("no normal model call captured")
	}
	joined := ""
	for _, m := range lastNormal {
		joined += m.Content
	}
	if !strings.Contains(joined, "SUMMARY_KEEP_ASSET") {
		t.Fatalf("summary not in next request messages")
	}
	if strings.Contains(joined, "OLDMARKER") {
		t.Fatalf("old entries should be beyond the summary window: calls=%d len=%d head=%.200q tail=%.200q", calls, len(joined), joined, joined[len(joined)-100:])
	}
	// The summary call's usage is added to the turn totals.
	if in, _ := res.Usage["inputTokens"].(int64); in < 50 {
		t.Fatalf("summary usage not counted: %#v", res.Usage)
	}
}

func TestCleanReportSummary(t *testing.T) {
	cases := map[string]string{
		"done</summary>":   "done",
		"  done  ":         "done",
		"done</summary>\n": "done",
		"a < b":            "a < b",
		"1 < 2 and 3 > 2":  "1 < 2 and 3 > 2",
		"summary text":     "summary text",
	}
	for in, want := range cases {
		if got := cleanReportSummary(in); got != want {
			t.Errorf("cleanReportSummary(%q) = %q, want %q", in, got, want)
		}
	}
}
