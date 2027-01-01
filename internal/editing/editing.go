// Package editing implements vivat_editing: a bounded, tool-wrapped timeline
// editing workflow. One call runs an internal LLM loop over a fixed allowlist
// of in-process timeline tools (read/ops/apply/check/refs/at/grep), applies
// edits atomically through timeline.ApplyWithOptions and verifies with
// timeline.CheckFile. There is no shell, no external memory and no session
// runtime; continuation uses the shared immutable llmthread store.
package editing

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/llmthread"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/timeline"
)

const (
	// DefaultMaxSteps is the default model-call budget for one editing call.
	DefaultMaxSteps = 8
	// MaxStepsCeiling is the hard ceiling for model-call steps.
	MaxStepsCeiling = 16
	// DefaultTimeout is the default per-call timeout bound.
	DefaultTimeout = 30 * time.Minute
	// EngineName is written into llmthread manifests for this workflow.
	EngineName = "vivat-editing"
	// ThreadPrefix is the handle prefix for editing threads.
	ThreadPrefix = "edt"

	maxStateChars       = 18000
	maxObservationChars = 12000
	maxTranscriptChars  = 24000
	maxDiffChars        = 4000
)

// Options configures one editing call.
type Options struct {
	Prompt   string
	Path     string // timeline path/dir, project/timeline ref, unique timeline id/name, or project name
	Project  string // project name/id (with Timeline, or resolving Path)
	Timeline string // timeline id/name inside Project
	Thread   string // earlier editing thread handle to continue / branch from

	Provider string
	Model    string
	MaxSteps int
	Timeout  time.Duration
	Progress func(stage string)
}

// Step records one internal loop step (tool call, final reply or invalid reply).
type Step struct {
	Index    int    `json:"index"`
	Kind     string `json:"kind"` // tool | final | invalid
	Tool     string `json:"tool,omitempty"`
	OK       bool   `json:"ok"`
	Summary  string `json:"summary,omitempty"`
	Error    string `json:"error,omitempty"`
	Revision int    `json:"revision,omitempty"`
}

// Result is the outcome of one editing call.
type Result struct {
	OK           bool                  `json:"ok"`
	Status       string                `json:"status"` // succeeded | max_steps
	Thread       string                `json:"thread,omitempty"`
	ParentThread string                `json:"parentThread,omitempty"`
	Summary      string                `json:"summary,omitempty"`
	Provider     string                `json:"provider,omitempty"`
	Model        string                `json:"model,omitempty"`
	Path         string                `json:"path"`
	Project      string                `json:"project,omitempty"`
	Timeline     string                `json:"timeline,omitempty"`
	Revision     int                   `json:"revision"`
	Applied      int                   `json:"applied,omitempty"`
	Steps        []Step                `json:"steps,omitempty"`
	Checks       *timeline.CheckReport `json:"checks,omitempty"`
	Usage        []map[string]any      `json:"usage,omitempty"`
	ModelCalls   int                   `json:"modelCalls,omitempty"`
	Error        string                `json:"error,omitempty"`
}

type threadData struct {
	Path     string `json:"path"`
	Revision int    `json:"revision,omitempty"`
	Project  string `json:"project,omitempty"`
	Timeline string `json:"timeline,omitempty"`
}

type loopState struct {
	cfg           *config.Config
	target        string
	provider      string
	model         string
	timeout       time.Duration
	dryRun        bool
	progress      func(string)
	applied       int
	steps         []Step
	usage         []map[string]any
	calls         int
	checks        *timeline.CheckReport
	lastApplyStep int
	lastCheckStep int
}

