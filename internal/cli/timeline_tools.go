package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/timeline"
)

// timelineCheck validates a timeline source and reports issues.
func timelineCheck(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline check <dir|index.tlml.html> [--json]")
		return ExitUsage
	}
	report := timeline.CheckFile(rest[0])
	if asJSON {
		payload := map[string]any{}
		if data, err := json.Marshal(report); err == nil {
			_ = json.Unmarshal(data, &payload)
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-check@1", payload)
		if !report.OK {
			return ExitError
		}
		return ExitOK
	}
	state := "ok"
	if !report.OK {
		state = "issues found"
	}
	fmt.Fprintf(e.out, "%s: %s (%dx%d @%vfps, revision %d, %.2fs, %d tracks, %d clips, %d items, %d markers, %d masks)\n",
		state, report.Path, report.Width, report.Height, report.FPS, report.Revision, report.Duration,
		report.Tracks, report.Clips, report.Items, report.Markers, report.Masks)
	for _, issue := range report.Issues {
		fmt.Fprintf(e.out, "  %-7s %-18s %s\n", issue.Severity, issue.Code, issue.Message)
	}
	if !report.OK {
		return ExitError
	}
	return ExitOK
}

// timelineVocabulary lists the TLML vocabulary and op names.
func timelineVocabulary(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	vocab := timeline.Vocabulary()
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-vocabulary@1", vocab)
		return ExitOK
	}
	for _, key := range []string{"trackKinds", "transitions", "blendModes", "effectPresets", "keyframeEasings", "textPresets", "textAnimations", "clipMarkerColors", "duckingPresets", "ops", "notPortedOps"} {
		if items, ok := vocab[key].([]string); ok {
			fmt.Fprintf(e.out, "%s: %s\n", key, strings.Join(items, ", "))
		}
	}
	return ExitOK
}

// timelinePreview validates a timeline and places the browser runtime beside it.
func timelinePreview(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline preview <dir|index.tlml.html> [--json]")
		return ExitUsage
	}
	info, err := timeline.PreparePreview(rest[0])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-preview@1", map[string]any{
			"ok": true, "source": info.Source, "runtime": info.Runtime, "three": info.Three, "url": info.URL, "page": info.Page,
		})
		return ExitOK
	}
	fmt.Fprintln(e.out, "Timeline preview — open this in a browser:")
	fmt.Fprintf(e.out, "  %s\n", info.URL)
	fmt.Fprintf(e.out, "Runtime written: %s\n", info.Runtime)
	fmt.Fprintln(e.out, "Add #t=12.5 to open at that second. The page compiles the source and plays it with timeline-runtime.js.")
	return ExitOK
}
