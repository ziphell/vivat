package cli

import (
	"context"
	"fmt"

	"github.com/vivat-ai/vivat/internal/ask"
	"github.com/vivat-ai/vivat/internal/story"
)

// storyPlausibilityAsk is the text-model call used by
// `vivat story plausibilityscan` (overridable in tests).
var storyPlausibilityAsk = defaultStoryPlausibilityAsk

func defaultStoryPlausibilityAsk(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
	return defaultStoryLeakAsk(ctx, system, prompt, provider, model, temperature)
}

func storyPlausibilityscan(e *env, args []string) int {
	fs := newFlagSet("story plausibilityscan")
	scene := fs.String("scene", "", "limit to one scene (scene id or beat id)")
	provider := fs.String("provider", "", "text provider (default: models.defaults.text)")
	model := fs.String("model", "", "text model id, <provider>://<model>")
	minConf := fs.Float64("min-confidence", 0.7, "drop findings below this confidence (0-1)")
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
		fmt.Fprintln(e.err, "usage: vivat story plausibilityscan <dir|script.xml> [--scene <id>] [--provider p --model m] [--min-confidence 0.7] [--temperature 0] [--refresh] [--timeout 2m] [--json]")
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
			_ = writeJSON(e.out, "vivat.cli-story-plausibilityscan@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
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
		return storyPlausibilityAsk(ctx, system, prompt, *provider, *model, *temperature)
	}
	provID, modelID := ask.ResolveTextTarget(*provider, *model)
	report, err := story.PlausibilityScan(ctx, doc, story.PlausibilityScanOptions{
		Scene: *scene, MinConfidence: *minConf, Ask: askFn,
		Provider: provID, Model: modelID, Temperature: *temperature,
		CacheDir: storyScanCacheDir(), Refresh: *refresh,
	})
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-plausibilityscan@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	errs, warns := report.IssueCounts()
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-plausibilityscan@1", map[string]any{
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
		fmt.Fprintf(e.out, "OK %s · %d scene(s) scanned · no plausibility issues found%s\n", file, len(report.Scenes), cacheNote)
		return ExitOK
	}
	fmt.Fprintf(e.out, "FAIL %s · %d plausibility finding(s) in %d scene(s) scanned%s\n", file, len(report.Findings), len(report.Scenes), cacheNote)
	for _, issue := range report.Issues {
		fmt.Fprintf(e.out, "  %s %s: %s\n", issue.Severity, issue.Code, issue.Message)
	}
	return ExitError
}
