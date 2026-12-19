package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/mcp"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func cmdMCP(e *env, args []string) int {
	fs := newFlagSet("mcp")
	var packs, toolsets, tools stringList
	fs.Var(&packs, "pack", "pack name(s) to expose (repeatable or comma-separated)")
	fs.Var(&toolsets, "toolsets", "alias of --pack")
	fs.Var(&tools, "tools", "explicit tool names to expose (intersect)")
	printConfig := fs.String("print-config", "", "print MCP client config: claude|codex|cursor|json")
	listTools := fs.Bool("list-tools", false, "print the exposed tool names and exit")
	listSchemas := fs.Bool("dump-tools", false, "print the full tools/list JSON and exit")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	selected := splitCSVList(append(append([]string{}, packs...), toolsets...))
	if len(selected) == 0 {
		selected = platformPacks(cfg, "mcp")
	}
	resolved, err := toolbox.Resolve(selected, cfg.Tools.Disabled)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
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
	if *printConfig != "" {
		return printMCPConfig(e, *printConfig, selected)
	}
	if *listTools {
		for _, t := range resolved {
			fmt.Fprintln(e.out, t.Name)
		}
		return ExitOK
	}
	if *listSchemas {
		if err := writeJSON(e.out, "vivat.cli-mcp-tools@1", map[string]any{
			"packs": selected,
			"count": len(resolved),
			"tools": resolved,
		}); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}
	if len(resolved) == 0 {
		fmt.Fprintln(e.err, "no tools enabled for this pack selection (see `vivat tools ls`)")
		return ExitError
	}
	server := mcp.NewServer(resolved)
	server.In = os.Stdin
	server.Out = os.Stdout
	if err := server.Serve(context.Background()); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	return ExitOK
}

func mcpClientArgs(selected []string) []string {
	args := []string{"mcp"}
	defaults := toolbox.DefaultPlatformPacks["mcp"]
	if strings.Join(selected, ",") != strings.Join(defaults, ",") && len(selected) > 0 {
		args = append(args, "--pack", strings.Join(selected, ","))
	}
	return args
}

func printMCPConfig(e *env, agent string, selected []string) int {
	exe, err := os.Executable()
	if err != nil {
		exe = "vivat"
	}
	if resolved, err := filepath.Abs(exe); err == nil {
		exe = resolved
	}
	args := mcpClientArgs(selected)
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
