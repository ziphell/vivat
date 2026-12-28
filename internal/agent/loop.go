package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/agentllm"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/host"
	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

// DefaultMaxSteps is the default hard cap on model steps per prompt.
const DefaultMaxSteps = 30

const (
	// DefaultToolTimeout bounds one tool execution (a generation job may run
	// for up to 30 minutes; local tools return immediately).
	DefaultToolTimeout = 30 * time.Minute
	// DefaultContextBudgetTokens triggers compaction when the next request's
	// estimated input exceeds this token budget.
	DefaultContextBudgetTokens = 60000
	modelMaxAttempts           = 2
)

// modelRetryDelay is the pause between transient model-call retries (tests
// lower it).
var modelRetryDelay = time.Second

// maxToolResultChars bounds a tool result kept in the session log and resent to
// the model (the full tool output is clipped when recorded).
const maxToolResultChars = 20000

// Options configures one agent Run. Everything the run may use comes from the
// resolved Definition (control plane); Options only carries the run's session,
// approval/event seams and the test overrides.
type Options struct {
	Session    *Session
	Definition *Definition
	Approver   Approver
	Emit       Emitter
	// FixedPrompt replaces the assembled system prompt (tests).
	FixedPrompt string
	// Chat overrides Definition.Chat (tests).
	Chat ModelFunc
}

// Result is the outcome of one prompt turn.
type Result struct {
	SessionID    string `json:"session"`
	Status       string `json:"status"` // ok | max_steps | interrupted | timeout
	Text         string `json:"text,omitempty"`
	Steps        int    `json:"steps"`
	ToolCalls    int    `json:"toolCalls"`
	Provider     string `json:"provider,omitempty"`
	Model        string `json:"model,omitempty"`
	ReportStatus string `json:"reportStatus,omitempty"`
	// Usage aggregates this turn's text-step tokens: {"inputTokens",
	// "outputTokens", "estimated": bool}. Nil when no tokens were recorded.
	Usage map[string]any `json:"usage,omitempty"`
}

type reportOutcome struct {
	status  string
	summary string
}

type runner struct {
	opts     Options
	session  *Session
	def      *Definition
	table    map[string]*ToolBinding
	order    []string
	maxSteps int
	chatFn   ModelFunc
	scope    func(context.Context) context.Context

	providerID      string
	modelID         string
	rates           pricing.Rates
	maxCostCurrency string
	maxMicros       int64
	spentMicro      int64
	steps           int
	toolCalls       int
	reported        *reportOutcome
	usageInput      int64
	usageOutput     int64
	usageEstimated  bool
}

