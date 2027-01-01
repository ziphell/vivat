package cli

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/protocol"
)

type protocolItem struct {
	ID                string                 `json:"id"`
	Name              string                 `json:"name,omitempty"`
	Vendor            string                 `json:"vendor,omitempty"`
	Version           string                 `json:"version,omitempty"`
	Capabilities      []string               `json:"capabilities,omitempty"`
	RequiresPublicURL bool                   `json:"requiresPublicUrl"`
	Kind              string                 `json:"kind,omitempty"`
	Providers         []string               `json:"providers,omitempty"`
	ProviderDetails   []protocolProviderItem `json:"providerDetails,omitempty"`
	Status            string                 `json:"status"`
	Error             string                 `json:"error,omitempty"`
	Source            string                 `json:"source,omitempty"`
}

// protocolProviderItem is one provider contribution inside a protocol manifest.
type protocolProviderItem struct {
	Protocol          string              `json:"protocol"`
	ID                string              `json:"id"`
	Name              string              `json:"name,omitempty"`
	Vendor            string              `json:"vendor,omitempty"`
	Version           string              `json:"version,omitempty"`
	Capabilities      []string            `json:"capabilities,omitempty"`
	Kind              string              `json:"kind,omitempty"`
	RequiresPublicURL bool                `json:"requiresPublicUrl"`
	Actions           []string            `json:"actions,omitempty"`
	ReferenceInputs   []string            `json:"referenceInputs,omitempty"`
	AudioOperations   []string            `json:"audioOperations,omitempty"`
	ModelActions      map[string][]string `json:"modelActions,omitempty"`
}

// loadBundledProtocols parses every embedded manifest into its adapters.
func loadBundledProtocols() (items []protocolItem, totalProviders int, failures int) {
	list, err := manifests.List()
	if err != nil {
		return []protocolItem{{ID: "(embedded)", Status: "error", Error: err.Error()}}, 0, 1
	}
	items = make([]protocolItem, 0, len(list))
	for _, m := range list {
		if m.Source == "bundled" && manifests.IsHiddenBundled(m.ID) {
			continue
		}
		item := protocolItem{ID: m.ID, Status: "ok", Source: m.Source}
		if m.Error != "" {
			item.Status = "error"
			item.Error = m.Error
			failures++
			items = append(items, item)
			continue
		}
		adapters, err := protocol.LoadInstalledProviders(m.Data, nil)
		if err != nil {
			item.Status = "error"
			item.Error = err.Error()
			failures++
			items = append(items, item)
			continue
		}
		caps := map[string]bool{}
		for _, a := range adapters {
			md := a.Metadata()
			if item.Name == "" {
				item.Name = md.Name
				item.Vendor = md.Vendor
				item.Version = md.Version
			}
			item.Providers = append(item.Providers, md.ID)
			providerCaps := make([]string, 0, len(md.Categories))
			for _, c := range md.Categories {
				caps[string(c)] = true
				providerCaps = append(providerCaps, string(c))
			}
			sort.Strings(providerCaps)
			item.ProviderDetails = append(item.ProviderDetails, protocolProviderItem{
				Protocol:          m.ID,
				ID:                md.ID,
				Name:              md.Name,
				Vendor:            md.Vendor,
				Version:           md.Version,
				Capabilities:      providerCaps,
				Kind:              protocolEffectiveKind(string(md.Kind)),
				RequiresPublicURL: md.RequiresPublicMediaURLs,
				Actions:           append([]string(nil), md.Actions...),
				ReferenceInputs:   append([]string(nil), md.ReferenceInputs...),
				AudioOperations:   append([]string(nil), md.AudioOperations...),
				ModelActions:      md.ModelActions,
			})
			if md.RequiresPublicMediaURLs {
				item.RequiresPublicURL = true
			}
			if item.Kind == "" && md.Kind != "" {
				item.Kind = string(md.Kind)
			}
		}
		for c := range caps {
			item.Capabilities = append(item.Capabilities, c)
		}
		sort.Strings(item.Capabilities)
		totalProviders += len(adapters)
		items = append(items, item)
	}
	return items, totalProviders, failures
}

type protocolListFilter struct {
	capabilities      []string
	providers         []string
	kinds             []string
	vendor            string
	search            string
	requiresPublicURL bool
	byProvider        bool
}

