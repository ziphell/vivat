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
	"github.com/vivat-ai/vivat/internal/skill"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func toolCallResult(id, name, argsJSON string, text string) *agentllm.Result {
	res := &agentllm.Result{Text: text, Provider: "p", Model: "m", Protocol: "deepseek-chat"}
	res.ToolCalls = []agentllm.ToolCall{{ID: id, Name: name, Arguments: argsJSON}}
	return res
}

func testSkillLoader(home string) func(name string) (BuiltinSkill, error) {
	return func(name string) (BuiltinSkill, error) {
		sk, err := skill.Load(home, name)
		if err != nil {
			return BuiltinSkill{}, err
		}
		return BuiltinSkill{Name: sk.Name, Description: sk.Description, WhenToUse: sk.WhenToUse, Source: sk.Source, Path: sk.Path, Body: sk.Body}, nil
	}
}

func testBuiltinOpts(home string, session *Session) BuiltinOptions {
	names := make([]string, 0, 4)
	for _, s := range skill.List(home) {
		names = append(names, s.Name)
	}
	return BuiltinOptions{Home: home, Session: session, LoadSkill: testSkillLoader(home), AllowedSkills: names}
}

// testDefinition builds a minimal Definition with the agent builtin tools and
// a skill catalog entry (the real assembly lives in internal/agentspec).
func testDefinition(home string, session *Session, chat ModelFunc, tweak func(*Definition)) *Definition {
	def := &Definition{
		SpecID: "test", SpecName: "test", Provider: "p", Model: "m",
		Tools:  BuiltinTools(testBuiltinOpts(home, session)),
		Limits: Limits{MaxSteps: DefaultMaxSteps, ContextBudgetTokens: DefaultContextBudgetTokens, ToolTimeoutSec: 1800},
		Policy: Policy{Spend: "ask", Write: "ask"},
		Prompt: PromptConfig{Skills: []SkillRef{{Name: "vivat-workflow", Description: "Core workflow for making or editing media with vivat tools."}}},
		Chat:   chat,
	}
	if tweak != nil {
		tweak(def)
	}
	return def
}