// Run executes one user prompt against the session: model step → tool calls
// (approved / budget-checked) → repeat until a final answer, a report, max
// steps or cancellation.
func Run(ctx context.Context, opts Options, prompt string) (*Result, error) {
	if opts.Session == nil {
		return nil, errors.New("session is required")
	}
	def := opts.Definition
	if def == nil {
		return nil, errors.New("agent definition is required")
	}
	maxSteps := def.Limits.MaxSteps
	if maxSteps <= 0 {
		maxSteps = DefaultMaxSteps
	}
	table := make(map[string]*ToolBinding, len(def.Tools))
	order := make([]string, 0, len(def.Tools))
	for _, b := range def.Tools {
		if b == nil || b.Name == "" {
			continue
		}
		table[b.Name] = b
		order = append(order, b.Name)
	}
	r := &runner{
		opts: opts, session: opts.Session, def: def,
		table: table, order: order, maxSteps: maxSteps,
		chatFn:     opts.Chat,
		providerID: def.Provider, modelID: def.Model,
		scope: def.Scope,
	}
	if r.chatFn == nil {
		r.chatFn = def.Chat
	}
	if r.chatFn == nil {
		return nil, errors.New("agent definition has no model caller")
	}
	if r.rates.Primary == "" && len(r.rates.PerUSD) == 0 {
		r.rates = pricing.LoadRates(config.Home())
	}
	primary := r.rates.Currency()
	budgetCurrency := strings.ToUpper(strings.TrimSpace(def.Limits.MaxCostCurrency))
	if budgetCurrency == "" {
		budgetCurrency = primary
	}
	r.maxCostCurrency = budgetCurrency
	// MaxCost is in MaxCostCurrency (default: the user's primary currency). Tool
	// costs in any pack currency are converted to primary before accumulating
	// spentMicro, so the budget is converted to primary once here.
	if def.Limits.MaxCost > 0 {
		if _, ok := r.rates.Rate(budgetCurrency); !ok {
			return nil, fmt.Errorf("max cost currency %s has no exchange rate (rates are USD-based); configure it with `vivat price rate %s <units per USD>`", budgetCurrency, budgetCurrency)
		}
		micros := int64(math.Round(def.Limits.MaxCost * 1_000_000))
		baseMicros, ok := r.rates.ConvertTo(micros, budgetCurrency, primary)
		if !ok {
			return nil, fmt.Errorf("no exchange rate to convert max cost from %s to primary currency %s; configure it with `vivat price rate %s <units per USD>`", budgetCurrency, primary, budgetCurrency)
		}
		r.maxMicros = baseMicros
	}
	promptMaxCost := 0.0
	if r.maxMicros > 0 {
		promptMaxCost = float64(r.maxMicros) / 1_000_000
	}

	systemPrompt := opts.FixedPrompt
	if systemPrompt == "" {
		systemPrompt = BuildSystemPrompt(PromptOptions{
			Identity:     def.Prompt.Identity,
			Instructions: def.Prompt.Instructions,
			Skills:       def.Prompt.Skills,
			Preloaded:    def.Prompt.Preloaded,
			Memory:       def.Prompt.Memory,
			User:         def.Prompt.User,
			Model:        def.Model,
			Provider:     def.Provider,
			Surface:      def.Surface,
			MaxSteps:     maxSteps,
			MaxCost:      promptMaxCost,
			Now:          time.Now(),
		})
	}
	// Compact long history before adding the new prompt, so the prompt itself
	// stays in the message window (not folded into the summary).
	if strings.TrimSpace(prompt) != "" || len(r.session.ActivePath()) > 0 {
		r.maybeCompact(ctx, systemPrompt)
	}
	if strings.TrimSpace(prompt) != "" {
		if _, aerr := r.session.Append(Entry{Type: EntryMessage, Role: "user", Content: prompt}); aerr != nil {
			return nil, aerr
		}
	}
	return r.loop(ctx, systemPrompt)
}

