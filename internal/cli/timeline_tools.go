package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// timelineCheck validates a timeline source and reports issues.
func timelineCheck(e *env, args []string) int {
	fs := newFlagSet("timeline check")
	asJSON := fs.Bool("json", false, "JSON output")
	renderFlag := fs.Bool("render", false, "draw sample frames twice and check determinism")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline check <dir|index.tlml.html> [--render] [--json]")
		return ExitUsage
	}
	report := timeline.CheckFile(rest[0])
	if *renderFlag {
		host, herr := render.New()
		if herr != nil {
			report.Issues = append(report.Issues, timeline.CheckIssue{Severity: "error", Code: "no-renderer", Message: herr.Error()})
			report.OK = false
		} else {
			defer host.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			issues, info, rerr := timeline.RunRenderCheck(ctx, host, rest[0])
			cancel()
			if rerr != nil {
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
		fmt.Fprintf(e.out, "render: %d frame(s) sampled, deterministic=%v\n", len(report.Render.Frames), report.Render.Deterministic)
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

// timelineProbe reads media container metadata (duration, size, fps, codec, sound).
func timelineProbe(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline probe <file> [--json]")
		return ExitUsage
	}
	path := rest[0]
	if abs, err := filepath.Abs(path); err == nil {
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
	if abs, aerr := filepath.Abs(path); aerr == nil {
		path = abs
	}
	host, herr := render.New()
	if herr != nil {
		fmt.Fprintln(e.err, "beats need the browser audio decoder:", herr)
		return ExitCapability
	}
	defer host.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	levels, lerr := timeline.AudioLevels(ctx, host, path, 0.01)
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
	return ExitOK
}

// timelineTemplates lists the text template catalog (花字/字幕 looks).
func timelineTemplates(e *env, args []string) int {
	fs := newFlagSet("timeline templates")
	category := fs.String("category", "", "filter by category (subtitle|title|label|promo|utility)")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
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
	fontDirs := []string{}
	if len(rest) == 1 {
		_, dir, rerr := timeline.ResolveSource(rest[0])
		if rerr != nil {
			fmt.Fprintln(e.err, rerr)
			return ExitError
		}
		fontDirs = append(fontDirs, filepath.Join(filepath.Dir(dir), "fonts"), filepath.Join(dir, "fonts"))
	}
	fonts := timeline.SafeFonts()
	rows := make([]map[string]any, 0, len(fonts))
	for _, f := range fonts {
		installed := false
		fontPath := ""
		for _, d := range fontDirs {
			for _, ext := range []string{".ttf", ".otf"} {
				candidate := filepath.Join(d, f.ID+ext)
				if st, serr := os.Stat(candidate); serr == nil && !st.IsDir() {
					installed = true
					fontPath = candidate
				}
			}
		}
		row := map[string]any{
			"id": f.ID, "label": f.Label, "family": f.Family, "aliases": f.Aliases, "license": f.License,
			"category": f.Category, "installed": installed,
		}
		if fontPath != "" {
			row["fontPath"] = fontPath
		}
		rows = append(rows, row)
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-fonts@1", map[string]any{
			"default": timeline.DefaultFontID(), "count": len(rows), "fonts": rows,
		})
		return ExitOK
	}
	for _, row := range rows {
		mark := "  "
		if row["installed"] == true {
			mark = "✓ "
		}
		fmt.Fprintf(e.out, "%s%-18s %-10s %-22s %s\n", mark, row["id"], row["category"], row["family"], row["label"])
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
			if abs, aerr := filepath.Abs(resolved); aerr == nil {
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
}

// timelineComponents lists motion components available to a timeline bundle
// (built-in templates plus <dir>/templates/<id>/).
func timelineComponents(e *env, args []string) int {
	fs := newFlagSet("timeline components")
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
		entries = append(entries, motionComponentEntry{ID: id, Builtin: builtinIDs[id], Manifest: manifest})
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
	if err := fs.Parse(flagArgs); err != nil {
		return nil, err
	}
	return pos, nil
}
