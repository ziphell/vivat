// Package surface implements named exposure presets ("surfaces", ADR 0009).
//
// A surface is a narrowing view over the tool catalog, the configured
// providers/models and policy. It never holds secrets and can only filter the
// inventory — every layer below it (packs, global Disabled, capability gates)
// still applies.
//
// A process (vivat mcp / vivat serve / one CLI invocation) binds at most one
// surface (Bind / Active / Reset). When nothing is bound, the helpers here are
// transparent: Load equals config.Load, ResolveTarget equals gen.ResolveTarget.
package surface

import (
	"context"
	"fmt"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

// EnvSurface names the surface bound to this process when no --surface flag is
// given (flag > env > none).
const EnvSurface = "VIVAT_SURFACE"

// ResolvedModels is the model plane of a resolved surface.
type ResolvedModels struct {
	// Providers is the allowed provider instance ids; empty means all
	// configured providers.
	Providers []string
	// Allow is the list of model glob patterns; empty means any model of the
	// allowed providers.
	Allow []string
	// Defaults is the effective per-capability defaults (Models.Defaults
	// overlaid with the surface's own defaults).
	Defaults map[string]string
}

// Resolved is one surface resolved against the current catalog and config.
type Resolved struct {
	Name           string
	Description    string
	Tools          []toolbox.Tool
	Bytes          int
	MaxSchemaBytes int
	Models         ResolvedModels
	AllowConfig    bool
}

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Validate checks a surface definition against the current catalog and config.
func Validate(name string, s config.Surface, cfg *config.Config) error {
	if !nameRE.MatchString(strings.TrimSpace(name)) {
		return fmt.Errorf("invalid surface name %q: use lowercase letters, digits and hyphens (e.g. video-editor)", name)
	}
	if cfg == nil {
		cfg = &config.Config{}
	}
	for _, p := range s.Tools.Packs {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !toolbox.IsKnownName(p) {
			return fmt.Errorf("surface %q: unknown pack %q (see `vivat tools packs`)", name, p)
		}
	}
	for _, n := range s.Tools.Include {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if !toolbox.IsTool(n) {
			return fmt.Errorf("surface %q: unknown tool %q in include (see `vivat tools ls`)", name, n)
		}
	}
	for _, n := range s.Tools.Exclude {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if !toolbox.IsTool(n) {
			return fmt.Errorf("surface %q: unknown tool %q in exclude (see `vivat tools ls`)", name, n)
		}
	}
	for _, id := range s.Models.Providers {
		id = strings.TrimSpace(id)
		if id == "" {
			return fmt.Errorf("surface %q: empty provider id", name)
		}
		if _, ok := cfg.Providers[id]; !ok {
			return fmt.Errorf("surface %q: provider %q is not configured (see `vivat provider list`)", name, id)
		}
	}
	for _, pat := range s.Models.Allow {
		pat = strings.TrimSpace(pat)
		if pat == "" {
			continue
		}
		if _, err := path.Match(pat, ""); err != nil {
			return fmt.Errorf("surface %q: invalid model pattern %q: %v", name, pat, err)
		}
	}
	for capName, target := range s.Models.Defaults {
		target = strings.TrimSpace(target)
		if strings.TrimSpace(capName) == "" || target == "" {
			return fmt.Errorf("surface %q: models.defaults entries need <capability>=<target>", name)
		}
		if err := checkDefaultTarget(name, s, cfg, target); err != nil {
			return err
		}
	}
	if s.Policy.MaxSchemaBytes < 0 {
		return fmt.Errorf("surface %q: maxSchemaBytes must be >= 0", name)
	}
	return nil
}

// checkDefaultTarget checks a defaults target against the surface's model
// narrowing when that can be decided statically.
func checkDefaultTarget(name string, s config.Surface, cfg *config.Config, target string) error {
	if alias, ok := cfg.Models.Aliases[target]; ok {
		target = strings.TrimSpace(alias)
	}
	if providerID, modelID, ok := strings.Cut(target, "/"); ok {
		if !providerAllowed(s, providerID) {
			return fmt.Errorf("surface %q: default model %q uses provider %q which is not allowed (allowed: %s)", name, target, providerID, allowedProvidersText(s))
		}
		if !AllowModel(s.Models.Allow, providerID, modelID) {
			return fmt.Errorf("surface %q: default model %q is not allowed (allowed: %s)", name, target, allowedModelsText(s))
		}
		return nil
	}
	if !AllowModel(s.Models.Allow, "", target) {
		return fmt.Errorf("surface %q: default model %q is not allowed (allowed: %s)", name, target, allowedModelsText(s))
	}
	return nil
}

// Resolve resolves a named surface against cfg and the runtime capabilities.
func Resolve(cfg *config.Config, name string, caps toolbox.Capabilities) (*Resolved, error) {
	if cfg == nil {
		cfg = &config.Config{}
	}
	name = strings.TrimSpace(name)
	s, ok := cfg.Surfaces[name]
	if !ok {
		return nil, fmt.Errorf("unknown surface %q (see `vivat surface list`)", name)
	}
	if err := Validate(name, s, cfg); err != nil {
		return nil, err
	}

	disabled := map[string]bool{}
	for _, d := range cfg.Tools.Disabled {
		disabled[strings.TrimSpace(d)] = true
	}

	selected := map[string]bool{}
	if len(s.Tools.Packs) > 0 {
		base, err := toolbox.Resolve(s.Tools.Packs, cfg.Tools.Disabled)
		if err != nil {
			return nil, fmt.Errorf("surface %q: %w", name, err)
		}
		for _, t := range base {
			selected[t.Name] = true
		}
	}
	for _, inc := range s.Tools.Include {
		inc = strings.TrimSpace(inc)
		if inc == "" || disabled[inc] {
			continue
		}
		if !toolbox.IsTool(inc) {
			return nil, fmt.Errorf("surface %q: unknown tool %q in include (see `vivat tools ls`)", name, inc)
		}
		selected[inc] = true
	}
	for _, ex := range s.Tools.Exclude {
		delete(selected, strings.TrimSpace(ex))
	}

	tools := make([]toolbox.Tool, 0, len(selected))
	for _, t := range toolbox.Catalog() {
		if selected[t.Name] {
			tools = append(tools, t)
		}
	}
	tools = toolbox.Gate(tools, caps)

	defaults := map[string]string{}
	for k, v := range cfg.Models.Defaults {
		defaults[k] = v
	}
	for k, v := range s.Models.Defaults {
		defaults[k] = v
	}
	if len(defaults) == 0 {
		defaults = nil
	}

	allowConfig := cfg.Tools.AllowConfig && (s.Policy.AllowConfig == nil || *s.Policy.AllowConfig)

	res := &Resolved{
		Name:           name,
		Description:    s.Description,
		MaxSchemaBytes: s.Policy.MaxSchemaBytes,
		Models: ResolvedModels{
			Providers: append([]string(nil), nonEmpty(s.Models.Providers)...),
			Allow:     append([]string(nil), nonEmpty(s.Models.Allow)...),
			Defaults:  defaults,
		},
		AllowConfig: allowConfig,
	}
	// Project the model plane onto the tool schemas first so the byte budget
	// accounts for the schema the entry point actually advertises.
	res.Tools = Project(res, tools)

	total := 0
	for _, t := range res.Tools {
		total += toolbox.SchemaBytes(t)
	}
	if s.Policy.MaxSchemaBytes > 0 && total > s.Policy.MaxSchemaBytes {
		return nil, fmt.Errorf("surface %q advertises %d bytes of tool schema, over maxSchemaBytes %d (narrow packs/include)", name, total, s.Policy.MaxSchemaBytes)
	}
	res.Bytes = total
	return res, nil
}

// Project returns copies of the tools with the surface's model plane projected
// into provider/model parameter descriptions (a deterministic suffix naming
// the allowed providers/models and defaults). The catalog definitions are
// never mutated. With no model narrowing it returns tools unchanged.
func Project(r *Resolved, tools []toolbox.Tool) []toolbox.Tool {
	if r == nil || len(tools) == 0 {
		return tools
	}
	providerSuffix := ""
	if len(r.Models.Providers) > 0 {
		providerSuffix = fmt.Sprintf("; surface %q allows providers: %s", r.Name, strings.Join(r.Models.Providers, ", "))
	}
	if providerSuffix == "" && len(r.Models.Allow) == 0 && len(r.Models.Defaults) == 0 {
		return tools
	}
	modelSuffix := ""
	if len(r.Models.Allow) > 0 {
		modelSuffix += fmt.Sprintf("; surface %q allows models: %s", r.Name, strings.Join(r.Models.Allow, ", "))
	}
	if len(r.Models.Defaults) > 0 {
		keys := make([]string, 0, len(r.Models.Defaults))
		for k := range r.Models.Defaults {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+"="+r.Models.Defaults[k])
		}
		if modelSuffix == "" {
			modelSuffix = fmt.Sprintf("; surface %q defaults: %s", r.Name, strings.Join(parts, ", "))
		} else {
			modelSuffix += fmt.Sprintf("; defaults: %s", strings.Join(parts, ", "))
		}
	}
	out := make([]toolbox.Tool, 0, len(tools))
	for _, t := range tools {
		if providerSuffix == "" && modelSuffix == "" {
			out = append(out, t)
			continue
		}
		nt := t
		if t.InputSchema != nil {
			schema := cloneObject(t.InputSchema)
			if props, ok := schema["properties"].(map[string]any); ok {
				for key, raw := range props {
					prop, ok := raw.(map[string]any)
					if !ok {
						continue
					}
					lower := strings.ToLower(key)
					suffix := ""
					switch {
					case lower == "provider" || strings.HasSuffix(lower, "_provider"):
						suffix = providerSuffix
					case lower == "model" || strings.HasSuffix(lower, "_model"):
						suffix = modelSuffix
					}
					if suffix == "" {
						continue
					}
					desc, _ := prop["description"].(string)
					prop["description"] = desc + suffix
				}
			}
			nt.InputSchema = schema
		}
		out = append(out, nt)
	}
	return out
}

