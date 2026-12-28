package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// timelineCheck validates a timeline source and reports issues.
func timelineCheck(e *env, args []string) int {
	fs := newFlagSet("timeline check")
	asJSON := fs.Bool("json", false, "JSON output")
	renderFlag := fs.Bool("render", false, "draw sample frames twice and check determinism")
	from := fs.Float64("from", 0, "render check range start in seconds")
	to := fs.Float64("to", 0, "render check range end in seconds (0 = timeline end)")
	every := fs.Float64("every", 0, "render check sampling interval in seconds (0 = uniform --samples in range)")
	atCSV := fs.String("at", "", "comma-separated render check sample times in seconds (e.g. 0.5,3,5.5)")
	samples := fs.Int("samples", timeline.DefaultRenderCheckSamples, "uniform frames to sample when --every/--at are not given")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline check <dir|index.tlml.html> [--render [--from S] [--to S] [--every S] [--at t1,t2,...] [--samples N]] [--json]")
		return ExitUsage
	}
	checkUsage := func(msg string) int {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-check@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitUsage
	}
	if *from < 0 || *to < 0 {
		return checkUsage("--from/--to must be >= 0 seconds")
	}
	if *every < 0 {
		return checkUsage("--every must be >= 0 seconds")
	}
	if *samples < 1 || *samples > timeline.MaxRenderCheckFrames {
		return checkUsage(fmt.Sprintf("--samples must be between 1 and %d", timeline.MaxRenderCheckFrames))
	}
	atTimes, atErr := parseTimeList(*atCSV)
	if atErr != nil {
		return checkUsage(atErr.Error())
	}
	if len(atTimes) > 0 && *every > 0 {
		return checkUsage("--at and --every are mutually exclusive")
	}
	if len(atTimes) > 0 && (*from > 0 || *to > 0) {
		return checkUsage("--at and --from/--to are mutually exclusive")
	}
	if *to > 0 && *to <= *from {
		return checkUsage("check range needs 0 <= --from < --to (seconds)")
	}
	renderOpts := timeline.RenderCheckOptions{Start: *from, End: *to, Every: *every, At: atTimes, Samples: *samples}
	report := timeline.CheckFile(rest[0])
	if *renderFlag {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		// Prefer the warm render daemon; fall back to an in-process browser.
		checked, handled, herr := renderhost.TryRenderCheckWithOptions(ctx, rest[0], renderOpts)
		var issues []timeline.CheckIssue
		var info *timeline.CheckRenderInfo
		var rerr error
		if handled {
			if herr != nil {
				rerr = herr
			} else if checked != nil {
				issues = checked.Issues
				info = checked.Info
			}
		} else {
			host, openErr := render.New()
			if openErr != nil {
				herr = openErr
			} else {
				defer host.Close()
				issues, info, rerr = timeline.RunRenderCheckWithOptions(ctx, host, rest[0], renderOpts)
			}
		}
		cancel()
		if !handled && herr != nil {
			report.Issues = append(report.Issues, timeline.CheckIssue{Severity: "error", Code: "no-renderer", Message: herr.Error()})
			report.OK = false
		} else if rerr != nil {
			report.Issues = append(report.Issues, timeline.CheckIssue{Severity: "error", Code: "render-failed", Message: rerr.Error()})
			report.OK = false
		} else {
			report.Issues = append(report.Issues, issues...)
			report.Render = info
			for _, issue := range issues {
				if issue.Severity == "error" {
					report.OK = false
				}
			}
			if info != nil && !info.Deterministic {
				report.OK = false
			}
		}
	}
	if *asJSON {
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
	if report.Render != nil {
		fmt.Fprintf(e.out, "render: %d frame(s) sampled, deterministic=%v (times:", len(report.Render.Frames), report.Render.Deterministic)
		for _, t := range report.Render.Times {
			fmt.Fprintf(e.out, " %ss", trimFloatCLI(t))
		}
		fmt.Fprintln(e.out, ")")
	}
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
	if catalog, ok := vocab["commandCatalog"].([]map[string]any); ok {
		fmt.Fprintf(e.out, "commandCatalog: %d ops with fields, ranges, examples and notes (--json)\n", len(catalog))
	}
	fmt.Fprintln(e.out, "reference: TLML semantics (timing, transitions, chroma key, masks, keyframes, overlays) in --json \"reference\" or docs/tlml-reference.md")
	return ExitOK
}