func (r *runner) loop(ctx context.Context, systemPrompt string) (*Result, error) {
	for step := 1; step <= r.maxSteps; step++ {
		r.steps = step
		if step > 1 {
			// Mid-turn compaction (between tool steps); the pre-turn compaction
			// ran before the user prompt was appended.
			r.maybeCompact(ctx, systemPrompt)
		}
		req := agentllm.Request{
			ProviderID: r.providerID,
			Model:      r.modelID,
			Messages:   pruneToolResults(r.buildMessages(systemPrompt)),
			Tools:      r.toolSchemas(),
			Timeout:    r.def.Limits.StepTimeoutDuration(),
		}
		if len(req.Tools) > 0 {
			req.ToolChoice = "auto"
		}
		if ctx.Err() != nil {
			return r.interrupt(ctx, ctx.Err(), req), nil
		}
		r.opts.Emit.emit(Event{Type: "step_start", Step: step})
		res, err := r.callModel(ctx, req)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
				return r.interrupt(ctx, err, req), nil
			}
			return nil, err
		}

		usage, usageSource := stepUsage(req, res)
		r.addUsage(usage, usageSource)

		entryCalls := make([]ToolCallEntry, 0, len(res.ToolCalls))
		eventCalls := make([]EventCall, 0, len(res.ToolCalls))
		parsedArgs := make([]map[string]any, len(res.ToolCalls))
		parseErrs := make([]error, len(res.ToolCalls))
		for i, c := range res.ToolCalls {
			args := map[string]any{}
			if strings.TrimSpace(c.Arguments) != "" {
				if perr := json.Unmarshal([]byte(c.Arguments), &args); perr != nil {
					parseErrs[i] = perr
				}
			}
			parsedArgs[i] = args
			entryCalls = append(entryCalls, ToolCallEntry{ID: c.ID, Name: c.Name, Arguments: args})
			eventCalls = append(eventCalls, EventCall{ID: c.ID, Name: c.Name, Arguments: args})
		}
		if _, aerr := r.session.Append(Entry{
			Type: EntryMessage, Role: "assistant", Content: res.Text, Reasoning: res.Reasoning,
			ToolCalls: entryCalls, Provider: res.Provider, Model: res.Model,
			Usage: usage, UsageSource: usageSource,
		}); aerr != nil {
			return nil, aerr
		}
		r.opts.Emit.emit(Event{Type: "assistant", Step: step, Text: res.Text, Reasoning: res.Reasoning, ToolCalls: eventCalls})
		r.opts.Emit.emit(Event{Type: "usage", Step: step, Usage: usage, UsageSource: usageSource})

		if len(res.ToolCalls) == 0 {
			if r.reported != nil {
				return r.finish("ok", r.reported.summary), nil
			}
			return r.finish("ok", res.Text), nil
		}

		r.executeBatch(ctx, res.ToolCalls, parsedArgs, parseErrs)
		if r.reported != nil {
			return r.finish("ok", r.reported.summary), nil
		}
	}
	text := lastAssistantText(r.session)
	if strings.TrimSpace(text) == "" {
		text = fmt.Sprintf("stopped after reaching the max step limit (%d)", r.maxSteps)
	}
	r.opts.Emit.emit(Event{Type: "error", Message: fmt.Sprintf("max steps reached (%d)", r.maxSteps)})
	return r.finish("max_steps", text), nil
}

// stopStatus distinguishes a deadline (timeout) from a user cancel.
func stopStatus(ctx context.Context, cause error) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(cause, context.DeadlineExceeded) {
		return "timeout"
	}
	return "interrupted"
}

// interrupt records an interrupted/timeout model step: the session gets an
// interrupted entry with estimated input-only usage (no response was received),
// then the turn finishes with the last assistant text.
func (r *runner) interrupt(ctx context.Context, cause error, req agentllm.Request) *Result {
	status := stopStatus(ctx, cause)
	reason := "context canceled"
	if cause != nil {
		reason = cause.Error()
	} else if ctx.Err() != nil {
		reason = ctx.Err().Error()
	}
	input := estimateRequestInputTokens(req)
	usage := map[string]any{"prompt_tokens": input, "completion_tokens": int64(0), "total_tokens": input}
	if _, aerr := r.session.Append(Entry{
		Type: EntryInterrupted, Content: reason, Usage: usage, UsageSource: "estimated",
	}); aerr != nil {
		r.opts.Emit.emit(Event{Type: "error", Message: "record interrupted step: " + aerr.Error()})
	}
	r.addUsage(usage, "estimated")
	r.opts.Emit.emit(Event{Type: "usage", Step: r.steps, Usage: usage, UsageSource: "estimated"})
	return r.finish(status, lastAssistantText(r.session))
}

// estimateRequestInputTokens approximates the prompt-side token count from all
// message text, tool calls and tool schemas (used when a response carries no
// usage or never arrived).
func estimateRequestInputTokens(req agentllm.Request) int64 {
	var b strings.Builder
	for _, m := range req.Messages {
		b.WriteString(m.Content)
		b.WriteByte('\n')
		for _, c := range m.ToolCalls {
			b.WriteString(c.Name)
			b.WriteString(c.Arguments)
		}
		b.WriteByte('\n')
	}
	if len(req.Tools) > 0 {
		if data, err := json.Marshal(req.Tools); err == nil {
			b.Write(data)
		}
	}
	return gen.EstimateTextTokens(b.String())
}