// cloneObject deep-copies a JSON-schema object (maps and slices) so project
// edits never leak back into the catalog or a sibling surface.
func cloneObject(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		switch vv := v.(type) {
		case map[string]any:
			out[k] = cloneObject(vv)
		case []any:
			cp := make([]any, len(vv))
			for i, item := range vv {
				if m, ok := item.(map[string]any); ok {
					cp[i] = cloneObject(m)
				} else {
					cp[i] = item
				}
			}
			out[k] = cp
		default:
			out[k] = v
		}
	}
	return out
}

// NarrowConfig returns a config view narrowed by the named surface: providers
// filtered to the allowlist and Models.Defaults overlaid with the surface's
// defaults. The input config is never mutated.
func NarrowConfig(cfg *config.Config, name string) (*config.Config, error) {
	if cfg == nil {
		cfg = &config.Config{}
	}
	name = strings.TrimSpace(name)
	s, ok := cfg.Surfaces[name]
	if !ok {
		return nil, fmt.Errorf("unknown surface %q (see `vivat surface list`)", name)
	}
	if err := Validate(name, s, cfg); err != nil {
		return nil, err
	}
	out := *cfg
	providers := nonEmpty(s.Models.Providers)
	if len(providers) > 0 {
		out.Providers = make(map[string]config.Provider, len(providers))
		for _, id := range providers {
			if p, ok := cfg.Providers[id]; ok {
				out.Providers[id] = p
			}
		}
	}
	defaults := map[string]string{}
	for k, v := range cfg.Models.Defaults {
		defaults[k] = v
	}
	for k, v := range s.Models.Defaults {
		defaults[k] = v
	}
	out.Models = cfg.Models
	out.Models.Defaults = defaults
	return &out, nil
}