func cmdProtocol(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat protocol list|show <id>")
		return ExitUsage
	}
	switch args[0] {
	case "list", "ls":
		return protocolList(e, args[1:])
	case "show":
		rest, asJSON := splitJSON(args[1:])
		if len(rest) == 0 {
			fmt.Fprintln(e.err, "usage: vivat protocol show <id>")
			return ExitUsage
		}
		return protocolShow(e, rest[0], asJSON)
	default:
		fmt.Fprintf(e.err, "unknown protocol subcommand %q\n", args[0])
		return ExitUsage
	}
}

func protocolEffectiveKind(kind string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k == "" {
		return "generation"
	}
	return k
}

func protocolList(e *env, args []string) int {
	fs := newFlagSet("protocol list")
	var capabilities, providers, kinds stringList
	fs.Var(&capabilities, "capability", "filter by capability (text,image,video,audio,transcription); repeatable and comma-separated, supports globs")
	fs.Var(&providers, "provider", "filter by provider id or glob; repeatable and comma-separated")
	fs.Var(&kinds, "kind", "filter by kind (generation|processing); repeatable and comma-separated")
	vendor := fs.String("vendor", "", "filter by vendor substring (case-insensitive)")
	search := fs.String("search", "", "search id/name/vendor/provider ids (case-insensitive substring)")
	requiresPublicURL := fs.Bool("requires-public-url", false, "only protocols/providers requiring public media URLs")
	byProvider := fs.Bool("by-provider", false, "provider-level output (one row per provider contribution)")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(e.err, "unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return ExitUsage
	}
	caps, err := protocolListValues(capabilities, map[string]bool{
		"text": true, "image": true, "video": true, "audio": true, "transcription": true,
	}, "--capability")
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	kindVals, err := protocolListValues(kinds, map[string]bool{"generation": true, "processing": true}, "--kind")
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	filter := protocolListFilter{
		capabilities:      caps,
		providers:         splitProtocolListValues(providers),
		kinds:             kindVals,
		vendor:            strings.ToLower(strings.TrimSpace(*vendor)),
		search:            strings.ToLower(strings.TrimSpace(*search)),
		requiresPublicURL: *requiresPublicURL,
		byProvider:        *byProvider,
	}
	items, _, failures := loadBundledProtocols()
	items = filterProtocolList(items, filter)
	if !filter.byProvider {
		for i := range items {
			items[i].ProviderDetails = nil
		}
	} else {
		for i := range items {
			ids := make([]string, 0, len(items[i].ProviderDetails))
			for _, pd := range items[i].ProviderDetails {
				ids = append(ids, pd.ID)
			}
			items[i].Providers = ids
		}
	}
	totalProviders := 0
	providerDetails := make([]protocolProviderItem, 0)
	for _, it := range items {
		if filter.byProvider {
			providerDetails = append(providerDetails, it.ProviderDetails...)
			continue
		}
		totalProviders += len(it.Providers)
	}
	if filter.byProvider {
		totalProviders = len(providerDetails)
	}
	if *asJSON {
		payload := map[string]any{
			"count":     len(items),
			"providers": totalProviders,
			"failures":  failures,
			"protocols": items,
		}
		if filter.byProvider {
			payload["byProvider"] = true
			payload["providerDetails"] = providerDetails
		}
		if err := writeJSON(e.out, "vivat.cli-protocol-list@1", payload); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if failures > 0 {
			return ExitError
		}
		return ExitOK
	}
	fmt.Fprintf(e.out, "%d protocols, %d providers\n\n", len(items), totalProviders)
	if filter.byProvider {
		for _, it := range items {
			for _, pd := range it.ProviderDetails {
				fmt.Fprintf(e.out, "%-24s %-30s %-24s %-10s publicUrl=%-5t %s\n",
					it.ID, pd.ID, strings.Join(pd.Capabilities, ","), pd.Kind, pd.RequiresPublicURL, pd.Name)
			}
		}
	} else {
		for _, it := range items {
			if it.Status != "ok" {
				fmt.Fprintf(e.out, "%-28s ERROR %s\n", it.ID, it.Error)
				continue
			}
			fmt.Fprintf(e.out, "%-28s %-24s %s\n", it.ID, strings.Join(it.Capabilities, ","), it.Name)
		}
	}
	if failures > 0 {
		return ExitError
	}
	return ExitOK
}

