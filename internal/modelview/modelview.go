// Package modelview builds the canonical model catalog view shared by the CLI
// (`vivat models list`), the MCP `vivat_models` tool and the HTTP/WebUI
// `/api/models` endpoint. Keeping one constructor avoids capability metadata
// drifting between surfaces.
package modelview

import (
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/modelcaps"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/surface"
)

// Model is one configured provider/model entry.
type Model struct {
	ID           string `json:"id"`
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Protocol     string `json:"protocol"`
	ProtocolName string `json:"protocolName,omitempty"`
	// Kind is "processing" for provider tools (cutout / erase / smart crop / expand /
	// matte / enhance) that transform an input media rather than generate one;
	// empty for generation models.
	Kind        string `json:"kind,omitempty"`
	Description string `json:"description,omitempty"`
	// Roles lists capability roles for this model (e.g. cutout, cutout-mask,
	// entity-segment, erase, smart-crop, expand, video-matte, video-enhance).
	// Resolved from the provider's manifest (modelRoles override roles).
	Roles             []string                  `json:"roles,omitempty"`
	Capabilities      []string                  `json:"capabilities,omitempty"`
	RequiresPublicURL bool                      `json:"requiresPublicUrl"`
	ProtocolParams    []protocol.Parameter      `json:"protocolParams,omitempty"`
	ImageParameters   []protocol.ImageParameter `json:"imageParameters,omitempty"`
	Modes             []protocol.ManifestMode   `json:"modes,omitempty"`
	ReferenceInputs   []string                  `json:"referenceInputs,omitempty"`
	AudioOperations   []string                  `json:"audioOperations,omitempty"`
	InputCaps         *modelcaps.Caps           `json:"inputCaps,omitempty"`
}

// Options narrows the catalog. Allow follows the surface model-allowlist glob
// syntax (nil/empty = allow everything); Capability matches a protocol
// capability string (image|video|audio|transcription|text); Model matches the
// bare model id exactly.
type Options struct {
	Allow      []string
	Capability string
	Model      string
	// Role filters to models whose manifest roles (or modelRoles override)
	// contain this token (case-insensitive).
	Role string
}

type protoInfo struct {
	caps        []protocol.Capability
	kind        protocol.ProviderKind
	description string
	roles       []string
	modelRoles  map[string][]string
	publicURL   bool
	name        string
	params      []protocol.Parameter
	imageParams []protocol.ImageParameter
	modes       []protocol.ManifestMode
	refInputs   []string
	audioOps    []string
}

// Describe returns the filtered model catalog, providers sorted by id.
func Describe(cfg *config.Config, opts Options) []Model {
	if cfg == nil {
		cfg = &config.Config{}
	}
	wantCap := strings.ToLower(strings.TrimSpace(opts.Capability))
	wantModel := strings.TrimSpace(opts.Model)
	wantRole := strings.ToLower(strings.TrimSpace(opts.Role))
	cache := map[string]protoInfo{}
	info := func(proto string) protoInfo {
		if cached, ok := cache[proto]; ok {
			return cached
		}
		var out protoInfo
		if adapter, err := gen.LoadAdapter(proto, ""); err == nil {
			md := adapter.Metadata()
			out.caps = md.Categories
			out.kind = md.Kind
			out.description = md.Description
			out.roles = md.Roles
			out.modelRoles = md.ModelRoles
			out.publicURL = md.RequiresPublicMediaURLs
			out.name = md.Name
			out.params = md.Parameters
			out.imageParams = md.ImageParameters
			out.modes = md.Modes
			out.refInputs = md.ReferenceInputs
			out.audioOps = md.AudioOperations
		}
		cache[proto] = out
		return out
	}
	ids := make([]string, 0, len(cfg.Providers))
	for id := range cfg.Providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	entries := make([]Model, 0)
	for _, id := range ids {
		p := cfg.Providers[id]
		proto := p.Protocol
		if proto == "" {
			proto = id
		}
		pi := info(proto)
		caps := make([]string, 0, len(pi.caps))
		for _, c := range pi.caps {
			caps = append(caps, string(c))
		}
		for _, m := range p.Models {
			if wantModel != "" && m != wantModel {
				continue
			}
			if len(opts.Allow) > 0 && !surface.AllowModel(opts.Allow, id, m) {
				continue
			}
			if wantCap != "" {
				matched := false
				for _, c := range caps {
					if c == wantCap {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
			}
			roles := pi.modelRoles[m]
			if len(roles) == 0 {
				roles = pi.roles
			}
			if wantRole != "" && !containsRole(roles, wantRole) {
				continue
			}
			var inputCaps *modelcaps.Caps
			for _, c := range pi.caps {
				if c == protocol.CapabilityText {
					mc := modelcaps.ResolveWithInputs(cfg, id, m, proto, pi.refInputs)
					inputCaps = &mc
					break
				}
			}
			entries = append(entries, Model{
				ID: id + "/" + m, Provider: id, Model: m, Protocol: proto, ProtocolName: pi.name,
				Kind: string(pi.kind), Description: pi.description, Roles: roles,
				Capabilities: caps, RequiresPublicURL: pi.publicURL,
				ProtocolParams: pi.params, ImageParameters: pi.imageParams, Modes: pi.modes,
				ReferenceInputs: pi.refInputs, AudioOperations: pi.audioOps, InputCaps: inputCaps,
			})
		}
	}
	return entries
}

// containsRole reports whether roles contains want (both compared case-insensitively).
func containsRole(roles []string, want string) bool {
	for _, role := range roles {
		if strings.ToLower(strings.TrimSpace(role)) == want {
			return true
		}
	}
	return false
}
