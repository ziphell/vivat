package agentspec

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/agent"
	"github.com/vivat-ai/vivat/internal/agentllm"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/mcp"
	"github.com/vivat-ai/vivat/internal/modelview"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/skill"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

// ResolveSpec loads ref (id or file path), merges its extends chain and
// resolves it into an immutable Definition under opts scope/overrides.
func ResolveSpec(cfg *config.Config, home, ref string, opts ResolveOptions) (*agent.Definition, error) {
	spec, source, _, _, err := LoadMerged(home, ref)
	if err != nil {
		return nil, err
	}
	opts.SpecSource = source
	return Resolve(cfg, home, spec, opts)
}

// Resolve resolves a merged spec into an immutable agent.Definition.
//
// Layers (each narrows, never widens):
//
//	inventory (capability catalog) → config.Tools.Disabled + runtime gate →
//	ceiling (entry-bound surface / spec.Surface / platform default packs) →
//	spec.tools (packs ∩ ceiling + include − exclude) → builtin agent tools →
//	explicit run overrides (limits, model within the surface allowlist)
//
// Unknown names are hard errors; capabilities that exist in the inventory but
// are currently unavailable (gated, disabled, outside the ceiling) are filtered
// with a warning and reason.
func Resolve(cfg *config.Config, home string, spec *Spec, opts ResolveOptions) (*agent.Definition, error) {
	if spec == nil {
		return nil, fmt.Errorf("agent spec is required")
	}
	if err := Validate(spec); err != nil {
		return nil, err
	}
	if cfg == nil {
		cfg = &config.Config{}
	}
	home = strings.TrimSpace(home)
	if home == "" {
		home = opts.home()
	}
	caps := toolbox.DetectCapabilities()
	var warnings []string

	// 1. Scope ceiling.
	bound := strings.TrimSpace(opts.Surface)
	specSurface := strings.TrimSpace(spec.Surface)
	if bound != "" && specSurface != "" && !strings.EqualFold(bound, specSurface) {
		return nil, fmt.Errorf("agent %q names surface %q but this entry is bound to surface %q — a bound surface cannot be widened or swapped; remove the spec surface or run with --surface %s", spec.ID, specSurface, bound, specSurface)
	}
	ceiling := bound
	if ceiling == "" {
		ceiling = specSurface
	}
	var ceilingTools []toolbox.Tool
	var surfaceRes *surface.Resolved
	if ceiling != "" {
		res, err := surface.Resolve(cfg, ceiling, caps)
		if err != nil {
			return nil, fmt.Errorf("agent %q: %w", spec.ID, err)
		}
		surfaceRes = res
		ceilingTools = res.Tools
	} else {
		tools, err := toolbox.ResolveAvailable(PlatformPacks(cfg, opts.platform()), cfg.Tools.Disabled)
		if err != nil {
			return nil, fmt.Errorf("agent %q: %w", spec.ID, err)
		}
		ceilingTools = tools
	}

	// 2. Tool selection within the ceiling.
	selectedTools, toolWarnings, err := selectTools(spec, ceilingTools, cfg, ceiling, caps)
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, toolWarnings...)

	// 3. Driver model (text): flags override the spec; both must satisfy the
	// surface allowlist.
	provOverride := strings.TrimSpace(opts.Provider)
	if provOverride == "" {
		provOverride = strings.TrimSpace(spec.Model.Provider)
	}
	modelOverride := strings.TrimSpace(opts.Model)
	if modelOverride == "" {
		modelOverride = strings.TrimSpace(spec.Model.Model)
	}
	providerID, modelID, err := surface.ResolveTargetFor(cfg, ceiling, protocol.CapabilityText, provOverride, modelOverride)
	if err != nil {
		return nil, fmt.Errorf("agent %q: %w", spec.ID, err)
	}

	// 4. Skills selection (generic + model-matched scoped skills, include /
	// exclude / preload).
	skillSel, err := selectSkills(spec, cfg, ceiling, surfaceRes, home)
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, skillSel.warnings...)

	// 5. Tool bindings: selected tools + agent builtins (skill tool restricted
	// to the selected skill set).
	bindings := toolBindings(selectedTools)
	bindings = append(bindings, agent.BuiltinTools(agent.BuiltinOptions{
		Home:          home,
		Session:       opts.Session,
		LoadSkill:     skillLoader(home),
		AllowedSkills: skillSel.allowed,
	})...)

	// 6. Prompt content + memory.
	memory, userText := agent.ReadMemory(home)
	prompt := agent.PromptConfig{
		Instructions: strings.TrimSpace(spec.Instructions),
		Skills:       skillSel.catalog,
		Preloaded:    skillSel.preloaded,
		Memory:       memory,
		User:         userText,
	}

	// 7. Limits and policy.
	limits := resolveLimits(spec, opts)
	policy := resolvePolicy(spec)

	// 8. Model caller: closure over the narrowed config view.
	chatCfg := cfg
	if ceiling != "" {
		narrow, nerr := surface.NarrowConfig(cfg, ceiling)
		if nerr != nil {
			return nil, nerr
		}
		chatCfg = narrow
	}
	chat := func(ctx context.Context, req agentllm.Request) (*agentllm.Result, error) {
		return agentllm.ChatTarget(ctx, chatCfg, providerID, modelID, req)
	}

	// 9. Per-run scope wrapper (context-carried surface for tool handlers).
	var scope func(context.Context) context.Context
	if ceiling != "" {
		name := ceiling
		scope = func(ctx context.Context) context.Context { return surface.WithContext(ctx, name) }
	}

	// 10. Composition record + digest.
	toolNames := make([]string, 0, len(bindings))
	for _, b := range bindings {
		toolNames = append(toolNames, b.Name)
	}
	skillNames := make([]string, 0, len(skillSel.catalog))
	for _, s := range skillSel.catalog {
		skillNames = append(skillNames, s.Name)
	}
	preloadNames := make([]string, 0, len(skillSel.preloaded))
	for _, s := range skillSel.preloaded {
		preloadNames = append(preloadNames, s.Name)
	}
	source := strings.TrimSpace(opts.SpecSource)
	if source == "" {
		source = "spec"
	}
	summary := agent.Composition{
		Spec:         spec.ID,
		SpecSource:   source,
		SpecDigest:   specDigest(*spec),
		Surface:      ceiling,
		Provider:     providerID,
		Model:        modelID,
		Tools:        toolNames,
		Skills:       skillNames,
		Preloaded:    preloadNames,
		PromptDigest: promptDigest(prompt),
		Limits:       limits,
		Policy:       policy,
	}
	summary.Digest = compositionDigest(summary)

	specName := strings.TrimSpace(spec.Name)
	if specName == "" {
		specName = spec.ID
	}
	return &agent.Definition{
		SpecID:     spec.ID,
		SpecName:   specName,
		SpecSource: source,
		SpecDigest: summary.SpecDigest,
		Surface:    ceiling,
		Provider:   providerID,
		Model:      modelID,
		Tools:      bindings,
		Limits:     limits,
		Policy:     policy,
		Prompt:     prompt,
		Chat:       chat,
		Scope:      scope,
		Summary:    summary,
		Warnings:   warnings,
	}, nil
}

