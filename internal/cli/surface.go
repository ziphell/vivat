package cli

import (
	"flag"
	"fmt"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

// surfaceView is the serializable form of one surface definition.
type surfaceView struct {
	Name        string               `json:"name"`
	Description string               `json:"description,omitempty"`
	Tools       config.SurfaceTools  `json:"tools"`
	Models      config.SurfaceModels `json:"models"`
	Policy      config.SurfacePolicy `json:"policy"`
}

type surfaceResolvedTool struct {
	Name         string `json:"name"`
	Pack         string `json:"pack"`
	Title        string `json:"title,omitempty"`
	Source       string `json:"source"`
	Bytes        int    `json:"bytes"`
	WritesConfig bool   `json:"writesConfig,omitempty"`
}

func surfaceViewOf(name string, s config.Surface) surfaceView {
	return surfaceView{Name: name, Description: s.Description, Tools: s.Tools, Models: s.Models, Policy: s.Policy}
}

func toolSource(t toolbox.Tool) string {
	if strings.TrimSpace(t.Source) != "" {
		return t.Source
	}
	return "builtin"
}

func cmdSurface(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat surface list|show|resolve|set|rm [--json]")
		return ExitUsage
	}
	switch args[0] {
	case "list", "ls":
		return surfaceList(e, args[1:])
	case "show":
		return surfaceShow(e, args[1:])
	case "resolve":
		return surfaceResolve(e, args[1:])
	case "set":
		return surfaceSet(e, args[1:])
	case "rm", "remove", "delete":
		return surfaceRemove(e, args[1:])
	default:
		fmt.Fprintf(e.err, "unknown surface subcommand %q\n", args[0])
		return ExitUsage
	}
}

func unknownSurface(e *env, name string) int {
	fmt.Fprintf(e.err, "unknown surface %q (see `vivat surface list`)\n", name)
	return ExitUsage
}

func surfaceList(e *env, args []string) int {
	fs := newFlagSet("surface list")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	names := make([]string, 0, len(cfg.Surfaces))
	for name := range cfg.Surfaces {
		names = append(names, name)
	}
	sort.Strings(names)
	views := make([]surfaceView, 0, len(names))
	for _, name := range names {
		views = append(views, surfaceViewOf(name, cfg.Surfaces[name]))
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-surface@1", map[string]any{"count": len(views), "surfaces": views})
		return ExitOK
	}
	if len(views) == 0 {
		fmt.Fprintln(e.out, "no surfaces (create one with `vivat surface set <name> --packs <pack> ...`)")
		return ExitOK
	}
	for _, v := range views {
		line := v.Name
		if v.Description != "" {
			line += "  " + v.Description
		}
		fmt.Fprintln(e.out, line)
	}
	return ExitOK
}

func surfaceShow(e *env, args []string) int {
	fs := newFlagSet("surface show")
	asJSON := fs.Bool("json", false, "JSON output")
	positional, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(positional) < 1 {
		fmt.Fprintln(e.err, "usage: vivat surface show <name> [--json]")
		return ExitUsage
	}
	name := positional[0]
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	s, ok := cfg.Surfaces[name]
	if !ok {
		return unknownSurface(e, name)
	}
	view := surfaceViewOf(name, s)
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-surface@1", map[string]any{"surface": view})
		return ExitOK
	}
	fmt.Fprintf(e.out, "name: %s\n", view.Name)
	if view.Description != "" {
		fmt.Fprintf(e.out, "description: %s\n", view.Description)
	}
	if len(view.Tools.Packs) > 0 {
		fmt.Fprintf(e.out, "packs: %s\n", strings.Join(view.Tools.Packs, ", "))
	}
	if len(view.Tools.Include) > 0 {
		fmt.Fprintf(e.out, "include: %s\n", strings.Join(view.Tools.Include, ", "))
	}
	if len(view.Tools.Exclude) > 0 {
		fmt.Fprintf(e.out, "exclude: %s\n", strings.Join(view.Tools.Exclude, ", "))
	}
	if len(view.Models.Providers) > 0 {
		fmt.Fprintf(e.out, "providers: %s\n", strings.Join(view.Models.Providers, ", "))
	}
	if len(view.Models.Allow) > 0 {
		fmt.Fprintf(e.out, "models: %s\n", strings.Join(view.Models.Allow, ", "))
	}
	if len(view.Models.Defaults) > 0 {
		keys := make([]string, 0, len(view.Models.Defaults))
		for k := range view.Models.Defaults {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+"="+view.Models.Defaults[k])
		}
		fmt.Fprintf(e.out, "defaults: %s\n", strings.Join(parts, ", "))
	}
	if view.Policy.AllowConfig != nil {
		fmt.Fprintf(e.out, "allowConfig: %t\n", *view.Policy.AllowConfig)
	}
	if view.Policy.MaxSchemaBytes > 0 {
		fmt.Fprintf(e.out, "maxSchemaBytes: %d\n", view.Policy.MaxSchemaBytes)
	}
	return ExitOK
}

