package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

type installedPluginView struct {
	ID               string   `json:"id"`
	Name             string   `json:"name,omitempty"`
	Version          string   `json:"version,omitempty"`
	Vendor           string   `json:"vendor,omitempty"`
	Providers        []string `json:"providers,omitempty"`
	Path             string   `json:"path,omitempty"`
	Status           string   `json:"status"`
	Error            string   `json:"error,omitempty"`
	BundledVersion   string   `json:"bundledVersion,omitempty"`
	OverridesBundled bool     `json:"overridesBundled,omitempty"`
}

type pluginProviderSummary struct {
	ID              string   `json:"id"`
	Label           string   `json:"label,omitempty"`
	Capabilities    []string `json:"capabilities,omitempty"`
	BaseURL         string   `json:"baseUrl,omitempty"`
	Create          string   `json:"create,omitempty"`
	ReferenceInputs []string `json:"referenceInputs,omitempty"`
	AudioOperations []string `json:"audioOperations,omitempty"`
}

type pluginInput struct {
	Manifest    protocol.Manifest
	ManifestRaw []byte
	Files       map[string][]byte
	Kind        string
}

func cmdPlugin(e *env, args []string) int {
	if len(args) == 0 {
		return pluginList(e, nil)
	}
	switch args[0] {
	case "list", "ls":
		return pluginList(e, args[1:])
	case "add", "import", "install":
		return pluginAdd(e, args[1:])
	case "remove", "rm", "uninstall":
		return pluginRemove(e, args[1:])
	case "validate", "check", "lint":
		return pluginValidate(e, args[1:])
	case "pack", "build", "package":
		return pluginPack(e, args[1:])
	case "init", "new", "scaffold":
		return pluginInit(e, args[1:])
	case "dir", "path":
		fmt.Fprintln(e.out, manifests.PluginsDir())
		return ExitOK
	default:
		fmt.Fprintf(e.err, "usage: vivat plugin list|init|validate|pack|add|remove|dir\n")
		return ExitUsage
	}
}

// loadPluginSource accepts a .yingce-plugin package, a raw manifest.json, or a
// plugin source directory containing manifest.json.
func loadPluginSource(path string) (pluginInput, error) {
	info, err := os.Stat(path)
	if err != nil {
		return pluginInput{}, err
	}
	if info.IsDir() {
		files, err := collectPluginDirFiles(path)
		if err != nil {
			return pluginInput{}, err
		}
		raw, ok := files["manifest.json"]
		if !ok {
			return pluginInput{}, fmt.Errorf("%s has no manifest.json", path)
		}
		var manifest protocol.Manifest
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return pluginInput{}, fmt.Errorf("decode plugin manifest: %w", err)
		}
		if err := protocol.ValidateManifest(manifest); err != nil {
			return pluginInput{}, err
		}
		return pluginInput{Manifest: manifest, ManifestRaw: raw, Files: files, Kind: "directory"}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return pluginInput{}, err
	}
	if len(data) >= 2 && data[0] == 'P' && data[1] == 'K' {
		pkg, err := protocol.ParsePluginPackage(data)
		if err != nil {
			return pluginInput{}, err
		}
		return pluginInput{Manifest: pkg.Manifest, ManifestRaw: pkg.ManifestRaw, Files: pkg.Files, Kind: "package"}, nil
	}
	var manifest protocol.Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return pluginInput{}, fmt.Errorf("decode plugin manifest: %w", err)
	}
	if err := protocol.ValidateManifest(manifest); err != nil {
		return pluginInput{}, err
	}
	return pluginInput{
		Manifest:    manifest,
		ManifestRaw: data,
		Files:       map[string][]byte{"manifest.json": data},
		Kind:        "manifest",
	}, nil
}