// stepUsage returns the step's usage map and its source: the provider-reported
// usage when present, otherwise an estimate from request text and the response.
func stepUsage(req agentllm.Request, res *agentllm.Result) (map[string]any, string) {
	if res != nil && len(res.Usage) > 0 {
		return res.Usage, "reported"
	}
	in := estimateRequestInputTokens(req)
	var b strings.Builder
	if res != nil {
		b.WriteString(res.Text)
		b.WriteString(res.Reasoning)
		for _, c := range res.ToolCalls {
			b.WriteString(c.Name)
			b.WriteString(c.Arguments)
		}
	}
	out := gen.EstimateTextTokens(b.String())
	return map[string]any{
		"prompt_tokens": in, "completion_tokens": out, "total_tokens": in + out,
	}, "estimated"
}

func (r *runner) addUsage(usage map[string]any, source string) {
	if len(usage) == 0 {
		return
	}
	u := pricing.NormalizeUsage(usage)
	r.usageInput += u.TotalInputTokens()
	r.usageOutput += u.OutputTokens
	if source != "reported" {
		r.usageEstimated = true
	}
}

func (r *runner) finish(status, text string) *Result {
	res := &Result{
		SessionID: r.session.ID, Status: status, Text: text,
		Steps: r.steps, ToolCalls: r.toolCalls, Provider: r.providerID, Model: r.modelID,
	}
	if r.reported != nil {
		res.ReportStatus = r.reported.status
	}
	if r.usageInput > 0 || r.usageOutput > 0 {
		res.Usage = map[string]any{
			"inputTokens": r.usageInput, "outputTokens": r.usageOutput, "estimated": r.usageEstimated,
		}
	}
	ev := Event{
		Type: "final", Format: "vivat.cli-agent@1", Session: res.SessionID, Status: status,
		Text: text, Steps: res.Steps, ToolCallsN: res.ToolCalls, Provider: res.Provider, Model: res.Model,
		ReportStatus: res.ReportStatus, Totals: res.Usage,
		BaseCurrency: r.rates.Currency(), MaxCost: r.def.Limits.MaxCost,
	}
	if r.def.Limits.MaxCost > 0 {
		ev.MaxCostCurrency = r.maxCostCurrency
	}
	r.opts.Emit.emit(ev)
	return res
}

func (r *runner) toolSchemas() []agentllm.Tool {
	out := make([]agentllm.Tool, 0, len(r.order))
	for _, name := range r.order {
		if b, ok := r.table[name]; ok {
			out = append(out, b.Tool)
		}
	}
	return out
}

// buildMessages converts the active conversation path into model messages. A
// compaction summary entry starts a new window: entries before the last
// summary are represented by that summary only.
func (r *runner) buildMessages(systemPrompt string) []agentllm.Message {
	msgs := make([]agentllm.Message, 0, len(r.session.Entries)+1)
	msgs = append(msgs, agentllm.Message{Role: "system", Content: systemPrompt})
	path := r.session.ActivePath()
	start := 0
	for i := len(path) - 1; i >= 0; i-- {
		if path[i].Type == EntrySummary {
			start = i
			break
		}
	}
	msgs = append(msgs, entryMessages(path[start:])...)
	return msgs
}