func surfaceResolve(e *env, args []string) int {
	fs := newFlagSet("surface resolve")
	asJSON := fs.Bool("json", false, "JSON output")
	positional, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(positional) < 1 {
		fmt.Fprintln(e.err, "usage: vivat surface resolve <name> [--json]")
		return ExitUsage
	}
	name := positional[0]
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	res, err := surface.Resolve(cfg, name, toolbox.DetectCapabilities())
	if err != nil {
		fmt.Fprintln(e.err, err)
		if surface.IsUnknownSurface(err) {
			return ExitUsage
		}
		return ExitError
	}
	rows := make([]surfaceResolvedTool, 0, len(res.Tools))
	for _, t := range res.Tools {
		rows = append(rows, surfaceResolvedTool{
			Name:         t.Name,
			Pack:         t.Pack,
			Title:        t.Title,
			Source:       toolSource(t),
			Bytes:        toolbox.SchemaBytes(t),
			WritesConfig: t.WritesConfig,
		})
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-surface-resolve@1", map[string]any{
			"name":           res.Name,
			"description":    res.Description,
			"tools":          rows,
			"count":          len(rows),
			"bytes":          res.Bytes,
			"maxSchemaBytes": res.MaxSchemaBytes,
			"models": map[string]any{
				"providers": res.Models.Providers,
				"allow":     res.Models.Allow,
				"defaults":  res.Models.Defaults,
			},
			"policy": map[string]any{"allowConfig": res.AllowConfig},
		})
		return ExitOK
	}
	budget := ""
	if res.MaxSchemaBytes > 0 {
		budget = fmt.Sprintf(" (max %d)", res.MaxSchemaBytes)
	}
	fmt.Fprintf(e.out, "surface %s: %d tools, %d bytes of tool schema%s\n", res.Name, len(rows), res.Bytes, budget)
	for _, r := range rows {
		fmt.Fprintf(e.out, "  %-18s pack=%-9s %5d B  %s\n", r.Name, r.Pack, r.Bytes, r.Title)
	}
	if len(res.Models.Providers) > 0 {
		fmt.Fprintf(e.out, "providers: %s\n", strings.Join(res.Models.Providers, ", "))
	} else {
		fmt.Fprintln(e.out, "providers: all configured")
	}
	if len(res.Models.Allow) > 0 {
		fmt.Fprintf(e.out, "models: %s\n", strings.Join(res.Models.Allow, ", "))
	}
	if len(res.Models.Defaults) > 0 {
		keys := make([]string, 0, len(res.Models.Defaults))
		for k := range res.Models.Defaults {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+"="+res.Models.Defaults[k])
		}
		fmt.Fprintf(e.out, "defaults: %s\n", strings.Join(parts, ", "))
	}
	fmt.Fprintf(e.out, "allowConfig: %t\n", res.AllowConfig)
	return ExitOK
}

