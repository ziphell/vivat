package skill

import (
	"path"
	"strings"
)

// Scope declares where a skill applies (frontmatter `appliesTo`). An empty
// dimension matches anything; declared dimensions are matched with AND
// semantics (every declared dimension must match). Patterns are case-insensitive
// globs (path.Match): `doubao-seed-audio-1-5*`, `volcengine-ark-*`.
type Scope struct {
	Protocols    []string `json:"protocols,omitempty"`
	Models       []string `json:"models,omitempty"`    // matched against <model> and <provider>/<model>
	Providers    []string `json:"providers,omitempty"` // provider instance id (prefer protocols/models: instance ids are user-chosen)
	Capabilities []string `json:"capabilities,omitempty"`
	Modes        []string `json:"modes,omitempty"`
}

// Scoped reports whether the scope restricts the skill to some models/protocols.
func (s Scope) Scoped() bool {
	return len(s.Protocols) > 0 || len(s.Models) > 0 || len(s.Providers) > 0 || len(s.Capabilities) > 0 || len(s.Modes) > 0
}

// ModelFacts is what scope matching needs to know about a configured model.
type ModelFacts struct {
	Provider     string
	Model        string
	Protocol     string
	Capabilities []string
	Modes        []string
}

// Matches reports whether the scope applies to the given model facts.
func (s Scope) Matches(f ModelFacts) bool {
	if !s.Scoped() {
		return true
	}
	if len(s.Protocols) > 0 && !matchAny(s.Protocols, f.Protocol) {
		return false
	}
	if len(s.Providers) > 0 && !matchAny(s.Providers, f.Provider) {
		return false
	}
	if len(s.Capabilities) > 0 && !matchAny(s.Capabilities, f.Capabilities...) {
		return false
	}
	if len(s.Modes) > 0 && !matchAny(s.Modes, f.Modes...) {
		return false
	}
	if len(s.Models) > 0 {
		full := f.Model
		if strings.TrimSpace(f.Provider) != "" {
			full = f.Provider + "/" + f.Model
		}
		if !matchAny(s.Models, f.Model, full) {
			return false
		}
	}
	return true
}

// matchAny reports whether any pattern matches any candidate (case-insensitive
// glob; a candidate is matched as-is).
func matchAny(patterns []string, candidates ...string) bool {
	for _, pat := range patterns {
		pat = strings.ToLower(strings.TrimSpace(pat))
		if pat == "" || pat == "*" {
			return true
		}
		for _, cand := range candidates {
			cand = strings.ToLower(strings.TrimSpace(cand))
			if cand == "" {
				continue
			}
			if pat == cand {
				return true
			}
			if ok, err := path.Match(pat, cand); err == nil && ok {
				return true
			}
		}
	}
	return false
}

// parseScope builds a Scope from the flat nested frontmatter / manifest maps.
func parseScope(values map[string]string) Scope {
	get := func(key string) []string { return splitList(values[strings.ToLower(strings.TrimSpace(key))]) }
	return Scope{
		Protocols:    get("protocols"),
		Models:       get("models"),
		Providers:    get("providers"),
		Capabilities: get("capabilities"),
		Modes:        get("modes"),
	}
}

// splitList splits a comma-separated list (also accepting YAML-ish inline
// bracket lists) into trimmed non-empty items.
func splitList(raw string) []string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "[")
	raw = strings.TrimSuffix(raw, "]")
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, `"'`)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// MatchingScoped returns the scoped summaries whose appliesTo matches facts.
// Unscoped (generic) skills are not included.
func MatchingScoped(summaries []Summary, facts ModelFacts) []Summary {
	var out []Summary
	for _, s := range summaries {
		if s.AppliesTo.Scoped() && s.AppliesTo.Matches(facts) {
			out = append(out, s)
		}
	}
	return out
}
