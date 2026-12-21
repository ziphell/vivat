// Package manifests embeds the bundled protocol manifests (one directory per
// plugin, each holding a manifest.json in the yingce.plugin/v2 shape) and
// exposes runtime-installed plugins dropped under $VIVAT_HOME/plugins.
package manifests

import (
	"archive/zip"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
)

//go:embed all:*/manifest.json
var fsys embed.FS

const maxUserManifestBytes = 512 << 10

// Manifest is one protocol plugin manifest.
type Manifest struct {
	// ID is the plugin id (directory name for bundled plugins, manifest id or
	// file stem for runtime plugins).
	ID string
	// Data is the raw manifest.json.
	Data []byte
	// Source is "bundled" for embedded plugins and "plugin" for runtime
	// plugins found under $VIVAT_HOME/plugins.
	Source string
	// Path is the file or directory a runtime plugin was loaded from.
	Path string
	// Error is non-empty when a runtime plugin entry could not be read.
	Error string
}

// PluginsDir returns the directory scanned for runtime protocol plugins.
func PluginsDir() string { return filepath.Join(config.Home(), "plugins") }

func bundledList() ([]Manifest, error) {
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
		out = append(out, Manifest{ID: entry.Name(), Data: data, Source: "bundled"})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// List returns every available manifest (bundled plus runtime plugins sorted
// by ID). A runtime plugin with the same id as a bundled one overrides it.
func List() ([]Manifest, error) {
	bundled, err := bundledList()
	if err != nil {
		return nil, err
	}
	user := scanUserPlugins()
	merged := make(map[string]Manifest, len(bundled)+len(user))
	for _, m := range bundled {
		merged[m.ID] = m
	}
	for _, m := range user {
		merged[m.ID] = m
	}
	out := make([]Manifest, 0, len(merged))
	for _, m := range merged {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Installed returns only the runtime plugins under $VIVAT_HOME/plugins.
func Installed() ([]Manifest, error) {
	user := scanUserPlugins()
	merged := make(map[string]Manifest, len(user))
	for _, m := range user {
		merged[m.ID] = m
	}
	out := make([]Manifest, 0, len(merged))
	for _, m := range merged {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func scanUserPlugins() []Manifest {
	dir := PluginsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]Manifest, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(dir, name)
		if entry.IsDir() {
			raw, err := os.ReadFile(filepath.Join(full, "manifest.json"))
			if err != nil {
				out = append(out, Manifest{ID: name, Source: "plugin", Path: full, Error: fmt.Sprintf("read manifest.json: %v", err)})
				continue
			}
			if len(raw) > maxUserManifestBytes {
				out = append(out, Manifest{ID: name, Source: "plugin", Path: full, Error: fmt.Sprintf("manifest.json exceeds %d bytes", maxUserManifestBytes)})
				continue
			}
			out = append(out, Manifest{ID: manifestID(raw, name), Data: raw, Source: "plugin", Path: full})
			continue
		}
		lower := strings.ToLower(name)
		var raw []byte
		switch {
		case strings.HasSuffix(lower, ".yingce-plugin"):
			raw, err = readPackageManifest(full)
		case strings.HasSuffix(lower, ".json"):
			raw, err = os.ReadFile(full)
			if err == nil && len(raw) > maxUserManifestBytes {
				err = fmt.Errorf("manifest.json exceeds %d bytes", maxUserManifestBytes)
			}
		default:
			continue
		}
		fallback := strings.TrimSuffix(name, filepath.Ext(name))
		if err != nil {
			out = append(out, Manifest{ID: fallback, Source: "plugin", Path: full, Error: err.Error()})
			continue
		}
		out = append(out, Manifest{ID: manifestID(raw, fallback), Data: raw, Source: "plugin", Path: full})
	}
	return out
}

func manifestID(raw []byte, fallback string) string {
	var shape struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &shape) == nil {
		if id := strings.TrimSpace(shape.ID); id != "" {
			return id
		}
	}
	return fallback
}

func readPackageManifest(path string) ([]byte, error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open plugin package: %w", err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		if file.Name != "manifest.json" || file.FileInfo().IsDir() {
			continue
		}
		if file.UncompressedSize64 > maxUserManifestBytes {
			return nil, fmt.Errorf("manifest.json exceeds %d bytes", maxUserManifestBytes)
		}
		stream, err := file.Open()
		if err != nil {
			return nil, fmt.Errorf("open manifest.json: %w", err)
		}
		data, readErr := io.ReadAll(io.LimitReader(stream, maxUserManifestBytes+1))
		closeErr := stream.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read manifest.json: %w", readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("close manifest.json: %w", closeErr)
		}
		if len(data) > maxUserManifestBytes {
			return nil, fmt.Errorf("manifest.json exceeds %d bytes", maxUserManifestBytes)
		}
		return data, nil
	}
	return nil, fmt.Errorf("plugin package has no manifest.json")
}

// RemoveInstalled removes installed plugin entries (a directory or loose
// package/manifest file) whose plugin id matches id. It returns the number of
// entries removed.
func RemoveInstalled(id string) (int, error) {
	id = strings.TrimSpace(id)
	if id == "" || strings.ContainsAny(id, `/\`) || id == "." || id == ".." {
		return 0, fmt.Errorf("invalid plugin id %q", id)
	}
	dir := PluginsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	removed := 0
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(dir, name)
		matches := false
		if entry.IsDir() {
			matches = name == id
			if raw, err := os.ReadFile(filepath.Join(full, "manifest.json")); err == nil {
				if manifestID(raw, name) == id {
					matches = true
				}
			}
		} else {
			lower := strings.ToLower(name)
			stem := strings.TrimSuffix(name, filepath.Ext(name))
			matches = stem == id
			switch {
			case strings.HasSuffix(lower, ".yingce-plugin"):
				if raw, err := readPackageManifest(full); err == nil && manifestID(raw, stem) == id {
					matches = true
				}
			case strings.HasSuffix(lower, ".json"):
				if raw, err := os.ReadFile(full); err == nil && manifestID(raw, stem) == id {
					matches = true
				}
			}
		}
		if !matches {
			continue
		}
		if err := os.RemoveAll(full); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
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

// DefaultBaseURL returns the baseUrl declared by the given provider inside any
// available manifest (bundled or runtime plugin), or "" when none declares it.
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
		if m.Error != "" {
			continue
		}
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
