package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/agentllm"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/skill"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

// DefaultMaxSteps is the default hard cap on model steps per prompt.
const DefaultMaxSteps = 30

// maxToolResultChars bounds a tool result kept in the session log and resent to
// the model (the full tool output is clipped when recorded).
const maxToolResultChars = 20000

// Options configures one agent Run.
type Options struct {
	Home       string
	Session    *Session
	ProviderID string
	Model      string
	MaxSteps   int
	// MaxCost is the run-level budget in yuan (price-pack currency); 0 = no cap.
	MaxCost     float64
	StepTimeout time.Duration
	Approver    Approver
	Emit        Emitter
	// FixedPrompt replaces the assembled system prompt (tests).
	FixedPrompt string
	// Chat overrides the model call (tests).
	Chat func(ctx context.Context, cfg *config.Config, req agentllm.Request) (*agentllm.Result, error)
}

// Result is the outcome of one prompt turn.
type Result struct {
	SessionID string `json:"session"`
	Status    string `json:"status"` // ok | max_steps | interrupted
	Text      string `json:"text,omitempty"`
	Steps     int    `json:"steps"`
	ToolCalls int    `json:"toolCalls"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
}

type reportOutcome struct {
	status  string
	summary string
}

type runner struct {
	cfg      *config.Config
	opts     Options
	home     string
	session  *Session
	table    map[string]*toolBinding
	order    []string
	maxSteps int
	chatFn   func(ctx context.Context, cfg *config.Config, req agentllm.Request) (*agentllm.Result, error)

	providerID string
	modelID    string
	maxMicros  int64
	spentMicro int64
	steps      int
	toolCalls  int
	reported   *reportOutcome
}

// Run executes one user prompt against the session: model step → tool calls
// (approved / budget-checked) → repeat until a final answer, a report, max
// steps or cancellation.
func Run(ctx context.Context, cfg *config.Config, opts Options, prompt string) (*Result, error) {
	if cfg == nil {
		cfg = &config.Config{}
	}
	home := strings.TrimSpace(opts.Home)
	if home == "" {
		home = config.Home()
	}
	if opts.Session == nil {
		return nil, errors.New("session is required")
	}
	if opts.MaxSteps <= 0 {
		opts.MaxSteps = DefaultMaxSteps
	}
	providerID, modelID, err := surface.ResolveTarget(cfg, protocol.CapabilityText, opts.ProviderID, opts.Model)
	if err != nil {
		return nil, err
	}
	table, order, err := buildToolTable(cfg, home, opts.Session)
	if err != nil {
		return nil, err
	}
	r := &runner{
		cfg: cfg, opts: opts, home: home, session: opts.Session,
		table: table, order: order, maxSteps: opts.MaxSteps,
		chatFn:     opts.Chat,
		providerID: providerID, modelID: modelID,
	}
	if r.chatFn == nil {
		r.chatFn = agentllm.Chat
	}
	if opts.MaxCost > 0 {
		r.maxMicros = int64(opts.MaxCost * 1_000_000)
	}

	if strings.TrimSpace(prompt) != "" {
		if _, aerr := r.session.Append(Entry{Type: EntryMessage, Role: "user", Content: prompt}); aerr != nil {
			return nil, aerr
		}
	}

	systemPrompt := opts.FixedPrompt
	if systemPrompt == "" {
		memory, userText := ReadMemory(home)
		systemPrompt = BuildSystemPrompt(PromptOptions{
			Home:      home,
			Model:     modelID,
			Provider:  providerID,
			Surface:   surface.Active(),
			MaxSteps:  r.maxSteps,
			MaxCost:   opts.MaxCost,
			Now:       time.Now(),
			SkillList: skill.List(home),
			Memory:    memory,
			User:      userText,
		})
	}
	return r.loop(ctx, systemPrompt)
}

func (r *runner) loop(ctx context.Context, systemPrompt string) (*Result, error) {
	for step := 1; step <= r.maxSteps; step++ {
		if ctx.Err() != nil {
			return r.finish("interrupted", lastAssistantText(r.session)), nil
		}
		r.steps = step
		r.opts.Emit.emit(Event{Type: "step_start", Step: step})

		req := agentllm.Request{
			ProviderID: r.providerID,
			Model:      r.modelID,
			Messages:   pruneToolResults(r.buildMessages(systemPrompt)),
			Tools:      r.toolSchemas(),
			Timeout:    r.opts.StepTimeout,
		}
		if len(req.Tools) > 0 {
			req.ToolChoice = "auto"
		}
		res, err := r.chatFn(ctx, r.cfg, req)
		if err != nil {
			if ctx.Err() != nil {
				return r.finish("interrupted", lastAssistantText(r.session)), nil
			}
			return nil, err
		}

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
		}); aerr != nil {
			return nil, aerr
		}
		r.opts.Emit.emit(Event{Type: "assistant", Step: step, Text: res.Text, Reasoning: res.Reasoning, ToolCalls: eventCalls})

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

func (r *runner) finish(status, text string) *Result {
	res := &Result{
		SessionID: r.session.ID, Status: status, Text: text,
		Steps: r.steps, ToolCalls: r.toolCalls, Provider: r.providerID, Model: r.modelID,
	}
	r.opts.Emit.emit(Event{
		Type: "final", Format: "vivat.cli-agent@1", Session: res.SessionID, Status: status,
		Text: text, Steps: res.Steps, ToolCallsN: res.ToolCalls, Provider: res.Provider, Model: res.Model,
	})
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

func (r *runner) buildMessages(systemPrompt string) []agentllm.Message {
	msgs := make([]agentllm.Message, 0, len(r.session.Entries)+1)
	msgs = append(msgs, agentllm.Message{Role: "system", Content: systemPrompt})
	for _, e := range r.session.ActivePath() {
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
			msgs = append(msgs, agentllm.Message{Role: "user", Content: "(summary of earlier steps)\n" + e.Content})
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
			break
		}
		start := time.Now()
		content, isError := r.executeOne(ctx, calls[i], parsedArgs[i], parseErrs[i])
		r.recordToolResult(calls[i], content, isError, time.Since(start).Milliseconds())
	}
}

func isDryRun(name string, args map[string]any) bool {
	if name != "vivat_generate" {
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
	if kind == toolbox.KindSpend && !isDryRun(call.Name, args) {
		if r.maxMicros > 0 {
			remaining := r.maxMicros - r.spentMicro
			if remaining <= 0 {
				return jsonError("budget exhausted: the run's max cost has been reached"), true
			}
			if call.Name == "vivat_generate" {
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
			Tool: call.Name, Action: actionOf(args), Kind: kind, Args: args,
			Summary: approvalSummary(call.Name, args),
		}
		r.opts.Emit.emit(Event{Type: "approval_request", CallID: call.ID, Name: call.Name, Arguments: args, Message: req.Summary})
		if r.opts.Approver == nil || !r.opts.Approver.Approve(ctx, req) {
			return jsonError("approval denied by user: " + call.Name + " was not executed (rerun with --yes or approve it)"), true
		}
	}
	content, isError := b.Execute(ctx, args)
	if kind == toolbox.KindSpend && !isError && !isDryRun(call.Name, args) {
		if micros := extractCostMicros(content); micros > 0 {
			r.spentMicro += micros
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
			r.reported = &reportOutcome{status: rep.Status, summary: rep.Summary}
		} else if strings.TrimSpace(content) != "" {
			r.reported = &reportOutcome{status: "ok", summary: content}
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

func extractCostMicros(text string) int64 {
	var v any
	if json.Unmarshal([]byte(text), &v) != nil {
		return 0
	}
	return costFromValue(v, 0)
}

func costFromValue(v any, depth int) int64 {
	if depth > 4 {
		return 0
	}
	switch m := v.(type) {
	case map[string]any:
		if b, ok := m["billing"].(map[string]any); ok {
			if n, ok := b["costMicrocredits"].(float64); ok && n > 0 {
				return int64(n)
			}
		}
		if q, ok := m["quote"].(map[string]any); ok {
			if n, ok := q["microcredits"].(float64); ok && n > 0 {
				return int64(n)
			}
		}
		for _, key := range []string{"job", "task", "result"} {
			if sub, ok := m[key]; ok {
				if n := costFromValue(sub, depth+1); n > 0 {
					return n
				}
			}
		}
	case []any:
		for _, it := range m {
			if n := costFromValue(it, depth+1); n > 0 {
				return n
			}
		}
	}
	return 0
}
