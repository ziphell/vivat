package gen

import (
	"fmt"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// RoleProviderInfo describes a bundled/installed protocol provider that
// declares a capability role, used in errors when no configured model offers it.
type RoleProviderInfo struct {
	Protocol    string   `json:"protocol"`
	Plugin      string   `json:"plugin"`
	Name        string   `json:"name,omitempty"`
	Models      []string `json:"models,omitempty"`
	Description string   `json:"description,omitempty"`
}

// RoleModelRoles returns the roles declared for one model: ModelRoles[model]
// when present, otherwise the provider-level Roles.
func RoleModelRoles(md protocol.Metadata, model string) []string {
	if roles, ok := md.ModelRoles[model]; ok && len(roles) > 0 {
		return roles
	}
	return md.Roles
}

// HasRole reports whether roles contains want (case-insensitive).
func HasRole(roles []string, want string) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	for _, role := range roles {
		if strings.ToLower(strings.TrimSpace(role)) == want {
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

// RoleProviders scans bundled and runtime-installed protocol plugins for
// providers that declare capRole (optionally limited to a capability). It is
// the "what could I configure?" answer when ResolveRole finds no candidate.
func RoleProviders(capRole string, capability protocol.Capability) []RoleProviderInfo {
	capRole = strings.ToLower(strings.TrimSpace(capRole))
	if capRole == "" {
		return nil
	}
	list, err := manifests.List()
	if err != nil {
		return nil
	}
	out := make([]RoleProviderInfo, 0)
	for _, m := range list {
		if m.Error != "" {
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
			info := RoleProviderInfo{Protocol: md.ID, Plugin: m.ID, Name: md.Name, Description: md.Description}
			for model, roles := range md.ModelRoles {
				if HasRole(roles, capRole) {
					info.Models = append(info.Models, model)
				}
			}
			if len(info.Models) == 0 {
				if !HasRole(md.Roles, capRole) {
					continue
				}
				// Provider-level roles apply to models without a ModelRoles override.
				declared := make([]string, 0)
				for _, param := range md.Parameters {
					if param.Name == "model" {
						declared = append(declared, param.Values...)
					}
				}
				for _, model := range declared {
					if _, overridden := md.ModelRoles[model]; overridden {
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

// ResolveRole picks the configured provider/model whose manifest declares role
// for capability. Exactly one candidate resolves; zero candidates return the
// bundled providers that could be configured; multiple candidates are reported
// as an ambiguity listing every candidate (the caller passes --provider/--model).
func ResolveRole(cfg *config.Config, capability protocol.Capability, role string) (providerID, modelID string, err error) {
	role = strings.ToLower(strings.TrimSpace(role))
	if role == "" {
		return "", "", fmt.Errorf("role is required")
	}
	if cfg == nil {
		cfg = &config.Config{}
	}
	type candidate struct {
		provider, model, protocol, name string
		roles                           []string
	}
	candidates := make([]candidate, 0)
	ids := make([]string, 0, len(cfg.Providers))
	for id := range cfg.Providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := cfg.Providers[id]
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
		for _, m := range p.Models {
			roles := RoleModelRoles(md, m)
			if !HasRole(roles, role) {
				continue
			}
			candidates = append(candidates, candidate{provider: id, model: m, protocol: md.ID, name: md.Name, roles: roles})
		}
	}
	switch len(candidates) {
	case 1:
		return candidates[0].provider, candidates[0].model, nil
	case 0:
		hint := ""
		if providers := RoleProviders(role, capability); len(providers) > 0 {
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
			hint = "; bundled providers with this role: " + strings.Join(parts, "; ")
		} else {
			hint = "; no bundled provider declares this role (known roles: cutout, cutout-mask, entity-segment, layer-decomposition, erase, smart-crop, expand, video-matte, video-matte-portrait, video-matte-greenscreen, video-enhance, video-depth)"
		}
		return "", "", fmt.Errorf("no configured %s has role %q — configure one with `vivat provider add <id> --protocol <provider-id> --key-env <VAR>`%s", capLabel(capability), role, hint)
	default:
		parts := make([]string, 0, len(candidates))
		for _, c := range candidates {
			label := c.provider + "/" + c.model
			if c.name != "" {
				label += " (" + c.name + ")"
			}
			if len(c.roles) > 0 {
				label += " roles=" + strings.Join(c.roles, ",")
			}
			parts = append(parts, label)
		}
		return "", "", fmt.Errorf("role %q is ambiguous for %s: %s — pass --provider/--model explicitly (see `vivat models list --role %s`)", role, capLabel(capability), strings.Join(parts, "; "), role)
	}
}