// entryMessages maps session entries to canonical model messages.
func entryMessages(entries []Entry) []agentllm.Message {
	msgs := make([]agentllm.Message, 0, len(entries))
	for _, e := range entries {
		switch e.Type {
		case EntryMessage:
			switch e.Role {
			case "user":
				msgs = append(msgs, agentllm.Message{Role: "user", Content: e.Content})
			case "assistant":
				calls := make([]agentllm.ToolCall, 0, len(e.ToolCalls))
				for _, c := range e.ToolCalls {
					argsJSON := []byte("{}")
					if len(c.Arguments) > 0 {
						if data, err := json.Marshal(c.Arguments); err == nil {
							argsJSON = data
						}
					}
					calls = append(calls, agentllm.ToolCall{ID: c.ID, Name: c.Name, Arguments: string(argsJSON)})
				}
				msgs = append(msgs, agentllm.Message{Role: "assistant", Content: e.Content, ToolCalls: calls})
			}
		case EntryToolResult:
			msgs = append(msgs, agentllm.Message{Role: "tool", ToolCallID: e.ToolCallID, Name: e.Name, Content: e.Content})
		case EntrySummary:
			msgs = append(msgs, agentllm.Message{Role: "user", Content: "(summary of earlier conversation)\n" + e.Content})
		}
	}
	return msgs
}

func (r *runner) executeBatch(ctx context.Context, calls []agentllm.ToolCall, parsedArgs []map[string]any, parseErrs []error) {
	needSequential := false
	for i, c := range calls {
		b, ok := r.table[c.Name]
		if !ok || parseErrs[i] != nil {
			needSequential = true
			continue
		}
		if k := b.Classify(parsedArgs[i]); k == toolbox.KindSpend || k == toolbox.KindWrite {
			needSequential = true
		}
	}
	if !needSequential && len(calls) > 1 {
		type outcome struct {
			content string
			isError bool
			durMs   int64
		}
		results := make([]outcome, len(calls))
		var wg sync.WaitGroup
		for i := range calls {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				start := time.Now()
				content, isError := r.executeOne(ctx, calls[i], parsedArgs[i], parseErrs[i])
				results[i] = outcome{content: content, isError: isError, durMs: time.Since(start).Milliseconds()}
			}(i)
		}
		wg.Wait()
		for i := range calls {
			r.recordToolResult(calls[i], results[i].content, results[i].isError, results[i].durMs)
		}
		return
	}
	for i := range calls {
		if r.reported != nil {
			// A report tool ended the task: pair the remaining tool calls with
			// skipped results so the session never leaves dangling tool_calls
			// (a later resume would otherwise be rejected by the provider).
			for j := i; j < len(calls); j++ {
				r.recordToolResult(calls[j], `{"skipped":true,"reason":"task finished by report tool"}`, false, 0)
			}
			break
		}
		start := time.Now()
		content, isError := r.executeOne(ctx, calls[i], parsedArgs[i], parseErrs[i])
		r.recordToolResult(calls[i], content, isError, time.Since(start).Milliseconds())
	}
}

func isDryRun(name string, args map[string]any) bool {
	if !toolbox.IsGenerateTool(name) {
		return false
	}
	dry, _ := args["dry_run"].(bool)
	return dry
}