// Run executes one editing call (fresh or thread follow-up).
func Run(ctx context.Context, cfg *config.Config, opts Options) (*Result, error) {
	if cfg == nil {
		cfg = &config.Config{}
	}
	progress := func(stage string) {
		if opts.Progress != nil {
			opts.Progress(stage)
		}
	}
	if strings.TrimSpace(opts.Prompt) == "" {
		return nil, fmt.Errorf("prompt is required")
	}
	if opts.MaxSteps <= 0 {
		opts.MaxSteps = DefaultMaxSteps
	}
	if opts.MaxSteps > MaxStepsCeiling {
		opts.MaxSteps = MaxStepsCeiling
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, opts.Timeout*time.Duration(opts.MaxSteps))
	defer cancel()

	var parent *llmthread.Manifest
	var target, projectName, timelineName string
	if raw := strings.TrimSpace(opts.Thread); raw != "" {
		m, err := llmthread.Load(raw)
		if err != nil {
			return nil, err
		}
		if m.Engine != "" && m.Engine != EngineName {
			return nil, fmt.Errorf("thread %q belongs to %s, not %s; start a new call without thread", raw, m.Engine, EngineName)
		}
		parent = m
		var td threadData
		if len(m.Data) > 0 {
			_ = json.Unmarshal(m.Data, &td)
		}
		if strings.TrimSpace(td.Path) == "" {
			return nil, fmt.Errorf("thread %q has no recorded timeline target; start a new call with a timeline target", raw)
		}
		target = td.Path
		projectName, timelineName = td.Project, td.Timeline
		if strings.TrimSpace(opts.Path) != "" || strings.TrimSpace(opts.Project) != "" || strings.TrimSpace(opts.Timeline) != "" {
			resolved, pname, tname, err := resolveTarget(opts)
			if err != nil {
				return nil, err
			}
			if !samePath(resolved, target) {
				return nil, fmt.Errorf("timeline is fixed for a thread (%s) and cannot change mid-thread; leave path/project/timeline out on the follow-up, or start a new call without thread", target)
			}
			projectName, timelineName = pname, tname
		}
	} else {
		resolved, pname, tname, err := resolveTarget(opts)
		if err != nil {
			return nil, err
		}
		target, projectName, timelineName = resolved, pname, tname
	}

	providerFlag, modelFlag := strings.TrimSpace(opts.Provider), strings.TrimSpace(opts.Model)
	if parent != nil {
		if providerFlag == "" && modelFlag == "" {
			providerFlag, modelFlag = parent.Provider, parent.Model
		}
	}
	providerID, modelID, err := resolveTargetModel(cfg, providerFlag, modelFlag)
	if err != nil {
		return nil, err
	}
	if parent != nil && parent.Provider != "" && parent.Model != "" && (providerID != parent.Provider || modelID != parent.Model) {
		return nil, fmt.Errorf("model is fixed for a thread (%s/%s) and cannot change mid-thread; leave provider/model out on the follow-up, or start a new call without thread", parent.Provider, parent.Model)
	}

	res := &Result{
		Provider: providerID, Model: modelID, Path: target,
		Project: projectName, Timeline: timelineName,
	}
	if rev, ok := fileRevision(target); ok {
		res.Revision = rev
	}
	st := &loopState{
		cfg: cfg, target: target, provider: providerID, model: modelID,
		timeout: opts.Timeout, progress: progress,
		lastApplyStep: -1, lastCheckStep: -1,
	}

	// Fresh state goes into the initial user prompt so the model starts from
	// the current revision without spending a step.
	stateJSON, serr := stateJSONForPrompt(target)
	if serr != nil {
		return res, serr
	}
	var history []llmthread.Turn
	if parent != nil {
		history = append(history, parent.History...)
	}
	transcript := make([]string, 0, opts.MaxSteps)
	finished := false
	var finalSummary string

	instructions := buildSystemPrompt()
	for step := 1; step <= opts.MaxSteps; step++ {
		if err := runCtx.Err(); err != nil {
			return res, err
		}
		progress(fmt.Sprintf("editing step %d/%d", step, opts.MaxSteps))
		userPrompt := buildUserPrompt(history, opts.Prompt, target, stateJSON, transcript)
		vl, verr := gen.Run(runCtx, cfg, gen.Request{
			Capability:   protocol.CapabilityText,
			ProviderID:   providerID,
			Model:        modelID,
			Prompt:       userPrompt,
			Instructions: instructions,
			NoAssets:     true,
			Timeout:      opts.Timeout,
		})
		st.calls++
		if vl != nil {
			if len(vl.Usage) > 0 {
				st.usage = append(st.usage, vl.Usage)
			} else if vl.Job != nil && len(vl.Job.Usage) > 0 {
				st.usage = append(st.usage, vl.Job.Usage)
			}
		}
		if verr != nil {
			res.Error = verr.Error()
			syncResult(res, st)
			return res, verr
		}
		text := ""
		if vl != nil {
			text = strings.TrimSpace(vl.Text)
		}
		reply, perr := parseModelReply(text)
		if perr != nil {
			stepRec := Step{Index: step, Kind: "invalid", OK: false, Error: perr.Error()}
			st.steps = append(st.steps, stepRec)
			appendTranscript(&transcript, fmt.Sprintf("Step %d:\nAssistant response was not a valid JSON command: %s\nExpected exactly one JSON object: {\"tool\":\"<name>\",\"args\":{...}} or {\"final\":{\"summary\":\"...\"}}.", step, truncateOneLine(text, 400)))
			continue
		}
		if reply.Final != nil {
			finalSummary = strings.TrimSpace(reply.Final.Summary)
			// Auto-verify edits that were not checked after the last apply.
			if st.applied > 0 && st.lastApplyStep > st.lastCheckStep {
				st.lastCheckStep = step
				st.checks = timeline.CheckFile(target)
			}
			// If verification found errors, feed them back for a bounded repair
			// attempt while steps remain instead of silently finishing.
			if st.checks != nil && !st.checks.OK && step < opts.MaxSteps {
				stepRec := Step{Index: step, Kind: "final", OK: false, Summary: finalSummary}
				st.steps = append(st.steps, stepRec)
				appendTranscript(&transcript, fmt.Sprintf("Step %d:\nAssistant tried to finish, but timeline check reported errors:\n%s\nFix the errors with the edit tools or revise the timeline before finishing.", step, checkSummaryJSON(st.checks)))
				finalSummary = ""
				continue
			}
			stepRec := Step{Index: step, Kind: "final", OK: true, Summary: finalSummary}
			st.steps = append(st.steps, stepRec)
			finished = true
			break
		}
		tool := strings.TrimSpace(reply.Tool)
		if tool == "" {
			stepRec := Step{Index: step, Kind: "invalid", OK: false, Error: "response has neither tool nor final"}
			st.steps = append(st.steps, stepRec)
			appendTranscript(&transcript, fmt.Sprintf("Step %d:\nAssistant response is missing \"tool\" or \"final\".", step))
			continue
		}
		argsPreview, _ := json.Marshal(reply.Args)
		outcome, terr := st.execTool(tool, reply.Args)
		stepRec := Step{Index: step, Kind: "tool", Tool: tool, OK: outcome.ok}
		if outcome.ok {
			stepRec.Summary = outcome.summary
			stepRec.Revision = outcome.revision
			if outcome.applied > 0 {
				st.applied += outcome.applied
				st.lastApplyStep = step
				if rev, ok := fileRevision(target); ok {
					stateJSON, _ = stateJSONForPrompt(target)
					res.Revision = rev
				}
			}
			if outcome.check != nil {
				st.checks = outcome.check
				st.lastCheckStep = step
			}
		} else {
			stepRec.Error = outcome.errText()
		}
		st.steps = append(st.steps, stepRec)
		resultText := outcome.observation()
		if terr != nil {
			resultText = mustJSON(map[string]any{"ok": false, "error": terr.Error()})
		}
		entry := fmt.Sprintf("Step %d:\nAssistant: %s\nTool %s result: %s", step, truncateText(string(argsPreview), 3000), tool, resultText)
		appendTranscript(&transcript, entry)
	}

	syncResult(res, st)
	res.Summary = finalSummary
	if finished && (st.checks == nil || st.checks.OK) {
		res.OK = true
		res.Status = "succeeded"
	} else if finished {
		res.OK = false
		res.Status = "check_failed"
		if res.Error == "" {
			res.Error = "timeline check reported errors after editing"
		}
	} else {
		res.OK = false
		res.Status = "max_steps"
		if res.Error == "" {
			res.Error = fmt.Sprintf("stopped after %d steps without a final answer", opts.MaxSteps)
		}
	}

	// Save an immutable thread node for continuation (also on max_steps so the
	// caller can continue with "continue").
	answer := finalSummary
	if !finished {
		answer = fmt.Sprintf("Status: %s. %s", res.Status, res.Error)
	} else if !res.OK && st.checks != nil {
		answer = fmt.Sprintf("%s\nTimeline check reported errors.", finalSummary)
	}
	td := threadData{Path: target, Revision: res.Revision, Project: projectName, Timeline: timelineName}
	data, _ := json.Marshal(td)
	id := llmthread.NewID(ThreadPrefix)
	m := &llmthread.Manifest{
		ID: id, Prefix: ThreadPrefix, Engine: EngineName,
		Provider: providerID, Model: modelID,
		Data: data,
		History: append(append([]llmthread.Turn{}, history...), llmthread.Turn{
			Question: opts.Prompt, Answer: answer,
		}),
	}
	if parent != nil {
		m.ParentID = parent.ID
	}
	if err := llmthread.Save(m); err == nil {
		res.Thread = id
		if parent != nil {
			res.ParentThread = parent.ID
		}
	}
	return res, nil
}

