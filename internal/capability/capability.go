// Package capability is vivat's unified capability catalog: one discoverable
// view over the tools (builtin + plugin), skills (bundled + plugin + user) and
// configured models, including source, policy, availability and the reason a
// capability is currently unavailable.
//
// The catalog is computed from the current config and environment on every
// Load — nothing is cached across requests, because a user's providers, models,
// plugins and object storage are incremental and can change at any time.
package capability

import (
	"fmt"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/materialize"
	"github.com/vivat-ai/vivat/internal/modelview"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/skill"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

// Kind is the capability family.
type Kind string

const (
	KindTool  Kind = "tool"
	KindSkill Kind = "skill"
	KindModel Kind = "model"
)

// Descriptor describes one discoverable capability.
type Descriptor struct {
	Name         string      `json:"name"`
	Kind         Kind        `json:"kind"`
	Source       string      `json:"source"` // builtin | bundled | user | plugin:<id> | config
	Title        string      `json:"title,omitempty"`
	Description  string      `json:"description,omitempty"`
	Pack         string      `json:"pack,omitempty"`
	Policy       string      `json:"policy,omitempty"` // tool: read|local|write|spend
	Requires     []string    `json:"requires,omitempty"`
	Available    bool        `json:"available"`
	Reason       string      `json:"reason,omitempty"`
	Path         string      `json:"path,omitempty"`
	WhenToUse    string      `json:"whenToUse,omitempty"`
	WritesConfig bool        `json:"writesConfig,omitempty"`
	Bytes        int         `json:"bytes,omitempty"`
	Scope        skill.Scope `json:"scope,omitempty"`
	Capabilities []string    `json:"capabilities,omitempty"`
	// Modes lists every mode id the protocol declares (request-derived pricing
	// modes and user-selectable task modes). ModeDetails carries each mode's
	// selectable flag, preset and constraints; SelectableModes is the subset
	// accepted by `gen --mode`; DefaultMode names the default selectable mode.
	Modes           []string                `json:"modes,omitempty"`
	ModeDetails     []protocol.ManifestMode `json:"modeDetails,omitempty"`
	SelectableModes []string                `json:"selectableModes,omitempty"`
	DefaultMode     string                  `json:"defaultMode,omitempty"`
	// Reference metadata for model capabilities (what reference media a model
	// accepts, per-kind limits, prompt slot naming, accepted roles).
	ReferenceInputs []string                          `json:"referenceInputs,omitempty"`
	ReferenceLimits *protocol.ManifestReferenceLimits `json:"referenceLimits,omitempty"`
	SlotNaming      map[string]string                 `json:"slotNaming,omitempty"`
	ReferenceRoles  []string                          `json:"referenceRoles,omitempty"`
	Protocol        string                            `json:"protocol,omitempty"`
	Limitations     []string                          `json:"limitations,omitempty"`
}

// PublicURLStatus mirrors materialize readiness in the environment facts.
type PublicURLStatus struct {
	Ready   bool   `json:"ready"`
	Reason  string `json:"reason,omitempty"`
	Storage string `json:"storage,omitempty"`
}

// Environment is the current config/environment snapshot the catalog was built
// from (shown by `capabilities` / `agents explain`).
type Environment struct {
	Browser    bool            `json:"browser"`
	PublicURL  PublicURLStatus `json:"publicUrl"`
	Providers  int             `json:"providers"`
	Models     int             `json:"models"`
	Skills     int             `json:"skills"`
	Tools      int             `json:"tools"`
	ConfigHome string          `json:"-"`
}

// Registry is one immutable snapshot of the capability catalog.
type Registry struct {
	tools  []Descriptor
	skills []Descriptor
	models []Descriptor
	facts  Environment
}

// Load builds the catalog from cfg and the vivat home, detecting runtime
// capabilities (browser) from the environment.
func Load(cfg *config.Config, home string) *Registry {
	return LoadWith(cfg, home, toolbox.DetectCapabilities())
}

// LoadWith is Load with explicit runtime capabilities (tests inject these).
func LoadWith(cfg *config.Config, home string, caps toolbox.Capabilities) *Registry {
	if cfg == nil {
		cfg = &config.Config{}
	}
	ready, reason, storage := materialize.Status(cfg)
	facts := Environment{
		Browser:    caps.Browser,
		PublicURL:  PublicURLStatus{Ready: ready, Reason: reason, Storage: storage},
		Providers:  len(cfg.Providers),
		ConfigHome: home,
	}

	r := &Registry{facts: facts}

	// Tools: builtin catalog + policy + runtime gate.
	for _, t := range toolbox.Catalog() {
		source := strings.TrimSpace(t.Source)
		if source == "" {
			source = "builtin"
		}
		var requires []string
		if t.Requires != "" {
			requires = []string{t.Requires}
		}
		pol, _ := toolbox.PolicyOf(t.Name)
		reason := toolbox.GateReason(t, caps)
		r.tools = append(r.tools, Descriptor{
			Name:         t.Name,
			Kind:         KindTool,
			Source:       source,
			Title:        t.Title,
			Description:  t.Description,
			Pack:         t.Pack,
			Policy:       string(pol.Kind),
			Requires:     requires,
			Available:    reason == "",
			Reason:       reason,
			WritesConfig: t.WritesConfig,
			Bytes:        toolbox.SchemaBytes(t),
		})
	}

	// Skills: bundled + plugin + user, with model/provider scope.
	for _, s := range skill.List(home) {
		source := s.Source
		if s.Source == "plugin" {
			source = "plugin"
			if s.Plugin != "" {
				source = "plugin:" + s.Plugin
			}
		}
		avail, reason := skillAvailability(s.Requires, facts)
		r.skills = append(r.skills, Descriptor{
			Name:        s.Name,
			Kind:        KindSkill,
			Source:      source,
			Description: s.Description,
			WhenToUse:   s.WhenToUse,
			Path:        s.Path,
			Requires:    s.Requires,
			Available:   avail,
			Reason:      reason,
			Scope:       s.AppliesTo,
		})
	}

	// Models: the configured provider/model catalog with transport facts.
	for _, m := range modelview.Describe(cfg, modelview.Options{Home: home}) {
		modes := make([]string, 0, len(m.Modes))
		var selectableModes []string
		for _, mode := range m.Modes {
			modes = append(modes, mode.ID)
			if protocol.ModeSelectable(mode) {
				selectableModes = append(selectableModes, mode.ID)
			}
		}
		var limitations []string
		limitations = append(limitations, m.Limitations...)
		avail := len(m.Capabilities) > 0
		reason := ""
		if !avail {
			reason = fmt.Sprintf("protocol %q could not be loaded", m.Protocol)
		}
		desc := strings.TrimSpace(m.Description)
		if desc == "" {
			desc = m.ProtocolName
		}
		r.models = append(r.models, Descriptor{
			Name:            m.ID,
			Kind:            KindModel,
			Source:          "config",
			Title:           m.ProtocolName,
			Description:     desc,
			Available:       avail,
			Reason:          reason,
			Capabilities:    m.Capabilities,
			Modes:           modes,
			ModeDetails:     m.Modes,
			SelectableModes: selectableModes,
			DefaultMode:     m.DefaultMode,
			ReferenceInputs: m.ReferenceInputs,
			ReferenceLimits: m.ReferenceLimits,
			SlotNaming:      m.SlotNaming,
			ReferenceRoles:  m.ReferenceRoles,
			Protocol:        m.Protocol,
			Limitations:     limitations,
		})
	}

	facts.Models = len(r.models)
	facts.Skills = len(r.skills)
	facts.Tools = len(r.tools)
	r.facts = facts
	return r
}

// skillAvailability evaluates a skill's declared preconditions (requires:
// object-storage | public-url | browser) against the environment facts.
func skillAvailability(requires []string, facts Environment) (bool, string) {
	var unmet []string
	for _, raw := range requires {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "":
		case "object-storage", "public-url":
			if !facts.PublicURL.Ready && !containsString(unmet, "object-storage") {
				unmet = append(unmet, "object-storage")
			}
		case "browser":
			if !facts.Browser && !containsString(unmet, "browser") {
				unmet = append(unmet, "browser")
			}
		default:
			if !containsString(unmet, "unknown:"+raw) {
				unmet = append(unmet, "unknown:"+raw)
			}
		}
	}
	if len(unmet) == 0 {
		return true, ""
	}
	parts := make([]string, 0, len(unmet))
	for _, u := range unmet {
		switch u {
		case "object-storage":
			parts = append(parts, "object storage ("+facts.PublicURL.Reason+")")
		case "browser":
			parts = append(parts, "a Chromium browser (none found)")
		default:
			parts = append(parts, "unknown requirement "+strings.TrimPrefix(u, "unknown:"))
		}
	}
	return false, "requires " + strings.Join(parts, ", ")
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// Facts returns the environment facts this snapshot was computed from.
func (r *Registry) Facts() Environment {
	if r == nil {
		return Environment{}
	}
	return r.facts
}

// List returns descriptors of one kind (catalog order).
func (r *Registry) List(kind Kind) []Descriptor {
	if r == nil {
		return nil
	}
	var src []Descriptor
	switch kind {
	case KindTool:
		src = r.tools
	case KindSkill:
		src = r.skills
	case KindModel:
		src = r.models
	default:
		return nil
	}
	out := make([]Descriptor, len(src))
	copy(out, src)
	return out
}

// All returns every descriptor: tools, then skills, then models.
func (r *Registry) All() []Descriptor {
	if r == nil {
		return nil
	}
	out := make([]Descriptor, 0, len(r.tools)+len(r.skills)+len(r.models))
	out = append(out, r.tools...)
	out = append(out, r.skills...)
	out = append(out, r.models...)
	return out
}

// Get looks up one capability by kind and name.
func (r *Registry) Get(kind Kind, name string) (Descriptor, bool) {
	if r == nil {
		return Descriptor{}, false
	}
	name = strings.TrimSpace(name)
	var src []Descriptor
	switch kind {
	case KindTool:
		src = r.tools
	case KindSkill:
		src = r.skills
	case KindModel:
		src = r.models
	default:
		return Descriptor{}, false
	}
	for _, d := range src {
		if strings.EqualFold(d.Name, name) {
			return d, true
		}
	}
	return Descriptor{}, false
}

// Find looks up a capability by name across tools, skills and models (in that
// order). Useful when the caller does not know the kind.
func (r *Registry) Find(name string) (Descriptor, bool) {
	for _, kind := range []Kind{KindTool, KindSkill, KindModel} {
		if d, ok := r.Get(kind, name); ok {
			return d, true
		}
	}
	return Descriptor{}, false
}

// SkillsForModel returns the scoped skills that apply to a model (matched by
// provider/model/protocol/capabilities/modes). Unscoped skills (generic
// workflows) are not included.
func (r *Registry) SkillsForModel(provider, model, protocol string) []Descriptor {
	if r == nil {
		return nil
	}
	var capsList, modes []string
	ref := strings.TrimSpace(provider) + "://" + strings.TrimSpace(model)
	for _, d := range r.models {
		if strings.EqualFold(d.Name, ref) {
			capsList = d.Capabilities
			modes = d.Modes
			break
		}
	}
	facts := skill.ModelFacts{
		Provider: provider, Model: model, Protocol: protocol,
		Capabilities: capsList, Modes: modes,
	}
	var out []Descriptor
	for _, d := range r.skills {
		if d.Scope.Scoped() && d.Scope.Matches(facts) {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