// validateDeclarative checks that the plugin can actually run in vivat
// (vivat only executes declarative protocol plugins).
func validateDeclarative(input pluginInput) ([]protocol.Adapter, error) {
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

// validatePluginTools checks contributes.tools: snake_case non-colliding name,
// a builtin base tool, a policy that never relaxes the base tool's policy, safe
// map paths and an object inputSchema.
func validatePluginTools(input pluginInput) error {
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

// maxPluginSkillBytes bounds a plugin-contributed skill markdown file.
const maxPluginSkillBytes = 16 << 10

// validatePluginSkills checks contributes.skills files: present in the package,
// within the size limit, non-empty, and appliesTo.protocols known (declared by
// this plugin or any bundled/installed manifest).
func validatePluginSkills(input pluginInput) error {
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

func summarizePluginProviders(input pluginInput, adapters []protocol.Adapter) []pluginProviderSummary {
	byID := map[string]protocol.ManifestProvider{}
	for _, p := range input.Manifest.Contributes.Providers {
		byID[p.ID] = p
	}
	views := make([]pluginProviderSummary, 0, len(adapters))
	for _, adapter := range adapters {
		md := adapter.Metadata()
		view := pluginProviderSummary{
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

// collectPluginDirFiles reads the files that belong in a plugin package from a
// source directory (manifest.json, README.md, LICENSE, docs/, assets/, web/,
// backend/).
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

func pluginList(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	installed, err := manifests.Installed()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	bundledByID := map[string]manifests.Manifest{}
	if bundled, berr := manifests.Bundled(); berr == nil {
		for _, b := range bundled {
			bundledByID[b.ID] = b
		}
	}
	items := make([]installedPluginView, 0, len(installed))
	for _, m := range installed {
		item := installedPluginView{ID: m.ID, Path: m.Path, Status: "ok", Version: m.Version}
		if b, ok := bundledByID[m.ID]; ok {
			item.BundledVersion = b.Version
			if m.OverrideBundled {
				item.Status = "overrides-bundled"
				item.OverridesBundled = true
			} else {
				item.Status = "shadowed"
				item.Error = "bundled plugin " + m.ID + " takes precedence (reinstall with --override-bundled to force local override)"
			}
		}
		if m.Error != "" {
			item.Status = "error"
			item.Error = m.Error
			items = append(items, item)
			continue
		}
		adapters, lerr := protocol.LoadInstalledProviders(m.Data, nil)
		if lerr != nil {
			item.Status = "error"
			item.Error = lerr.Error()
			items = append(items, item)
			continue
		}
		for _, adapter := range adapters {
			md := adapter.Metadata()
			if item.Name == "" {
				item.Name = md.Name
				if item.Version == "" {
					item.Version = md.Version
				}
				item.Vendor = md.Vendor
			}
			item.Providers = append(item.Providers, md.ID)
		}
		items = append(items, item)
	}
	if asJSON {
		if err := writeJSON(e.out, "vivat.cli-plugin-list@1", map[string]any{
			"count":   len(items),
			"dir":     manifests.PluginsDir(),
			"plugins": items,
		}); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}
	fmt.Fprintf(e.out, "%d runtime plugins in %s\n", len(items), manifests.PluginsDir())
	if len(items) > 0 {
		fmt.Fprintln(e.out)
	}
	failed := false
	for _, item := range items {
		switch item.Status {
		case "error":
			fmt.Fprintf(e.out, "%-24s ERROR %s\n", item.ID, item.Error)
			failed = true
		case "shadowed":
			fmt.Fprintf(e.out, "%-24s SHADOWED bundled=%s (local v%s ignored; use --override-bundled to force)  [%s]\n", item.ID, item.BundledVersion, item.Version, item.Path)
		case "overrides-bundled":
			fmt.Fprintf(e.out, "%-24s %-10s %s  [%s]  OVERRIDES_BUNDLED v%s\n", item.ID, item.Version, strings.Join(item.Providers, ","), item.Path, item.BundledVersion)
		default:
			fmt.Fprintf(e.out, "%-24s %-10s %s  [%s]\n", item.ID, item.Version, strings.Join(item.Providers, ","), item.Path)
		}
	}
	if failed {
		return ExitError
	}
	return ExitOK
}

func pluginValidate(e *env, args []string) int {
	fs := newFlagSet("plugin validate")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat plugin validate <file.yingce-plugin|manifest.json|dir>")
		return ExitUsage
	}
	fail := func(err error) int {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-plugin-validate@1", map[string]any{
				"ok":    false,
				"path":  rest[0],
				"error": err.Error(),
			})
		}
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	input, err := loadPluginSource(rest[0])
	if err != nil {
		return fail(err)
	}
	adapters, err := validateDeclarative(input)
	if err != nil {
		return fail(err)
	}
	md := input.Manifest.Metadata
	views := summarizePluginProviders(input, adapters)
	if *asJSON {
		if err := writeJSON(e.out, "vivat.cli-plugin-validate@1", map[string]any{
			"ok":         true,
			"path":       rest[0],
			"kind":       input.Kind,
			"id":         md.ID,
			"name":       md.Name,
			"vendor":     md.Vendor,
			"version":    md.Version,
			"apiVersion": input.Manifest.APIVersion,
			"providers":  views,
		}); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}
	fmt.Fprintf(e.out, "ok: %s (%s) — %d provider(s), %s\n", md.ID, md.Version, len(views), input.Kind)
	for _, p := range views {
		fmt.Fprintf(e.out, "  %s [%s] create=%s", p.ID, strings.Join(p.Capabilities, ","), p.Create)
		if p.BaseURL != "" {
			fmt.Fprintf(e.out, " baseUrl=%s", p.BaseURL)
		}
		if len(p.ReferenceInputs) > 0 {
			fmt.Fprintf(e.out, " referenceInputs=%s", strings.Join(p.ReferenceInputs, ","))
		}
		if len(p.AudioOperations) > 0 {
			fmt.Fprintf(e.out, " audioOperations=%s", strings.Join(p.AudioOperations, ","))
		}
		fmt.Fprintln(e.out)
	}
	return ExitOK
}

func pluginPack(e *env, args []string) int {
	fs := newFlagSet("plugin pack")
	outPath := fs.String("out", "", "output .yingce-plugin path")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat plugin pack <source-dir> [--out <file.yingce-plugin>]")
		return ExitUsage
	}
	dir := rest[0]
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		fmt.Fprintf(e.err, "%s is not a plugin source directory\n", dir)
		return ExitError
	}
	input, err := loadPluginSource(dir)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if _, err := validateDeclarative(input); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	id := input.Manifest.Metadata.ID
	out := strings.TrimSpace(*outPath)
	if out == "" {
		out = id + ".yingce-plugin"
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(input.Files))
	for name := range input.Files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0o644)
		writer, err := zw.CreateHeader(header)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if _, err := writer.Write(input.Files[name]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
	}
	if err := zw.Close(); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	pkg, err := protocol.ParsePluginPackage(buf.Bytes())
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if _, err := validateDeclarative(pluginInput{Manifest: pkg.Manifest, ManifestRaw: pkg.ManifestRaw, Files: pkg.Files}); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	tmp := out + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if err := os.Rename(tmp, out); err != nil {
		_ = os.Remove(tmp)
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	abs, _ := pathx.Abs(out)
	if *asJSON {
		if err := writeJSON(e.out, "vivat.cli-plugin-pack@1", map[string]any{
			"id":      id,
			"version": input.Manifest.Metadata.Version,
			"path":    abs,
			"size":    buf.Len(),
			"files":   names,
		}); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}
	fmt.Fprintf(e.out, "packed %s (%d bytes, %d files) -> %s\n", id, buf.Len(), len(names), abs)
	return ExitOK
}

func pluginAdd(e *env, args []string) int {
	fs := newFlagSet("plugin add")
	asJSON := fs.Bool("json", false, "JSON output")
	overrideBundled := fs.Bool("override-bundled", false, "explicitly let this runtime plugin shadow a bundled plugin with the same id")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) == 0 {
		fmt.Fprintln(e.err, "usage: vivat plugin add <file.yingce-plugin|manifest.json|source-dir>")
		return ExitUsage
	}
	input, err := loadPluginSource(rest[0])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	adapters, err := validateDeclarative(input)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	id := strings.TrimSpace(input.Manifest.Metadata.ID)
	var bundledMatch *manifests.Manifest
	if bundled, berr := manifests.Bundled(); berr == nil {
		for i := range bundled {
			if bundled[i].ID == id {
				bundledMatch = &bundled[i]
				break
			}
		}
	}
	if bundledMatch != nil && !*overrideBundled {
		fmt.Fprintf(e.err, "plugin %q is already bundled (version %s); choose a different plugin id or pass --override-bundled to intentionally shadow it\n", id, bundledMatch.Version)
		return ExitError
	}
	// Provider ids share one global namespace. Refuse a provider id already
	// owned by another active plugin instead of letting protocolInfos silently
	// overwrite it.
	if active, aerr := manifests.List(); aerr == nil {
		for _, existing := range active {
			if existing.Error != "" || existing.ID == id {
				continue
			}
			existingAdapters, lerr := protocol.LoadInstalledProviders(existing.Data, nil)
			if lerr != nil {
				continue
			}
			for _, ea := range existingAdapters {
				epid := strings.TrimSpace(ea.Metadata().ID)
				if epid == "" {
					continue
				}
				for _, adapter := range adapters {
					if strings.TrimSpace(adapter.Metadata().ID) == epid {
						fmt.Fprintf(e.err, "provider id %q is already declared by plugin %q; choose a unique provider id\n", epid, existing.ID)
						return ExitError
					}
				}
			}
		}
	}
	dir := manifests.PluginsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	tmp, err := os.MkdirTemp(dir, "."+id+"-install-")
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	defer os.RemoveAll(tmp)
	for name, content := range input.Files {
		if content == nil {
			continue
		}
		dest := filepath.Join(tmp, filepath.FromSlash(name))
		rel, err := filepath.Rel(tmp, dest)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			fmt.Fprintf(e.err, "invalid plugin file path %q\n", name)
			return ExitError
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if err := os.WriteFile(dest, content, 0o644); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
	}
	if bundledMatch != nil {
		if err := os.WriteFile(filepath.Join(tmp, manifests.OverrideBundledMarker), []byte("1\n"), 0o600); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
	}
	if _, err := manifests.RemoveInstalled(id); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	target := filepath.Join(dir, id)
	if err := os.Rename(tmp, target); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	providers := make([]string, 0, len(adapters))
	for _, adapter := range adapters {
		providers = append(providers, adapter.Metadata().ID)
	}
	md := input.Manifest.Metadata
	if *asJSON {
		payload := map[string]any{
			"id":        md.ID,
			"name":      md.Name,
			"vendor":    md.Vendor,
			"version":   md.Version,
			"providers": providers,
			"path":      target,
		}
		if bundledMatch != nil {
			payload["overridesBundled"] = true
			payload["bundledVersion"] = bundledMatch.Version
		}
		if err := writeJSON(e.out, "vivat.cli-plugin-add@1", payload); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}
	fmt.Fprintf(e.out, "installed plugin %s (%s) -> %s\n", md.ID, md.Version, target)
	if bundledMatch != nil {
		fmt.Fprintf(e.out, "warning: overrides bundled plugin %s (%s); remove it with `vivat plugin remove %s` to restore the bundled version\n", md.ID, bundledMatch.Version, md.ID)
	}
	if len(providers) > 0 {
		fmt.Fprintf(e.out, "providers: %s\n", strings.Join(providers, ", "))
	}
	return ExitOK
}

