package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func platformPacks(cfg *config.Config, platform string) []string {
	if cfg != nil {
		if packs, ok := cfg.Tools.PlatformPacks[platform]; ok && len(packs) > 0 {
			return packs
		}
	}
	if packs, ok := toolbox.DefaultPlatformPacks[platform]; ok {
		return packs
	}
	return []string{"core"}
}

func splitCSVList(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

type toolRow struct {
	Name    string `json:"name"`
	Pack    string `json:"pack"`
	Title   string `json:"title,omitempty"`
	Source  string `json:"source"`
	Bytes   int    `json:"bytes"`
	Enabled bool   `json:"enabled"`
	Writes  bool   `json:"writesConfig,omitempty"`
}

func cmdTools(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat tools ls|size|packs [--platform mcp|cli|webui] [--json]")
		return ExitUsage
	}
	switch args[0] {
	case "ls", "list":
		fs := newFlagSet("tools ls")
		platform := fs.String("platform", "mcp", "platform (cli|mcp|webui)")
		asJSON := fs.Bool("json", false, "JSON output")
		if err := parseFlagSet(fs, args[1:]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		bound := surface.Active()
		packs := platformPacks(cfg, *platform)
		var enabled []toolbox.Tool
		enabledBytes := 0
		maxSchemaBytes := 0
		if bound != "" {
			res, rerr := surface.Resolve(cfg, bound, toolbox.DetectCapabilities())
			if rerr != nil {
				fmt.Fprintln(e.err, rerr)
				return ExitError
			}
			enabled = res.Tools
			enabledBytes = res.Bytes
			maxSchemaBytes = res.MaxSchemaBytes
			if s, ok := cfg.Surfaces[bound]; ok && len(s.Tools.Packs) > 0 {
				packs = s.Tools.Packs
			}
		} else {
			var rerr error
			enabled, rerr = toolbox.ResolveAvailable(packs, cfg.Tools.Disabled)
			if rerr != nil {
				fmt.Fprintln(e.err, rerr)
				return ExitError
			}
		}
		enabledSet := map[string]bool{}
		enabledBytesByName := map[string]int{}
		for _, t := range enabled {
			enabledSet[t.Name] = true
			enabledBytesByName[t.Name] = toolbox.SchemaBytes(t)
		}
		rows := make([]toolRow, 0, len(toolbox.Catalog()))
		for _, t := range toolbox.Catalog() {
			bytes := toolbox.SchemaBytes(t)
			if b, ok := enabledBytesByName[t.Name]; ok {
				bytes = b
			}
			row := toolRow{Name: t.Name, Pack: t.Pack, Title: t.Title, Source: toolSource(t), Bytes: bytes, Enabled: enabledSet[t.Name], Writes: t.WritesConfig}
			rows = append(rows, row)
			if bound == "" && row.Enabled {
				enabledBytes += row.Bytes
			}
		}
		if *asJSON {
			payload := map[string]any{
				"platform":     *platform,
				"packs":        packs,
				"count":        len(rows),
				"enabled":      len(enabled),
				"enabledBytes": enabledBytes,
				"tools":        rows,
			}
			if bound != "" {
				payload["surface"] = bound
				payload["maxSchemaBytes"] = maxSchemaBytes
			}
			_ = writeJSON(e.out, "vivat.cli-tools@1", payload)
			return ExitOK
		}
		if bound != "" {
			budget := ""
			if maxSchemaBytes > 0 {
				budget = fmt.Sprintf(", max %d", maxSchemaBytes)
			}
			fmt.Fprintf(e.out, "surface=%s packs=%s enabled=%d/%d (%d bytes of tool schema%s)\n\n", bound, strings.Join(packs, ","), len(enabled), len(rows), enabledBytes, budget)
		} else {
			fmt.Fprintf(e.out, "platform=%s packs=%s enabled=%d/%d (%d bytes of tool schema)\n\n", *platform, strings.Join(packs, ","), len(enabled), len(rows), enabledBytes)
		}
		for _, r := range rows {
			mark := " "
			if r.Enabled {
				mark = "x"
			}
			fmt.Fprintf(e.out, "[%s] %-18s pack=%-9s %5d B  %s\n", mark, r.Name, r.Pack, r.Bytes, r.Title)
		}
		return ExitOK
	case "size":
		fs := newFlagSet("tools size")
		asJSON := fs.Bool("json", false, "JSON output")
		if err := parseFlagSet(fs, args[1:]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		type packSize struct {
			Name  string   `json:"name"`
			Bytes int      `json:"bytes"`
			Tools []string `json:"tools"`
		}
		names := toolbox.PackNames()
		sizes := make([]packSize, 0, len(names))
		total := 0
		for _, name := range names {
			tools, err := toolbox.ResolveAvailable([]string{name}, nil)
			if err != nil {
				fmt.Fprintln(e.err, err)
				return ExitError
			}
			bytes := 0
			toolNames := make([]string, 0, len(tools))
			for _, t := range tools {
				bytes += toolbox.SchemaBytes(t)
				toolNames = append(toolNames, t.Name)
			}
			sort.Strings(toolNames)
			sizes = append(sizes, packSize{Name: name, Bytes: bytes, Tools: toolNames})
			if name == "all" {
				total = bytes
			}
		}
		bound := surface.Active()
		if bound != "" {
			cfg, err := config.Load()
			if err != nil {
				fmt.Fprintln(e.err, err)
				return ExitError
			}
			res, err := surface.Resolve(cfg, bound, toolbox.DetectCapabilities())
			if err != nil {
				fmt.Fprintln(e.err, err)
				return ExitError
			}
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-tools-size@1", map[string]any{
					"allBytes": total, "packs": sizes,
					"surface": bound, "surfaceBytes": res.Bytes, "maxSchemaBytes": res.MaxSchemaBytes,
				})
				return ExitOK
			}
			for _, ps := range sizes {
				fmt.Fprintf(e.out, "%-14s %5d B  %d tools\n", ps.Name, ps.Bytes, len(ps.Tools))
			}
			fmt.Fprintf(e.out, "surface %-14s %5d B  %d tools\n", bound, res.Bytes, len(res.Tools))
			return ExitOK
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-tools-size@1", map[string]any{"allBytes": total, "packs": sizes})
			return ExitOK
		}
		for _, ps := range sizes {
			fmt.Fprintf(e.out, "%-14s %5d B  %d tools\n", ps.Name, ps.Bytes, len(ps.Tools))
		}
		return ExitOK
	case "packs":
		_, asJSON := splitJSON(args[1:])
		names := toolbox.PackNames()
		type packRow struct {
			Name  string   `json:"name"`
			Tools []string `json:"tools"`
		}
		rows := make([]packRow, 0, len(names))
		for _, name := range names {
			tools, _ := toolbox.ResolveAvailable([]string{name}, nil)
			toolNames := make([]string, 0, len(tools))
			for _, t := range tools {
				toolNames = append(toolNames, t.Name)
			}
			rows = append(rows, packRow{Name: name, Tools: toolNames})
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-tools-packs@1", map[string]any{"packs": rows, "defaults": toolbox.DefaultPlatformPacks})
			return ExitOK
		}
		for _, r := range rows {
			fmt.Fprintf(e.out, "%-14s %s\n", r.Name, strings.Join(r.Tools, ", "))
		}
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown tools subcommand %q\n", args[0])
		return ExitUsage
	}
}
