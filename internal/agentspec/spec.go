// Package agentspec is vivat's agent control plane: it stores declarative
// agent definitions ($VIVAT_HOME/agents/<id>.json), merges them through
// `extends`, and resolves an immutable agent.Definition (tools, skills, model,
// prompt content, limits, policy, approval scope) from the capability catalog
// and the current config/environment.
//
// The execution plane (internal/agent) consumes only the resolved Definition;
// this package never runs a loop and the loop never reads globals.
package agentspec

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/agent"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pricing"
)

// ModelSpec optionally pins the agent's driver model (text capability).
// Empty fields fall back to models.defaults.text / the bound surface default.
type ModelSpec struct {
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
}

// ToolsSpec selects the agent's tool set: packs expanded within the scope
// ceiling, plus extra tool names, minus excluded names. An empty block inherits
// the scope ceiling set (surface / platform default packs).
type ToolsSpec struct {
	Packs   []string `json:"packs,omitempty"`
	Include []string `json:"include,omitempty"`
	Exclude []string `json:"exclude,omitempty"`
}

// Empty reports whether the block selects nothing (inherit the ceiling set).
func (t ToolsSpec) Empty() bool {
	return len(t.Packs) == 0 && len(t.Include) == 0 && len(t.Exclude) == 0
}

// SkillsSpec selects the skill catalog (glob patterns over skill names),
// excludes some, and preloads others (their bodies are injected into the
// system prompt; preloaded skills are not repeated in the catalog).
// Empty include = generic skills plus scoped skills matching a configured,
// in-scope model.
type SkillsSpec struct {
	Include []string `json:"include,omitempty"`
	Exclude []string `json:"exclude,omitempty"`
	Preload []string `json:"preload,omitempty"`
}

// Empty reports whether the block selects nothing (inherit defaults).
func (s SkillsSpec) Empty() bool {
	return len(s.Include) == 0 && len(s.Exclude) == 0 && len(s.Preload) == 0
}

// LimitsSpec overrides individual run limits; unset (nil) fields inherit.
type LimitsSpec struct {
	MaxSteps            *int     `json:"maxSteps,omitempty"`
	MaxCost             *float64 `json:"maxCost,omitempty"`
	MaxCostCurrency     *string  `json:"maxCostCurrency,omitempty"`
	ContextBudgetTokens *int     `json:"contextBudgetTokens,omitempty"`
	ToolTimeoutSec      *int     `json:"toolTimeoutSec,omitempty"`
	StepTimeoutSec      *int     `json:"stepTimeoutSec,omitempty"`
}

// PolicySpec declares the approval ceiling per capability kind: "ask" (default;
// the approver decides) or "deny" (refused before the approver; --yes cannot
// override). Omitted fields inherit (in an extends chain) or default to ask.
type PolicySpec struct {
	Spend string `json:"spend,omitempty"` // ask | deny
	Write string `json:"write,omitempty"` // ask | deny
}

// Spec is one agent definition as stored on disk (or synthesized as a builtin).
type Spec struct {
	ID           string      `json:"id"`
	Name         string      `json:"name,omitempty"`
	Description  string      `json:"description,omitempty"`
	Extends      string      `json:"extends,omitempty"`
	Surface      string      `json:"surface,omitempty"`
	Model        ModelSpec   `json:"model,omitempty"`
	Tools        ToolsSpec   `json:"tools,omitempty"`
	Skills       SkillsSpec  `json:"skills,omitempty"`
	Instructions string      `json:"instructions,omitempty"`
	Limits       *LimitsSpec `json:"limits,omitempty"`
	Policy       *PolicySpec `json:"policy,omitempty"`
}

// builtinSpecs are the shipped agent definitions. `default` reproduces the
// pre-composition built-in agent (platform default packs, full skill catalog,
// ask/ask policy); a user file $VIVAT_HOME/agents/default.json overrides it.
func builtinSpecs() []Spec {
	return []Spec{
		{
			ID:          "default",
			Name:        "Default media agent",
			Description: "All-round media agent: generation, understanding, media transforms, timeline editing and projects with the platform's default tool set.",
		},
		{
			ID:          "editor",
			Name:        "Timeline editor",
			Description: "NLE / project editing agent: timeline, project, assets, source inspection and local media transforms. Never spends on paid generation.",
			Tools: ToolsSpec{Include: []string{
				"vivat_timeline", "vivat_project", "vivat_asset", "vivat_models",
				"vivat_recording", "vivat_video", "vivat_image",
			}},
			Skills: SkillsSpec{
				Include: []string{"timeline-editing"},
				Preload: []string{"timeline-editing"},
			},
			Policy: &PolicySpec{Spend: "deny", Write: "ask"},
		},
		{
			ID:          "analyst",
			Name:        "Read-only analyst",
			Description: "Read-only analysis agent: understand, ask, source inspection and assets. Never writes timelines/config; paid analysis asks for approval.",
			Tools: ToolsSpec{Include: []string{
				"vivat_understand", "vivat_ask", "vivat_recording", "vivat_asset", "vivat_models",
			}},
			Skills: SkillsSpec{Include: []string{"vivat-workflow"}},
			Policy: &PolicySpec{Spend: "ask", Write: "deny"},
		},
	}
}