func (r *runner) executeOne(ctx context.Context, call agentllm.ToolCall, args map[string]any, parseErr error) (string, bool) {
	r.opts.Emit.emit(Event{Type: "tool_call", CallID: call.ID, Name: call.Name, Arguments: args})
	if parseErr != nil {
		return jsonError(fmt.Sprintf("invalid tool arguments JSON: %v", parseErr)), true
	}
	b, ok := r.table[call.Name]
	if !ok {
		return jsonError(fmt.Sprintf("unknown tool %q (not in this session's tool table)", call.Name)), true
	}
	kind := b.Classify(args)
	if (kind == toolbox.KindSpend || kind == toolbox.KindWrite) && !isDryRun(call.Name, args) && r.def.Policy.Denies(kind) {
		return jsonError(fmt.Sprintf("agent policy denies %s tools (%s was not executed)", kind, call.Name)), true
	}
	if kind == toolbox.KindSpend && !isDryRun(call.Name, args) {
		if r.maxMicros > 0 {
			remaining := r.maxMicros - r.spentMicro
			if remaining <= 0 {
				return jsonError("budget exhausted: the run's max cost has been reached"), true
			}
			if toolbox.IsGenerateTool(call.Name) {
				limit := float64(remaining) / 1_000_000
				if cur, ok := args["max_cost"].(float64); !ok || cur <= 0 || cur > limit {
					args["max_cost"] = limit
				}
			}
		}
	}
	needsApproval := (kind == toolbox.KindSpend || kind == toolbox.KindWrite) && !isDryRun(call.Name, args)
	if needsApproval {
		req := ApprovalRequest{
			Tool: call.Name, CallID: call.ID, Action: actionOf(args), Kind: kind, Args: args,
			Summary: approvalSummary(call.Name, args),
		}
		r.opts.Emit.emit(Event{Type: "approval_request", CallID: call.ID, Name: call.Name, Arguments: args, Message: req.Summary})
		if r.opts.Approver == nil || !r.opts.Approver.Approve(ctx, req) {
			return jsonError("approval denied by user: " + call.Name + " was not executed (rerun with --yes or approve it)"), true
		}
	}
	toolTimeout := r.def.Limits.ToolTimeoutDuration()
	toolCtx := ctx
	var cancel context.CancelFunc
	if toolTimeout > 0 {
		toolCtx, cancel = context.WithTimeout(ctx, toolTimeout)
		defer cancel()
	}
	if r.scope != nil {
		// Per-run scope (e.g. context-carried surface) for tool handlers.
		toolCtx = r.scope(toolCtx)
	}
	content, isError := b.Execute(toolCtx, args)
	if isError && toolCtx.Err() != nil && ctx.Err() == nil && strings.Contains(content, "deadline") == false {
		// Surface the tool timeout even if the tool's own error text was terse.
		content = jsonError(fmt.Sprintf("tool %s timed out after %s: %s", call.Name, toolTimeout, clipRunes(content, 300)))
	}
	if kind == toolbox.KindSpend && !isError && !isDryRun(call.Name, args) {
		if micros, currency := extractCost(content); micros > 0 {
			if base, ok := r.rates.Convert(micros, currency); ok {
				r.spentMicro += base
			} else {
				// Fail closed: a cost in an unconvertible currency cannot be
				// measured against the base-currency budget, so treat the budget
				// as exhausted rather than under-counting it.
				r.spentMicro = r.maxMicros
			}
		}
	}
	return content, isError
}

func (r *runner) recordToolResult(call agentllm.ToolCall, content string, isError bool, durMs int64) {
	stored := clipRunes(content, maxToolResultChars)
	if _, err := r.session.Append(Entry{
		Type: EntryToolResult, ToolCallID: call.ID, Name: call.Name,
		Content: stored, IsError: isError, DurationMs: durMs,
	}); err != nil {
		r.opts.Emit.emit(Event{Type: "error", Message: "record tool result: " + err.Error()})
	}
	r.toolCalls++
	if call.Name == "report" && !isError && r.reported == nil {
		var rep struct {
			Status  string `json:"status"`
			Summary string `json:"summary"`
		}
		if json.Unmarshal([]byte(content), &rep) == nil && strings.TrimSpace(rep.Summary) != "" {
			r.reported = &reportOutcome{status: rep.Status, summary: cleanReportSummary(rep.Summary)}
		} else if strings.TrimSpace(content) != "" {
			r.reported = &reportOutcome{status: "ok", summary: cleanReportSummary(content)}
		}
	}
	r.opts.Emit.emit(Event{
		Type: "tool_result", CallID: call.ID, Name: call.Name,
		IsError: isError, Content: clipRunes(content, 2000), DurationMs: durMs,
	})
}

func approvalSummary(tool string, args map[string]any) string {
	var parts []string
	for _, key := range []string{"capability", "provider", "model", "prompt", "action", "path"} {
		if v, ok := args[key]; ok {
			s := fmt.Sprint(v)
			if key == "prompt" {
				s = clipRunes(s, 120)
			}
			parts = append(parts, key+"="+s)
		}
	}
	if len(parts) == 0 {
		return tool
	}
	return tool + " " + strings.Join(parts, " ")
}