func TestLoopToolCallMemorySkillReport(t *testing.T) {
	home := t.TempDir()
	s, err := CreateSession(home)
	if err != nil {
		t.Fatal(err)
	}
	var seen [][]agentllm.Message
	calls := 0
	fakeChat := func(_ context.Context, req agentllm.Request) (*agentllm.Result, error) {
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
	res, err := Run(context.Background(), Options{
		Session:    s,
		Definition: testDefinition(home, s, fakeChat, nil),
		Approver:   AutoApprover{Allow: true},
		Emit:       func(ev Event) { events = append(events, ev) },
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
	foundSkill := false
	for _, m := range seen[2] {
		if m.Role == "tool" && m.Name == "skill" && strings.Contains(m.Content, "Assets are the currency") {
			foundSkill = true
		}
	}
	if !foundSkill {
		t.Fatalf("skill body missing from messages: %+v", seen[2])
	}
	last := events[len(events)-1]
	if last.Type != "final" || last.Format != "vivat.cli-agent@1" || last.Status != "ok" || last.Session != s.ID {
		t.Fatalf("final event = %+v", last)
	}
	loaded, _ := LoadSession(home, s.ID)
	if len(loaded.Entries) != 7 {
		t.Fatalf("entries = %d: %+v", len(loaded.Entries), loaded.Entries)
	}
}

func TestLoopMaxSteps(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	fakeChat := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		return toolCallResult("c", "skill", `{"name":"vivat-workflow"}`, ""), nil
	}
	def := testDefinition(home, s, fakeChat, func(d *Definition) { d.Limits.MaxSteps = 2 })
	res, err := Run(context.Background(), Options{Session: s, Definition: def}, "loop forever")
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
	fakeChat := func(c context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		cancel()
		<-c.Done()
		return nil, c.Err()
	}
	def := testDefinition(home, s, fakeChat, nil)
	res, err := Run(ctx, Options{Session: s, Definition: def}, "cancel me")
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
	spendTool := &ToolBinding{
		Name:     "vivat_fake_spend",
		Classify: func(map[string]any) toolbox.Kind { return toolbox.KindSpend },
		Execute: func(context.Context, map[string]any) (string, bool) {
			atomic.AddInt32(&execCount, 1)
			return `{"ok":true,"billing":{"status":"computed","costMicrocredits":100}}`, false
		},
	}
	step := 0
	fakeChat := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		step++
		if step == 1 {
			return toolCallResult("c1", "vivat_fake_spend", `{"prompt":"x"}`, ""), nil
		}
		return &agentllm.Result{Text: "done"}, nil
	}
	mkRunner := func(a Approver) *runner {
		return &runner{
			session:  s,
			def:      &Definition{Provider: "p", Model: "m", Policy: Policy{Spend: "ask", Write: "ask"}},
			opts:     Options{Session: s, Approver: a},
			table:    map[string]*ToolBinding{"vivat_fake_spend": spendTool},
			order:    []string{"vivat_fake_spend"},
			maxSteps: 5, chatFn: fakeChat, providerID: "p", modelID: "m",
		}
	}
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

func TestLoopPolicyDenyBeatsApprover(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	var execCount int32
	spendTool := &ToolBinding{
		Name:     "vivat_fake_spend",
		Classify: func(map[string]any) toolbox.Kind { return toolbox.KindSpend },
		Execute: func(context.Context, map[string]any) (string, bool) {
			atomic.AddInt32(&execCount, 1)
			return `{"ok":true}`, false
		},
	}
	step := 0
	fakeChat := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		step++
		if step == 1 {
			return toolCallResult("c1", "vivat_fake_spend", `{"prompt":"x"}`, ""), nil
		}
		return &agentllm.Result{Text: "done"}, nil
	}
	def := testDefinition(home, s, fakeChat, func(d *Definition) {
		d.Policy = Policy{Spend: "deny", Write: "ask"}
		d.Tools = append(d.Tools, spendTool)
	})
	res, err := Run(context.Background(), Options{Session: s, Definition: def, Approver: AutoApprover{Allow: true}}, "spend please")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "ok" || atomic.LoadInt32(&execCount) != 0 {
		t.Fatalf("policy deny did not block spend: status=%s exec=%d", res.Status, execCount)
	}
	loaded, _ := LoadSession(home, s.ID)
	found := false
	for _, e := range loaded.Entries {
		if e.Type == EntryToolResult && e.IsError && strings.Contains(e.Content, "agent policy denies") {
			found = true
		}
	}
	if !found {
		t.Fatalf("policy denial not recorded: %+v", loaded.Entries)
	}
}

func TestLoopBudgetExhaustion(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	var execCount int32
	spendTool := &ToolBinding{
		Name:     "vivat_fake_spend",
		Classify: func(map[string]any) toolbox.Kind { return toolbox.KindSpend },
		Execute: func(context.Context, map[string]any) (string, bool) {
			atomic.AddInt32(&execCount, 1)
			return `{"ok":true,"billing":{"status":"computed","costMicrocredits":600000}}`, false
		},
	}
	step := 0
	fakeChat := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		step++
		if step <= 3 {
			return toolCallResult("c", "vivat_fake_spend", `{}`, ""), nil
		}
		return &agentllm.Result{Text: "done"}, nil
	}
	r := &runner{
		session:  s,
		def:      &Definition{Provider: "p", Model: "m", Policy: Policy{Spend: "ask", Write: "ask"}},
		opts:     Options{Session: s, Approver: AutoApprover{Allow: true}},
		table:    map[string]*ToolBinding{"vivat_fake_spend": spendTool},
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
	readTool := func(name, out string, delay time.Duration) *ToolBinding {
		return &ToolBinding{
			Name:     name,
			Classify: func(map[string]any) toolbox.Kind { return toolbox.KindRead },
			Execute: func(context.Context, map[string]any) (string, bool) {
				time.Sleep(delay)
				return out, false
			},
		}
	}
	step := 0
	fakeChat := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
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
		session: s,
		def:     &Definition{Provider: "p", Model: "m", Policy: Policy{Spend: "ask", Write: "ask"}},
		opts:    Options{Session: s, Approver: AutoApprover{Allow: true}},
		table: map[string]*ToolBinding{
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
	if micros, cur := extractCost(`{"billing":{"costMicrocredits":500,"currency":"CNY"}}`); micros != 500 || cur != "CNY" {
		t.Fatalf("extractCost = %d %q, want 500 CNY", micros, cur)
	}
}

func TestLoopBudgetConvertsMixedCurrencies(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	run := func(billing string, maxMicros int64) int32 {
		s, _ := CreateSession(home)
		var execCount int32
		spendTool := &ToolBinding{
			Name:     "vivat_fake_spend",
			Classify: func(map[string]any) toolbox.Kind { return toolbox.KindSpend },
			Execute: func(context.Context, map[string]any) (string, bool) {
				atomic.AddInt32(&execCount, 1)
				return `{"ok":true,"billing":` + billing + `}`, false
			},
		}
		step := 0
		fakeChat := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
			step++
			if step <= 3 {
				return toolCallResult("c", "vivat_fake_spend", `{}`, ""), nil
			}
			return &agentllm.Result{Text: "done"}, nil
		}
		r := &runner{
			session:  s,
			def:      &Definition{Provider: "p", Model: "m", Policy: Policy{Spend: "ask", Write: "ask"}},
			opts:     Options{Session: s, Approver: AutoApprover{Allow: true}},
			table:    map[string]*ToolBinding{"vivat_fake_spend": spendTool},
			order:    []string{"vivat_fake_spend"},
			maxSteps: 6, chatFn: fakeChat, providerID: "p", modelID: "m", maxMicros: maxMicros,
		}
		if _, err := r.loop(context.Background(), "sys"); err != nil {
			t.Fatalf("loop: %v", err)
		}
		return atomic.LoadInt32(&execCount)
	}

	// ¥3.6 = $0.5 (built-in 1 USD = 7.2 CNY): a $0.6 budget allows two calls.
	if got := run(`{"status":"computed","currency":"CNY","costMicrocredits":3600000}`, 600_000); got != 2 {
		t.Fatalf("CNY spend exec count = %d, want 2", got)
	}
	// USD spend is compared directly against the base budget.
	if got := run(`{"status":"computed","currency":"USD","costMicrocredits":400000}`, 1_000_000); got != 3 {
		t.Fatalf("USD spend exec count = %d, want 3", got)
	}
	// A cost in a currency without an exchange rate exhausts the budget (fail closed).
	if got := run(`{"status":"computed","currency":"EUR","costMicrocredits":100000}`, 1_000_000); got != 1 {
		t.Fatalf("EUR spend exec count = %d, want 1", got)
	}
}

func TestPromptMoneyContextIsCurrencyAgnostic(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	p := BuildSystemPrompt(PromptOptions{MaxCost: 1.5, Now: now})
	for _, want := range []string{
		"max cost: 1.5000 (primary currency; see baseCurrency in tool results)",
		"Money: price packs keep their own currency",
	} {
		if !strings.Contains(p, want) {
			t.Fatalf("prompt missing %q:\n%s", want, p)
		}
	}
	// The system prompt must not bake in the configured currency/rates:
	// switching the primary currency keeps the prompt (and cached prefix)
	// identical.
	if strings.Contains(p, "CNY") || strings.Contains(p, "= 7.2") || strings.Contains(p, "base currency:") {
		t.Fatalf("prompt must not embed currency config:\n%s", p)
	}
}

func TestLoopFinalEventCarriesBaseCurrencyAndMaxCost(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := &config.Config{Pricing: config.PricingConfig{
		Currency: "CNY",
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	s, _ := CreateSession(home)
	var systemPrompt string
	fakeChat := func(_ context.Context, req agentllm.Request) (*agentllm.Result, error) {
		if len(req.Messages) > 0 {
			systemPrompt = req.Messages[0].Content
		}
		return &agentllm.Result{Text: "done"}, nil
	}
	def := testDefinition(home, s, fakeChat, func(d *Definition) { d.Limits.MaxCost = 2 })
	var events []Event
	res, err := Run(context.Background(), Options{
		Session: s, Definition: def,
		Emit: func(ev Event) { events = append(events, ev) },
	}, "hi")
	if err != nil || res.Status != "ok" {
		t.Fatalf("run = %+v err=%v", res, err)
	}
	if strings.Contains(systemPrompt, "CNY") {
		t.Fatalf("system prompt should not embed the configured currency:\n%s", systemPrompt)
	}
	if len(events) == 0 {
		t.Fatal("no events emitted")
	}
	final := events[len(events)-1]
	if final.Type != "final" || final.BaseCurrency != "CNY" || final.MaxCost != 2 || final.MaxCostCurrency != "CNY" {
		t.Fatalf("final event = %+v, want baseCurrency CNY maxCost 2 maxCostCurrency CNY", final)
	}
}

func TestLoopMaxCostCurrencyIsConvertedToBase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	s, _ := CreateSession(home)
	var execCount int32
	spendTool := &ToolBinding{
		Name:     "vivat_fake_spend",
		Classify: func(map[string]any) toolbox.Kind { return toolbox.KindSpend },
		Execute: func(context.Context, map[string]any) (string, bool) {
			atomic.AddInt32(&execCount, 1)
			return `{"ok":true,"billing":{"status":"computed","currency":"USD","costMicrocredits":400000}}`, false
		},
	}
	step := 0
	fakeChat := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		step++
		if step <= 3 {
			return toolCallResult("c", "vivat_fake_spend", `{}`, ""), nil
		}
		return &agentllm.Result{Text: "done"}, nil
	}
	var events []Event
	def := testDefinition(home, s, fakeChat, func(d *Definition) {
		d.Tools = append(d.Tools, spendTool)
		d.Limits.MaxCost = 3.6
		d.Limits.MaxCostCurrency = "CNY"
	})
	res, err := Run(context.Background(), Options{
		Session: s, Definition: def, Approver: AutoApprover{Allow: true},
		Emit: func(ev Event) { events = append(events, ev) },
	}, "spend")
	if err != nil || res.Status != "ok" {
		t.Fatalf("run = %+v err=%v", res, err)
	}
	// ¥3.6 / 7.2 = $0.5 (500000 micros). Each USD call spends $0.4: two calls
	// pass (400k, then 800k), the third is blocked by the converted budget.
	if got := atomic.LoadInt32(&execCount); got != 2 {
		t.Fatalf("exec count = %d, want 2 (CNY max cost converted to USD base)", got)
	}
	final := events[len(events)-1]
	if final.Type != "final" || final.BaseCurrency != "USD" || final.MaxCost != 3.6 || final.MaxCostCurrency != "CNY" {
		t.Fatalf("final event = %+v, want baseCurrency USD maxCost 3.6 maxCostCurrency CNY", final)
	}
}

func TestBuiltinToolsMemoryAndSkill(t *testing.T) {
	home := t.TempDir()
	tbl := map[string]*ToolBinding{}
	for _, b := range BuiltinTools(testBuiltinOpts(home, nil)) {
		tbl[b.Name] = b
	}
	for _, want := range []string{"memory", "skill", "note", "session_search", "report"} {
		if _, ok := tbl[want]; !ok {
			t.Errorf("builtin tool table missing %s", want)
		}
	}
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
	out, isErr = tbl["skill"].Execute(context.Background(), map[string]any{"name": "nope"})
	if !isErr || !strings.Contains(out, "vivat-workflow") {
		t.Fatalf("unknown skill = %s %v", out, isErr)
	}
	// A restricted allowed list refuses skills outside it.
	restricted := BuiltinTools(BuiltinOptions{Home: home, LoadSkill: testSkillLoader(home), AllowedSkills: []string{"vivat-workflow"}})
	for _, b := range restricted {
		if b.Name == "skill" {
			out, isErr := b.Execute(context.Background(), map[string]any{"name": "timeline-editing"})
			if !isErr || !strings.Contains(out, "not enabled") {
				t.Fatalf("restricted skill = %s %v", out, isErr)
			}
		}
	}
}

func TestLoopTimeoutStatusAndEntry(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	fakeChat := func(c context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		<-c.Done()
		return nil, c.Err()
	}
	def := testDefinition(home, s, fakeChat, nil)
	res, err := Run(ctx, Options{Session: s, Definition: def, FixedPrompt: "sys"}, "slow task")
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
	reported := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		return &agentllm.Result{
			Text: "hello", Usage: map[string]any{"prompt_tokens": float64(100), "completion_tokens": float64(20), "total_tokens": float64(120)},
		}, nil
	}
	def := testDefinition(home, s, reported, nil)
	res, err := Run(context.Background(), Options{
		Session: s, Definition: def, FixedPrompt: "sys",
		Emit: func(ev Event) { events = append(events, ev) },
	}, "say hi")
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage["inputTokens"] != int64(100) || res.Usage["outputTokens"] != int64(20) || res.Usage["estimated"] != false {
		t.Fatalf("reported usage = %#v", res.Usage)
	}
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

	home2 := t.TempDir()
	s2, _ := CreateSession(home2)
	noUsage := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		return &agentllm.Result{Text: "made up answer"}, nil
	}
	def2 := testDefinition(home2, s2, noUsage, nil)
	res2, err := Run(context.Background(), Options{Session: s2, Definition: def2, FixedPrompt: "sys"}, "say hi")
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
	var spendCount int32
	fakeChat := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		return &agentllm.Result{Text: "should not be called"}, nil
	}
	step := 0
	fakeChat = func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		step++
		if step == 1 {
			return &agentllm.Result{ToolCalls: []agentllm.ToolCall{
				{ID: "c1", Name: "report", Arguments: `{"status":"ok","summary":"finished early"}`},
				{ID: "c2", Name: "vivat_fake_spend", Arguments: `{}`},
			}}, nil
		}
		return &agentllm.Result{Text: "should not be called"}, nil
	}
	def := testDefinition(home, s, fakeChat, nil)
	def.Tools = append(def.Tools, &ToolBinding{
		Name:     "vivat_fake_spend",
		Classify: func(map[string]any) toolbox.Kind { return toolbox.KindSpend },
		Execute: func(context.Context, map[string]any) (string, bool) {
			atomic.AddInt32(&spendCount, 1)
			return `{"ok":true}`, false
		},
	})
	tbl := map[string]*ToolBinding{}
	order := make([]string, 0, len(def.Tools))
	for _, b := range def.Tools {
		tbl[b.Name] = b
		order = append(order, b.Name)
	}
	r := &runner{
		session: s, def: def,
		opts:  Options{Session: s, Approver: AutoApprover{Allow: true}},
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
	fakeChat := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		if atomic.AddInt32(&calls, 1) == 1 {
			return nil, &host.HTTPError{StatusCode: 429, Message: "rate limited"}
		}
		return &agentllm.Result{Text: "recovered"}, nil
	}
	var events []Event
	def := testDefinition(home, s, fakeChat, nil)
	res, err := Run(context.Background(), Options{
		Session: s, Definition: def, FixedPrompt: "sys",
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
	fakeChat := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		atomic.AddInt32(&calls, 1)
		return nil, &host.HTTPError{StatusCode: 400, Message: "bad request"}
	}
	def := testDefinition(home, s, fakeChat, nil)
	if _, err := Run(context.Background(), Options{Session: s, Definition: def, FixedPrompt: "sys"}, "hi"); err == nil {
		t.Fatal("expected error")
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("400 must not be retried; calls=%d", calls)
	}
}