func splitProtocolListValues(values []string) []string {
	var out []string
	for _, raw := range values {
		for _, part := range strings.Split(raw, ",") {
			if part = strings.ToLower(strings.TrimSpace(part)); part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

func protocolListValues(values []string, allowed map[string]bool, flagName string) ([]string, error) {
	out := splitProtocolListValues(values)
	for _, value := range out {
		if value == "*" || allowed[value] {
			continue
		}
		if strings.ContainsAny(value, "*?[") {
			continue
		}
		keys := make([]string, 0, len(allowed))
		for k := range allowed {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return nil, fmt.Errorf("unknown %s value %q (allowed: %s)", flagName, value, strings.Join(keys, ", "))
	}
	return out, nil
}

func protocolMatchPatterns(patterns []string, candidates ...string) bool {
	for _, pat := range patterns {
		pat = strings.ToLower(strings.TrimSpace(pat))
		if pat == "" {
			continue
		}
		if pat == "*" {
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

func protocolContainsFold(haystack, needle string) bool {
	if needle == "" {
		return true
	}
	return strings.Contains(strings.ToLower(haystack), needle)
}

func filterProtocolList(items []protocolItem, f protocolListFilter) []protocolItem {
	anyFilter := len(f.capabilities) > 0 || len(f.providers) > 0 || len(f.kinds) > 0 || f.vendor != "" || f.search != "" || f.requiresPublicURL
	out := make([]protocolItem, 0, len(items))
	for _, it := range items {
		if it.Status != "ok" {
			if !anyFilter {
				out = append(out, it)
			}
			continue
		}
		if f.vendor != "" && !protocolContainsFold(it.Vendor, f.vendor) {
			continue
		}
		if !f.byProvider {
			if f.search != "" && !protocolContainsFold(strings.Join(append([]string{it.ID, it.Name, it.Vendor}, it.Providers...), " "), f.search) {
				continue
			}
			if len(f.capabilities) > 0 && !protocolMatchPatterns(f.capabilities, it.Capabilities...) {
				continue
			}
			if len(f.providers) > 0 && !protocolMatchPatterns(f.providers, it.Providers...) {
				continue
			}
			if len(f.kinds) > 0 {
				matched := false
				for _, pd := range it.ProviderDetails {
					if protocolMatchPatterns(f.kinds, pd.Kind) {
						matched = true
						break
					}
				}
				if !matched && !protocolMatchPatterns(f.kinds, protocolEffectiveKind(it.Kind)) {
					continue
				}
			}
			if f.requiresPublicURL && !it.RequiresPublicURL {
				continue
			}
			out = append(out, it)
			continue
		}
		kept := make([]protocolProviderItem, 0, len(it.ProviderDetails))
		for _, pd := range it.ProviderDetails {
			haystack := strings.Join([]string{it.ID, it.Name, it.Vendor, pd.ID, pd.Name, pd.Vendor}, " ")
			if f.search != "" && !protocolContainsFold(haystack, f.search) {
				continue
			}
			if len(f.capabilities) > 0 && !protocolMatchPatterns(f.capabilities, pd.Capabilities...) {
				continue
			}
			if len(f.providers) > 0 && !protocolMatchPatterns(f.providers, pd.ID) {
				continue
			}
			if len(f.kinds) > 0 && !protocolMatchPatterns(f.kinds, pd.Kind) {
				continue
			}
			if f.requiresPublicURL && !pd.RequiresPublicURL {
				continue
			}
			kept = append(kept, pd)
		}
		if len(kept) == 0 {
			continue
		}
		cp := it
		cp.ProviderDetails = kept
		out = append(out, cp)
	}
	return out
}

func protocolShow(e *env, id string, asJSON bool) int {
	list, err := manifests.List()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	var found *manifests.Manifest
	for i := range list {
		if list[i].ID == id {
			found = &list[i]
			break
		}
	}
	if found != nil && found.Error != "" {
		fmt.Fprintf(e.err, "protocol %q failed to load: %s\n", id, found.Error)
		return ExitError
	}
	if found == nil {
		// fall back to matching a provider id inside the manifests
		for i := range list {
			if list[i].Error != "" {
				continue
			}
			adapters, err := protocol.LoadInstalledProviders(list[i].Data, nil)
			if err != nil {
				continue
			}
			for _, a := range adapters {
				if a.Metadata().ID == id {
					found = &list[i]
					break
				}
			}
			if found != nil {
				break
			}
		}
	}
	if found == nil {
		fmt.Fprintf(e.err, "protocol %q not found (see `vivat protocol list`)\n", id)
		return ExitError
	}
	adapters, err := protocol.LoadInstalledProviders(found.Data, nil)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	type providerView struct {
		ID                 string                    `json:"id"`
		Name               string                    `json:"name,omitempty"`
		Vendor             string                    `json:"vendor,omitempty"`
		Version            string                    `json:"version,omitempty"`
		Categories         []protocol.Capability     `json:"categories,omitempty"`
		RequiresPublicURL  bool                      `json:"requiresPublicUrl"`
		UploadKinds        []string                  `json:"uploadKinds,omitempty"`
		MediaTransports    map[string]string         `json:"mediaTransports,omitempty"`
		Kind               string                    `json:"kind,omitempty"`
		ReferenceInputs    []string                  `json:"referenceInputs,omitempty"`
		AudioOperations    []string                  `json:"audioOperations,omitempty"`
		Actions            []string                  `json:"actions,omitempty"`
		ModelActions       map[string][]string       `json:"modelActions,omitempty"`
		Parameters         []protocol.Parameter      `json:"parameters,omitempty"`
		ImageParameters    []protocol.ImageParameter `json:"imageParameters,omitempty"`
		DocumentationBytes int                       `json:"documentationBytes"`
	}
	views := make([]providerView, 0, len(adapters))
	for _, a := range adapters {
		md := a.Metadata()
		views = append(views, providerView{
			ID:                 md.ID,
			Name:               md.Name,
			Vendor:             md.Vendor,
			Version:            md.Version,
			Categories:         md.Categories,
			RequiresPublicURL:  md.RequiresPublicMediaURLs,
			UploadKinds:        md.UploadKinds(),
			MediaTransports:    md.DefaultMediaTransports(),
			Kind:               string(md.Kind),
			ReferenceInputs:    md.ReferenceInputs,
			AudioOperations:    md.AudioOperations,
			Actions:            md.Actions,
			ModelActions:       md.ModelActions,
			Parameters:         md.Parameters,
			ImageParameters:    md.ImageParameters,
			DocumentationBytes: len(md.Documentation),
		})
	}
	if asJSON {
		if err := writeJSON(e.out, "vivat.cli-protocol-show@1", map[string]any{
			"id":        found.ID,
			"source":    found.Source,
			"providers": views,
		}); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}
	for _, v := range views {
		fmt.Fprintf(e.out, "%s — %s (%s %s)\n", v.ID, v.Name, v.Vendor, v.Version)
		fmt.Fprintf(e.out, "  capabilities: %s\n", strings.Join(capSlice(v.Categories), ","))
		fmt.Fprintf(e.out, "  requiresPublicUrl: %v\n", v.RequiresPublicURL)
		if len(v.UploadKinds) > 0 {
			fmt.Fprintf(e.out, "  uploadKinds (native Files API / asset library): %s\n", strings.Join(v.UploadKinds, ","))
		}
		if len(v.ReferenceInputs) > 0 {
			fmt.Fprintf(e.out, "  referenceInputs: %s\n", strings.Join(v.ReferenceInputs, ","))
		}
		if len(v.AudioOperations) > 0 {
			fmt.Fprintf(e.out, "  audioOperations: %s\n", strings.Join(v.AudioOperations, ","))
		}
		if len(v.Actions) > 0 {
			fmt.Fprintf(e.out, "  actions: %s\n", strings.Join(v.Actions, ","))
		}
		if len(v.ModelActions) > 0 {
			models := make([]string, 0, len(v.ModelActions))
			for model := range v.ModelActions {
				models = append(models, model)
			}
			sort.Strings(models)
			for _, model := range models {
				fmt.Fprintf(e.out, "  actions[%s]: %s\n", model, strings.Join(v.ModelActions[model], ","))
			}
		}
		if len(v.MediaTransports) > 0 {
			parts := make([]string, 0, len(v.MediaTransports))
			for _, kind := range protocol.MediaKinds {
				if t, ok := v.MediaTransports[kind]; ok {
					parts = append(parts, kind+"="+t)
				}
			}
			fmt.Fprintf(e.out, "  mediaTransports (provider default): %s\n", strings.Join(parts, " "))
		}
		if len(v.Parameters) > 0 {
			names := make([]string, 0, len(v.Parameters))
			for _, p := range v.Parameters {
				names = append(names, p.Name)
			}
			fmt.Fprintf(e.out, "  parameters: %s\n", strings.Join(names, ", "))
		}
	}
	return ExitOK
}

func capSlice(caps []protocol.Capability) []string {
	out := make([]string, 0, len(caps))
	for _, c := range caps {
		out = append(out, string(c))
	}
	return out
}
