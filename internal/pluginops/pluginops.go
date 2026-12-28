// Package pluginops holds the declarative-plugin loading, validation and
// installation logic shared by the CLI and the HTTP management API.
package pluginops

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

// Input is one loaded plugin source: a .yingce-plugin package, a raw
// manifest.json, or a plugin source directory.
type Input struct {
	Manifest    protocol.Manifest
	ManifestRaw []byte
	Files       map[string][]byte
	Kind        string
}

// ProviderSummary is the compact provider view returned by the management
// API and `vivat plugin validate`.
type ProviderSummary struct {
	ID              string   `json:"id"`
	Label           string   `json:"label,omitempty"`
	Capabilities    []string `json:"capabilities,omitempty"`
	BaseURL         string   `json:"baseUrl,omitempty"`
	Create          string   `json:"create,omitempty"`
	ReferenceInputs []string `json:"referenceInputs,omitempty"`
	AudioOperations []string `json:"audioOperations,omitempty"`
}

// InstallResult is the result of installing a validated plugin.
type InstallResult struct {
	ID        string   `json:"id"`
	Name      string   `json:"name,omitempty"`
	Vendor    string   `json:"vendor,omitempty"`
	Version   string   `json:"version,omitempty"`
	Providers []string `json:"providers"`
	Path      string   `json:"path"`
}

// LoadSource accepts a .yingce-plugin package, a raw manifest.json, or a
// plugin source directory containing manifest.json.
func LoadSource(path string) (Input, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Input{}, err
	}
	if info.IsDir() {
		files, err := collectPluginDirFiles(path)
		if err != nil {
			return Input{}, err
		}
		raw, ok := files["manifest.json"]
		if !ok {
			return Input{}, fmt.Errorf("%s has no manifest.json", path)
		}
		var manifest protocol.Manifest
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return Input{}, fmt.Errorf("decode plugin manifest: %w", err)
		}
		if err := protocol.ValidateManifest(manifest); err != nil {
			return Input{}, err
		}
		return Input{Manifest: manifest, ManifestRaw: raw, Files: files, Kind: "directory"}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Input{}, err
	}
	if len(data) >= 2 && data[0] == 'P' && data[1] == 'K' {
		pkg, err := protocol.ParsePluginPackage(data)
		if err != nil {
			return Input{}, err
		}
		return Input{Manifest: pkg.Manifest, ManifestRaw: pkg.ManifestRaw, Files: pkg.Files, Kind: "package"}, nil
	}
	var manifest protocol.Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Input{}, fmt.Errorf("decode plugin manifest: %w", err)
	}
	if err := protocol.ValidateManifest(manifest); err != nil {
		return Input{}, err
	}
	return Input{
		Manifest:    manifest,
		ManifestRaw: data,
		Files:       map[string][]byte{"manifest.json": data},
		Kind:        "manifest",
	}, nil
}

// Validate checks that the plugin can actually run in vivat (vivat only
// executes declarative protocol plugins and validates contributed tools/skills).
func Validate(input Input) ([]protocol.Adapter, error) {
	backend := strings.TrimSpace(input.Manifest.Runtime.Backend)
	if backend != "" && backend != "declarative" {
		return nil, fmt.Errorf("unsupported plugin backend %q: vivat only loads declarative protocol plugins", backend)
	}
	adapters, err := protocol.LoadInstalledProviders(input.ManifestRaw, nil)
	if err != nil {
		return nil, err
	}
	if len(adapters) == 0 && len(input.Manifest.Contributes.Skills) == 0 && len(input.Manifest.Contributes.Tools) == 0 {
		return nil, fmt.Errorf("plugin does not provide an executable provider, a skill or a tool contribution")
	}
	if err := validatePluginSkills(input); err != nil {
		return nil, err
	}
	if err := validatePluginTools(input); err != nil {
		return nil, err
	}
	return adapters, nil
}

func validatePluginTools(input Input) error {
	tools := input.Manifest.Contributes.Tools
	if len(tools) == 0 {
		return nil
	}
	for _, t := range tools {
		name := strings.TrimSpace(t.Name)
		if !toolbox.ValidPluginToolName(name) {
			return fmt.Errorf("tool contribution %q: invalid name (use snake_case: lowercase letters, digits, underscore)", name)
		}
		if toolbox.IsBuiltinTool(name) {
			return fmt.Errorf("tool contribution %q collides with a builtin tool", name)
		}
		base := strings.TrimSpace(t.BaseTool)
		if !toolbox.IsBuiltinTool(base) {
			return fmt.Errorf("tool contribution %q: baseTool %q is not a builtin tool (plugin tools cannot wrap other plugin tools)", name, base)
		}
		basePolicy, ok := toolbox.PolicyOf(base)
		raw := strings.ToLower(strings.TrimSpace(t.Policy))
		if raw != "" {
			if !ok || toolbox.Kind(raw) != basePolicy.Kind {
				return fmt.Errorf("tool contribution %q: policy %q must match the base tool policy %q (a contributed tool cannot relax approvals)", name, raw, string(basePolicy.Kind))
			}
		}
		for key, target := range t.Map {
			if strings.TrimSpace(key) == "" || !toolbox.ValidPluginToolPath(target) {
				return fmt.Errorf("tool contribution %q: invalid map entry %q -> %q (use dotted paths like extra.audioVoice)", name, key, target)
			}
		}
		if t.InputSchema != nil {
			if typ, _ := t.InputSchema["type"].(string); typ != "" && typ != "object" {
				return fmt.Errorf("tool contribution %q: inputSchema type must be object", name)
			}
		}
	}
	return nil
}