// PlatformPacks mirrors the CLI platform default pack list. Exported for
// explain tooling and tests.
func PlatformPacks(cfg *config.Config, platform string) []string {
	if cfg != nil {
		if packs, ok := cfg.Tools.PlatformPacks[platform]; ok && len(packs) > 0 {
			return packs
		}
	}
	if packs, ok := toolbox.DefaultPlatformPacks[platform]; ok {
		return packs
	}
	return []string{"core"}
}

func selectTools(spec *Spec, ceilingTools []toolbox.Tool, cfg *config.Config, ceilingName string, caps toolbox.Capabilities) ([]toolbox.Tool, []string, error) {
	var warnings []string
	if spec.Tools.Empty() {
		return append([]toolbox.Tool(nil), ceilingTools...), warnings, nil
	}
	ceiling := map[string]toolbox.Tool{}
	for _, t := range ceilingTools {
		ceiling[t.Name] = t
	}
	inventory := map[string]toolbox.Tool{}
	for _, t := range toolbox.Catalog() {
		inventory[t.Name] = t
	}
	disabled := map[string]bool{}
	for _, d := range cfg.Tools.Disabled {
		disabled[strings.TrimSpace(d)] = true
	}
	for _, p := range spec.Tools.Packs {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !toolbox.IsKnownName(p) {
			return nil, nil, fmt.Errorf("agent %q: unknown pack or tool %q in tools.packs (see `vivat tools packs`)", spec.ID, p)
		}
	}
	validateNames := func(field string, names []string) error {
		for _, n := range names {
			n = strings.TrimSpace(n)
			if n == "" {
				continue
			}
			if !toolbox.IsTool(n) {
				return fmt.Errorf("agent %q: unknown tool %q in tools.%s (see `vivat tools ls`)", spec.ID, n, field)
			}
		}
		return nil
	}
	if err := validateNames("include", spec.Tools.Include); err != nil {
		return nil, nil, err
	}
	if err := validateNames("exclude", spec.Tools.Exclude); err != nil {
		return nil, nil, err
	}

	intended := map[string]bool{}
	if len(spec.Tools.Packs) == 0 && len(spec.Tools.Include) == 0 {
		// exclude-only: start from the full ceiling set and subtract.
		for _, t := range ceilingTools {
			intended[t.Name] = true
		}
	} else {
		if len(spec.Tools.Packs) > 0 {
			expanded, err := toolbox.Resolve(spec.Tools.Packs, nil)
			if err != nil {
				return nil, nil, fmt.Errorf("agent %q: %w", spec.ID, err)
			}
			for _, t := range expanded {
				intended[t.Name] = true
			}
		}
		for _, n := range spec.Tools.Include {
			if n = strings.TrimSpace(n); n != "" {
				intended[n] = true
			}
		}
	}
	for _, n := range spec.Tools.Exclude {
		delete(intended, strings.TrimSpace(n))
	}

	explicitInclude := map[string]bool{}
	for _, n := range spec.Tools.Include {
		if n = strings.TrimSpace(n); n != "" {
			explicitInclude[strings.ToLower(n)] = true
		}
	}
	selected := map[string]bool{}
	extra := map[string]toolbox.Tool{} // inventory tools explicitly included beyond the platform packs (no surface bound)
	for name := range intended {
		if _, ok := ceiling[name]; ok {
			selected[name] = true
			continue
		}
		t := inventory[name]
		switch {
		case disabled[name]:
			warnings = append(warnings, fmt.Sprintf("tool %s is disabled in config (tools.disabled)", name))
		default:
			if reason := toolbox.GateReason(t, caps); reason != "" {
				warnings = append(warnings, fmt.Sprintf("tool %s is unavailable: %s", name, reason))
			} else if ceilingName != "" {
				warnings = append(warnings, fmt.Sprintf("tool %s is not allowed by surface %q", name, ceilingName))
			} else if explicitInclude[strings.ToLower(name)] {
				// With no surface bound an explicit include may add any
				// inventory tool (e.g. a plugin-contributed tool) beyond the
				// platform default packs.
				selected[name] = true
				extra[name] = t
			} else {
				warnings = append(warnings, fmt.Sprintf("tool %s is outside the platform default packs for this entry — add a pack or include it in a surface", name))
			}
		}
	}
	out := make([]toolbox.Tool, 0, len(selected))
	for _, ct := range toolbox.Catalog() {
		if !selected[ct.Name] {
			continue
		}
		if t, ok := ceiling[ct.Name]; ok {
			out = append(out, t)
		} else if t, ok := extra[ct.Name]; ok {
			out = append(out, t)
		}
	}
	return out, warnings, nil
}

