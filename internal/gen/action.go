package gen

import (
	"fmt"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// ActionProviderInfo describes a bundled/installed protocol provider that
// declares a capability action, used in errors when no configured model offers it.
type ActionProviderInfo struct {
	Protocol    string   `json:"protocol"`
	Plugin      string   `json:"plugin"`
	Name        string   `json:"name,omitempty"`
	Models      []string `json:"models,omitempty"`
	Description string   `json:"description,omitempty"`
}

// ModelActions returns the actions declared for one model: ModelActions[model]
// when present, otherwise the provider-level Actions.
func ModelActions(md protocol.Metadata, model string) []string {
	if actions, ok := md.ModelActions[model]; ok && len(actions) > 0 {
		return actions
	}
	return md.Actions
}

// HasAction reports whether actions contains want (case-insensitive).
func HasAction(actions []string, want string) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	for _, action := range actions {
		if strings.ToLower(strings.TrimSpace(action)) == want {
			return true
		}
	}
	return false
}

func manifestHasModelParameter(md protocol.Metadata) bool {
	for _, param := range md.Parameters {
		if strings.EqualFold(strings.TrimSpace(param.Name), "model") {
			return true
		}
	}
	return false
}

func capLabel(capability protocol.Capability) string {
	if strings.TrimSpace(string(capability)) == "" {
		return "model"
	}
	return string(capability) + " model"
}

// ActionProviders scans bundled and runtime-installed protocol plugins for
// providers that declare capAction (optionally limited to a capability). It is
// the "what could I configure?" answer when ResolveAction finds no candidate.
func ActionProviders(capAction string, capability protocol.Capability) []ActionProviderInfo {
	capAction = strings.ToLower(strings.TrimSpace(capAction))
	if capAction == "" {
		return nil
	}
	list, err := manifests.List()
	if err != nil {
		return nil
	}
	out := make([]ActionProviderInfo, 0)
	for _, m := range list {
		if m.Error != "" || manifests.IsHiddenBundled(m.ID) {
			continue
		}
		adapters, err := protocol.LoadInstalledProviders(m.Data, nil)
		if err != nil {
			continue
		}
		for _, adapter := range adapters {
			md := adapter.Metadata()
			if capability != "" && !hasCapability(md.Categories, capability) {
				continue
			}
			info := ActionProviderInfo{Protocol: md.ID, Plugin: m.ID, Name: md.Name, Description: md.Description}
			for model, actions := range md.ModelActions {
				if HasAction(actions, capAction) {
					info.Models = append(info.Models, model)
				}
			}
			if len(info.Models) == 0 {
				if !HasAction(md.Actions, capAction) {
					continue
				}
				// Provider-level actions apply to models without a ModelActions override.
				declared := make([]string, 0)
				for _, param := range md.Parameters {
					if param.Name == "model" {
						declared = append(declared, param.Values...)
					}
				}
				for _, model := range declared {
					if _, overridden := md.ModelActions[model]; overridden {
						continue
					}
					info.Models = append(info.Models, model)
				}
			}
			sort.Strings(info.Models)
			out = append(out, info)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Protocol < out[j].Protocol })
	return out
}

// ResolveAction picks the configured provider/model whose manifest declares action
// for capability. Exactly one candidate resolves; zero candidates return the
// bundled providers that could be configured; multiple candidates are reported
// as an ambiguity listing every candidate (the caller passes --provider/--model).
func ResolveAction(cfg *config.Config, capability protocol.Capability, action string) (providerID, modelID string, err error) {
	action = strings.ToLower(strings.TrimSpace(action))
	if action == "" {
		return "", "", fmt.Errorf("action is required")
	}
	if cfg == nil {
		cfg = &config.Config{}
	}
	type candidate struct {
		provider, model, protocol, name string
		actions                         []string
	}
	candidates := make([]candidate, 0)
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
		proto := strings.TrimSpace(p.Protocol)
		if proto == "" {
			proto = id
		}
		adapter, lerr := LoadAdapter(proto, "")
		if lerr != nil {
			continue
		}
		md := adapter.Metadata()
		if capability != "" && !hasCapability(md.Categories, capability) {
			continue
		}
		models := p.Models
		if len(models) == 0 && !manifestHasModelParameter(md) {
			// Fixed processing tools (e.g. MediaKit enhance-video / video-depth)
			// have no model parameter; a model-less provider still exposes its
			// provider-level actions through an implicit model equal to the protocol id.
			models = []string{proto}
		}
		for _, m := range models {
			if p.ModelDisabled(m) {
				continue
			}
			actions := ModelActions(md, m)
			if !HasAction(actions, action) {
				continue
			}
			candidates = append(candidates, candidate{provider: id, model: m, protocol: md.ID, name: md.Name, actions: actions})
		}
	}
	switch len(candidates) {
	case 1:
		return candidates[0].provider, candidates[0].model, nil
	case 0:
		hint := ""
		if providers := ActionProviders(action, capability); len(providers) > 0 {
			parts := make([]string, 0, len(providers))
			for _, rp := range providers {
				label := rp.Protocol
				if rp.Name != "" {
					label += " (" + rp.Name + ")"
				}
				if len(rp.Models) > 0 {
					label += " models=" + strings.Join(rp.Models, ",")
				}
				parts = append(parts, label)
			}
			hint = "; bundled providers with this action: " + strings.Join(parts, "; ")
		} else {
			hint = "; no bundled provider declares this action (known actions: cutout, image-enhance, layer-decomposition, video-matte, video-matte-portrait, video-matte-greenscreen, video-enhance, video-depth, voice-separate, audio-separate)"
		}
		return "", "", fmt.Errorf("no configured %s has action %q — configure one with `vivat provider add <id> --protocol <provider-id> --key-env <VAR>`%s", capLabel(capability), action, hint)
	default:
		parts := make([]string, 0, len(candidates))
		for _, c := range candidates {
			label := c.provider + "/" + c.model
			if c.name != "" {
				label += " (" + c.name + ")"
			}
			if len(c.actions) > 0 {
				label += " actions=" + strings.Join(c.actions, ",")
			}
			parts = append(parts, label)
		}
		return "", "", fmt.Errorf("action %q is ambiguous for %s: %s — pass --provider/--model explicitly (see `vivat models list --action %s`)", action, capLabel(capability), strings.Join(parts, "; "), action)
	}
}