// BuiltinSpecs returns the shipped builtin agent definitions.
func BuiltinSpecs() []Spec {
	out := builtinSpecs()
	for i := range out {
		out[i].ID = strings.TrimSpace(out[i].ID)
	}
	return out
}

// Builtin finds a shipped builtin spec by id.
func Builtin(id string) (Spec, bool) {
	id = strings.TrimSpace(id)
	for _, s := range builtinSpecs() {
		if s.ID == id {
			return s, true
		}
	}
	return Spec{}, false
}

// Validate checks the structural rules of a spec (names, policy values,
// limits ranges).
func Validate(spec *Spec) error {
	if spec == nil {
		return fmt.Errorf("agent spec is required")
	}
	if !ValidID(spec.ID) {
		return fmt.Errorf("invalid agent id %q: use lowercase letters, digits and hyphens (e.g. editor)", spec.ID)
	}
	if s := strings.TrimSpace(spec.Extends); s != "" && !ValidID(s) {
		return fmt.Errorf("agent %q: invalid extends %q", spec.ID, s)
	}
	if s := strings.TrimSpace(spec.Surface); s != "" {
		if _, ok := surfaceNameOK(s); !ok {
			return fmt.Errorf("agent %q: invalid surface name %q", spec.ID, s)
		}
	}
	if spec.Policy != nil {
		for _, field := range []struct{ name, value string }{
			{"spend", spec.Policy.Spend}, {"write", spec.Policy.Write},
		} {
			v := strings.ToLower(strings.TrimSpace(field.value))
			if v != "" && v != "ask" && v != "deny" {
				return fmt.Errorf("agent %q: policy.%s must be ask or deny (got %q)", spec.ID, field.name, field.value)
			}
		}
	}
	if l := spec.Limits; l != nil {
		if l.MaxSteps != nil && *l.MaxSteps <= 0 {
			return fmt.Errorf("agent %q: limits.maxSteps must be > 0", spec.ID)
		}
		if l.MaxCost != nil && *l.MaxCost < 0 {
			return fmt.Errorf("agent %q: limits.maxCost must be >= 0", spec.ID)
		}
		if l.MaxCostCurrency != nil {
			code := strings.TrimSpace(*l.MaxCostCurrency)
			if code != "" && !pricing.ValidCurrencyCode(code) {
				return fmt.Errorf("agent %q: limits.maxCostCurrency %q is invalid (want an ISO-style currency code like USD or CNY)", spec.ID, *l.MaxCostCurrency)
			}
		}
		if l.ContextBudgetTokens != nil && *l.ContextBudgetTokens < 0 {
			return fmt.Errorf("agent %q: limits.contextBudgetTokens must be >= 0", spec.ID)
		}
		if l.ToolTimeoutSec != nil && *l.ToolTimeoutSec < 0 {
			return fmt.Errorf("agent %q: limits.toolTimeoutSec must be >= 0", spec.ID)
		}
		if l.StepTimeoutSec != nil && *l.StepTimeoutSec < 0 {
			return fmt.Errorf("agent %q: limits.stepTimeoutSec must be >= 0", spec.ID)
		}
	}
	for _, name := range spec.Tools.Exclude {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("agent %q: tools.exclude has an empty entry", spec.ID)
		}
	}
	return nil
}

// surfaceNameOK mirrors surface's kebab-case name rule (kept local to avoid
// an import cycle concern; surface itself validates the real definition).
func surfaceNameOK(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 64 {
		return "", false
	}
	for i, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || (r == '-' && i > 0)
		if !ok {
			return "", false
		}
	}
	return name, true
}