type skillSelection struct {
	catalog   []agent.SkillRef
	preloaded []agent.SkillRef
	allowed   []string
	warnings  []string
}

func matchSkillNames(all []skill.Summary, pattern string) ([]string, error) {
	pat := strings.ToLower(strings.TrimSpace(pattern))
	if pat == "" {
		return nil, nil
	}
	glob := strings.ContainsAny(pat, "*?[")
	var out []string
	for _, s := range all {
		name := strings.ToLower(s.Name)
		if glob {
			ok, err := path.Match(pat, name)
			if err != nil {
				return nil, fmt.Errorf("invalid pattern: %v", err)
			}
			if ok {
				out = append(out, s.Name)
			}
		} else if name == pat {
			out = append(out, s.Name)
		}
	}
	return out, nil
}

// ScopeText renders a skill scope as a concise human/agent-facing hint.
func ScopeText(sc skill.Scope) string {
	var parts []string
	add := func(label string, vals []string) {
		if len(vals) > 0 {
			parts = append(parts, label+": "+strings.Join(vals, ","))
		}
	}
	add("protocols", sc.Protocols)
	add("models", sc.Models)
	add("providers", sc.Providers)
	add("capabilities", sc.Capabilities)
	add("modes", sc.Modes)
	return strings.Join(parts, "; ")
}