// timelineProbe reads media container metadata (duration, size, fps, codec, sound).
func timelineProbe(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline probe <file> [--json]")
		return ExitUsage
	}
	path := rest[0]
	if abs, err := pathx.Abs(path); err == nil {
		path = abs
	}
	info := timeline.ProbeFile(path)
	if asJSON {
		data, _ := json.Marshal(info)
		payload := map[string]any{}
		_ = json.Unmarshal(data, &payload)
		_ = writeJSON(e.out, "vivat.cli-timeline-probe@1", payload)
		if info.Duration == nil {
			return ExitError
		}
		return ExitOK
	}
	if info.Duration == nil {
		fmt.Fprintf(e.out, "%s: %s\n", info.Path, info.Message)
		return ExitError
	}
	dur := *info.Duration
	line := fmt.Sprintf("%s: %.3fs", info.Path, dur)
	if info.Width > 0 && info.Height > 0 {
		line += fmt.Sprintf(" %dx%d", info.Width, info.Height)
	}
	if info.FPS > 0 {
		line += fmt.Sprintf(" @%vfps", info.FPS)
	}
	if info.FrameCount > 0 {
		line += fmt.Sprintf(" %d frames", info.FrameCount)
	}
	if info.Codec != "" {
		line += " codec=" + info.Codec
	}
	if info.HasAudio {
		line += " audio=yes"
	} else {
		line += " audio=no"
	}
	fmt.Fprintln(e.out, line)
	return ExitOK
}

