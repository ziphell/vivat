package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/mcp"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func cmdMCP(e *env, args []string) int {
	fs := newFlagSet("mcp")
	var packs, toolsets, tools, installAgents stringList
	fs.Var(&packs, "pack", "pack name(s) to expose (repeatable or comma-separated)")
	fs.Var(&toolsets, "toolsets", "alias of --pack")
	fs.Var(&tools, "tools", "explicit tool names to expose (intersect)")
	fs.Var(&installAgents, "install", "write MCP client config: claude|cursor|codex")
	printConfig := fs.String("print-config", "", "print MCP client config: claude|codex|cursor|json")
	listTools := fs.Bool("list-tools", false, "print the exposed tool names and exit")
	listSchemas := fs.Bool("dump-tools", false, "print the full tools/list JSON and exit")
	asJSON := fs.Bool("json", false, "JSON output (install/list-tools)")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	selected := splitCSVList(append(append([]string{}, packs...), toolsets...))
	bound := surface.Active()
	var resolved []toolbox.Tool
	if bound != "" {
		res, serr := surface.Resolve(cfg, bound, toolbox.DetectCapabilities())
		if serr != nil {
			fmt.Fprintln(e.err, serr)
			return ExitError
		}
		resolved = res.Tools
		if len(selected) > 0 {
			// Explicit --pack/--toolsets can only narrow the bound surface.
			narrow, nerr := toolbox.Resolve(selected, nil)
			if nerr != nil {
				fmt.Fprintln(e.err, nerr)
				return ExitError
			}
			wanted := map[string]bool{}
			for _, t := range narrow {
				wanted[t.Name] = true
			}
			filtered := resolved[:0]
			for _, t := range resolved {
				if wanted[t.Name] {
					filtered = append(filtered, t)
				}
			}
			resolved = filtered
		}
	} else {
		if len(selected) == 0 {
			selected = platformPacks(cfg, "mcp")
		}
		var rerr error
		resolved, rerr = toolbox.ResolveAvailable(selected, cfg.Tools.Disabled)
		if rerr != nil {
			fmt.Fprintln(e.err, rerr)
			return ExitError
		}
	}
	if explicit := splitCSVList(tools); len(explicit) > 0 {
		wanted := map[string]bool{}
		for _, name := range explicit {
			wanted[name] = true
		}
		filtered := resolved[:0]
		for _, t := range resolved {
			if wanted[t.Name] {
				filtered = append(filtered, t)
			}
		}
		resolved = filtered
	}
	if len(installAgents) > 0 {
		return installMCPConfig(e, splitCSVList(installAgents), selected, bound, surface.ConfigWritesAllowed(cfg), *asJSON)
	}
	if *printConfig != "" {
		return printMCPConfig(e, *printConfig, selected, bound)
	}
	if *listTools {
		for _, t := range resolved {
			fmt.Fprintln(e.out, t.Name)
		}
		return ExitOK
	}
	if *listSchemas {
		payload := map[string]any{
			"packs": selected,
			"count": len(resolved),
			"tools": resolved,
		}
		if bound != "" {
			payload["surface"] = bound
		}
		if err := writeJSON(e.out, "vivat.cli-mcp-tools@1", payload); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}
	if len(resolved) == 0 {
		if bound != "" {
			fmt.Fprintf(e.err, "surface %q exposes no available tools (see `vivat surface resolve %s`)\n", bound, bound)
		} else {
			fmt.Fprintln(e.err, "no tools enabled for this pack selection (see `vivat tools ls`)")
		}
		return ExitError
	}
	server := mcp.NewServer(resolved)
	defer render.CloseShared()
	server.Surface = bound
	server.In = os.Stdin
	server.Out = os.Stdout
	if err := server.Serve(context.Background()); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	return ExitOK
}

func mcpClientArgs(selected []string, surfaceName string) []string {
	args := []string{"mcp"}
	if surfaceName != "" {
		return append(args, "--surface", surfaceName)
	}
	defaults := toolbox.DefaultPlatformPacks["mcp"]
	if strings.Join(selected, ",") != strings.Join(defaults, ",") && len(selected) > 0 {
		args = append(args, "--pack", strings.Join(selected, ","))
	}
	return args
}