// ConfigWritesAllowedCtx is ConfigWritesAllowed for a call context (context
// scope wins over the process binding).
func ConfigWritesAllowedCtx(ctx context.Context, cfg *config.Config) bool {
	return ConfigWritesAllowedFor(cfg, ActiveCtx(ctx))
}

// ConfigWritesAllowed reports whether config writes are allowed under the
// bound surface: global Tools.AllowConfig AND the surface's policy.allowConfig
// (unset inherits). A surface can switch writes off, never on.
func ConfigWritesAllowed(cfg *config.Config) bool {
	return ConfigWritesAllowedFor(cfg, Active())
}

// ConfigWritesAllowedFor is ConfigWritesAllowed for an explicit surface name
// ("" = unbound: global policy only).
func ConfigWritesAllowedFor(cfg *config.Config, name string) bool {
	if cfg == nil {
		return false
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return cfg.Tools.AllowConfig
	}
	s, ok := cfg.Surfaces[name]
	if !ok {
		return false
	}
	return cfg.Tools.AllowConfig && (s.Policy.AllowConfig == nil || *s.Policy.AllowConfig)
}

// AllowModel reports whether modelID satisfies the surface's allow patterns.
// Patterns are matched with path.Match against "<provider>/<model>" and against
// the bare "<model>" ("*" does not cross "/"). No patterns allows everything.
func AllowModel(allow []string, providerID, modelID string) bool {
	patterns := nonEmpty(allow)
	if len(patterns) == 0 {
		return true
	}
	full := modelID
	if providerID != "" {
		full = providerID + "/" + modelID
	}
	for _, pat := range patterns {
		if ok, _ := path.Match(pat, modelID); ok {
			return true
		}
		if providerID != "" {
			if ok, _ := path.Match(pat, full); ok {
				return true
			}
		}
	}
	return false
}