// timelineBeats analyses a source's tempo/beat grid (and maps it onto a clip when
// given a timeline path + --clip).
func timelineBeats(e *env, args []string) int {
	fs := newFlagSet("timeline beats")
	srcFlag := fs.String("src", "", "audio/video file to analyse (default: the clip's own source)")
	clipFlag := fs.String("clip", "", "map the beats onto this clip's timeline window")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	var clip *timeline.Clip
	var baseDir string
	src := strings.TrimSpace(*srcFlag)
	if len(rest) == 1 {
		file, _, lerr := timeline.ResolveSource(rest[0])
		if lerr != nil {
			fmt.Fprintln(e.err, lerr)
			return ExitError
		}
		baseDir = filepath.Dir(file)
		if *clipFlag != "" {
			doc, _, lerr := timeline.Load(rest[0])
			if lerr != nil {
				fmt.Fprintln(e.err, lerr)
				return ExitError
			}
			for ti := range doc.Tracks {
				for ci := range doc.Tracks[ti].Clips {
					if doc.Tracks[ti].Clips[ci].ID == *clipFlag {
						c := doc.Tracks[ti].Clips[ci]
						clip = &c
					}
				}
			}
			if clip == nil {
				fmt.Fprintf(e.err, "no clip %s in %s\n", *clipFlag, rest[0])
				return ExitError
			}
			if src == "" {
				src = clip.Src
			}
		}
	}
	if src == "" {
		fmt.Fprintln(e.err, "usage: vivat timeline beats --src <file> | <dir|index.tlml.html> --clip <id> [--json]")
		return ExitUsage
	}
	path := timeline.ResolveSrc(baseDir, src)
	if abs, aerr := pathx.Abs(path); aerr == nil {
		path = abs
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	levels, handled, lerr := renderhost.TryAudioLevels(ctx, path, 0.01)
	if !handled {
		host, herr := render.New()
		if herr != nil {
			fmt.Fprintln(e.err, "beats need the browser audio decoder:", herr)
			return ExitCapability
		}
		defer host.Close()
		levels, lerr = timeline.AudioLevels(ctx, host, path, 0.01)
	}
	if lerr != nil {
		fmt.Fprintln(e.err, lerr)
		return ExitError
	}
	analysis := timeline.AnalyzeBeats(levels.RMS, timeline.BeatAnalyzeOptions{BucketSeconds: levels.BucketSeconds})
	if clip != nil {
		analysis = timeline.ClipBeatsOf(clip.At, clip.In, clip.For, timeline.ClipSpeed(clip), analysis)
	}
	if *asJSON {
		data, _ := json.Marshal(analysis)
		payload := map[string]any{}
		_ = json.Unmarshal(data, &payload)
		_ = writeJSON(e.out, "vivat.cli-timeline-beats@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "bpm=%.0f confidence=%.2f duration=%.2fs onsets=%d beats=%d downbeats=%d\n",
		analysis.BPM, analysis.Confidence, analysis.Duration, len(analysis.Onsets), len(analysis.Beats), len(analysis.Downbeats))
	if strings.TrimSpace(analysis.Warning) != "" {
		fmt.Fprintln(e.err, "warning:", analysis.Warning)
	}
	if len(analysis.Downbeats) > 0 {
		parts := make([]string, 0, min(12, len(analysis.Downbeats)))
		for i, t := range analysis.Downbeats {
			if i >= 12 {
				break
			}
			parts = append(parts, fmt.Sprintf("%.2fs", t))
		}
		fmt.Fprintln(e.out, "downbeats:", strings.Join(parts, " "))
	}
	if len(analysis.Sections) > 0 {
		parts := make([]string, 0, len(analysis.Sections))
		for _, s := range analysis.Sections {
			parts = append(parts, fmt.Sprintf("%s %.2f-%.2fs (e=%.2f)", s.Label, s.Start, s.End, s.Energy))
		}
		fmt.Fprintln(e.out, "sections (heuristic):", strings.Join(parts, " · "))
	}
	if len(analysis.Drops) > 0 {
		parts := make([]string, 0, len(analysis.Drops))
		for _, t := range analysis.Drops {
			parts = append(parts, fmt.Sprintf("%.2fs", t))
		}
		fmt.Fprintln(e.out, "drops:", strings.Join(parts, " "))
	}
	return ExitOK
}

// describeLoudness is one line of measured loudness, shared by the timeline and
// recording doors. Null fields read as "—"; a silent source says so in words.
func describeLoudness(r *timeline.LoudnessReport) string {
	if r == nil {
		return "no loudness measurement"
	}
	if r.IntegratedLufs == nil {
		return fmt.Sprintf("%.2fs · no measurable loudness (silence, or shorter than one 400 ms block)", r.Duration)
	}
	lu := func(v *float64) string {
		if v == nil {
			return "—"
		}
		return fmt.Sprintf("%.1f LUFS", *v)
	}
	db := func(v *float64, unit string) string {
		if v == nil {
			return "—"
		}
		return fmt.Sprintf("%.1f %s", *v, unit)
	}
	rang := "—"
	if r.LoudnessRangeLu != nil {
		rang = fmt.Sprintf("%.1f LU", *r.LoudnessRangeLu)
	}
	return fmt.Sprintf("%.2fs · integrated %s · true peak %s · sample peak %s · max momentary %s · max short-term %s · range %s",
		r.Duration, lu(r.IntegratedLufs), db(r.TruePeakDbtp, "dBTP"), db(r.SamplePeakDbfs, "dBFS"),
		lu(r.MaxMomentaryLufs), lu(r.MaxShortTermLufs), rang)
}

// timelineLoudness measures a source's loudness the way broadcast delivery does
// (ITU-R BS.1770-4 / EBU R128): integrated LUFS, true peak dBTP and range.
// describeLoudnessTarget is the one line comparing a measurement with a delivery target; the
// tolerance (±0.5 LU) is the same one the exporter's correction pass aims for.
func describeLoudnessTarget(target float64, measured *float64) (string, map[string]any) {
	verdict := map[string]any{"target": target, "deviationLu": nil, "withinTolerance": false}
	if measured == nil {
		return fmt.Sprintf("Loudness target %v LUFS — nothing measurable to compare", trimFloatCLI(target)), verdict
	}
	deviation := math.Round((*measured-target)*100) / 100
	within := math.Abs(deviation) <= 0.5
	verdict["deviationLu"] = deviation
	verdict["withinTolerance"] = within
	if within {
		return fmt.Sprintf("Loudness target %v LUFS — on target (%.1f LUFS, within ±0.5 LU)", trimFloatCLI(target), *measured), verdict
	}
	return fmt.Sprintf("Loudness target %v LUFS — off by %+.1f LU (%.1f LUFS)", trimFloatCLI(target), deviation, *measured), verdict
}

func timelineLoudness(e *env, args []string) int {
	fs := newFlagSet("timeline loudness")
	srcFlag := fs.String("src", "", "audio/video file to measure")
	targetFlag := fs.Float64("target", 0, "compare with an integrated loudness target in LUFS (-40..-5): reports the deviation and whether it is within ±0.5 LU")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if *targetFlag != 0 && (math.IsNaN(*targetFlag) || *targetFlag < -40 || *targetFlag > -5) {
		fmt.Fprintln(e.err, "--target is an integrated loudness target in LUFS, between -40 and -5 (e.g. -14)")
		return ExitUsage
	}
	src := strings.TrimSpace(*srcFlag)
	if src == "" && len(rest) == 1 {
		src = strings.TrimSpace(rest[0])
	}
	if src == "" {
		fmt.Fprintln(e.err, "usage: vivat timeline loudness --src <file> [--target <LUFS>] [--json]")
		return ExitUsage
	}
	path := timeline.ResolveSrc("", src)
	if abs, aerr := pathx.Abs(path); aerr == nil {
		path = abs
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	levels, handled, lerr := renderhost.TryAudioLoudness(ctx, path)
	if !handled {
		host, herr := render.New()
		if herr != nil {
			fmt.Fprintln(e.err, "loudness needs the browser audio decoder:", herr)
			return ExitCapability
		}
		defer host.Close()
		levels, lerr = timeline.AudioLoudness(ctx, host, path, timeline.LoudnessOptions{})
	}
	if lerr != nil {
		fmt.Fprintln(e.err, lerr)
		return ExitError
	}
	if levels.Loudness == nil {
		fmt.Fprintln(e.err, "the audio decoder returned no loudness measurement")
		return ExitError
	}
	if *asJSON {
		payload := map[string]any{}
		data, _ := json.Marshal(levels.Loudness)
		_ = json.Unmarshal(data, &payload)
		payload["source"] = path
		if *targetFlag != 0 {
			_, verdict := describeLoudnessTarget(*targetFlag, levels.Loudness.IntegratedLufs)
			for key, value := range verdict {
				payload[key] = value
			}
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-loudness@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "%s — %s\n", path, describeLoudness(levels.Loudness))
	if *targetFlag != 0 {
		verdictLine, _ := describeLoudnessTarget(*targetFlag, levels.Loudness.IntegratedLufs)
		fmt.Fprintln(e.out, verdictLine)
	}
	return ExitOK
}

// timelineTemplates lists the text template catalog (花字/字幕 looks).
func timelineTemplates(e *env, args []string) int {
	fs := newFlagSet("timeline templates")
	category := fs.String("category", "", "filter by category (subtitle|title|label|promo|utility)")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	all := timeline.Templates()
	list := make([]timeline.TextTemplate, 0, len(all))
	for _, tpl := range all {
		if *category != "" && tpl.Category != *category {
			continue
		}
		list = append(list, tpl)
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-templates@1", map[string]any{
			"categories": timeline.TemplateCategories(), "count": len(list), "templates": list,
		})
		return ExitOK
	}
	for _, tpl := range list {
		line := fmt.Sprintf("%-16s %-10s %s", tpl.ID, tpl.Category, tpl.Label)
		if tpl.When != "" {
			line += " — " + tpl.When
		}
		fmt.Fprintln(e.out, line)
	}
	return ExitOK
}

// timelineFonts lists the commercial-safe project font catalog.
func timelineFonts(e *env, args []string) int {
	fs := newFlagSet("timeline fonts")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseLeadingOptionalPositionals(fs, args, 1)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	baseDir := ""
	if len(rest) == 1 {
		_, dir, rerr := timeline.ResolveSource(rest[0])
		if rerr != nil {
			fmt.Fprintln(e.err, rerr)
			return ExitError
		}
		baseDir = dir
	}
	rows := timeline.FontCatalogStatus(baseDir)
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-fonts@1", map[string]any{
			"default": timeline.DefaultFontID(), "count": len(rows), "fonts": rows,
		})
		return ExitOK
	}
	for _, row := range rows {
		mark := "  "
		source := ""
		switch {
		case row.Installed:
			mark = "✓ "
		case row.SystemInstalled:
			mark = "✓ "
			source = " (system: " + row.InstalledFamily + ")"
		}
		fmt.Fprintf(e.out, "%s%-18s %-10s %-22s %s%s\n", mark, row.ID, row.Category, row.Family, row.Label, source)
	}
	return ExitOK
}