func selectSkills(spec *Spec, cfg *config.Config, ceilingName string, surfaceRes *surface.Resolved, home string) (*skillSelection, error) {
	all := skill.List(home)
	byName := map[string]skill.Summary{}
	for _, s := range all {
		byName[s.Name] = s
	}

	// Which scoped skills are relevant to at least one configured, in-scope model?
	matched := map[string]bool{}
	modelCfg := cfg
	var allow []string
	if ceilingName != "" {
		if narrow, err := surface.NarrowConfig(cfg, ceilingName); err == nil {
			modelCfg = narrow
		}
		if surfaceRes != nil {
			allow = surfaceRes.Models.Allow
		}
	}
	for _, m := range modelview.Describe(modelCfg, modelview.Options{Allow: allow, Home: home}) {
		modes := make([]string, 0, len(m.Modes))
		for _, mode := range m.Modes {
			modes = append(modes, mode.ID)
		}
		facts := skill.ModelFacts{
			Provider: m.Provider, Model: m.Model, Protocol: m.Protocol,
			Capabilities: m.Capabilities, Modes: modes,
		}
		for _, s := range skill.MatchingScoped(all, facts) {
			matched[s.Name] = true
		}
	}

	selected := map[string]bool{}
	var warnings []string
	if len(spec.Skills.Include) > 0 {
		for _, pat := range spec.Skills.Include {
			pat = strings.TrimSpace(pat)
			if pat == "" {
				continue
			}
			hits, err := matchSkillNames(all, pat)
			if err != nil {
				return nil, fmt.Errorf("agent %q: skills.include %q: %v", spec.ID, pat, err)
			}
			if len(hits) == 0 {
				return nil, fmt.Errorf("agent %q: unknown skill pattern %q in skills.include (see `vivat skill list`)", spec.ID, pat)
			}
			for _, n := range hits {
				selected[n] = true
			}
		}
		// Explicit includes that are scoped but match no configured model are
		// allowed but flagged.
		for name := range selected {
			if s, ok := byName[name]; ok && s.AppliesTo.Scoped() && !matched[name] {
				warnings = append(warnings, fmt.Sprintf("skill %s is scoped (%s) but no configured model matches it right now", name, ScopeText(s.AppliesTo)))
			}
		}
	} else {
		for _, s := range all {
			if !s.AppliesTo.Scoped() || matched[s.Name] {
				selected[s.Name] = true
			}
		}
	}

	excluded := map[string]bool{}
	for _, pat := range spec.Skills.Exclude {
		pat = strings.TrimSpace(pat)
		if pat == "" {
			continue
		}
		hits, err := matchSkillNames(all, pat)
		if err != nil {
			return nil, fmt.Errorf("agent %q: skills.exclude %q: %v", spec.ID, pat, err)
		}
		if len(hits) == 0 {
			return nil, fmt.Errorf("agent %q: unknown skill pattern %q in skills.exclude (see `vivat skill list`)", spec.ID, pat)
		}
		for _, n := range hits {
			excluded[n] = true
			delete(selected, n)
		}
	}

	preloadNames := make([]string, 0, len(spec.Skills.Preload))
	preloadSet := map[string]bool{}
	for _, raw := range spec.Skills.Preload {
		n := strings.TrimSpace(raw)
		if n == "" {
			continue
		}
		if _, ok := byName[n]; !ok {
			return nil, fmt.Errorf("agent %q: unknown skill %q in skills.preload (see `vivat skill list`)", spec.ID, n)
		}
		if excluded[n] {
			return nil, fmt.Errorf("agent %q: skill %q is both excluded and preloaded", spec.ID, n)
		}
		selected[n] = true
		if !preloadSet[n] {
			preloadSet[n] = true
			preloadNames = append(preloadNames, n)
		}
		if s := byName[n]; s.AppliesTo.Scoped() && !matched[n] {
			warnings = append(warnings, fmt.Sprintf("preload skill %s is scoped (%s) but no configured model matches it right now", n, ScopeText(s.AppliesTo)))
		}
	}

	out := &skillSelection{warnings: warnings}
	allowed := make([]string, 0, len(selected))
	for _, s := range all {
		if !selected[s.Name] {
			continue
		}
		allowed = append(allowed, s.Name)
		if preloadSet[s.Name] {
			sk, err := skill.Load(home, s.Name)
			if err != nil {
				return nil, fmt.Errorf("agent %q: preload skill %q: %w", spec.ID, s.Name, err)
			}
			out.preloaded = append(out.preloaded, agent.SkillRef{
				Name: s.Name, Description: s.Description, WhenToUse: s.WhenToUse,
				Source: s.Source, AppliesTo: ScopeText(s.AppliesTo), Preloaded: true, Body: sk.Body,
			})
			continue
		}
		out.catalog = append(out.catalog, agent.SkillRef{
			Name: s.Name, Description: s.Description, WhenToUse: s.WhenToUse,
			Source: s.Source, AppliesTo: ScopeText(s.AppliesTo),
		})
	}
	sort.Strings(allowed)
	out.allowed = allowed
	return out, nil
}