func mcpExeArgs(selected []string, surfaceName string) (string, []string) {
	exe, err := os.Executable()
	if err != nil {
		exe = "vivat"
	}
	if resolved, err := pathx.Abs(exe); err == nil {
		exe = resolved
	}
	return exe, mcpClientArgs(selected, surfaceName)
}

func printMCPConfig(e *env, agent string, selected []string, surfaceName string) int {
	exe, args := mcpExeArgs(selected, surfaceName)
	switch strings.ToLower(strings.TrimSpace(agent)) {
	case "claude", "claude-code", "cursor", "json":
		entry := map[string]any{
			"mcpServers": map[string]any{
				"vivat": map[string]any{
					"command": exe,
					"args":    args,
				},
			},
		}
		if err := writeJSON(e.out, "vivat.cli-mcp-config@1", entry); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	case "codex":
		fmt.Fprintf(e.out, "[mcp_servers.vivat]\ncommand = %q\nargs = [", exe)
		for i, a := range args {
			if i > 0 {
				fmt.Fprint(e.out, ", ")
			}
			fmt.Fprintf(e.out, "%q", a)
		}
		fmt.Fprintln(e.out, "]")
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown agent %q (claude|codex|cursor|json)\n", agent)
		return ExitUsage
	}
}

func installMCPConfig(e *env, agents []string, selected []string, surfaceName string, allowConfig bool, asJSON bool) int {
	exe, args := mcpExeArgs(selected, surfaceName)
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	type installed struct {
		Agent string `json:"agent"`
		Path  string `json:"path"`
	}
	var out []installed
	for _, agent := range agents {
		var path string
		var werr error
		switch strings.ToLower(strings.TrimSpace(agent)) {
		case "claude", "claude-code":
			path = filepath.Join(home, ".claude.json")
			werr = upsertJSONMCP(path, exe, args)
		case "cursor":
			path = filepath.Join(home, ".cursor", "mcp.json")
			werr = upsertJSONMCP(path, exe, args)
		case "codex":
			path = filepath.Join(home, ".codex", "config.toml")
			werr = upsertCodexTOML(path, exe, args)
		default:
			fmt.Fprintf(e.err, "unknown agent %q (claude|cursor|codex)\n", agent)
			return ExitUsage
		}
		if werr != nil {
			fmt.Fprintf(e.err, "install %s: %v\n", agent, werr)
			return ExitError
		}
		out = append(out, installed{Agent: agent, Path: path})
	}
	if asJSON {
		payload := map[string]any{"installed": out, "allowConfig": allowConfig}
		if surfaceName != "" {
			payload["surface"] = surfaceName
		}
		if allowConfig {
			payload["note"] = "tools.allowConfig is true: agents may add/remove providers via vivat_config"
		}
		if err := writeJSON(e.out, "vivat.cli-mcp-install@1", payload); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}
	for _, item := range out {
		fmt.Fprintf(e.out, "installed vivat MCP server for %s -> %s\n", item.Agent, item.Path)
	}
	return ExitOK
}

func upsertJSONMCP(path, exe string, args []string) error {
	root := map[string]any{}
	if data, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &root); err != nil {
			return fmt.Errorf("existing %s is not a JSON object: %w", path, err)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	servers["vivat"] = map[string]any{"command": exe, "args": args}
	root["mcpServers"] = servers
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func upsertCodexTOML(path, exe string, args []string) error {
	block := "[mcp_servers.vivat]\ncommand = " + strconv.Quote(exe) + "\nargs = ["
	for i, a := range args {
		if i > 0 {
			block += ", "
		}
		block += strconv.Quote(a)
	}
	block += "]\n"
	existing := ""
	if data, err := os.ReadFile(path); err == nil {
		existing = string(data)
	} else if !os.IsNotExist(err) {
		return err
	}
	lines := strings.Split(existing, "\n")
	out := make([]string, 0, len(lines)+4)
	replaced := false
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "[mcp_servers.vivat]" {
			j := i + 1
			for j < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[j]), "[") {
				j++
			}
			out = append(out, strings.TrimSuffix(block, "\n"))
			i = j - 1
			replaced = true
			continue
		}
		out = append(out, lines[i])
	}
	if !replaced {
		if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
			out = append(out, "")
		}
		out = append(out, strings.TrimSuffix(block, "\n"))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	text := strings.Join(out, "\n")
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return os.WriteFile(path, []byte(text), 0o644)
}