// timelineFcpxml exports the cut as FCPXML 1.9 (Final Cut Pro / Resolve / Premiere).
func timelineFcpxml(e *env, args []string) int {
	fs := newFlagSet("timeline fcpxml")
	out := fs.String("out", "", "write the FCPXML to this path (default: print to stdout)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline fcpxml <dir|index.tlml.html> [--out cut.fcpxml] [--json]")
		return ExitUsage
	}
	file, _, rerr := timeline.ResolveSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	doc, warnings, lerr := timeline.Load(rest[0])
	if lerr != nil {
		fmt.Fprintln(e.err, lerr)
		return ExitError
	}
	for _, w := range warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	dir := filepath.Dir(file)
	xml := timeline.ToFcpxml(doc, timeline.FcpxmlOptions{
		FileFor: func(src string) string {
			resolved := timeline.ResolveSrc(dir, src)
			if abs, aerr := pathx.Abs(resolved); aerr == nil {
				return abs
			}
			return resolved
		},
	})
	fidelity := timeline.TimelineFidelity(doc)
	if *asJSON {
		payload := map[string]any{"ok": true, "bytes": len(xml), "fidelity": fidelity}
		if strings.TrimSpace(*out) != "" {
			if werr := os.WriteFile(*out, []byte(xml), 0o644); werr != nil {
				fmt.Fprintln(e.err, werr)
				return ExitError
			}
			payload["out"] = *out
			payload["written"] = true
		} else {
			payload["fcpxml"] = xml
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-fcpxml@1", payload)
		return ExitOK
	}
	if strings.TrimSpace(*out) != "" {
		if werr := os.WriteFile(*out, []byte(xml), 0o644); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
		fmt.Fprintf(e.out, "wrote %s (%d bytes)\n%s\n", *out, len(xml), timeline.FormatFidelity(fidelity))
		return ExitOK
	}
	fmt.Fprint(e.out, xml)
	return ExitOK
}

