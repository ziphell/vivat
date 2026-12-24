package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/protocol"
)

type protocolItem struct {
	ID                string   `json:"id"`
	Name              string   `json:"name,omitempty"`
	Vendor            string   `json:"vendor,omitempty"`
	Version           string   `json:"version,omitempty"`
	Capabilities      []string `json:"capabilities,omitempty"`
	RequiresPublicURL bool     `json:"requiresPublicUrl"`
	Kind              string   `json:"kind,omitempty"`
	Providers         []string `json:"providers,omitempty"`
	Status            string   `json:"status"`
	Error             string   `json:"error,omitempty"`
	Source            string   `json:"source,omitempty"`
}

// loadBundledProtocols parses every embedded manifest into its adapters.
func loadBundledProtocols() (items []protocolItem, totalProviders int, failures int) {
	list, err := manifests.List()
	if err != nil {
		return []protocolItem{{ID: "(embedded)", Status: "error", Error: err.Error()}}, 0, 1
	}
	items = make([]protocolItem, 0, len(list))
	for _, m := range list {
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
			for _, c := range md.Categories {
				caps[string(c)] = true
			}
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

func cmdProtocol(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat protocol list|show <id>")
		return ExitUsage
	}
	switch args[0] {
	case "list", "ls":
		_, asJSON := splitJSON(args[1:])
		items, total, failures := loadBundledProtocols()
		if asJSON {
			err := writeJSON(e.out, "vivat.cli-protocol-list@1", map[string]any{
				"count":     len(items),
				"providers": total,
				"failures":  failures,
				"protocols": items,
			})
			if err != nil {
				fmt.Fprintln(e.err, err)
				return ExitError
			}
			if failures > 0 {
				return ExitError
			}
			return ExitOK
		}
		fmt.Fprintf(e.out, "%d protocols, %d providers\n\n", len(items), total)
		for _, it := range items {
			if it.Status != "ok" {
				fmt.Fprintf(e.out, "%-28s ERROR %s\n", it.ID, it.Error)
				continue
			}
			fmt.Fprintf(e.out, "%-28s %-24s %s\n", it.ID, strings.Join(it.Capabilities, ","), it.Name)
		}
		if failures > 0 {
			return ExitError
		}
		return ExitOK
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