// mergeSpec merges a child spec over its parent: unset scalars inherit, tools
// and skills blocks replace wholesale when present, instructions append
// (parent then child), limits and policy merge field by field.
func mergeSpec(parent, child Spec) Spec {
	out := parent
	out.ID = child.ID
	if strings.TrimSpace(child.Name) != "" {
		out.Name = child.Name
	}
	if strings.TrimSpace(child.Description) != "" {
		out.Description = child.Description
	}
	out.Extends = ""
	if strings.TrimSpace(child.Surface) != "" {
		out.Surface = child.Surface
	}
	if strings.TrimSpace(child.Model.Provider) != "" {
		out.Model.Provider = child.Model.Provider
	}
	if strings.TrimSpace(child.Model.Model) != "" {
		out.Model.Model = child.Model.Model
	}
	if !child.Tools.Empty() {
		out.Tools = child.Tools
	}
	if !child.Skills.Empty() {
		out.Skills = child.Skills
	}
	base := strings.TrimSpace(parent.Instructions)
	extra := strings.TrimSpace(child.Instructions)
	switch {
	case base != "" && extra != "":
		out.Instructions = base + "\n\n" + extra
	case extra != "":
		out.Instructions = extra
	default:
		out.Instructions = base
	}
	if child.Limits != nil {
		if out.Limits == nil {
			out.Limits = &LimitsSpec{}
		} else {
			cp := *out.Limits
			out.Limits = &cp
		}
		if p := parent.Limits; p != nil {
			out.Limits = &LimitsSpec{
				MaxSteps:            cloneInt(p.MaxSteps),
				MaxCost:             cloneFloat(p.MaxCost),
				MaxCostCurrency:     cloneString(p.MaxCostCurrency),
				ContextBudgetTokens: cloneInt(p.ContextBudgetTokens),
				ToolTimeoutSec:      cloneInt(p.ToolTimeoutSec),
				StepTimeoutSec:      cloneInt(p.StepTimeoutSec),
			}
		}
		c := child.Limits
		if c.MaxSteps != nil {
			out.Limits.MaxSteps = cloneInt(c.MaxSteps)
		}
		if c.MaxCost != nil {
			out.Limits.MaxCost = cloneFloat(c.MaxCost)
		}
		if c.MaxCostCurrency != nil {
			out.Limits.MaxCostCurrency = cloneString(c.MaxCostCurrency)
		}
		if c.ContextBudgetTokens != nil {
			out.Limits.ContextBudgetTokens = cloneInt(c.ContextBudgetTokens)
		}
		if c.ToolTimeoutSec != nil {
			out.Limits.ToolTimeoutSec = cloneInt(c.ToolTimeoutSec)
		}
		if c.StepTimeoutSec != nil {
			out.Limits.StepTimeoutSec = cloneInt(c.StepTimeoutSec)
		}
	}
	if child.Policy != nil {
		if parent.Policy != nil {
			cp := *parent.Policy
			out.Policy = &cp
		} else {
			out.Policy = &PolicySpec{}
		}
		if strings.TrimSpace(child.Policy.Spend) != "" {
			out.Policy.Spend = child.Policy.Spend
		}
		if strings.TrimSpace(child.Policy.Write) != "" {
			out.Policy.Write = child.Policy.Write
		}
	}
	return out
}

func cloneInt(v *int) *int {
	if v == nil {
		return nil
	}
	n := *v
	return &n
}

func cloneFloat(v *float64) *float64 {
	if v == nil {
		return nil
	}
	n := *v
	return &n
}

func cloneString(v *string) *string {
	if v == nil {
		return nil
	}
	n := *v
	return &n
}

// specDigest is a short stable digest of the merged spec.
func specDigest(spec Spec) string {
	data, _ := json.Marshal(spec)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:6])
}

// ResolveOptions carries entry-bound scope and explicit per-run overrides.
// Overrides are applied on top of the spec (CLI flags / API body fields).
type ResolveOptions struct {
	Home     string
	Surface  string // entry-bound surface ceiling ("" = none; spec.Surface applies)
	Platform string // cli | webui | mcp (default cli)
	Session  *agent.Session

	// Explicit run overrides (zero/empty = not provided).
	Provider            string
	Model               string
	MaxSteps            int
	MaxCost             *float64
	MaxCostCurrency     string
	ContextBudgetTokens int
	ToolTimeoutSec      int
	StepTimeoutSec      int
	// Explicit durations (CLI --step-timeout / --tool-timeout); override the
	// second-granular fields when > 0 and keep sub-second precision.
	ToolTimeout time.Duration
	StepTimeout time.Duration

	// SpecSource is filled by ResolveSpec (builtin | user | file).
	SpecSource string
}

// DefaultHome returns opts.Home or the configured VIVAT_HOME.
func (o ResolveOptions) home() string {
	if h := strings.TrimSpace(o.Home); h != "" {
		return h
	}
	return config.Home()
}

func (o ResolveOptions) platform() string {
	p := strings.ToLower(strings.TrimSpace(o.Platform))
	if p == "" {
		return "cli"
	}
	return p
}