func pluginRemove(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) == 0 {
		fmt.Fprintln(e.err, "usage: vivat plugin remove <id>")
		return ExitUsage
	}
	id := strings.TrimSpace(rest[0])
	removed, err := manifests.RemoveInstalled(id)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if removed == 0 {
		fmt.Fprintf(e.err, "plugin %q is not installed\n", id)
		return ExitError
	}
	if asJSON {
		if err := writeJSON(e.out, "vivat.cli-plugin-remove@1", map[string]any{
			"id":      id,
			"removed": removed,
		}); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed plugin %s\n", id)
	return ExitOK
}

func validPluginID(value string) bool {
	if len(value) == 0 || len(value) > 96 {
		return false
	}
	for index, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-' || char == '_' || char == '.' {
			if index == 0 && (char == '-' || char == '_' || char == '.') {
				return false
			}
			continue
		}
		return false
	}
	return true
}

func initProviderTemplate(id, name, capability string) map[string]any {
	scopes := []any{"admin.system-channel", "user.custom-channel", "canvas", "creation", "agent"}
	provider := map[string]any{
		"id":                      id,
		"label":                   name,
		"capabilities":            []any{capability},
		"scopes":                  scopes,
		"baseUrl":                 "https://api.example.com",
		"requiresPublicMediaUrls": false,
		"auth": map[string]any{
			"type":  "bearer",
			"field": "apiKey",
		},
		"parameters": []any{
			map[string]any{"name": "model", "type": "string", "required": true, "mapping": "model", "description": "上游模型 ID。"},
			map[string]any{"name": "prompt", "type": "string", "required": true, "mapping": "prompt", "description": "提示词或文本输入。"},
			map[string]any{"name": "providerOptions", "type": "object", "required": false, "mapping": "provider-specific fields", "description": "插件命名空间内的厂商扩展字段。"},
		},
	}
	switch capability {
	case "image":
		provider["create"] = map[string]any{
			"method":      "POST",
			"path":        "/v1/images/generations",
			"contentType": "application/json",
			"body": map[string]any{
				"model":  map[string]any{"$ref": "request.model"},
				"prompt": map[string]any{"$ref": "request.prompt"},
			},
		}
		provider["response"] = map[string]any{
			"status": "succeeded",
			"images": map[string]any{
				"$map": map[string]any{
					"from": map[string]any{"$ref": "response.data"},
					"as":   "item",
					"in": map[string]any{
						"url":      map[string]any{"$omitEmpty": map[string]any{"$ref": "item.url"}},
						"b64_json": map[string]any{"$omitEmpty": map[string]any{"$ref": "item.b64_json"}},
					},
				},
			},
			"errorPaths":   []any{"error.code"},
			"messagePaths": []any{"error.message"},
		}
	case "video":
		provider["create"] = map[string]any{
			"method":      "POST",
			"path":        "/v1/videos",
			"contentType": "application/json",
			"body": map[string]any{
				"model":  map[string]any{"$ref": "request.model"},
				"prompt": map[string]any{"$ref": "request.prompt"},
			},
		}
		provider["poll"] = map[string]any{"method": "GET", "path": "/v1/videos/{{taskId}}"}
		provider["response"] = map[string]any{
			"taskId":          map[string]any{"$coalesce": []any{map[string]any{"$ref": "response.id"}, map[string]any{"$ref": "response.task_id"}, map[string]any{"$ref": "taskId"}}},
			"status":          map[string]any{"$coalesce": []any{map[string]any{"$ref": "response.status"}, "pending"}},
			"videos":          map[string]any{"$coalesce": []any{map[string]any{"$ref": "response.video_url"}, map[string]any{"$ref": "response.output.video_url"}, map[string]any{"$ref": "response.data.video_url"}}},
			"errorPaths":      []any{"error.code"},
			"messagePaths":    []any{"error.message"},
			"resultEphemeral": true,
		}
	case "audio":
		provider["create"] = map[string]any{
			"method":      "POST",
			"path":        "/v1/audio/speech",
			"contentType": "application/json",
			"body": map[string]any{
				"model": map[string]any{"$ref": "request.model"},
				"input": map[string]any{"$ref": "request.prompt"},
			},
		}
		provider["response"] = map[string]any{
			"binaryPayload": true,
			"resultKind":    "audio",
			"status":        "succeeded",
			"errorPaths":    []any{"error.code"},
			"messagePaths":  []any{"error.message"},
		}
	default:
		provider["create"] = map[string]any{
			"method":      "POST",
			"path":        "/v1/chat/completions",
			"contentType": "application/json",
			"body": map[string]any{
				"model": map[string]any{"$ref": "request.model"},
				"messages": []any{
					map[string]any{
						"role":    "user",
						"content": map[string]any{"$ref": "request.prompt"},
					},
				},
			},
		}
		provider["response"] = map[string]any{
			"status":       "succeeded",
			"textPaths":    []any{"choices.0.message.content"},
			"errorPaths":   []any{"error.code"},
			"messagePaths": []any{"error.message"},
		}
	}
	return provider
}