func skillLoader(home string) func(name string) (agent.BuiltinSkill, error) {
	return func(name string) (agent.BuiltinSkill, error) {
		sk, err := skill.Load(home, name)
		if err != nil {
			return agent.BuiltinSkill{}, err
		}
		return agent.BuiltinSkill{
			Name: sk.Name, Description: sk.Description, WhenToUse: sk.WhenToUse,
			Source: sk.Source, Path: sk.Path, Body: sk.Body,
		}, nil
	}
}

func toolBindings(tools []toolbox.Tool) []*agent.ToolBinding {
	handlers := mcp.BuildHandlers()
	content := mcp.BuildContentHandlers()
	out := make([]*agent.ToolBinding, 0, len(tools))
	for _, t := range tools {
		name := t.Name
		pol, _ := toolbox.PolicyOf(name)
		schema := t.InputSchema
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		handler := handlers[name]
		rich := content[name]
		out = append(out, &agent.ToolBinding{
			Name: name,
			Tool: agentllm.Tool{Name: name, Description: t.Description, Parameters: schema},
			Classify: func(args map[string]any) toolbox.Kind {
				return pol.ForAction(actionOf(args))
			},
			Execute: func(ctx context.Context, args map[string]any) (string, bool) {
				if rich != nil {
					blocks, isError := rich(ctx, args)
					return joinBlocks(blocks), isError
				}
				if handler != nil {
					return handler(ctx, args)
				}
				return fmt.Sprintf(`{"error":"tool %q has no handler"}`, name), true
			},
		})
	}
	return out
}