const maxPluginSkillBytes = 16 << 10

func validatePluginSkills(input Input) error {
	skills := input.Manifest.Contributes.Skills
	if len(skills) == 0 {
		return nil
	}
	known := map[string]bool{}
	for _, p := range input.Manifest.Contributes.Providers {
		known[strings.ToLower(strings.TrimSpace(p.ID))] = true
	}
	if list, err := manifests.List(); err == nil {
		for _, m := range list {
			if m.Error != "" {
				continue
			}
			var shape struct {
				Contributes struct {
					Providers []struct {
						ID string `json:"id"`
					} `json:"providers"`
				} `json:"contributes"`
			}
			if json.Unmarshal(m.Data, &shape) != nil {
				continue
			}
			for _, p := range shape.Contributes.Providers {
				known[strings.ToLower(strings.TrimSpace(p.ID))] = true
			}
		}
	}
	for _, sk := range skills {
		rel := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(strings.TrimSpace(sk.Path))), "./")
		data, ok := input.Files[rel]
		if !ok {
			return fmt.Errorf("skill contribution %q: file %q not found in the plugin package", sk.Name, sk.Path)
		}
		if len(data) == 0 {
			return fmt.Errorf("skill contribution %q: %q is empty", sk.Name, sk.Path)
		}
		if len(data) > maxPluginSkillBytes {
			return fmt.Errorf("skill contribution %q: %q is %d bytes (limit %d)", sk.Name, sk.Path, len(data), maxPluginSkillBytes)
		}
		for key, values := range sk.AppliesTo {
			if !strings.EqualFold(strings.TrimSpace(key), "protocols") {
				continue
			}
			for _, proto := range values {
				p := strings.ToLower(strings.TrimSpace(proto))
				if p == "" || strings.ContainsAny(p, "*?") {
					continue
				}
				if !known[p] {
					return fmt.Errorf("skill contribution %q: appliesTo protocol %q is not declared by this plugin or any installed/bundled protocol", sk.Name, proto)
				}
			}
		}
	}
	return nil
}

// SummarizeProviders returns the compact provider list for a validated plugin.
func SummarizeProviders(input Input, adapters []protocol.Adapter) []ProviderSummary {
	byID := map[string]protocol.ManifestProvider{}
	for _, p := range input.Manifest.Contributes.Providers {
		byID[p.ID] = p
	}
	views := make([]ProviderSummary, 0, len(adapters))
	for _, adapter := range adapters {
		md := adapter.Metadata()
		view := ProviderSummary{
			ID:              md.ID,
			BaseURL:         md.Create,
			Create:          md.Create,
			ReferenceInputs: md.ReferenceInputs,
			AudioOperations: md.AudioOperations,
		}
		if p, ok := byID[md.ID]; ok {
			view.Label = p.Label
			view.BaseURL = p.BaseURL
		}
		for _, c := range md.Categories {
			view.Capabilities = append(view.Capabilities, string(c))
		}
		views = append(views, view)
	}
	return views
}

func collectPluginDirFiles(dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == dir {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("plugin source cannot contain symlink %q", rel)
		}
		name := filepath.Base(rel)
		allowed := rel == "manifest.json" || name == "README.md" || name == "LICENSE" ||
			strings.HasPrefix(rel, "docs/") || strings.HasPrefix(rel, "assets/") ||
			strings.HasPrefix(rel, "web/") || strings.HasPrefix(rel, "backend/") ||
			strings.HasPrefix(rel, "skills/")
		if !allowed {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if len(data) > 16<<20 {
			return fmt.Errorf("plugin file %q exceeds size limit", rel)
		}
		files[rel] = data
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// Install validates the input and writes it under $VIVAT_HOME/plugins/<id>,
// replacing an existing installation with the same id.
func Install(input Input) (InstallResult, []protocol.Adapter, error) {
	adapters, err := Validate(input)
	if err != nil {
		return InstallResult{}, nil, err
	}
	id := strings.TrimSpace(input.Manifest.Metadata.ID)
	dir := manifests.PluginsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return InstallResult{}, nil, err
	}
	tmp, err := os.MkdirTemp(dir, "."+id+"-install-")
	if err != nil {
		return InstallResult{}, nil, err
	}
	defer os.RemoveAll(tmp)
	for name, content := range input.Files {
		if content == nil {
			continue
		}
		dest := filepath.Join(tmp, filepath.FromSlash(name))
		rel, err := filepath.Rel(tmp, dest)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return InstallResult{}, nil, fmt.Errorf("invalid plugin file path %q", name)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return InstallResult{}, nil, err
		}
		if err := os.WriteFile(dest, content, 0o644); err != nil {
			return InstallResult{}, nil, err
		}
	}
	if _, err := manifests.RemoveInstalled(id); err != nil {
		return InstallResult{}, nil, err
	}
	target := filepath.Join(dir, id)
	if err := os.Rename(tmp, target); err != nil {
		return InstallResult{}, nil, err
	}
	providers := make([]string, 0, len(adapters))
	for _, adapter := range adapters {
		providers = append(providers, adapter.Metadata().ID)
	}
	md := input.Manifest.Metadata
	return InstallResult{
		ID: id, Name: md.Name, Vendor: md.Vendor, Version: md.Version,
		Providers: providers, Path: target,
	}, adapters, nil
}
