// Package modelview builds the canonical model catalog view shared by the CLI
// (`vivat models list`), the MCP `vivat_models` tool and the HTTP/WebUI
// `/api/models` endpoint. Keeping one constructor avoids capability metadata
// drifting between surfaces.
package modelview

import (
	"fmt"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/materialize"
	"github.com/vivat-ai/vivat/internal/modelcaps"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/skill"
	"github.com/vivat-ai/vivat/internal/surface"
)

// Model is one configured provider/model entry.
type Model struct {
	// ID is the bare model id (never includes the provider/protocol prefix).
	ID string `json:"id"`
	// Ref is the unambiguous "<provider>://<model>" reference; use it (or Provider+Model) as the model target.
	Ref          string `json:"ref"`
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Protocol     string `json:"protocol"`
	ProtocolName string `json:"protocolName,omitempty"`
	// Kind is "processing" for provider tools (cutout / layer decomposition / video matte /
	// matte / enhance) that transform an input media rather than generate one;
	// empty for generation models.
	Kind        string `json:"kind,omitempty"`
	Description string `json:"description,omitempty"`
	// Actions lists operation names for this model (e.g. cutout,
	// layer-decomposition, video-matte, video-enhance, video-depth).
	// Resolved from the provider's manifest (modelActions override actions).
	Actions           []string                  `json:"actions,omitempty"`
	Capabilities      []string                  `json:"capabilities,omitempty"`
	RequiresPublicURL bool                      `json:"requiresPublicUrl"`
	ProtocolParams    []protocol.Parameter      `json:"protocolParams,omitempty"`
	ImageParameters   []protocol.ImageParameter `json:"imageParameters,omitempty"`
	Modes             []protocol.ManifestMode   `json:"modes,omitempty"`
	ReferenceInputs   []string                  `json:"referenceInputs,omitempty"`
	AudioOperations   []string                  `json:"audioOperations,omitempty"`
	InputCaps         *modelcaps.Caps           `json:"inputCaps,omitempty"`
	// MediaTransports is the resolved transport per media kind for this
	// provider instance (upload | url | inline), applying the protocol default
	// and providers.<id>.transport overrides.
	MediaTransports map[string]string `json:"mediaTransports,omitempty"`
	// PublicURLMaterialization is set when at least one media kind needs a
	// public URL: whether object storage can materialize local/asset refs.
	PublicURLMaterialization *PublicURLStatus `json:"publicUrlMaterialization,omitempty"`
	// Limitations lists known reachability caveats for this model (e.g. local
	// video refs need object storage or an http(s) URL).
	Limitations []string `json:"limitations,omitempty"`
	// UsageSkills names the model/provider-scoped skills that teach this
	// model's usage (load with the `skill` tool before generating).
	UsageSkills []string `json:"usageSkills,omitempty"`
}

// PublicURLStatus reports whether object storage can materialize public URLs.
type PublicURLStatus struct {
	Ready   bool   `json:"ready"`
	Reason  string `json:"reason,omitempty"`
	Storage string `json:"storage,omitempty"`
}

// Options narrows the catalog. Allow follows the surface model-allowlist glob
// syntax (nil/empty = allow everything); Capability matches a protocol
// capability string (image|video|audio|transcription|text); Model matches the
// bare model id exactly.
type Options struct {
	Allow      []string
	Capability string
	Model      string
	// Action filters to models whose manifest actions (or modelActions override)
	// contain this token (case-insensitive).
	Action string
	// Home is the vivat home used to resolve scoped skills into UsageSkills.
	Home string
}

type protoInfo struct {
	caps         []protocol.Capability
	kind         protocol.ProviderKind
	description  string
	actions      []string
	modelActions map[string][]string
	publicURL    bool
	name         string
	params       []protocol.Parameter
	imageParams  []protocol.ImageParameter
	modes        []protocol.ManifestMode
	refInputs    []string
	audioOps     []string
	md           protocol.Metadata
}

// Describe returns the filtered model catalog, providers sorted by id.
func Describe(cfg *config.Config, opts Options) []Model {
	if cfg == nil {
		cfg = &config.Config{}
	}
	wantCap := strings.ToLower(strings.TrimSpace(opts.Capability))
	wantModel := strings.TrimSpace(opts.Model)
	wantAction := strings.ToLower(strings.TrimSpace(opts.Action))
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
			out.actions = md.Actions
			out.modelActions = md.ModelActions
			out.publicURL = md.RequiresPublicMediaURLs
			out.name = md.Name
			out.params = md.Parameters
			out.imageParams = md.ImageParameters
			out.modes = md.Modes
			out.refInputs = md.ReferenceInputs
			out.audioOps = md.AudioOperations
			out.md = md
		}
		cache[proto] = out
		return out
	}
	pubReady, pubReason, pubStorage := materialize.Status(cfg)
	allSkills := skill.List(opts.Home)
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
			actions := pi.modelActions[m]
			if len(actions) == 0 {
				actions = pi.actions
			}
			if wantAction != "" && !containsAction(actions, wantAction) {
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
			modes := pi.modes
			var transports map[string]string
			var limitations []string
			hasURL := false
			if len(pi.md.ID) > 0 {
				transports = map[string]string{}
				for _, kind := range protocol.MediaKinds {
					decision, derr := protocol.ResolveMediaTransport(p.Transport, pi.md, kind)
					if derr != nil {
						transports[kind] = "invalid"
						limitations = append(limitations, fmt.Sprintf("%s transport: %v", kind, derr))
						continue
					}
					transports[kind] = decision
					if decision == protocol.MediaTransportURL {
						hasURL = true
						if !pubReady {
							limitations = append(limitations, fmt.Sprintf("local/asset %s references need a public URL (media transport url): pass an http(s) URL or configure storage.oss — object storage is not configured", kind))
						}
					}
				}
			}
			var pubStatus *PublicURLStatus
			if hasURL {
				pubStatus = &PublicURLStatus{Ready: pubReady, Reason: pubReason, Storage: pubStorage}
			}
			modeIDs := make([]string, 0, len(modes))
			for _, m := range modes {
				modeIDs = append(modeIDs, m.ID)
			}
			facts := skill.ModelFacts{Provider: id, Model: m, Protocol: proto, Capabilities: caps, Modes: modeIDs}
			var usageSkills []string
			for _, sk := range skill.MatchingScoped(allSkills, facts) {
				usageSkills = append(usageSkills, sk.Name)
			}
			entries = append(entries, Model{
				ID: m, Ref: id + "://" + m, Provider: id, Model: m, Protocol: proto, ProtocolName: pi.name,
				Kind: string(pi.kind), Description: pi.description, Actions: actions,
				Capabilities: caps, RequiresPublicURL: pi.publicURL,
				ProtocolParams: pi.params, ImageParameters: pi.imageParams, Modes: modes,
				ReferenceInputs: pi.refInputs, AudioOperations: pi.audioOps, InputCaps: inputCaps,
				MediaTransports: transports, PublicURLMaterialization: pubStatus, Limitations: limitations,
				UsageSkills: usageSkills,
			})
		}
	}
	return entries
}

// containsAction reports whether actions contains want (both compared case-insensitively).
func containsAction(actions []string, want string) bool {
	for _, action := range actions {
		if strings.ToLower(strings.TrimSpace(action)) == want {
			return true
		}
	}
	return false
}