type motionComponentEntry struct {
	ID       string         `json:"id"`
	Builtin  bool           `json:"builtin"`
	Manifest map[string]any `json:"manifest"`
	Code     string         `json:"code,omitempty"`
}

// timelineComponents lists motion components available to a timeline bundle
// (built-in templates plus <dir>/templates/<id>/).
func timelineComponents(e *env, args []string) int {
	fs := newFlagSet("timeline components")
	asJSON := fs.Bool("json", false, "JSON output")
	withSource := fs.Bool("source", false, "include component.js source in each JSON entry (code field)")
	rest, err := parseLeadingOptionalPositionals(fs, args, 1)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	baseDir := ""
	if len(rest) == 1 {
		_, dir, rerr := timeline.ResolveSource(rest[0])
		if rerr != nil {
			fmt.Fprintln(e.err, rerr)
			return ExitError
		}
		baseDir = dir
	}
	sources := timeline.MotionSourcesFor(baseDir)
	builtinIDs := map[string]bool{}
	for _, m := range timeline.BuiltinMotions() {
		builtinIDs[m.ID] = true
	}
	ids := make([]string, 0, len(sources))
	for id := range sources {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	entries := make([]motionComponentEntry, 0, len(ids))
	for _, id := range ids {
		src, _ := sources[id].(map[string]any)
		manifest, _ := src["manifest"].(map[string]any)
		entry := motionComponentEntry{ID: id, Builtin: builtinIDs[id], Manifest: manifest}
		if *withSource {
			entry.Code, _ = src["code"].(string)
		}
		entries = append(entries, entry)
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-components@1", map[string]any{"count": len(entries), "components": entries})
		return ExitOK
	}
	for _, entry := range entries {
		kind := "custom"
		if entry.Builtin {
			kind = "builtin"
		}
		three := ""
		if v, _ := entry.Manifest["three"].(bool); v {
			three = " three"
		}
		fmt.Fprintf(e.out, "%-26s %-8s%s\n", entry.ID, kind, three)
	}
	return ExitOK
}

// parseLeadingOptionalPositionals parses flags and up to max positional
// arguments that may appear before, after or between flags.
func parseLeadingOptionalPositionals(fs *flag.FlagSet, args []string, max int) ([]string, error) {
	var pos []string
	var flagArgs []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flagArgs = append(flagArgs, arg)
			if !strings.Contains(arg, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				// value may be a boolean's absent value; let the flag set decide by
				// including the next token only for non-bool flags
				name := strings.TrimLeft(arg, "-")
				if f := fs.Lookup(name); f != nil {
					if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !bf.IsBoolFlag() {
						i++
						flagArgs = append(flagArgs, args[i])
					}
				}
			}
			continue
		}
		if len(pos) < max {
			pos = append(pos, arg)
		} else {
			return nil, fmt.Errorf("unexpected positional argument %q", arg)
		}
	}
	if err := parseFlagSet(fs, flagArgs); err != nil {
		return nil, err
	}
	return pos, nil
}