func syncResult(res *Result, st *loopState) {
	res.Steps = append([]Step{}, st.steps...)
	res.Usage = append([]map[string]any{}, st.usage...)
	res.ModelCalls = st.calls
	res.Applied = st.applied
	if st.checks != nil {
		cp := *st.checks
		if len(cp.Issues) > 50 {
			cp.Issues = cp.Issues[:50]
		}
		res.Checks = &cp
	}
	if rev, ok := fileRevision(st.target); ok {
		res.Revision = rev
	}
}

type modelReply struct {
	Tool  string         `json:"tool"`
	Args  map[string]any `json:"args"`
	Final *finalReply    `json:"final"`
}

type finalReply struct {
	Summary string `json:"summary"`
}

func parseModelReply(text string) (*modelReply, error) {
	raw, err := extractJSONObject(text)
	if err != nil {
		return nil, err
	}
	var probe struct {
		Tool  string          `json:"tool"`
		Args  map[string]any  `json:"args"`
		Final json.RawMessage `json:"final"`
	}
	if err := json.Unmarshal([]byte(raw), &probe); err != nil {
		return nil, fmt.Errorf("invalid JSON command: %w", err)
	}
	if len(probe.Final) > 0 && string(probe.Final) != "null" {
		var fr finalReply
		if err := json.Unmarshal(probe.Final, &fr); err != nil {
			// Allow "final": "summary text" as a tolerant fallback.
			var s string
			if jerr := json.Unmarshal(probe.Final, &s); jerr == nil {
				fr.Summary = s
			} else {
				return nil, fmt.Errorf("invalid final object: %w", err)
			}
		}
		return &modelReply{Final: &fr}, nil
	}
	if strings.TrimSpace(probe.Tool) == "" {
		return nil, fmt.Errorf("JSON command has neither tool nor final")
	}
	args := probe.Args
	if args == nil {
		args = map[string]any{}
	}
	return &modelReply{Tool: probe.Tool, Args: args}, nil
}