func providerAllowed(s config.Surface, id string) bool {
	providers := nonEmpty(s.Models.Providers)
	if len(providers) == 0 {
		return true
	}
	for _, p := range providers {
		if p == id {
			return true
		}
	}
	return false
}

func allowedProvidersText(s config.Surface) string {
	providers := nonEmpty(s.Models.Providers)
	if len(providers) == 0 {
		return "all configured providers"
	}
	return strings.Join(providers, ", ")
}

func allowedModelsText(s config.Surface) string {
	patterns := nonEmpty(s.Models.Allow)
	if len(patterns) == 0 {
		return "any model of the allowed providers"
	}
	return strings.Join(patterns, ", ")
}

func nonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// ---- process binding -------------------------------------------------------

var (
	bindMu sync.RWMutex
	bound  string
)

// Active returns the surface bound to this process, or "" when none is bound.
func Active() string {
	bindMu.RLock()
	defer bindMu.RUnlock()
	return bound
}

type scopeCtxKey struct{}

// WithContext returns a child context carrying a per-run surface scope. It is
// how a single agent run or tool call declares its scope without mutating the
// process-global binding: the execution context (mcp handlers etc.) reads it
// through ActiveCtx / LoadCtx / ConfigWritesAllowedCtx. An empty name returns
// ctx unchanged.
func WithContext(ctx context.Context, name string) context.Context {
	name = strings.TrimSpace(name)
	if name == "" || ctx == nil {
		return ctx
	}
	return context.WithValue(ctx, scopeCtxKey{}, name)
}

// ScopeFromContext returns the surface carried by ctx, if any.
func ScopeFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	name, ok := ctx.Value(scopeCtxKey{}).(string)
	name = strings.TrimSpace(name)
	return name, ok && name != ""
}

// ActiveCtx is Active for a call context: the context scope wins over the
// process-global binding.
func ActiveCtx(ctx context.Context) string {
	if name, ok := ScopeFromContext(ctx); ok {
		return name
	}
	return Active()
}

// Reset clears the process binding (tests call it from t.Cleanup).
func Reset() {
	bindMu.Lock()
	bound = ""
	bindMu.Unlock()
}

func setActive(name string) {
	bindMu.Lock()
	bound = name
	bindMu.Unlock()
}

// Bind binds a named surface to this process. An empty name unbinds. Binding
// validates the surface now (catalog, providers, budget) so later calls do not
// fail halfway through a request.
func Bind(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		setActive("")
		return nil
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if _, ok := cfg.Surfaces[name]; !ok {
		return fmt.Errorf("unknown surface %q (see `vivat surface list`)", name)
	}
	if _, err := Resolve(cfg, name, toolbox.DetectCapabilities()); err != nil {
		return err
	}
	setActive(name)
	return nil
}

// Load loads the config narrowed by the bound surface. With no bound surface
// it is exactly config.Load.
func Load() (*config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	name := Active()
	if name == "" {
		return cfg, nil
	}
	return NarrowConfig(cfg, name)
}

// LoadCtx is Load honoring a context-carried surface scope (ActiveCtx).
func LoadCtx(ctx context.Context) (*config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	name := ActiveCtx(ctx)
	if name == "" {
		return cfg, nil
	}
	return NarrowConfig(cfg, name)
}

// ResolveTarget resolves provider + model under the bound surface: the config
// view is narrowed first and the resolved target is checked against the
// surface's model allowlist. With no bound surface it is gen.ResolveTarget.
func ResolveTarget(cfg *config.Config, capability protocol.Capability, providerFlag, modelFlag string) (providerID, modelID string, err error) {
	return ResolveTargetFor(cfg, Active(), capability, providerFlag, modelFlag)
}