func lastAssistantText(s *Session) string {
	path := s.ActivePath()
	for i := len(path) - 1; i >= 0; i-- {
		e := path[i]
		if e.Type == EntryMessage && e.Role == "assistant" && strings.TrimSpace(e.Content) != "" {
			return e.Content
		}
	}
	return ""
}

func clipRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "\n…[truncated]"
}

// extractCost returns the recorded cost in microcredits and its currency from
// a tool result JSON (billing preferred over quote). An empty currency means
// the caller treats it as the primary currency (legacy/fake results).
func extractCost(text string) (int64, string) {
	var v any
	if json.Unmarshal([]byte(text), &v) != nil {
		return 0, ""
	}
	return costFromValue(v, 0)
}

// extractCostMicros keeps the legacy microcredits-only helper.
func extractCostMicros(text string) int64 {
	micros, _ := extractCost(text)
	return micros
}

func costFromValue(v any, depth int) (int64, string) {
	if depth > 4 {
		return 0, ""
	}
	switch m := v.(type) {
	case map[string]any:
		if b, ok := m["billing"].(map[string]any); ok {
			if n, ok := b["costMicrocredits"].(float64); ok && n > 0 {
				currency, _ := b["currency"].(string)
				return int64(n), currency
			}
		}
		if q, ok := m["quote"].(map[string]any); ok {
			if n, ok := q["microcredits"].(float64); ok && n > 0 {
				currency, _ := q["currency"].(string)
				return int64(n), currency
			}
		}
		for _, key := range []string{"job", "task", "result"} {
			if sub, ok := m[key]; ok {
				if n, cur := costFromValue(sub, depth+1); n > 0 {
					return n, cur
				}
			}
		}
	case []any:
		for _, it := range m {
			if n, cur := costFromValue(it, depth+1); n > 0 {
				return n, cur
			}
		}
	}
	return 0, ""
}

// callModel runs one model call with one retry for transient failures
// (HTTP 429 / 5xx / network errors). Context cancellation and deadlines are
// never retried.
func (r *runner) callModel(ctx context.Context, req agentllm.Request) (*agentllm.Result, error) {
	var lastErr error
	for attempt := 1; attempt <= modelMaxAttempts; attempt++ {
		res, err := r.chatFn(ctx, req)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return nil, err
		}
		if attempt >= modelMaxAttempts || !isRetryableModelError(err) {
			return nil, err
		}
		r.opts.Emit.emit(Event{Type: "retry", Message: fmt.Sprintf("model call failed (attempt %d/%d): %v — retrying", attempt, modelMaxAttempts, err)})
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(modelRetryDelay):
		}
	}
	return nil, lastErr
}

// isRetryableModelError reports whether a model-call error is worth one retry:
// HTTP 429, HTTP 5xx, and generic transport errors (not HTTP 4xx).
func isRetryableModelError(err error) bool {
	if err == nil {
		return false
	}
	var httpErr *host.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode == 429 || httpErr.StatusCode >= 500
	}
	// Errors wrapped by the outbound host as "upstream request failed: …" are
	// transport-level (DNS, connection reset, timeout) and worth a retry.
	return strings.Contains(err.Error(), "upstream request failed")
}

// estimateMessagesTokens approximates the request size in tokens (messages
// plus tool schemas) using the same heuristic as the usage estimator.
func estimateMessagesTokens(messages []agentllm.Message, tools []agentllm.Tool) int64 {
	var b strings.Builder
	for _, m := range messages {
		b.WriteString(m.Content)
		b.WriteByte('\n')
		for _, c := range m.ToolCalls {
			b.WriteString(c.Name)
			b.WriteString(c.Arguments)
		}
		b.WriteByte('\n')
	}
	if len(tools) > 0 {
		if data, err := json.Marshal(tools); err == nil {
			b.Write(data)
		}
	}
	return gen.EstimateTextTokens(b.String())
}

