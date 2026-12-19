package cli

import (
	"fmt"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/toolbox"
	"github.com/vivat-ai/vivat/internal/version"
)

func cmdStatus(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	home := config.Home()
	out := map[string]any{
		"format":     "vivat.cli-status@1",
		"version":    version.Version,
		"home":       home,
		"configPath": config.Path(),
	}
	cfg, cfgErr := config.Load()
	if cfgErr != nil {
		out["configError"] = cfgErr.Error()
	}
	providers, models := 0, 0
	if cfg != nil {
		providers = len(cfg.Providers)
		for _, p := range cfg.Providers {
			if len(p.Models) > 0 {
				models += len(p.Models)
			}
		}
	}
	out["providers"] = providers
	out["models"] = models
	if list, err := assets.NewStore(home).List(); err == nil {
		out["assets"] = len(list)
	} else {
		out["assets"] = 0
	}
	if list, err := jobs.NewStore(home).List(); err == nil {
		out["tasks"] = len(list)
	} else {
		out["tasks"] = 0
	}
	disabled := []string(nil)
	if cfg != nil {
		disabled = cfg.Tools.Disabled
	}
	mcpTools := 0
	if tools, err := toolbox.ResolveAvailable(platformPacks(cfg, "mcp"), disabled); err == nil {
		mcpTools = len(tools)
	}
	out["mcpTools"] = mcpTools
	out["browser"] = "not-installed"
	if asJSON {
		if err := writeJSON(e.out, "vivat.cli-status@1", out); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}
	fmt.Fprintf(e.out, "vivat %s\n", version.Version)
	fmt.Fprintf(e.out, "home:       %s\n", home)
	fmt.Fprintf(e.out, "config:     %s\n", config.Path())
	fmt.Fprintf(e.out, "providers:  %d configured, %d models\n", providers, models)
	fmt.Fprintf(e.out, "assets:     %v\n", out["assets"])
	fmt.Fprintf(e.out, "tasks:      %v\n", out["tasks"])
	fmt.Fprintf(e.out, "mcp tools:  %d (mcp pack)\n", mcpTools)
	if cfgErr != nil {
		fmt.Fprintf(e.out, "config err: %v\n", cfgErr)
		return ExitError
	}
	return ExitOK
}