func extractJSONObject(text string) (string, error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return "", fmt.Errorf("empty model response")
	}
	if strings.HasPrefix(s, "```") {
		if i := strings.Index(s, "\n"); i >= 0 {
			s = s[i+1:]
		}
		if j := strings.LastIndex(s, "```"); j >= 0 {
			s = s[:j]
		}
		s = strings.TrimSpace(s)
	}
	start := strings.IndexByte(s, '{')
	if start < 0 {
		return "", fmt.Errorf("model response does not contain a JSON object")
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1], nil
			}
		}
	}
	return "", fmt.Errorf("model response contains an incomplete JSON object")
}

func buildUserPrompt(history []llmthread.Turn, task, target, stateJSON string, transcript []string) string {
	var b strings.Builder
	if len(history) > 0 {
		b.WriteString("Earlier in this thread:\n")
		for _, turn := range history {
			fmt.Fprintf(&b, "Q: %s\nA: %s\n\n", strings.TrimSpace(turn.Question), strings.TrimSpace(turn.Answer))
		}
	}
	fmt.Fprintf(&b, "Task:\n%s\n\n", strings.TrimSpace(task))
	fmt.Fprintf(&b, "Timeline target: %s\n\n", target)
	b.WriteString("Current timeline state (JSON):\n")
	if len(stateJSON) > maxStateChars {
		b.WriteString(truncateText(stateJSON, maxStateChars))
		b.WriteString("\n(state was truncated for length; call timeline_state with track/kind/from/to/limit to inspect the rest — revision is near the start of the JSON above)")
	} else {
		b.WriteString(stateJSON)
	}
	b.WriteString("\n")
	if len(transcript) > 0 {
		b.WriteString("\nSteps so far:\n")
		b.WriteString(truncateHeadJoin(transcript, maxTranscriptChars))
		b.WriteString("\n")
	}
	b.WriteString("\nRespond with exactly one JSON object: {\"tool\":\"<name>\",\"args\":{...}} or {\"final\":{\"summary\":\"...\"}}.")
	return b.String()
}

func appendTranscript(transcript *[]string, entry string) {
	*transcript = append(*transcript, entry)
	// Keep the tail of the transcript if it grows past the budget.
	total := 0
	for _, e := range *transcript {
		total += len(e)
	}
	for total > maxTranscriptChars && len(*transcript) > 1 {
		total -= len((*transcript)[0])
		*transcript = (*transcript)[1:]
	}
}

func truncateHeadJoin(parts []string, max int) string {
	if len(parts) == 0 {
		return ""
	}
	var b strings.Builder
	for i, p := range parts {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(p)
	}
	s := b.String()
	if len(s) <= max {
		return s
	}
	// Keep the most recent steps (tail).
	return "…(earlier steps omitted)…\n" + s[len(s)-max:]
}

