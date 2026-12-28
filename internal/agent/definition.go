package agent

import (
	"context"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/agentllm"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

// ModelFunc runs one tool-capable text model step. The control plane builds it
// (capturing the narrowed config view and provider/model), so the execution
// plane never reads config or the process-global surface itself.
type ModelFunc func(ctx context.Context, req agentllm.Request) (*agentllm.Result, error)

// ToolBinding is one resolved tool offered to a run: schema, policy classifier
// and executor. Tool bindings are built by the control plane (agentspec); the
// execution plane only dispatches through them.
type ToolBinding struct {
	Name     string
	Tool     agentllm.Tool
	Builtin  bool
	Classify func(args map[string]any) toolbox.Kind
	Execute  func(ctx context.Context, args map[string]any) (string, bool)
}

// PolicyKindDeny is the policy value that refuses a capability kind outright
// (it cannot be overridden by --yes / an approver).
const PolicyKindDeny = "deny"

// Limits bounds one agent run. Durations are stored in seconds so the
// structure serializes cleanly into a session composition record.
type Limits struct {
	MaxSteps            int     `json:"maxSteps,omitempty"`
	MaxCost             float64 `json:"maxCost,omitempty"` // in MaxCostCurrency (default: primary currency); 0 = no cap
	MaxCostCurrency     string  `json:"maxCostCurrency,omitempty"`
	ContextBudgetTokens int     `json:"contextBudgetTokens,omitempty"`
	ToolTimeoutSec      int     `json:"toolTimeoutSec,omitempty"`
	StepTimeoutSec      int     `json:"stepTimeoutSec,omitempty"`

	// Sub-second durations for in-process callers/tests; they override the
	// second-granular spec fields and are not serialized.
	ToolTimeout time.Duration `json:"-"`
	StepTimeout time.Duration `json:"-"`
}

// ToolTimeoutDuration returns the per-tool timeout (default DefaultToolTimeout).
func (l Limits) ToolTimeoutDuration() time.Duration {
	if l.ToolTimeout > 0 {
		return l.ToolTimeout
	}
	if l.ToolTimeoutSec <= 0 {
		return DefaultToolTimeout
	}
	return time.Duration(l.ToolTimeoutSec) * time.Second
}

// StepTimeoutDuration returns the per-model-call timeout (0 = none).
func (l Limits) StepTimeoutDuration() time.Duration {
	if l.StepTimeout > 0 {
		return l.StepTimeout
	}
	if l.StepTimeoutSec <= 0 {
		return 0
	}
	return time.Duration(l.StepTimeoutSec) * time.Second
}

// Policy is the declarative approval policy of an agent: each kind is either
// "ask" (default: the approver decides) or "deny" (refused before the approver
// is consulted; --yes cannot override it).
type Policy struct {
	Spend string `json:"spend,omitempty"` // ask | deny
	Write string `json:"write,omitempty"` // ask | deny
}

// Denies reports whether the policy refuses a capability kind outright.
func (p Policy) Denies(kind toolbox.Kind) bool {
	switch kind {
	case toolbox.KindSpend:
		return strings.EqualFold(strings.TrimSpace(p.Spend), PolicyKindDeny)
	case toolbox.KindWrite:
		return strings.EqualFold(strings.TrimSpace(p.Write), PolicyKindDeny)
	}
	return false
}

// SkillRef is one skill entry rendered into the system prompt: catalog entries
// carry name/description/scope; preloaded entries also carry the body.
type SkillRef struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	WhenToUse   string `json:"whenToUse,omitempty"`
	Source      string `json:"source,omitempty"`
	AppliesTo   string `json:"appliesTo,omitempty"` // human-readable scope hint
	Preloaded   bool   `json:"preloaded,omitempty"`
	Body        string `json:"body,omitempty"`
}

// PromptConfig is the composition-owned content of the system prompt. The
// execution plane renders it (stable identity/rules/instructions → skills →
// context → volatile facts).
type PromptConfig struct {
	Identity     string     `json:"identity,omitempty"`
	Instructions string     `json:"instructions,omitempty"`
	Skills       []SkillRef `json:"skills,omitempty"`
	Preloaded    []SkillRef `json:"preloaded,omitempty"`
	Memory       string     `json:"memory,omitempty"`
	User         string     `json:"user,omitempty"`
}

// Composition is the serializable summary of one resolved agent composition
// (recorded in the session as a `composition` entry for audit and resume).
type Composition struct {
	Spec         string   `json:"spec"`
	SpecSource   string   `json:"specSource,omitempty"` // builtin | user | file
	SpecDigest   string   `json:"specDigest,omitempty"`
	Surface      string   `json:"surface,omitempty"`
	Provider     string   `json:"provider,omitempty"`
	Model        string   `json:"model,omitempty"`
	Tools        []string `json:"tools,omitempty"`
	Skills       []string `json:"skills,omitempty"`
	Preloaded    []string `json:"preloaded,omitempty"`
	PromptDigest string   `json:"promptDigest,omitempty"`
	Limits       Limits   `json:"limits,omitempty"`
	Policy       Policy   `json:"policy,omitempty"`
	Digest       string   `json:"digest,omitempty"`
}

// Definition is the immutable resolved composition of one agent: everything
// the execution plane needs to run a prompt turn, and nothing it has to look
// up from globals.
type Definition struct {
	SpecID     string
	SpecName   string
	SpecSource string
	SpecDigest string
	Surface    string
	Provider   string
	Model      string
	Tools      []*ToolBinding
	Limits     Limits
	Policy     Policy
	Prompt     PromptConfig
	Chat       ModelFunc
	// Scope wraps a tool-execution context with the run's scope (e.g. a
	// surface-bound context). Optional; nil means no scope wrapper.
	Scope   func(context.Context) context.Context
	Summary Composition
	// Warnings are non-fatal resolution notes (filtered/unavailable things).
	Warnings []string
}

// ToolOrder returns the tool binding names in order (for tests/explain).
func (d *Definition) ToolOrder() []string {
	if d == nil {
		return nil
	}
	out := make([]string, 0, len(d.Tools))
	for _, t := range d.Tools {
		out = append(out, t.Name)
	}
	return out
}