func actionOf(args map[string]any) string {
	if s, ok := args["action"].(string); ok {
		return strings.ToLower(strings.TrimSpace(s))
	}
	return ""
}

func joinBlocks(blocks []map[string]any) string {
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if t, _ := b["type"].(string); t != "text" {
			continue
		}
		if text, ok := b["text"].(string); ok && text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n")
}

func resolveLimits(spec *Spec, opts ResolveOptions) agent.Limits {
	l := agent.Limits{
		MaxSteps:            agent.DefaultMaxSteps,
		ContextBudgetTokens: agent.DefaultContextBudgetTokens,
		ToolTimeoutSec:      1800,
	}
	if sl := spec.Limits; sl != nil {
		if sl.MaxSteps != nil {
			l.MaxSteps = *sl.MaxSteps
		}
		if sl.MaxCost != nil {
			l.MaxCost = *sl.MaxCost
		}
		if sl.MaxCostCurrency != nil {
			l.MaxCostCurrency = strings.ToUpper(strings.TrimSpace(*sl.MaxCostCurrency))
		}
		if sl.ContextBudgetTokens != nil {
			l.ContextBudgetTokens = *sl.ContextBudgetTokens
		}
		if sl.ToolTimeoutSec != nil {
			l.ToolTimeoutSec = *sl.ToolTimeoutSec
		}
		if sl.StepTimeoutSec != nil {
			l.StepTimeoutSec = *sl.StepTimeoutSec
		}
	}
	if opts.MaxSteps > 0 {
		l.MaxSteps = opts.MaxSteps
	}
	if opts.MaxCost != nil {
		l.MaxCost = *opts.MaxCost
	}
	if strings.TrimSpace(opts.MaxCostCurrency) != "" {
		l.MaxCostCurrency = strings.ToUpper(strings.TrimSpace(opts.MaxCostCurrency))
	}
	if opts.ContextBudgetTokens > 0 {
		l.ContextBudgetTokens = opts.ContextBudgetTokens
	}
	if opts.ToolTimeoutSec > 0 {
		l.ToolTimeoutSec = opts.ToolTimeoutSec
	}
	if opts.StepTimeoutSec > 0 {
		l.StepTimeoutSec = opts.StepTimeoutSec
	}
	if opts.ToolTimeout > 0 {
		l.ToolTimeout = opts.ToolTimeout
	}
	if opts.StepTimeout > 0 {
		l.StepTimeout = opts.StepTimeout
	}
	return l
}

func resolvePolicy(spec *Spec) agent.Policy {
	p := agent.Policy{Spend: "ask", Write: "ask"}
	if spec.Policy != nil {
		if v := strings.ToLower(strings.TrimSpace(spec.Policy.Spend)); v != "" {
			p.Spend = v
		}
		if v := strings.ToLower(strings.TrimSpace(spec.Policy.Write)); v != "" {
			p.Write = v
		}
	}
	return p
}

func promptDigest(p agent.PromptConfig) string {
	cp := p
	cp.Memory = ""
	cp.User = ""
	data, _ := json.Marshal(cp)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:6])
}

func compositionDigest(c agent.Composition) string {
	c.Digest = ""
	data, _ := json.Marshal(c)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// CompositionFrom returns the composition summary record of a resolved
// Definition (empty when def is nil).
func CompositionFrom(def *agent.Definition) agent.Composition {
	if def == nil {
		return agent.Composition{}
	}
	return def.Summary
}