func TestLoopToolTimeout(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	slowTool := &ToolBinding{
		Name:     "slow_tool",
		Classify: func(map[string]any) toolbox.Kind { return toolbox.KindRead },
		Execute: func(ctx context.Context, _ map[string]any) (string, bool) {
			<-ctx.Done()
			return `{"error":"gave up"}`, true
		},
	}
	step := 0
	fakeChat := func(_ context.Context, _ agentllm.Request) (*agentllm.Result, error) {
		step++
		if step == 1 {
			return &agentllm.Result{ToolCalls: []agentllm.ToolCall{{ID: "c1", Name: "slow_tool", Arguments: "{}"}}}, nil
		}
		return &agentllm.Result{Text: "done"}, nil
	}
	r := &runner{
		session: s,
		def:     &Definition{Provider: "p", Model: "m", Policy: Policy{Spend: "ask", Write: "ask"}, Limits: Limits{ToolTimeout: 25 * time.Millisecond}},
		opts:    Options{Session: s, Approver: AutoApprover{Allow: true}},
		table:   map[string]*ToolBinding{"slow_tool": slowTool}, order: []string{"slow_tool"},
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
	for i := 0; i < 16; i++ {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		_, _ = s.Append(Entry{Type: EntryMessage, Role: role, Content: "OLDMARKER " + strings.Repeat("padding text ", 300)})
	}
	var calls int32
	var lastNormal []agentllm.Message
	fakeChat := func(_ context.Context, req agentllm.Request) (*agentllm.Result, error) {
		atomic.AddInt32(&calls, 1)
		if len(req.Tools) == 0 {
			return &agentllm.Result{
				Text:  "SUMMARY_KEEP_ASSET asset_abc123",
				Usage: map[string]any{"prompt_tokens": float64(50), "completion_tokens": float64(10)},
			}, nil
		}
		lastNormal = req.Messages
		return &agentllm.Result{Text: "final answer"}, nil
	}
	def := testDefinition(home, s, fakeChat, func(d *Definition) { d.Limits.ContextBudgetTokens = 12000 })
	var events []Event
	res, err := Run(context.Background(), Options{
		Session: s, Definition: def, FixedPrompt: "sys",
		Emit: func(ev Event) { events = append(events, ev) },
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
		t.Fatalf("old entries should be beyond the summary window: calls=%d", calls)
	}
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