func pluginInit(e *env, args []string) int {
	fs := newFlagSet("plugin init")
	dirFlag := fs.String("dir", "", "target source directory (default: ./<id>)")
	nameFlag := fs.String("name", "", "plugin display name")
	capFlag := fs.String("capability", "text", "provider capability: text|image|video|audio")
	force := fs.Bool("force", false, "overwrite an existing non-empty directory")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat plugin init <id> [--dir <dir>] [--name <name>] [--capability text|image|video|audio]")
		return ExitUsage
	}
	id := strings.TrimSpace(rest[0])
	if !validPluginID(id) {
		fmt.Fprintf(e.err, "invalid plugin id %q (lowercase letters, digits, - _ .; must start with a letter or digit)\n", id)
		return ExitError
	}
	capability := strings.ToLower(strings.TrimSpace(*capFlag))
	switch capability {
	case "text", "image", "video", "audio":
	default:
		fmt.Fprintf(e.err, "unsupported capability %q (use text|image|video|audio)\n", capability)
		return ExitError
	}
	name := strings.TrimSpace(*nameFlag)
	if name == "" {
		name = id
	}
	dir := strings.TrimSpace(*dirFlag)
	if dir == "" {
		dir = id
	}
	if entries, err := os.ReadDir(dir); err == nil {
		if len(entries) > 0 && !*force {
			fmt.Fprintf(e.err, "directory %s is not empty (use --force to overwrite)\n", dir)
			return ExitError
		}
	} else if !os.IsNotExist(err) {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	manifest := map[string]any{
		"apiVersion":    "yingce.plugin/v2",
		"id":            id,
		"name":          name,
		"version":       "0.1.0",
		"author":        "vivat plugin init",
		"description":   name + " protocol plugin.",
		"documentation": "# " + name + "\n\nGenerated by `vivat plugin init`. Edit `manifest.json`, then run `vivat plugin validate .` and `vivat plugin pack .`.",
		"permissions":   []any{"generation.run", "media.read"},
		"configuration": map[string]any{
			"fields": []any{
				map[string]any{"name": "apiKey", "type": "secret", "label": "API Key", "required": true},
			},
		},
		"contributes": map[string]any{
			"providers": []any{initProviderTemplate(id, name, capability)},
		},
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	raw = append(raw, '\n')
	var parsed protocol.Manifest
	if err := json.Unmarshal(raw, &parsed); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if _, err := validateDeclarative(pluginInput{Manifest: parsed, ManifestRaw: raw}); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	readme := fmt.Sprintf("# %s\n\n协议插件源码（由 `vivat plugin init` 生成）。\n\n## 流程\n\n1. 编辑 `manifest.json` 的 baseUrl、鉴权、请求与响应映射。\n2. `vivat plugin validate .`\n3. `vivat plugin pack . --out %s.yingce-plugin`\n4. `vivat plugin add %s.yingce-plugin`\n5. `vivat protocol show %s` / `vivat provider add <name> --protocol %s ...`\n", name, id, id, id, id)
	iface := fmt.Sprintf("# %s 接口\n\n- 插件 ID：`%s`\n- 能力：`%s`\n- 默认 Base URL：`https://api.example.com`\n- 鉴权：`bearer`（`Authorization: Bearer <apiKey>`）\n", name, id, capability)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0o644); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(readme), 0o644); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "interface.md"), []byte(iface), 0o644); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	abs, _ := pathx.Abs(dir)
	if *asJSON {
		if err := writeJSON(e.out, "vivat.cli-plugin-init@1", map[string]any{
			"id":         id,
			"name":       name,
			"capability": capability,
			"dir":        abs,
			"files":      []string{"manifest.json", "README.md", "docs/interface.md"},
		}); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}
	fmt.Fprintf(e.out, "created plugin source %s -> %s\n", id, abs)
	fmt.Fprintf(e.out, "next: vivat plugin validate %s && vivat plugin pack %s && vivat plugin add %s.yingce-plugin\n", dir, dir, id)
	return ExitOK
}