func truncateText(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

func truncateOneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	rs := []rune(s)
	if max > 0 && len(rs) > max {
		return string(rs[:max]) + "…"
	}
	return s
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"ok":false,"error":"json marshal failed"}`
	}
	return string(b)
}

func stateJSONForPrompt(target string) (string, error) {
	doc, warnings, err := timeline.Load(target)
	if err != nil {
		return "", err
	}
	sum, serr := doc.SummaryWithOptions(timeline.SummaryOptions{})
	if serr != nil {
		return "", serr
	}
	fields := map[string]any{}
	raw, _ := json.Marshal(sum)
	_ = json.Unmarshal(raw, &fields)
	if len(warnings) > 0 {
		fields["warnings"] = warnings
	}
	b, _ := json.Marshal(fields)
	return string(b), nil
}

func fileRevision(target string) (int, bool) {
	doc, _, err := timeline.Load(target)
	if err != nil {
		return 0, false
	}
	return doc.Revision, true
}

func samePath(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb))
}

func resolveTarget(opts Options) (file, projectName, timelineName string, err error) {
	path := strings.TrimSpace(opts.Path)
	pRef := strings.TrimSpace(opts.Project)
	tRef := strings.TrimSpace(opts.Timeline)
	if path != "" && (pRef != "" || tRef != "") {
		return "", "", "", fmt.Errorf("give either path, or project + timeline (not both)")
	}
	if path == "" && (pRef != "" || tRef != "") {
		if pRef == "" || tRef == "" {
			return "", "", "", fmt.Errorf("project and timeline must be given together (project name/id + timeline id/name)")
		}
		p, perr := project.ResolveStoredProject(pRef)
		if perr != nil {
			return "", "", "", perr
		}
		ref, rerr := p.TimelineByName(tRef)
		if rerr != nil {
			return "", "", "", rerr
		}
		if ref.SourcePath == "" {
			return "", "", "", fmt.Errorf("timeline %q has no source path", tRef)
		}
		file, _, serr := timeline.ResolveSource(ref.SourcePath)
		if serr != nil {
			return "", "", "", serr
		}
		abs, aerr := filepath.Abs(file)
		if aerr == nil {
			file = abs
		}
		return file, p.Manifest.Name, ref.Entry.Name, nil
	}
	if path == "" {
		return "", "", "", fmt.Errorf("a timeline target is required (path, or project + timeline)")
	}
	if file, _, serr := timeline.ResolveSource(path); serr == nil {
		abs, aerr := filepath.Abs(file)
		if aerr == nil {
			file = abs
		}
		return file, "", "", nil
	}
	if looksLikeTimelinePath(path) {
		return "", "", "", fmt.Errorf("timeline source not found: %s", path)
	}
	target, terr := project.ResolveTimelineSpec(path)
	if terr != nil {
		return "", "", "", terr
	}
	file, _, serr := timeline.ResolveSource(target.SourcePath())
	if serr != nil {
		return "", "", "", serr
	}
	abs, aerr := filepath.Abs(file)
	if aerr == nil {
		file = abs
	}
	return file, target.Project.Info().Name, target.Ref.Entry.Name, nil
}

func looksLikeTimelinePath(arg string) bool {
	return strings.HasPrefix(arg, ".") || strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, `\`) ||
		(len(arg) >= 2 && arg[1] == ':') || strings.Contains(arg, `\`)
}

func resolveTargetModel(cfg *config.Config, providerFlag, modelFlag string) (string, string, error) {
	providerFlag, modelFlag = strings.TrimSpace(providerFlag), strings.TrimSpace(modelFlag)
	if providerFlag != "" || modelFlag != "" {
		return surface.ResolveTarget(cfg, protocol.CapabilityText, providerFlag, modelFlag)
	}
	if def := strings.TrimSpace(cfg.Models.Defaults[string(protocol.CapabilityText)]); def != "" {
		return surface.ResolveTarget(cfg, protocol.CapabilityText, "", def)
	}
	ids := make([]string, 0, len(cfg.Providers))
	for id := range cfg.Providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := cfg.Providers[id]
		if p.Disabled {
			continue
		}
		if def := strings.TrimSpace(p.Defaults[string(protocol.CapabilityText)]); def != "" && !p.ModelDisabled(def) {
			return surface.ResolveTarget(cfg, protocol.CapabilityText, id, def)
		}
	}
	return gen.ResolveTarget(cfg, protocol.CapabilityText, "", "")
}
