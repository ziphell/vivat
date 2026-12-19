// Package manifests embeds the bundled protocol manifests (one directory per
// plugin, each holding a manifest.json in the yingce.plugin/v2 shape).
package manifests

import (
	"embed"
	"encoding/json"
	"io/fs"
	"sort"
)

//go:embed all:*/manifest.json
var fsys embed.FS

// Manifest is one bundled protocol plugin manifest.
type Manifest struct {
	// ID is the plugin id (directory name).
	ID string
	// Data is the raw manifest.json.
	Data []byte
}

// List returns every bundled manifest sorted by ID.
func List() ([]Manifest, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	out := make([]Manifest, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		data, err := fs.ReadFile(fsys, entry.Name()+"/manifest.json")
		if err != nil {
			return nil, err
		}
		out = append(out, Manifest{ID: entry.Name(), Data: data})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Count returns the number of bundled manifests.
func Count() int {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return 0
	}
	n := 0
	for _, entry := range entries {
		if entry.IsDir() {
			n++
		}
	}
	return n
}

// DefaultBaseURL returns the baseUrl declared by the given provider inside a
// bundled manifest, or "" when none declares it.
func DefaultBaseURL(providerID string) string {
	list, err := List()
	if err != nil {
		return ""
	}
	type manifestProvider struct {
		ID      string `json:"id"`
		BaseURL string `json:"baseUrl"`
	}
	type manifestShape struct {
		Contributes struct {
			Providers []manifestProvider `json:"providers"`
		} `json:"contributes"`
	}
	for _, m := range list {
		var parsed manifestShape
		if json.Unmarshal(m.Data, &parsed) != nil {
			continue
		}
		for _, p := range parsed.Contributes.Providers {
			if p.ID == providerID {
				return p.BaseURL
			}
		}
	}
	return ""
}
