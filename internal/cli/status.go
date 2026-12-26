package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/vivat-ai/vivat/internal/asr"
	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/browser"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/llmthread"
	"github.com/vivat-ai/vivat/internal/matting"
	"github.com/vivat-ai/vivat/internal/ocr"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/toolbox"
	"github.com/vivat-ai/vivat/internal/version"
	"github.com/vivat-ai/vivat/internal/vindex"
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
	bound := surface.Active()
	effective := cfg
	if cfg != nil && bound != "" {
		if view, verr := surface.NarrowConfig(cfg, bound); verr == nil {
			effective = view
		}
	}
	providers, models := 0, 0
	if effective != nil {
		providers = len(effective.Providers)
		for _, p := range effective.Providers {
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
	// Resources: reusable inputs/environments/intermediates (projects, local
	// models, scratch, caches) — never Library assets.
	resources := map[string]any{}
	projectsN, timelinesN := 0, 0
	if list, _, perr := project.ListProjects(); perr == nil {
		projectsN = len(list)
		for _, p := range list {
			timelinesN += len(p.Timelines)
		}
	}
	asrModels, embedModels, cutoutModels, ocrModels := 0, 0, 0, 0
	for _, m := range asr.Status(home) {
		if m.Installed {
			asrModels++
		}
	}
	for _, m := range embed.Status(home) {
		if m.Installed {
			embedModels++
		}
	}
	for _, m := range matting.Status(home) {
		if m.Installed {
			cutoutModels++
		}
	}
	for _, m := range ocr.Status(home) {
		if m.Installed {
			ocrModels++
		}
	}
	tmpRoot := vivatTmpRoot()
	scratchRuns := 0
	if entries, rerr := os.ReadDir(tmpRoot); rerr == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				scratchRuns++
			}
		}
	}
	preparedDir := llmthread.PreparedDir()
	resources["projects"] = projectsN
	resources["timelines"] = timelinesN
	resources["localModels"] = map[string]any{"asr": asrModels, "embed": embedModels, "cutout": cutoutModels, "ocr": ocrModels}
	resources["scratch"] = map[string]any{"dir": tmpRoot, "runs": scratchRuns, "bytes": dirSize(tmpRoot)}
	indexInfo, _ := vindex.Inspect(home)
	resources["caches"] = map[string]any{
		"preparedEntries": countEntries(preparedDir, ".json"),
		"preparedBytes":   dirSize(preparedDir),
		"vectorsBytes":    dirSize(filepath.Join(home, "vectors")),
		"index": map[string]any{
			"exists": indexInfo.Exists, "records": indexInfo.Records,
			"pending": indexInfo.Pending, "orphaned": indexInfo.Orphaned,
		},
	}
	out["resources"] = resources
	disabled := []string(nil)
	if cfg != nil {
		disabled = cfg.Tools.Disabled
	}
	mcpTools := 0
	if bound != "" && cfg != nil {
		if res, rerr := surface.Resolve(cfg, bound, toolbox.DetectCapabilities()); rerr == nil {
			mcpTools = len(res.Tools)
		}
		out["surface"] = bound
	} else if tools, err := toolbox.ResolveAvailable(platformPacks(cfg, "mcp"), disabled); err == nil {
		mcpTools = len(tools)
	}
	out["mcpTools"] = mcpTools
	browserInfo := browser.Resolve()
	if browserInfo.Found {
		out["browser"] = browserInfo.Path
		out["browserSource"] = browserInfo.Source
		if browserInfo.Version != "" {
			out["browserVersion"] = browserInfo.Version
		}
	} else {
		out["browser"] = "not-installed"
	}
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
	if bound != "" {
		fmt.Fprintf(e.out, "surface:    %s (bound)\n", bound)
	}
	fmt.Fprintf(e.out, "providers:  %d configured, %d models\n", providers, models)
	fmt.Fprintf(e.out, "assets:     %v\n", out["assets"])
	fmt.Fprintf(e.out, "tasks:      %v\n", out["tasks"])
	resView, _ := out["resources"].(map[string]any)
	lm, _ := resView["localModels"].(map[string]any)
	scr, _ := resView["scratch"].(map[string]any)
	indexDetail := ""
	if caches, ok := resView["caches"].(map[string]any); ok {
		if idx, ok := caches["index"].(map[string]any); ok {
			if exists, _ := idx["exists"].(bool); exists {
				indexDetail = fmt.Sprintf(" · index %v records", idx["records"])
				if p, _ := idx["pending"].(int); p > 0 {
					indexDetail += fmt.Sprintf(" (pending %d)", p)
				}
			}
		}
	}
	fmt.Fprintf(e.out, "resources:  %v project(s), %v timeline(s) · local models asr=%v embed=%v cutout=%v ocr=%v · scratch %v run(s)%s\n",
		resView["projects"], resView["timelines"], lm["asr"], lm["embed"], lm["cutout"], lm["ocr"], scr["runs"], indexDetail)
	fmt.Fprintf(e.out, "mcp tools:  %d (mcp pack)\n", mcpTools)
	if browserInfo.Found {
		browserLine := browserInfo.Path
		if browserInfo.Source != "" {
			browserLine += " (" + string(browserInfo.Source) + ")"
		}
		fmt.Fprintf(e.out, "browser:    %s\n", browserLine)
	} else {
		fmt.Fprintln(e.out, "browser:    not-installed")
	}
	if cfgErr != nil {
		fmt.Fprintf(e.out, "config err: %v\n", cfgErr)
		return ExitError
	}
	return ExitOK
}