// ResolveTargetFor is ResolveTarget for an explicit surface name ("" = unbound:
// plain gen.ResolveTarget). The HTTP daemon uses it with its Options.Surface so
// handlers do not depend on process-global binding.
func ResolveTargetFor(cfg *config.Config, name string, capability protocol.Capability, providerFlag, modelFlag string) (providerID, modelID string, err error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return gen.ResolveTarget(cfg, capability, providerFlag, modelFlag)
	}
	if cfg == nil {
		cfg = &config.Config{}
	}
	s, ok := cfg.Surfaces[name]
	if !ok {
		return "", "", fmt.Errorf("unknown surface %q (see `vivat surface list`)", name)
	}
	pf := strings.TrimSpace(providerFlag)
	mf := strings.TrimSpace(modelFlag)
	if pf != "" && !providerAllowed(s, pf) {
		return "", "", fmt.Errorf("provider %q is not allowed by surface %q (allowed: %s)", pf, name, allowedProvidersText(s))
	}
	if pf == "" {
		refProvider := ""
		if first, _, ok := gen.SplitModelScheme(mf); ok {
			refProvider = first
		} else if first, _, found := strings.Cut(mf, "/"); found {
			refProvider = first
		}
		if refProvider != "" && !providerAllowed(s, refProvider) {
			return "", "", fmt.Errorf("provider %q is not allowed by surface %q (allowed: %s)", refProvider, name, allowedProvidersText(s))
		}
	}
	narrowed, err := NarrowConfig(cfg, name)
	if err != nil {
		return "", "", err
	}
	providerID, modelID, err = gen.ResolveTarget(narrowed, capability, providerFlag, modelFlag)
	if err != nil {
		// When the target resolves in the full config but not in the narrowed
		// one, the surface is the reason — say so instead of "not configured".
		if rawProvider, rawModel, rawErr := gen.ResolveTarget(cfg, capability, providerFlag, modelFlag); rawErr == nil {
			return "", "", fmt.Errorf("model %q is not allowed by surface %q (allowed: %s)", rawProvider+"/"+rawModel, name, allowedModelsText(s))
		}
		return "", "", err
	}
	if !AllowModel(s.Models.Allow, providerID, modelID) {
		return "", "", fmt.Errorf("model %q is not allowed by surface %q (allowed: %s)", modelID, name, allowedModelsText(s))
	}
	return providerID, modelID, nil
}

// ResolveAction resolves provider + model by manifest media action under the
// bound surface (narrowed config + model allowlist). With no bound surface it
// is gen.ResolveAction.
func ResolveAction(cfg *config.Config, capability protocol.Capability, action string) (providerID, modelID string, err error) {
	return ResolveActionFor(cfg, Active(), capability, action)
}

// ResolveActionFor is ResolveAction for an explicit surface name ("" = unbound).
func ResolveActionFor(cfg *config.Config, name string, capability protocol.Capability, action string) (providerID, modelID string, err error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return gen.ResolveAction(cfg, capability, action)
	}
	if cfg == nil {
		cfg = &config.Config{}
	}
	s, ok := cfg.Surfaces[name]
	if !ok {
		return "", "", fmt.Errorf("unknown surface %q (see `vivat surface list`)", name)
	}
	narrowed, err := NarrowConfig(cfg, name)
	if err != nil {
		return "", "", err
	}
	providerID, modelID, err = gen.ResolveAction(narrowed, capability, action)
	if err != nil {
		if rawProvider, rawModel, rawErr := gen.ResolveAction(cfg, capability, action); rawErr == nil {
			return "", "", fmt.Errorf("action %q resolves to %s/%s but is not allowed by surface %q (allowed: %s)", action, rawProvider, rawModel, name, allowedModelsText(s))
		}
		return "", "", err
	}
	if !AllowModel(s.Models.Allow, providerID, modelID) {
		return "", "", fmt.Errorf("model %q is not allowed by surface %q (allowed: %s)", modelID, name, allowedModelsText(s))
	}
	return providerID, modelID, nil
}

// FromArgs extracts --surface <name> / --surface=<name> from anywhere in args
// and returns the remaining arguments. Arguments after "--" are left untouched.
// The last occurrence wins.
func FromArgs(args []string) (name string, rest []string) {
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		if a == "--surface" {
			if i+1 < len(args) {
				name = args[i+1]
				i++
			}
			continue
		}
		if strings.HasPrefix(a, "--surface=") {
			name = strings.TrimPrefix(a, "--surface=")
			continue
		}
		rest = append(rest, a)
	}
	return strings.TrimSpace(name), rest
}

// ActiveFromEnv returns the surface named by --surface (preferred) or
// VIVAT_SURFACE, or "".
func ActiveFromEnv(flagValue string) string {
	if v := strings.TrimSpace(flagValue); v != "" {
		return v
	}
	if v, ok := os.LookupEnv(EnvSurface); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// IsUnknownSurface reports whether err is the unknown-surface error.
func IsUnknownSurface(err error) bool {
	return err != nil && strings.Contains(err.Error(), "unknown surface")
}
