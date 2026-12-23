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
	ID                string                    `json:"id"`
	Provider          string                    `json:"provider"`
	Model             string                    `json:"model"`
	Protocol          string                    `json:"protocol"`
	ProtocolName      string                    `json:"protocolName,omitempty"`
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
}

type protoInfo struct {
	caps        []protocol.Capability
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
	cache := map[string]protoInfo{}
	info := func(proto string) protoInfo {
		if cached, ok := cache[proto]; ok {
			return cached
		}
		var out protoInfo
		if adapter, err := gen.LoadAdapter(proto, ""); err == nil {
			md := adapter.Metadata()
			out.caps = md.Categories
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
				Capabilities: caps, RequiresPublicURL: pi.publicURL,
				ProtocolParams: pi.params, ImageParameters: pi.imageParams, Modes: pi.modes,
				ReferenceInputs: pi.refInputs, AudioOperations: pi.audioOps, InputCaps: inputCaps,
			})
		}
	}
	return entries
}