const compactSystemPrompt = "You compact an agent conversation transcript for continuation. " +
	"Write a concise plain-text summary that preserves: the user's goal, decisions and constraints, " +
	"facts learned (asset ids, job ids, file paths, model/provider names, costs, errors), what tools were called and their key outcomes, " +
	"and what remains to be done. Do not invent details. Output only the summary."

// maybeCompact summarizes the active conversation into a summary entry when
// the next request would exceed the context token budget. The summary entry
// becomes the new window start (buildMessages skips entries before it), and
// the summarization call's usage is recorded on the summary entry.
func (r *runner) maybeCompact(ctx context.Context, systemPrompt string) {
	budget := int64(r.def.Limits.ContextBudgetTokens)
	if budget <= 0 {
		budget = DefaultContextBudgetTokens
	}
	path := r.session.ActivePath()
	if len(path) < 2 {
		return
	}
	if path[len(path)-1].Type == EntrySummary {
		return // nothing new since the last compaction
	}
	msgs := r.buildMessages(systemPrompt)
	est := estimateMessagesTokens(msgs, r.toolSchemas())
	if est <= budget {
		return
	}
	// Transcript for the summarizer: messages without the system prompt,
	// clipped per message to keep the summarization call bounded.
	var b strings.Builder
	for _, m := range msgs {
		if m.Role == "system" {
			continue
		}
		b.WriteString(m.Role)
		if m.Name != "" {
			b.WriteString("(" + m.Name + ")")
		}
		b.WriteString(": ")
		b.WriteString(clipRunes(m.Content, 4000))
		if len(m.ToolCalls) > 0 {
			if data, err := json.Marshal(m.ToolCalls); err == nil {
				b.WriteString(" toolCalls=" + clipRunes(string(data), 2000))
			}
		}
		b.WriteString("\n\n")
	}
	req := agentllm.Request{
		ProviderID: r.providerID,
		Model:      r.modelID,
		Messages: []agentllm.Message{
			{Role: "system", Content: compactSystemPrompt},
			{Role: "user", Content: b.String()},
		},
		Timeout: r.def.Limits.StepTimeoutDuration(),
	}
	res, err := r.callModel(ctx, req)
	if err != nil {
		r.opts.Emit.emit(Event{Type: "error", Message: "context compaction failed: " + err.Error()})
		return
	}
	summary := strings.TrimSpace(res.Text)
	if summary == "" {
		return
	}
	summary = clipRunes(summary, 12000)
	usage, source := stepUsage(req, res)
	r.addUsage(usage, source)
	if _, aerr := r.session.Append(Entry{
		Type: EntrySummary, Content: summary, Provider: res.Provider, Model: res.Model,
		Usage: usage, UsageSource: source,
	}); aerr != nil {
		r.opts.Emit.emit(Event{Type: "error", Message: "record summary: " + aerr.Error()})
		return
	}
	r.opts.Emit.emit(Event{
		Type: "compaction", Step: r.steps,
		Message: fmt.Sprintf("context budget exceeded (%d > %d tokens): compressed %d entries into a summary", est, budget, len(path)),
	})
}

// cleanReportSummary trims whitespace and drops trailing XML-like closing tags
// a model sometimes appends to a report summary (e.g. "</summary>").
func cleanReportSummary(text string) string {
	s := strings.TrimSpace(text)
	for {
		trimmed := strings.TrimSpace(s)
		if !strings.HasSuffix(trimmed, ">") {
			s = trimmed
			break
		}
		open := strings.LastIndex(trimmed, "<")
		if open <= 0 {
			s = trimmed
			break
		}
		tag := trimmed[open+1 : len(trimmed)-1]
		tag = strings.TrimPrefix(tag, "/")
		if tag == "" || !isTagName(tag) || strings.ContainsAny(tag, "<> \t\n") {
			s = trimmed
			break
		}
		s = trimmed[:open]
	}
	return strings.TrimSpace(s)
}

func isTagName(tag string) bool {
	for i, r := range tag {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-' || r == '_' || (i > 0 && r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return true
}