func surfaceSet(e *env, args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(e.err, "usage: vivat surface set <name> [flags]")
		return ExitUsage
	}
	name := args[0]
	fs := newFlagSet("surface set")
	description := fs.String("description", "", "one-line description")
	var packs, include, exclude, providers, models, defaults stringList
	fs.Var(&packs, "packs", "pack names or tool names (comma-separated or repeatable)")
	fs.Var(&include, "include", "extra tool names (comma-separated or repeatable)")
	fs.Var(&exclude, "exclude", "tool names subtracted last (comma-separated or repeatable)")
	fs.Var(&providers, "providers", "allowed provider instance ids (comma-separated or repeatable)")
	fs.Var(&models, "models", "allowed model patterns (comma-separated or repeatable; globs)")
	fs.Var(&defaults, "default", "capability=target per-capability default (repeatable; replaces all defaults)")
	allowConfig := fs.String("allow-config", "", "true|false (unset inherits the global tools.allowConfig)")
	maxSchema := fs.Int("max-schema-bytes", 0, "tool schema byte budget (0 = no budget)")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args[1:]); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(e.err, "unexpected argument %q\n", fs.Arg(0))
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	s := cfg.Surfaces[name] // zero value when creating
	visited := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	if visited["description"] {
		s.Description = strings.TrimSpace(*description)
	}
	if visited["packs"] {
		s.Tools.Packs = splitCSVList(packs)
	}
	if visited["include"] {
		s.Tools.Include = splitCSVList(include)
	}
	if visited["exclude"] {
		s.Tools.Exclude = splitCSVList(exclude)
	}
	if visited["providers"] {
		s.Models.Providers = splitCSVList(providers)
	}
	if visited["models"] {
		s.Models.Allow = splitCSVList(models)
	}
	if visited["default"] {
		d := map[string]string{}
		for _, item := range defaults {
			k, v, ok := strings.Cut(item, "=")
			k, v = strings.TrimSpace(k), strings.TrimSpace(v)
			if !ok || k == "" || v == "" {
				fmt.Fprintf(e.err, "invalid --default %q (want capability=target)\n", item)
				return ExitUsage
			}
			d[k] = v
		}
		s.Models.Defaults = d
	}
	if visited["allow-config"] {
		switch strings.ToLower(strings.TrimSpace(*allowConfig)) {
		case "true", "1", "yes":
			v := true
			s.Policy.AllowConfig = &v
		case "false", "0", "no":
			v := false
			s.Policy.AllowConfig = &v
		default:
			fmt.Fprintf(e.err, "invalid --allow-config %q (want true or false)\n", *allowConfig)
			return ExitUsage
		}
	}
	if visited["max-schema-bytes"] {
		s.Policy.MaxSchemaBytes = *maxSchema
	}
	if err := surface.Validate(name, s, cfg); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if cfg.Surfaces == nil {
		cfg.Surfaces = map[string]config.Surface{}
	}
	cfg.Surfaces[name] = s
	if err := config.Save(cfg); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-surface@1", map[string]any{"ok": true, "name": name, "surface": surfaceViewOf(name, s)})
		return ExitOK
	}
	fmt.Fprintf(e.out, "surface %s saved\n", name)
	return ExitOK
}

func surfaceRemove(e *env, args []string) int {
	fs := newFlagSet("surface rm")
	asJSON := fs.Bool("json", false, "JSON output")
	positional, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(positional) < 1 {
		fmt.Fprintln(e.err, "usage: vivat surface rm <name> [--json]")
		return ExitUsage
	}
	name := positional[0]
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if _, ok := cfg.Surfaces[name]; !ok {
		return unknownSurface(e, name)
	}
	delete(cfg.Surfaces, name)
	if err := config.Save(cfg); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-surface@1", map[string]any{"ok": true, "name": name, "removed": true})
		return ExitOK
	}
	fmt.Fprintf(e.out, "surface %s removed\n", name)
	return ExitOK
}
