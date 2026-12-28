package cli

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/vivat-ai/vivat/internal/ask"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/story"
)

// storyLeakAsk is the text-model call used by `vivat story leakscan`
// (overridable in tests).
var storyLeakAsk = defaultStoryLeakAsk

// storyScanCacheDir is where the CLI caches LLM scan reports (leakscan /
// personascan): $VIVAT_HOME/cache/story-scan.
func storyScanCacheDir() string {
	return filepath.Join(config.Home(), "cache", story.ScanCacheDirName)
}

// storyAskTemperature converts the --temperature flag to an ask.Options value:
// a negative value leaves the provider default (nil pointer), 0 and up are sent.
func storyAskTemperature(temperature float64) *float64 {
	if temperature < 0 {
		return nil
	}
	t := temperature
	return &t
}

func defaultStoryLeakAsk(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	res, err := ask.Run(ctx, cfg, ask.Options{
		Prompt: prompt, System: system, Provider: provider, Model: model,
		Temperature: storyAskTemperature(temperature),
	})
	if err != nil {
		return "", err
	}
	return res.Text, nil
}

func storyLeakscan(e *env, args []string) int {
	fs := newFlagSet("story leakscan")
	scene := fs.String("scene", "", "limit to one scene (scene id or beat id)")
	provider := fs.String("provider", "", "text provider (default: models.defaults.text)")
	model := fs.String("model", "", "text model id, <provider>://<model>")
	minConf := fs.Float64("min-confidence", 0.75, "drop findings below this confidence (0-1); default 0.75")
	temperature := fs.Float64("temperature", 0, "sampling temperature sent to the model (0 = as deterministic as the provider allows; -1 = provider default)")
	refresh := fs.Bool("refresh", false, "ignore the cached report for this content+parameters and call the model again")
	timeout := fs.Duration("timeout", 0, "overall timeout (default: none), e.g. 2m")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story leakscan <dir|script.xml> [--scene <id>] [--provider p --model m] [--min-confidence 0.75] [--temperature 0] [--refresh] [--timeout 2m] [--json]")
		return ExitUsage
	}
	if *minConf < 0 || *minConf > 1 {
		fmt.Fprintln(e.err, "--min-confidence must be between 0 and 1")
		return ExitUsage
	}
	file, _, rerr := story.ResolveSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-leakscan@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	ctx := context.Background()
	if *timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *timeout)
		defer cancel()
	}
	askFn := func(ctx context.Context, system, prompt string) (string, error) {
		return storyLeakAsk(ctx, system, prompt, *provider, *model, *temperature)
	}
	provID, modelID := ask.ResolveTextTarget(*provider, *model)
	report, err := story.LeakScan(ctx, doc, story.LeakScanOptions{
		Scene: *scene, MinConfidence: *minConf, Ask: askFn,
		Provider: provID, Model: modelID, Temperature: *temperature,
		CacheDir: storyScanCacheDir(), Refresh: *refresh,
	})
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-leakscan@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	errs, warns := report.IssueCounts()
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-leakscan@1", map[string]any{
			"ok": report.OK, "path": file, "name": report.Name, "revision": report.Revision,
			"scenes": report.Scenes, "units": report.Units, "findings": report.Findings,
			"issues": report.Issues, "errors": errs, "warnings": warns,
			"cached": report.Cached, "cacheKey": report.CacheKey,
		})
		if !report.OK {
			return ExitError
		}
		return ExitOK
	}
	cacheNote := ""
	if report.Cached {
		cacheNote = " · cached (--refresh to rescan)"
	}
	if report.OK {
		fmt.Fprintf(e.out, "OK %s · %d scene(s), %d unit(s) scanned · no possible leaks found%s\n", file, len(report.Scenes), report.Units, cacheNote)
		return ExitOK
	}
	fmt.Fprintf(e.out, "FAIL %s · %d possible leak(s) in %d scene(s), %d unit(s) scanned%s\n", file, len(report.Findings), len(report.Scenes), report.Units, cacheNote)
	for _, issue := range report.Issues {
		fmt.Fprintf(e.out, "  %s %s: %s\n", issue.Severity, issue.Code, issue.Message)
	}
	return ExitError
}
